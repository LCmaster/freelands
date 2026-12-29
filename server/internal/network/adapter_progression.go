package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

func (a *gameAdapter) subscribeProgression() []func() {
	return []func(){
		events.On(a.bus, func(evt gameevents.TechniqueDiscoverResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionTechniqueDiscover, protocol.TechniqueDiscoverResponsePayload{
				TechniqueID: evt.TechniqueID,
				Success:     evt.Success,
			})
		}),
		events.On(a.bus, func(evt gameevents.LoadoutUpdateResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionLoadoutUpdate, protocol.LoadoutUpdateResponsePayload{
				Success: evt.Success,
				Loadout: evt.Loadout,
			})
		}),
		events.On(a.bus, func(evt gameevents.TechniqueToggleResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionTechniqueToggle, protocol.TechniqueToggleResponsePayload{
				TechniqueID: evt.TechniqueID,
				Active:      evt.Active,
			})
		}),
		events.On(a.bus, func(evt gameevents.TechniqueUseResolved) {
			a.sendResponse(evt.SessionID, evt.CorrelationID, protocol.ActionTechniqueUse, protocol.TechniqueUseResponsePayload{
				TechniqueID:    evt.TechniqueID,
				Queued:         evt.Queued,
				Active:         evt.Active,
				CooldownMs:     evt.CooldownMs,
				RestoredHealth: evt.RestoredHealth,
			})
		}),
		events.On(a.bus, func(evt gameevents.PlayerProgressionUpdated) {
			masteries := make([]protocol.DisciplineMasterySnapshot, 0, len(evt.Masteries))
			for _, m := range evt.Masteries {
				masteries = append(masteries, protocol.DisciplineMasterySnapshot{
					DisciplineID: m.DisciplineID,
					Primary: protocol.MasteryEffectSnapshot{
						Label:            m.Primary.Label,
						Qualitative:      m.Primary.Qualitative,
						EndpointsPending: m.Primary.EndpointsPending,
						CurrentPercent:   m.Primary.CurrentPercent,
						MaxPercent:       m.Primary.MaxPercent,
					},
					Secondary: protocol.MasteryEffectSnapshot{
						Label:            m.Secondary.Label,
						Qualitative:      m.Secondary.Qualitative,
						EndpointsPending: m.Secondary.EndpointsPending,
						CurrentPercent:   m.Secondary.CurrentPercent,
						MaxPercent:       m.Secondary.MaxPercent,
					},
				})
			}
			eqStatus := make([]protocol.EquippedTechniqueStatusSnapshot, 0, len(evt.EquippedStatus))
			for _, es := range evt.EquippedStatus {
				eqStatus = append(eqStatus, protocol.EquippedTechniqueStatusSnapshot{
					TechniqueID:       es.TechniqueID,
					Usable:            es.Usable,
					UnavailableReason: es.UnavailableReason,
					SustainedActive:   es.SustainedActive,
				})
			}
			var catSnap *protocol.ProgressionCatalogSnapshot
			if evt.Catalog != nil {
				catSnap = encodeProgressionCatalog(evt.Catalog)
			}
			a.sendEvent(evt.SessionID, protocol.ActionPlayerProgression, protocol.PlayerProgressionPayload{
				StageID:                evt.StageID.String(),
				EntityID:               evt.EntityID.String(),
				Proficiencies:          evt.Proficiencies,
				HighestStratum:         evt.HighestStratum,
				GlobalCapacity:         evt.GlobalCapacity,
				Masteries:              masteries,
				DiscoveredTechniques:   evt.DiscoveredTechniques,
				Loadout:                evt.Loadout,
				EquippedStatus:         eqStatus,
				AtPlaceOfContemplation: evt.AtPlaceOfContemplation,
				QueuedTechniqueID:      evt.QueuedTechniqueID,
				CooldownsMs:            evt.CooldownsMs,
				Catalog:                catSnap,
			}, true)
		}),
	}
}

func (a *gameAdapter) handleProgressionInbound(sessionID netevents.SessionID, msg protocol.Message) bool {
	switch msg.Action {
	case protocol.ActionTechniqueDiscover:
		req, err := protocol.DecodePayload[protocol.TechniqueDiscoverRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.TechniqueDiscoverRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueID:   req.TechniqueID,
		})

	case protocol.ActionLoadoutUpdate:
		req, err := protocol.DecodePayload[protocol.LoadoutUpdateRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.LoadoutUpdateRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueIDs:  req.TechniqueIDs,
		})

	case protocol.ActionTechniqueToggle:
		req, err := protocol.DecodePayload[protocol.TechniqueToggleRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.TechniqueToggleRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueID:   req.TechniqueID,
			Active:        *req.Active,
		})

	case protocol.ActionTechniqueUse:
		req, err := protocol.DecodePayload[protocol.TechniqueUseRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.TechniqueUseRequested{
			SessionID:     sessionID,
			CorrelationID: msg.RequestID,
			TechniqueID:   req.TechniqueID,
		})
	default:
		return false
	}
	return true
}

func encodeProgressionCatalog(cat *gameevents.ProgressionCatalogView) *protocol.ProgressionCatalogSnapshot {
	discs := make([]protocol.DisciplineMetaSnapshot, len(cat.Disciplines))
	for i, d := range cat.Disciplines {
		discs[i] = protocol.DisciplineMetaSnapshot{
			ID:          d.ID,
			Name:        d.Name,
			Description: d.Description,
			LeftID:      d.LeftID,
			RightID:     d.RightID,
		}
	}
	seams := make([]protocol.SeamDefSnapshot, len(cat.Seams))
	for i, sm := range cat.Seams {
		seams[i] = protocol.SeamDefSnapshot{
			ID:            sm.ID,
			LeftID:        sm.LeftID,
			RightID:       sm.RightID,
			ArchetypeName: sm.ArchetypeName,
			Theme:         sm.Theme,
		}
	}
	techs := make([]protocol.TechniqueDefSnapshot, len(cat.Techniques))
	for i, t := range cat.Techniques {
		reqs := make([]protocol.DisciplineRequirementSnapshot, len(t.Requirements))
		for j, r := range t.Requirements {
			reqs[j] = protocol.DisciplineRequirementSnapshot{
				DisciplineID:   r.DisciplineID,
				MinProficiency: r.MinProficiency,
			}
		}
		allocs := make([]protocol.DisciplineAllocationSnapshot, len(t.Allocations))
		for j, a := range t.Allocations {
			allocs[j] = protocol.DisciplineAllocationSnapshot{
				DisciplineID: a.DisciplineID,
				Amount:       a.Amount,
			}
		}
		techs[i] = protocol.TechniqueDefSnapshot{
			ID:                        t.ID,
			Name:                      t.Name,
			ShortSummary:              t.ShortSummary,
			Description:               t.Description,
			Stratum:                   t.Stratum,
			SeamID:                    t.SeamID,
			DisciplineIDs:             t.DisciplineIDs,
			Requirements:              reqs,
			PrerequisiteTechniqueIDs:  t.PrerequisiteTechniqueIDs,
			RelatedTechniqueIDs:       t.RelatedTechniqueIDs,
			Lifecycle:                 t.Lifecycle,
			Resource:                  t.Resource,
			ResourceCost:              t.ResourceCost,
			CooldownMs:                t.CooldownMs,
			GlobalCost:                t.GlobalCost,
			Allocations:               allocs,
			RequiredWeaponDisciplines: t.RequiredWeaponDisciplines,
			EffectKind:                t.EffectKind,
			EffectSummary:             t.EffectSummary,
			EffectDefined:             t.EffectDefined,
		}
	}
	return &protocol.ProgressionCatalogSnapshot{
		Disciplines: discs,
		Seams:       seams,
		Techniques:  techs,
	}
}
