package network

import (
	"net/http"
	"sort"

	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

type progressionCatalogHandler struct {
	catalog protocol.ProgressionCatalogSnapshot
}

func newProgressionCatalogHandler(cat *progression.Catalog) *progressionCatalogHandler {
	if cat == nil {
		cat = progression.DefaultCatalog()
	}
	discs := make([]protocol.DisciplineMetaSnapshot, len(cat.Disciplines))
	for i, d := range cat.Disciplines {
		discs[i] = protocol.DisciplineMetaSnapshot{
			ID:          string(d.ID),
			Name:        d.Name,
			Description: d.Description,
			LeftID:      string(d.LeftID),
			RightID:     string(d.RightID),
		}
	}
	seams := make([]protocol.SeamDefSnapshot, len(cat.Seams))
	for i, sm := range cat.Seams {
		seams[i] = protocol.SeamDefSnapshot{
			ID:            string(sm.ID),
			LeftID:        string(sm.LeftID),
			RightID:       string(sm.RightID),
			ArchetypeName: sm.ArchetypeName,
			Theme:         sm.Theme,
		}
	}
	techIDs := make([]string, 0, len(cat.Techniques))
	for id := range cat.Techniques {
		techIDs = append(techIDs, string(id))
	}
	sort.Strings(techIDs)
	techs := make([]protocol.TechniqueDefSnapshot, 0, len(techIDs))
	for _, rawID := range techIDs {
		t := cat.Techniques[progression.TechniqueID(rawID)]
		dIDs := make([]string, len(t.DisciplineIDs))
		for j, id := range t.DisciplineIDs {
			dIDs[j] = string(id)
		}
		reqs := make([]protocol.DisciplineRequirementSnapshot, len(t.Requirements))
		for j, r := range t.Requirements {
			reqs[j] = protocol.DisciplineRequirementSnapshot{
				DisciplineID:   string(r.DisciplineID),
				MinProficiency: r.MinProficiency,
			}
		}
		prereqs := make([]string, len(t.PrerequisiteTechniqueIDs))
		for j, id := range t.PrerequisiteTechniqueIDs {
			prereqs[j] = string(id)
		}
		related := make([]string, len(t.RelatedTechniqueIDs))
		for j, id := range t.RelatedTechniqueIDs {
			related[j] = string(id)
		}
		allocs := make([]protocol.DisciplineAllocationSnapshot, len(t.Allocations))
		for j, a := range t.Allocations {
			allocs[j] = protocol.DisciplineAllocationSnapshot{
				DisciplineID: string(a.DisciplineID),
				Amount:       a.Amount,
			}
		}
		reqW := make([]string, len(t.RequiredWeaponDisciplines))
		for j, id := range t.RequiredWeaponDisciplines {
			reqW[j] = string(id)
		}
		effectKind := ""
		if t.Effect != nil {
			effectKind = string(t.Effect.Kind)
		}
		techs = append(techs, protocol.TechniqueDefSnapshot{
			ID:                        string(t.ID),
			Name:                      t.Name,
			ShortSummary:              t.ShortSummary,
			Description:               t.Description,
			Stratum:                   t.Stratum.String(),
			SeamID:                    string(t.SeamID),
			DisciplineIDs:             dIDs,
			Requirements:              reqs,
			PrerequisiteTechniqueIDs:  prereqs,
			RelatedTechniqueIDs:       related,
			Lifecycle:                 string(t.Lifecycle),
			Resource:                  string(t.Resource),
			ResourceCost:              t.ResourceCost,
			CooldownMs:                t.CooldownMs,
			GlobalCost:                t.GlobalCost,
			Allocations:               allocs,
			RequiredWeaponDisciplines: reqW,
			EffectKind:                effectKind,
			EffectSummary:             t.EffectSummary,
			EffectDefined:             t.EffectDefined,
		})
	}
	return &progressionCatalogHandler{
		catalog: protocol.ProgressionCatalogSnapshot{
			Disciplines: discs,
			Seams:       seams,
			Techniques:  techs,
		},
	}
}

func (h *progressionCatalogHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, h.catalog)
}
