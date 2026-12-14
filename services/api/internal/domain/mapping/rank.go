package mapping

import (
	"bytes"
	"sort"
	"time"

	"github.com/google/uuid"
)

// MaxHistoryPerKey is how many distinct mappings are kept per
// (workspace, normalized_merchant, normalized_raw_name) key.
const MaxHistoryPerKey = 5

// MaxAlternatives is how many non-default suggestions the UI shows as chips.
const MaxAlternatives = MaxHistoryPerKey - 1

// Entry is one row of item_mapping_history.
type Entry struct {
	ID                 uuid.UUID
	NormalizedMerchant string
	NormalizedRawName  string
	CategoryID         uuid.UUID
	ModifierIDs        []uuid.UUID // canonical: sorted, unique
	DisplayName        *string
	UseCount           int
	LastUsedAt         time.Time
}

// Suggestions is what bill entry / OCR enrichment renders for one item.
type Suggestions struct {
	Default      *Entry  `json:"default_mapping"`
	Alternatives []Entry `json:"alternative_mappings"`
}

// CanonicalModifierIDs sorts (byte order == PostgreSQL uuid order) and
// de-duplicates ids, so equal modifier sets share one unique-index key.
func CanonicalModifierIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i][:], out[j][:]) < 0 })
	return out
}

// targetKey identifies "the same mapping" regardless of which merchant it was
// learned at: same category and same modifier set.
func targetKey(e Entry) string {
	var b bytes.Buffer
	b.Write(e.CategoryID[:])
	for _, m := range CanonicalModifierIDs(e.ModifierIDs) {
		b.Write(m[:])
	}
	return b.String()
}

// less orders history best-first: merchant match, then most recent, then most
// used, then id (total order => deterministic chips).
func less(a, b Entry, merchant string) bool {
	am, bm := a.NormalizedMerchant == merchant, b.NormalizedMerchant == merchant
	if am != bm {
		return am
	}
	if !a.LastUsedAt.Equal(b.LastUsedAt) {
		return a.LastUsedAt.After(b.LastUsedAt)
	}
	if a.UseCount != b.UseCount {
		return a.UseCount > b.UseCount
	}
	return bytes.Compare(a.ID[:], b.ID[:]) < 0
}

// Rank turns all history rows for one normalized raw name (across merchants)
// into suggestions for an item bought at `merchant` (normalized). Mappings
// learned at the same merchant win; identical targets learned elsewhere are
// collapsed into the best-ranked row. The SQL query SuggestMappings implements
// the same ordering.
func Rank(entries []Entry, rawName, merchant string) Suggestions {
	var candidates []Entry
	for _, e := range entries {
		if e.NormalizedRawName == rawName {
			candidates = append(candidates, e)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return less(candidates[i], candidates[j], merchant) })
	seen := map[string]bool{}
	var top []Entry
	for _, e := range candidates {
		k := targetKey(e)
		if seen[k] {
			continue
		}
		seen[k] = true
		top = append(top, e)
		if len(top) == MaxHistoryPerKey {
			break
		}
	}
	if len(top) == 0 {
		return Suggestions{Alternatives: []Entry{}}
	}
	def := top[0]
	return Suggestions{Default: &def, Alternatives: append([]Entry{}, top[1:]...)}
}

// Prune returns the ids to delete so that each (merchant, raw name) key keeps
// only its MaxHistoryPerKey most recently used rows (ties: higher use count,
// then id). Mirrors the PruneMappings SQL query.
func Prune(entries []Entry) []uuid.UUID {
	byKey := map[[2]string][]Entry{}
	for _, e := range entries {
		k := [2]string{e.NormalizedMerchant, e.NormalizedRawName}
		byKey[k] = append(byKey[k], e)
	}
	var drop []uuid.UUID
	for _, list := range byKey {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if !a.LastUsedAt.Equal(b.LastUsedAt) {
				return a.LastUsedAt.After(b.LastUsedAt)
			}
			if a.UseCount != b.UseCount {
				return a.UseCount > b.UseCount
			}
			return bytes.Compare(a.ID[:], b.ID[:]) < 0
		})
		for i := MaxHistoryPerKey; i < len(list); i++ {
			drop = append(drop, list[i].ID)
		}
	}
	sort.Slice(drop, func(i, j int) bool { return bytes.Compare(drop[i][:], drop[j][:]) < 0 })
	return drop
}
