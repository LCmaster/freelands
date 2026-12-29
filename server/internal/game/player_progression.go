package game

import (
	"context"
	"sort"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func loadPlayerProgressionState(store character.ProgressionStore, cat *progression.Catalog, log *logger.Logger, ch character.Character) (progression.CharacterState, error) {
	state := progression.NewCharacterState()
	if store == nil {
		return state, nil
	}
	rec, err := store.LoadCharacterProgression(context.Background(), ch.ID)
	if err != nil {
		return state, err
	}
	for _, id := range rec.DiscoveredTechniques {
		if id == "" {
			if log != nil {
				log.Warn("Ignoring empty persisted discovered technique ID", logger.String("character_id", ch.ID.String()))
			}
			continue
		}
		if cat != nil {
			if _, ok := cat.Technique(id); !ok {
				if log != nil {
					log.Warn("Ignoring obsolete persisted discovered technique", logger.String("character_id", ch.ID.String()), logger.String("technique_id", string(id)))
				}
				continue
			}
		}
		state.DiscoveredTechniques[id] = true
	}
	seen := make(map[progression.TechniqueID]bool, len(rec.Loadout))
	for _, id := range rec.Loadout {
		if len(state.Loadout) >= progression.MaxEquippedTechniques {
			if log != nil {
				log.Warn("Truncating persisted loadout beyond max slots", logger.String("character_id", ch.ID.String()), logger.String("technique_id", string(id)))
			}
			break
		}
		if id == "" || seen[id] {
			if log != nil {
				log.Warn("Ignoring invalid or duplicate persisted loadout entry", logger.String("character_id", ch.ID.String()), logger.String("technique_id", string(id)))
			}
			continue
		}
		if cat != nil {
			if _, ok := cat.Technique(id); !ok {
				if log != nil {
					log.Warn("Ignoring obsolete persisted loadout technique", logger.String("character_id", ch.ID.String()), logger.String("technique_id", string(id)))
				}
				continue
			}
		}
		if !state.DiscoveredTechniques[id] {
			if log != nil {
				log.Warn("Ignoring undiscovered persisted loadout technique", logger.String("character_id", ch.ID.String()), logger.String("technique_id", string(id)))
			}
			continue
		}
		seen[id] = true
		state.Loadout = append(state.Loadout, id)
	}
	return state, nil
}

func resolveEquippedWeaponDiscipline(s *stage.Stage, entityID ecs.EntityID) progression.DisciplineID {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil || entityID == uuid.Nil {
		return progression.DisciplineUnarmed
	}
	eq, ok := ecs.Get[stage.EquipmentComponent](s.ECS, entityID)
	if !ok {
		return progression.DisciplineUnarmed
	}
	entry, ok := eq.Get(item.EquipmentMainHandSlot)
	if !ok {
		return progression.DisciplineUnarmed
	}
	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok || def.Weapon == nil {
		return progression.DisciplineUnarmed
	}
	return def.Weapon.Discipline
}

func buildProgressionCatalogView(cat *progression.Catalog) *gameevents.ProgressionCatalogView {
	if cat == nil {
		return nil
	}
	discs := make([]gameevents.DisciplineMetaView, 0, len(cat.Disciplines))
	for _, d := range cat.Disciplines {
		discs = append(discs, gameevents.DisciplineMetaView{
			ID:          string(d.ID),
			Name:        d.Name,
			Description: d.Description,
			LeftID:      string(d.LeftID),
			RightID:     string(d.RightID),
		})
	}
	seams := make([]gameevents.SeamDefView, 0, len(cat.Seams))
	for _, sm := range cat.Seams {
		seams = append(seams, gameevents.SeamDefView{
			ID:            string(sm.ID),
			LeftID:        string(sm.LeftID),
			RightID:       string(sm.RightID),
			ArchetypeName: sm.ArchetypeName,
			Theme:         sm.Theme,
		})
	}
	techIDs := make([]string, 0, len(cat.Techniques))
	for id := range cat.Techniques {
		techIDs = append(techIDs, string(id))
	}
	sort.Strings(techIDs)

	techs := make([]gameevents.TechniqueDefView, 0, len(techIDs))
	for _, rawID := range techIDs {
		t := cat.Techniques[progression.TechniqueID(rawID)]
		dIDs := make([]string, len(t.DisciplineIDs))
		for i, id := range t.DisciplineIDs {
			dIDs[i] = string(id)
		}
		reqs := make([]gameevents.DisciplineRequirementView, len(t.Requirements))
		for i, r := range t.Requirements {
			reqs[i] = gameevents.DisciplineRequirementView{
				DisciplineID:   string(r.DisciplineID),
				MinProficiency: r.MinProficiency,
			}
		}
		prereqs := make([]string, len(t.PrerequisiteTechniqueIDs))
		for i, id := range t.PrerequisiteTechniqueIDs {
			prereqs[i] = string(id)
		}
		related := make([]string, len(t.RelatedTechniqueIDs))
		for i, id := range t.RelatedTechniqueIDs {
			related[i] = string(id)
		}
		allocs := make([]gameevents.DisciplineAllocationView, len(t.Allocations))
		for i, a := range t.Allocations {
			allocs[i] = gameevents.DisciplineAllocationView{
				DisciplineID: string(a.DisciplineID),
				Amount:       a.Amount,
			}
		}
		reqWeapons := make([]string, len(t.RequiredWeaponDisciplines))
		for i, id := range t.RequiredWeaponDisciplines {
			reqWeapons[i] = string(id)
		}
		effectKind := ""
		if t.Effect != nil {
			effectKind = string(t.Effect.Kind)
		}
		techs = append(techs, gameevents.TechniqueDefView{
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
			RequiredWeaponDisciplines: reqWeapons,
			EffectKind:                effectKind,
			EffectSummary:             t.EffectSummary,
			EffectDefined:             t.EffectDefined,
		})
	}

	return &gameevents.ProgressionCatalogView{
		Disciplines: discs,
		Seams:       seams,
		Techniques:  techs,
	}
}

func publishPlayerProgression(bus *events.Bus, s *stage.Stage, sess *playerSession, cat *progression.Catalog, includeCatalog bool, unarmedNoviceBase, unarmedEliteBase float64) {
	if bus == nil || s == nil || sess == nil || sess.player == nil || sess.player.EntityID == uuid.Nil {
		return
	}
	disc := sess.player.Character.Disciplines
	if discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, sess.player.EntityID); ok {
		disc = discCmp.Disciplines
	}
	progState := sess.player.Progression
	if progCmp, ok := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID); ok {
		progState = progCmp.State
	}

	profs := make(map[string]uint16, 9)
	masteries := make([]gameevents.DisciplineMasteryView, 0, 9)
	for _, dID := range progression.AllDisciplines() {
		v, err := disc.Get(dID)
		if err != nil {
			continue
		}
		profs[string(dID)] = v
		if mv, err := progression.DisciplineMasterySummaryWithUnarmed(dID, v, unarmedNoviceBase, unarmedEliteBase); err == nil {
			masteries = append(masteries, gameevents.DisciplineMasteryView{
				DisciplineID: string(mv.DisciplineID),
				Primary: gameevents.MasteryEffectView{
					Label:            mv.Primary.Label,
					Qualitative:      mv.Primary.Qualitative,
					EndpointsPending: mv.Primary.EndpointsPending,
					CurrentPercent:   mv.Primary.CurrentPercent,
					MaxPercent:       mv.Primary.MaxPercent,
				},
				Secondary: gameevents.MasteryEffectView{
					Label:            mv.Secondary.Label,
					Qualitative:      mv.Secondary.Qualitative,
					EndpointsPending: mv.Secondary.EndpointsPending,
					CurrentPercent:   mv.Secondary.CurrentPercent,
					MaxPercent:       mv.Secondary.MaxPercent,
				},
			})
		}
	}

	highest, err := disc.HighestStratum()
	if err != nil {
		return
	}
	capVal := highest.SpecializationCapacity()

	techs := make([]string, 0, len(progState.DiscoveredTechniques))
	for id, ok := range progState.DiscoveredTechniques {
		if ok {
			techs = append(techs, string(id))
		}
	}
	sort.Strings(techs)

	weaponDisc := resolveEquippedWeaponDiscipline(s, sess.player.EntityID)
	loadout := make([]string, len(progState.Loadout))
	equippedStatus := make([]gameevents.EquippedTechniqueStatusView, 0, len(progState.Loadout))
	for i, techID := range progState.Loadout {
		loadout[i] = string(techID)
		status := gameevents.EquippedTechniqueStatusView{
			TechniqueID:     string(techID),
			Usable:          true,
			SustainedActive: progState.ActiveSustained[techID],
		}
		if cat != nil {
			if def, ok := cat.Technique(techID); ok {
				usable, reason := progression.CheckTechniqueEquipmentCompatibility(def, weaponDisc)
				status.Usable = usable
				status.UnavailableReason = reason
			}
		}
		equippedStatus = append(equippedStatus, status)
	}

	atSpot := stage.IsAtPlaceOfContemplation(s, sess.player.EntityID)
	sess.hasSentContemplation = true
	sess.lastAtPlaceOfContemplation = atSpot

	var queuedID string
	now := time.Now()
	if progState.QueuedTechnique != nil && now.Before(progState.QueuedTechnique.ExpiresAt) {
		queuedID = string(progState.QueuedTechnique.TechniqueID)
	}
	var cooldownsMs map[string]int64
	for tID, readyAt := range progState.Cooldowns {
		rem := readyAt.Sub(now).Milliseconds()
		if rem > 0 {
			if cooldownsMs == nil {
				cooldownsMs = make(map[string]int64)
			}
			cooldownsMs[string(tID)] = rem
		}
	}

	var catView *gameevents.ProgressionCatalogView
	if includeCatalog {
		catView = buildProgressionCatalogView(cat)
	}

	bus.Publish(gameevents.PlayerProgressionUpdated{
		SessionID:              sess.sessionID,
		StageID:                uuid.UUID(s.ID),
		EntityID:               uuid.UUID(sess.player.EntityID),
		Proficiencies:          profs,
		HighestStratum:         highest.String(),
		GlobalCapacity:         capVal,
		Masteries:              masteries,
		DiscoveredTechniques:   techs,
		Loadout:                loadout,
		EquippedStatus:         equippedStatus,
		AtPlaceOfContemplation: atSpot,
		QueuedTechniqueID:      queuedID,
		CooldownsMs:            cooldownsMs,
		Catalog:                catView,
	})
}
