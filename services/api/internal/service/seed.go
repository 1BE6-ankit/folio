package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
)

type seedNode struct {
	name     string
	color    string
	baseline bool
	children []seedNode
}

// starterTree is the optional starter hierarchy (PRD §6 seed-starter).
var starterTree = []seedNode{
	{name: "Essentials", color: "#10B981", baseline: true, children: []seedNode{
		{name: "Food", children: []seedNode{{name: "Fruits"}, {name: "Vegetables"}, {name: "Dairy"}, {name: "Bakery"}, {name: "Drinks"}, {name: "Snacks"}}},
		{name: "Household"}, {name: "Drugstore"}, {name: "Transport"},
	}},
	{name: "Fixed", color: "#6366F1", baseline: true, children: []seedNode{
		{name: "Rent"}, {name: "Utilities"}, {name: "Insurance"}, {name: "Phone & Internet"},
		{name: "Subscriptions"},
	}},
	{name: "Misc", color: "#F59E0B", baseline: false, children: []seedNode{
		{name: "Clothes"}, {name: "Eating Out"}, {name: "Gifts"}, {name: "Laundry"},
	}},
	{name: "Investments", color: "#8B5CF6", baseline: false, children: []seedNode{
		{name: "Savings Plan"}, {name: "Electronics"},
	}},
}

var starterModifiers = []struct{ name, code, color string }{
	{"Healthy", "+", "#10B981"},
	{"Lazy / Convenience", "-L", "#F59E0B"},
	{"Treat / Extra", "-X", "#F43F5E"},
	{"Vegan", "-LV", "#22C55E"},
}

// SeedReport counts what the seed created (existing items are kept).
type SeedReport struct {
	CategoriesCreated int `json:"categories_created"`
	ModifiersCreated  int `json:"modifiers_created"`
}

// SeedStarter idempotently adds the starter hierarchy and modifiers: nodes
// and modifiers that already exist (by name) are left untouched.
func (s *Service) SeedStarter(ctx context.Context, t Tenant) (SeedReport, error) {
	var rep SeedReport
	err := s.tx(ctx, func(q *gen.Queries) error {
		if err := q.LockCategoryTree(ctx, t.WorkspaceID); err != nil {
			return err
		}
		var add func(parent *uuid.UUID, nodes []seedNode, order int) error
		add = func(parent *uuid.UUID, nodes []seedNode, _ int) error {
			for i, n := range nodes {
				existing, err := q.GetActiveChildByName(ctx, gen.GetActiveChildByNameParams{WorkspaceID: t.WorkspaceID, ParentID: parent, Name: n.name})
				id := existing.ID
				if db.IsNotFound(err) {
					var color *string
					if n.color != "" {
						c := n.color
						color = &c
					}
					c, err := q.CreateCategory(ctx, gen.CreateCategoryParams{WorkspaceID: t.WorkspaceID, ParentID: parent, Name: n.name,
						ColorHex: color, IncludeInBaseline: parent != nil || n.baseline, SortOrder: int32(i)})
					if err != nil {
						return err
					}
					id = c.ID
					rep.CategoriesCreated++
				} else if err != nil {
					return err
				}
				if err := add(&id, n.children, 0); err != nil {
					return err
				}
			}
			return nil
		}
		if err := add(nil, starterTree, 0); err != nil {
			return err
		}
		existing, err := q.ListModifiers(ctx, gen.ListModifiersParams{WorkspaceID: t.WorkspaceID, IncludeArchived: true})
		if err != nil {
			return err
		}
		have := map[string]bool{}
		for _, m := range existing {
			have[lower(m.Name)] = true
		}
		for i, m := range starterModifiers {
			if have[lower(m.name)] {
				continue
			}
			if _, err := q.CreateModifier(ctx, gen.CreateModifierParams{WorkspaceID: t.WorkspaceID, Name: m.name, ShortCode: m.code, ColorHex: m.color, SortOrder: int32(i)}); err != nil {
				if db.IsCode(err, db.CodeUniqueViolation) {
					continue
				}
				return err
			}
			rep.ModifiersCreated++
		}
		return nil
	})
	return rep, mapDBError(err, "seed data")
}
