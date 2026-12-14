package service

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/httpx"
)

var shortCodeRe = regexp.MustCompile(`^\S{1,8}$`)

// ModifierInput is the POST/PATCH /modifiers body.
type ModifierInput struct {
	Name      *string `json:"name"`
	ShortCode *string `json:"short_code"`
	ColorHex  *string `json:"color_hex"`
	SortOrder *int    `json:"sort_order"`
	Archived  *bool   `json:"archived"`
}

func (in *ModifierInput) normalize(create bool) error {
	if in.Name != nil {
		n := strings.Join(strings.Fields(*in.Name), " ")
		if n == "" || utf8.RuneCountInString(n) > 60 {
			return httpx.Validation("name must be 1-60 characters")
		}
		in.Name = &n
	} else if create {
		return httpx.Validation("name is required")
	}
	if in.ShortCode != nil {
		c := strings.TrimSpace(*in.ShortCode)
		if !shortCodeRe.MatchString(c) {
			return httpx.Validation("short_code must be 1-8 characters without spaces (e.g. +, -L, -X)")
		}
		in.ShortCode = &c
	} else if create {
		return httpx.Validation("short_code is required")
	}
	if in.ColorHex != nil {
		c, err := categorytree.NormalizeColor(in.ColorHex)
		if err != nil {
			return httpx.Validation("color_hex must be #RRGGBB")
		}
		in.ColorHex = c
	} else if create {
		c := "#8E95A2"
		in.ColorHex = &c
	}
	return nil
}

// ListModifiers returns the workspace's modifiers.
func (s *Service) ListModifiers(ctx context.Context, t Tenant, includeArchived bool) ([]ModifierDTO, error) {
	ms, err := s.Q.ListModifiers(ctx, gen.ListModifiersParams{WorkspaceID: t.WorkspaceID, IncludeArchived: includeArchived})
	if err != nil {
		return nil, err
	}
	out := make([]ModifierDTO, len(ms))
	for i, m := range ms {
		out[i] = modifierDTO(m)
	}
	return out, nil
}

// CreateModifier creates a modifier (name unique per workspace).
func (s *Service) CreateModifier(ctx context.Context, t Tenant, in ModifierInput) (ModifierDTO, error) {
	if err := in.normalize(true); err != nil {
		return ModifierDTO{}, err
	}
	sort := int32(0)
	if in.SortOrder != nil {
		sort = int32(*in.SortOrder)
	}
	m, err := s.Q.CreateModifier(ctx, gen.CreateModifierParams{WorkspaceID: t.WorkspaceID, Name: *in.Name, ShortCode: *in.ShortCode, ColorHex: *in.ColorHex, SortOrder: sort})
	if err != nil {
		return ModifierDTO{}, mapDBError(err, "modifier")
	}
	return modifierDTO(m), nil
}

// UpdateModifier edits or (un)archives a modifier.
func (s *Service) UpdateModifier(ctx context.Context, t Tenant, id uuid.UUID, in ModifierInput) (ModifierDTO, error) {
	if err := in.normalize(false); err != nil {
		return ModifierDTO{}, err
	}
	var out gen.Modifier
	err := s.tx(ctx, func(q *gen.Queries) error {
		var sort *int32
		if in.SortOrder != nil {
			v := int32(*in.SortOrder)
			sort = &v
		}
		m, err := q.UpdateModifier(ctx, gen.UpdateModifierParams{WorkspaceID: t.WorkspaceID, ID: id, Name: in.Name, ShortCode: in.ShortCode, ColorHex: in.ColorHex, SortOrder: sort})
		if err != nil {
			return err
		}
		out = m
		if in.Archived != nil {
			out, err = q.SetModifierArchived(ctx, gen.SetModifierArchivedParams{WorkspaceID: t.WorkspaceID, ID: id, Archived: *in.Archived})
		}
		return err
	})
	if err != nil {
		return ModifierDTO{}, mapDBError(err, "modifier")
	}
	return modifierDTO(out), nil
}

// DeleteModifier archives (default) or hard-deletes a modifier. Hard delete
// removes its tags from bills/items and purges mappings that used it.
func (s *Service) DeleteModifier(ctx context.Context, t Tenant, id uuid.UUID, mode string) error {
	switch mode {
	case "", "archive":
		_, err := s.Q.SetModifierArchived(ctx, gen.SetModifierArchivedParams{WorkspaceID: t.WorkspaceID, ID: id, Archived: true})
		return mapDBError(err, "modifier")
	case "delete":
		n, err := s.Q.DeleteModifier(ctx, gen.DeleteModifierParams{WorkspaceID: t.WorkspaceID, ID: id})
		if err != nil {
			return mapDBError(err, "modifier")
		}
		if n == 0 {
			return httpx.NotFound("modifier")
		}
		return nil
	}
	return httpx.Validation("mode must be archive or delete")
}
