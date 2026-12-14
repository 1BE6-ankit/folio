package service

import (
	"context"
	"strings"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/mapping"
	"github.com/folio/folio/services/api/internal/httpx"
)

func mappingDTO(h gen.ItemMappingHistory, merchant string) MappingDTO {
	return MappingDTO{ID: h.ID, CategoryID: h.CategoryID, ModifierIDs: nonNil(h.ModifierIds), DisplayName: h.DisplayName,
		NormalizedMerchant: h.NormalizedMerchant, MerchantMatch: h.NormalizedMerchant == merchant,
		UseCount: int(h.UseCount), LastUsedAt: h.LastUsedAt}
}

// SuggestMappings returns the default mapping (most recent, same merchant
// first) and up to 4 alternatives for a raw item name.
func (s *Service) SuggestMappings(ctx context.Context, t Tenant, merchant, rawName string) (SuggestionsDTO, error) {
	if strings.TrimSpace(rawName) == "" {
		return SuggestionsDTO{}, httpx.Validation("raw_name is required")
	}
	nm, nr := mapping.NormalizeMerchant(merchant), mapping.NormalizeName(rawName)
	out := SuggestionsDTO{NormalizedMerchant: nm, NormalizedRawName: nr, AlternativeMappings: []MappingDTO{}}
	if nr == "" {
		return out, nil
	}
	rows, err := s.Q.SuggestMappings(ctx, gen.SuggestMappingsParams{WorkspaceID: t.WorkspaceID, NormalizedMerchant: nm, NormalizedRawName: nr})
	if err != nil {
		return SuggestionsDTO{}, err
	}
	for i, r := range rows {
		d := mappingDTO(r, nm)
		if i == 0 {
			out.DefaultMapping = &d
			continue
		}
		out.AlternativeMappings = append(out.AlternativeMappings, d)
	}
	return out, nil
}

// EnrichItems ranks history for many raw names at once (OCR enrichment,
// Phase 4): one query, ranking in Go with the same order as SuggestMappings.
func (s *Service) EnrichItems(ctx context.Context, t Tenant, merchant string, rawNames []string) (map[string]SuggestionsDTO, error) {
	nm := mapping.NormalizeMerchant(merchant)
	norm := make([]string, 0, len(rawNames))
	byNorm := map[string]bool{}
	for _, r := range rawNames {
		if n := mapping.NormalizeName(r); n != "" && !byNorm[n] {
			byNorm[n] = true
			norm = append(norm, n)
		}
	}
	out := map[string]SuggestionsDTO{}
	if len(norm) == 0 {
		return out, nil
	}
	rows, err := s.Q.ListMappingCandidates(ctx, gen.ListMappingCandidatesParams{WorkspaceID: t.WorkspaceID, NormalizedRawNames: norm})
	if err != nil {
		return nil, err
	}
	entries := make([]mapping.Entry, len(rows))
	byID := map[string]gen.ItemMappingHistory{}
	for i, r := range rows {
		entries[i] = mapping.Entry{ID: r.ID, NormalizedMerchant: r.NormalizedMerchant, NormalizedRawName: r.NormalizedRawName,
			CategoryID: r.CategoryID, ModifierIDs: r.ModifierIds, DisplayName: r.DisplayName, UseCount: int(r.UseCount), LastUsedAt: r.LastUsedAt}
		byID[r.ID.String()] = r
	}
	for _, n := range norm {
		ranked := mapping.Rank(entries, n, nm)
		d := SuggestionsDTO{NormalizedMerchant: nm, NormalizedRawName: n, AlternativeMappings: []MappingDTO{}}
		if ranked.Default != nil {
			m := mappingDTO(byID[ranked.Default.ID.String()], nm)
			d.DefaultMapping = &m
		}
		for _, a := range ranked.Alternatives {
			d.AlternativeMappings = append(d.AlternativeMappings, mappingDTO(byID[a.ID.String()], nm))
		}
		out[n] = d
	}
	return out, nil
}
