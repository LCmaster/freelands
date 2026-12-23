package network

import (
	"net/http"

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
	nodes := make([]protocol.KnowledgeNodeSnapshot, len(cat.Nodes))
	for i, n := range cat.Nodes {
		dIDs := make([]string, len(n.DisciplineIDs))
		for j, id := range n.DisciplineIDs {
			dIDs[j] = string(id)
		}
		reqs := make([]protocol.DisciplineRequirementSnapshot, len(n.Requirements))
		for j, r := range n.Requirements {
			reqs[j] = protocol.DisciplineRequirementSnapshot{
				DisciplineID:   string(r.DisciplineID),
				MinProficiency: r.MinProficiency,
			}
		}
		prereqs := make([]string, len(n.PrerequisiteNodeIDs))
		for j, id := range n.PrerequisiteNodeIDs {
			prereqs[j] = string(id)
		}
		related := make([]string, len(n.RelatedNodeIDs))
		for j, id := range n.RelatedNodeIDs {
			related[j] = string(id)
		}
		techs := make([]string, len(n.TechniqueIDs))
		for j, id := range n.TechniqueIDs {
			techs[j] = string(id)
		}
		nodes[i] = protocol.KnowledgeNodeSnapshot{
			ID:                  string(n.ID),
			Name:                n.Name,
			ShortSummary:        n.ShortSummary,
			Description:         n.Description,
			Stratum:             n.Stratum.String(),
			IsPassive:           n.IsPassive,
			PendingDesign:       n.PendingDesign,
			DisciplineIDs:       dIDs,
			SeamID:              string(n.SeamID),
			Requirements:        reqs,
			PrerequisiteNodeIDs: prereqs,
			RelatedNodeIDs:      related,
			TechniqueIDs:        techs,
		}
	}
	techs := make([]protocol.TechniqueDefSnapshot, 0, len(cat.Techniques))
	for _, t := range cat.Techniques {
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
		techs = append(techs, protocol.TechniqueDefSnapshot{
			ID:                        string(t.ID),
			Name:                      t.Name,
			Description:               t.Description,
			DisciplineIDs:             dIDs,
			Requirements:              reqs,
			Lifecycle:                 string(t.Lifecycle),
			Resource:                  string(t.Resource),
			GlobalCost:                t.GlobalCost,
			Allocations:               allocs,
			RequiredWeaponDisciplines: reqW,
			EffectDefined:             t.EffectDefined,
		})
	}
	return &progressionCatalogHandler{
		catalog: protocol.ProgressionCatalogSnapshot{
			Disciplines: discs,
			Seams:       seams,
			Nodes:       nodes,
			Techniques:  techs,
		},
	}
}

func (h *progressionCatalogHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.catalog)
}
