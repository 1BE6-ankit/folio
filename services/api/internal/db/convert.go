package db

import (
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/domain/mapping"
)

// CategoryNode converts a stored category into the tree domain type.
func CategoryNode(c gen.Category) categorytree.Node {
	return categorytree.Node{
		ID:                c.ID,
		ParentID:          c.ParentID,
		RootUmbrellaID:    c.RootUmbrellaID,
		Path:              c.Path,
		Depth:             int(c.Depth),
		Name:              c.Name,
		ColorHex:          c.ColorHex,
		Icon:              c.Icon,
		IncludeInBaseline: c.IncludeInBaseline,
		SortOrder:         int(c.SortOrder),
		Archived:          c.ArchivedAt != nil,
	}
}

// CategoryNodes converts a slice of stored categories.
func CategoryNodes(cs []gen.Category) []categorytree.Node {
	out := make([]categorytree.Node, len(cs))
	for i, c := range cs {
		out[i] = CategoryNode(c)
	}
	return out
}

// MappingEntry converts a stored mapping-history row into the ranking type.
func MappingEntry(h gen.ItemMappingHistory) mapping.Entry {
	return mapping.Entry{
		ID:                 h.ID,
		NormalizedMerchant: h.NormalizedMerchant,
		NormalizedRawName:  h.NormalizedRawName,
		CategoryID:         h.CategoryID,
		ModifierIDs:        h.ModifierIds,
		DisplayName:        h.DisplayName,
		UseCount:           int(h.UseCount),
		LastUsedAt:         h.LastUsedAt,
	}
}
