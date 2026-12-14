package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/httpx"
)

// UmbrellaPalette is the curated default umbrella palette (PRD §7.1); new
// roots created without a color take the first unused entry.
var UmbrellaPalette = []string{"#10B981", "#6366F1", "#F59E0B", "#8B5CF6", "#0EA5E9", "#F43F5E"}

func categoryDTO(n categorytree.Node, idx *categorytree.Index) CategoryDTO {
	ids, _ := categorytree.ParsePath(n.Path)
	anc := []uuid.UUID{}
	if len(ids) > 1 {
		anc = ids[:len(ids)-1]
	}
	return CategoryDTO{ID: n.ID, ParentID: n.ParentID, RootUmbrellaID: n.RootUmbrellaID, AncestorIDs: anc, Depth: n.Depth,
		Name: n.Name, ColorHex: n.ColorHex, EffectiveColor: idx.EffectiveColor(n.ID), Icon: n.Icon,
		IncludeInBaseline: n.IncludeInBaseline, SortOrder: n.SortOrder, Archived: n.Archived}
}

func (s *Service) loadNodes(ctx context.Context, q *gen.Queries, ws uuid.UUID) ([]categorytree.Node, *categorytree.Index, error) {
	cs, err := q.ListCategories(ctx, gen.ListCategoriesParams{WorkspaceID: ws, IncludeArchived: true})
	if err != nil {
		return nil, nil, err
	}
	nodes := db.CategoryNodes(cs)
	return nodes, categorytree.NewIndex(nodes), nil
}

// ListCategories returns the flat list and the nested tree.
func (s *Service) ListCategories(ctx context.Context, t Tenant, includeArchived bool) (CategoriesDTO, error) {
	nodes, idx, err := s.loadNodes(ctx, s.Q, t.WorkspaceID)
	if err != nil {
		return CategoriesDTO{}, err
	}
	tree, err := categorytree.BuildTree(nodes, includeArchived)
	if err != nil {
		return CategoriesDTO{}, err
	}
	out := CategoriesDTO{Categories: []CategoryDTO{}, Tree: []*CategoryTreeDTO{}}
	for _, n := range nodes {
		if includeArchived || !n.Archived {
			out.Categories = append(out.Categories, categoryDTO(n, idx))
		}
	}
	var conv func([]*categorytree.TreeNode) []*CategoryTreeDTO
	conv = func(list []*categorytree.TreeNode) []*CategoryTreeDTO {
		res := make([]*CategoryTreeDTO, 0, len(list))
		for _, tn := range list {
			res = append(res, &CategoryTreeDTO{CategoryDTO: categoryDTO(tn.Node, idx), Children: conv(tn.Children)})
		}
		return res
	}
	out.Tree = conv(tree)
	return out, nil
}

// CategoryInput is the POST /categories body.
type CategoryInput struct {
	ParentID          *uuid.UUID `json:"parent_id"`
	Name              string     `json:"name"`
	ColorHex          *string    `json:"color_hex"`
	Icon              *string    `json:"icon"`
	IncludeInBaseline *bool      `json:"include_in_baseline"`
	SortOrder         *int       `json:"sort_order"`
}

func normalizeIcon(icon *string) (*string, error) {
	if icon == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*icon)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > 64 {
		return nil, httpx.Validation("icon must be at most 64 characters")
	}
	return &v, nil
}

// CreateCategory creates a category anywhere in the tree. It is idempotent
// for inline creation while tagging: an active sibling with the same name
// (case-insensitive) is returned instead (created=false).
func (s *Service) CreateCategory(ctx context.Context, t Tenant, in CategoryInput) (CategoryDTO, bool, error) {
	name, err := categorytree.NormalizeName(in.Name)
	if err != nil {
		return CategoryDTO{}, false, mapDomainError(err)
	}
	color, err := categorytree.NormalizeColor(in.ColorHex)
	if err != nil {
		return CategoryDTO{}, false, mapDomainError(err)
	}
	icon, err := normalizeIcon(in.Icon)
	if err != nil {
		return CategoryDTO{}, false, err
	}
	nodes, idx, err := s.loadNodes(ctx, s.Q, t.WorkspaceID)
	if err != nil {
		return CategoryDTO{}, false, err
	}
	if in.ParentID != nil {
		parent, ok := idx.Get(*in.ParentID)
		if !ok {
			return CategoryDTO{}, false, httpx.NotFound("parent category")
		}
		if _, err := categorytree.NewChild(uuid.New(), &parent, name, color); err != nil {
			return CategoryDTO{}, false, mapDomainError(err)
		}
	} else if color == nil {
		c := nextPaletteColor(nodes)
		color = &c
	}
	if existing, err := s.Q.GetActiveChildByName(ctx, gen.GetActiveChildByNameParams{WorkspaceID: t.WorkspaceID, ParentID: in.ParentID, Name: name}); err == nil {
		return categoryDTO(db.CategoryNode(existing), idx), false, nil
	}
	baseline := true
	if in.IncludeInBaseline != nil {
		baseline = *in.IncludeInBaseline
	}
	sortOrder := int32(0)
	if in.SortOrder != nil {
		sortOrder = int32(*in.SortOrder)
	}
	c, err := s.Q.CreateCategory(ctx, gen.CreateCategoryParams{WorkspaceID: t.WorkspaceID, ParentID: in.ParentID, Name: name,
		ColorHex: color, Icon: icon, IncludeInBaseline: baseline, SortOrder: sortOrder})
	if db.IsCode(err, db.CodeUniqueViolation) {
		// Lost a race with a concurrent inline create of the same name.
		if existing, gerr := s.Q.GetActiveChildByName(ctx, gen.GetActiveChildByNameParams{WorkspaceID: t.WorkspaceID, ParentID: in.ParentID, Name: name}); gerr == nil {
			return s.categoryByID(ctx, t, existing.ID, false)
		}
	}
	if err != nil {
		return CategoryDTO{}, false, mapDBError(err, "category")
	}
	return s.categoryByID(ctx, t, c.ID, true)
}

func (s *Service) categoryByID(ctx context.Context, t Tenant, id uuid.UUID, created bool) (CategoryDTO, bool, error) {
	_, idx, err := s.loadNodes(ctx, s.Q, t.WorkspaceID)
	if err != nil {
		return CategoryDTO{}, false, err
	}
	n, ok := idx.Get(id)
	if !ok {
		return CategoryDTO{}, false, httpx.NotFound("category")
	}
	return categoryDTO(n, idx), created, nil
}

func nextPaletteColor(nodes []categorytree.Node) string {
	used := map[string]bool{}
	roots := 0
	for _, n := range nodes {
		if n.IsRoot() && !n.Archived {
			roots++
			if n.ColorHex != nil {
				used[*n.ColorHex] = true
			}
		}
	}
	for _, c := range UmbrellaPalette {
		if !used[c] {
			return c
		}
	}
	return UmbrellaPalette[roots%len(UmbrellaPalette)]
}

// CategoryPatch is the PATCH /categories/{id} body.
type CategoryPatch struct {
	Name              *string `json:"name"`
	ColorHex          *string `json:"color_hex"`
	ClearColor        bool    `json:"clear_color"`
	Icon              *string `json:"icon"`
	IncludeInBaseline *bool   `json:"include_in_baseline"`
	SortOrder         *int    `json:"sort_order"`
	Archived          *bool   `json:"archived"`
}

// UpdateCategory renames, recolors, toggles baseline, reorders or
// (un)archives a category.
func (s *Service) UpdateCategory(ctx context.Context, t Tenant, id uuid.UUID, in CategoryPatch) (CategoryDTO, error) {
	p := gen.UpdateCategoryParams{WorkspaceID: t.WorkspaceID, ID: id, ClearColor: in.ClearColor, IncludeInBaseline: in.IncludeInBaseline}
	if in.Name != nil {
		n, err := categorytree.NormalizeName(*in.Name)
		if err != nil {
			return CategoryDTO{}, mapDomainError(err)
		}
		p.Name = &n
	}
	if in.ColorHex != nil {
		c, err := categorytree.NormalizeColor(in.ColorHex)
		if err != nil {
			return CategoryDTO{}, mapDomainError(err)
		}
		p.ColorHex = c
	}
	icon, err := normalizeIcon(in.Icon)
	if err != nil {
		return CategoryDTO{}, err
	}
	p.Icon = icon
	if in.SortOrder != nil {
		v := int32(*in.SortOrder)
		p.SortOrder = &v
	}
	err = s.tx(ctx, func(q *gen.Queries) error {
		c, err := q.UpdateCategory(ctx, p)
		if err != nil {
			return err
		}
		if in.ClearColor && c.ParentID == nil {
			return httpx.Validation("root umbrellas must keep a color")
		}
		if in.Archived != nil {
			if *in.Archived {
				_, err = q.ArchiveCategorySubtree(ctx, gen.ArchiveCategorySubtreeParams{WorkspaceID: t.WorkspaceID, CategoryID: id})
			} else if c.ArchivedAt != nil {
				if _, err = q.UnarchiveCategory(ctx, gen.UnarchiveCategoryParams{WorkspaceID: t.WorkspaceID, ID: id}); db.IsNotFound(err) {
					return httpx.Validation("unarchive the parent category first")
				}
			}
		}
		return err
	})
	if err != nil {
		return CategoryDTO{}, mapDBError(err, "category")
	}
	dto, _, err := s.categoryByID(ctx, t, id, false)
	return dto, err
}

// MoveInput is the POST /categories/{id}/move body.
type MoveInput struct {
	ParentID *uuid.UUID `json:"parent_id"`
	ColorHex *string    `json:"color_hex"` // color for a node promoted to an umbrella
}

// MoveCategory reparents a subtree. The move is planned (and cycle-checked)
// in the domain layer, then applied set-wise under a per-workspace lock; the
// SQL re-checks the cycle condition and a deferred trigger re-validates paths.
func (s *Service) MoveCategory(ctx context.Context, t Tenant, id uuid.UUID, in MoveInput) (CategoryDTO, error) {
	color, err := categorytree.NormalizeColor(in.ColorHex)
	if err != nil {
		return CategoryDTO{}, mapDomainError(err)
	}
	err = s.tx(ctx, func(q *gen.Queries) error {
		if err := q.LockCategoryTree(ctx, t.WorkspaceID); err != nil {
			return err
		}
		_, idx, err := s.loadNodes(ctx, q, t.WorkspaceID)
		if err != nil {
			return err
		}
		plan, err := idx.PlanMove(id, in.ParentID)
		if err != nil {
			return mapDomainError(err)
		}
		if plan.Noop {
			return nil
		}
		if plan.BecomesRoot && color == nil {
			if c := idx.EffectiveColor(id); c != "" {
				color = &c
			}
		}
		n, err := q.MoveCategorySubtree(ctx, gen.MoveCategorySubtreeParams{WorkspaceID: t.WorkspaceID, CategoryID: id, NewParentID: in.ParentID, RootColor: color})
		if err != nil {
			return err
		}
		if int(n) != len(plan.Updates) {
			return httpx.Conflict("concurrent_change", "the category tree changed during the move; retry")
		}
		return nil
	})
	if err != nil {
		return CategoryDTO{}, mapDBError(err, "category")
	}
	dto, _, err := s.categoryByID(ctx, t, id, false)
	return dto, err
}

// DeleteCategory archives a subtree (default) or hard-deletes it, first
// reassigning every bill / item / template that uses it to reassignTo.
func (s *Service) DeleteCategory(ctx context.Context, t Tenant, id uuid.UUID, mode string, reassignTo *uuid.UUID) error {
	switch mode {
	case "", "archive":
		n, err := s.Q.ArchiveCategorySubtree(ctx, gen.ArchiveCategorySubtreeParams{WorkspaceID: t.WorkspaceID, CategoryID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			if _, err := s.Q.GetCategory(ctx, gen.GetCategoryParams{WorkspaceID: t.WorkspaceID, ID: id}); err != nil {
				return mapDBError(err, "category")
			}
		}
		return nil
	case "delete":
	default:
		return httpx.Validation("mode must be archive or delete")
	}
	err := s.tx(ctx, func(q *gen.Queries) error {
		if err := q.LockCategoryTree(ctx, t.WorkspaceID); err != nil {
			return err
		}
		node, err := q.GetCategory(ctx, gen.GetCategoryParams{WorkspaceID: t.WorkspaceID, ID: id})
		if err != nil {
			return err
		}
		usage, err := q.CountCategorySubtreeUsage(ctx, gen.CountCategorySubtreeUsageParams{WorkspaceID: t.WorkspaceID, CategoryID: id})
		if err != nil {
			return err
		}
		inUse := usage.ItemCount + usage.BillCount + usage.TemplateCount
		if inUse > 0 {
			if reassignTo == nil {
				return httpx.Conflict("category_in_use", "the category subtree is in use; pass reassign_to or archive it").
					WithDetail("item_count", usage.ItemCount).WithDetail("bill_count", usage.BillCount).
					WithDetail("template_count", usage.TemplateCount)
			}
			target, err := q.GetCategory(ctx, gen.GetCategoryParams{WorkspaceID: t.WorkspaceID, ID: *reassignTo})
			if err != nil {
				return httpx.NotFound("reassign_to category")
			}
			if target.ArchivedAt != nil || categorytree.IsDescendantPath(target.Path, node.Path) {
				return httpx.Validation("reassign_to must be an active category outside the deleted subtree")
			}
			if _, err := q.ReassignSubtreeItems(ctx, gen.ReassignSubtreeItemsParams{WorkspaceID: t.WorkspaceID, CategoryID: id, TargetID: target.ID}); err != nil {
				return err
			}
			if _, err := q.ReassignSubtreeBillOverviews(ctx, gen.ReassignSubtreeBillOverviewsParams{WorkspaceID: t.WorkspaceID, CategoryID: id, TargetID: &target.ID}); err != nil {
				return err
			}
			if _, err := q.ReassignSubtreeTemplates(ctx, gen.ReassignSubtreeTemplatesParams{WorkspaceID: t.WorkspaceID, CategoryID: id, TargetID: target.ID}); err != nil {
				return err
			}
		}
		_, err = q.DeleteCategorySubtree(ctx, gen.DeleteCategorySubtreeParams{WorkspaceID: t.WorkspaceID, CategoryID: id})
		return err
	})
	return mapDBError(err, "category")
}
