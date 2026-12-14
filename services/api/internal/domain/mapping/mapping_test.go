package mapping

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"Bio Blattspinat":          "bio blattspinat",
		"  BIO  Blattspinat*450g ": "bio blattspinat 450g",
		"Müller Milch 1,5%":        "muller milch 1 5%",
		"Muller Milch 1.5 %":       "muller milch 1 5 %",
		"Straße":                   "strasse",
		"STRASSE":                  "strasse",
		"ToiPa 8x150Bl.":           "toipa 8x150bl",
		"Pfand -0,25":              "pfand 0 25",
		"Ｆｕｌｌｗｉｄｔｈ":                "fullwidth",
		"Crème brûlée":             "creme brulee",
		"***":                      "",
		"":                         "",
	}
	for in, want := range cases {
		if got := NormalizeName(in); got != want {
			t.Errorf("NormalizeName(%q) = %q want %q", in, got, want)
		}
	}
}

func TestNormalizeMerchant(t *testing.T) {
	cases := map[string]string{
		"PENNY Markt GmbH":                "penny markt",
		"Penny Markt":                     "penny markt",
		"dm-drogerie markt GmbH + Co. KG": "dm drogerie markt",
		"Lidl":                            "lidl",
		"AG":                              "ag", // never strip the only token
		"Amazon EU S.à r.l.":              "amazon eu s a r l",
	}
	for in, want := range cases {
		if got := NormalizeMerchant(in); got != want {
			t.Errorf("NormalizeMerchant(%q) = %q want %q", in, got, want)
		}
	}
}

func TestCanonicalModifierIDs(t *testing.T) {
	a := uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	b := uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	c := uuid.MustParse("f0000000-0000-0000-0000-000000000000")
	got := CanonicalModifierIDs([]uuid.UUID{c, a, b, a})
	if len(got) != 3 || got[0] != a || got[1] != b || got[2] != c {
		t.Fatalf("got %v", got)
	}
	if got := CanonicalModifierIDs(nil); got == nil || len(got) != 0 {
		t.Fatal("nil must canonicalize to an empty (non-nil) slice for '{}'")
	}
}

func TestRankPrefersMerchantThenRecency(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	shake, salad, smoothie, juice := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	healthy := uuid.New()
	e := func(merchant string, cat uuid.UUID, mods []uuid.UUID, ago time.Duration, uses int) Entry {
		return Entry{ID: uuid.New(), NormalizedMerchant: merchant, NormalizedRawName: "bio blattspinat",
			CategoryID: cat, ModifierIDs: mods, UseCount: uses, LastUsedAt: now.Add(-ago)}
	}
	entries := []Entry{
		e("penny", shake, nil, 48*time.Hour, 9),
		e("penny", salad, []uuid.UUID{healthy}, 24*time.Hour, 1), // most recent at penny -> default
		e("lidl", smoothie, nil, time.Hour, 3),                   // newer, but other merchant
		e("lidl", shake, nil, 2*time.Hour, 1),                    // same target as penny/shake -> collapsed
		e("", juice, nil, 72*time.Hour, 1),
		{ID: uuid.New(), NormalizedMerchant: "penny", NormalizedRawName: "other item", CategoryID: juice, LastUsedAt: now},
	}
	s := Rank(entries, "bio blattspinat", "penny")
	if s.Default == nil || s.Default.CategoryID != salad {
		t.Fatalf("default = %+v", s.Default)
	}
	var cats []uuid.UUID
	for _, a := range s.Alternatives {
		cats = append(cats, a.CategoryID)
	}
	if len(cats) != 3 || cats[0] != shake || cats[1] != smoothie || cats[2] != juice {
		t.Fatalf("alternatives = %v", cats)
	}
	if s.Alternatives[0].NormalizedMerchant != "penny" {
		t.Fatal("collapsed duplicate must keep the merchant-matching row")
	}
	// Same modifier set + same category but different modifier order => same target.
	m1, m2 := uuid.New(), uuid.New()
	dup := Rank([]Entry{e("x", shake, []uuid.UUID{m1, m2}, time.Hour, 1), e("x", shake, []uuid.UUID{m2, m1}, 2*time.Hour, 1)}, "bio blattspinat", "x")
	if len(dup.Alternatives) != 0 {
		t.Fatal("modifier order must not create distinct suggestions")
	}
	if empty := Rank(nil, "x", "y"); empty.Default != nil || empty.Alternatives == nil {
		t.Fatal("empty history => no default, empty alternatives")
	}
}

func TestRankCapsAtFive(t *testing.T) {
	now := time.Now()
	var entries []Entry
	for i := 0; i < 9; i++ {
		entries = append(entries, Entry{ID: uuid.New(), NormalizedMerchant: "m", NormalizedRawName: "milk",
			CategoryID: uuid.New(), LastUsedAt: now.Add(-time.Duration(i) * time.Minute)})
	}
	s := Rank(entries, "milk", "m")
	if s.Default.CategoryID != entries[0].CategoryID || len(s.Alternatives) != MaxAlternatives {
		t.Fatalf("default=%v alts=%d", s.Default.CategoryID, len(s.Alternatives))
	}
	for i, a := range s.Alternatives {
		if a.CategoryID != entries[i+1].CategoryID {
			t.Fatalf("alternative %d out of order", i)
		}
	}
}

func TestPruneKeepsFiveMostRecentPerKey(t *testing.T) {
	now := time.Now()
	var entries []Entry
	var oldest []uuid.UUID
	for i := 0; i < 7; i++ {
		e := Entry{ID: uuid.New(), NormalizedMerchant: "penny", NormalizedRawName: "eggs", CategoryID: uuid.New(),
			LastUsedAt: now.Add(-time.Duration(i) * time.Hour)}
		entries = append(entries, e)
		if i >= 5 {
			oldest = append(oldest, e.ID)
		}
	}
	// A different key with 2 rows is untouched.
	for i := 0; i < 2; i++ {
		entries = append(entries, Entry{ID: uuid.New(), NormalizedMerchant: "lidl", NormalizedRawName: "eggs", CategoryID: uuid.New(), LastUsedAt: now})
	}
	drop := Prune(entries)
	if len(drop) != 2 {
		t.Fatalf("drop = %v", drop)
	}
	want := map[uuid.UUID]bool{oldest[0]: true, oldest[1]: true}
	for _, id := range drop {
		if !want[id] {
			t.Fatalf("dropped a recent row %s", id)
		}
	}
}
