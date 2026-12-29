package systems

import (
	"math"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/progression"
)

// ResourceRegen regenerates player Stamina (respecting the post-spend delay) and Focus
// (continuous, minus any active sustained technique Focus upkeep).
type ResourceRegen struct {
	Catalog                *progression.Catalog
	Now                    func() time.Time
	OnSustainedDeactivated func(s *stage.Stage, entityID ecs.EntityID, techID progression.TechniqueID)
}

func NewResourceRegen(cat *progression.Catalog) *ResourceRegen {
	return &ResourceRegen{
		Catalog: cat,
		Now:     time.Now,
	}
}

func (r *ResourceRegen) Name() string { return "resource_regen" }

func (r *ResourceRegen) now() time.Time {
	if r != nil && r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *ResourceRegen) Tick(s *stage.Stage, dt float64) {
	if s == nil || s.ECS == nil || dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		return
	}
	now := r.now()
	for _, p := range s.Players {
		if p == nil || p.EntityID == (ecs.EntityID{}) {
			continue
		}
		if health, ok := ecs.Get[stage.HealthComponent](s.ECS, p.EntityID); ok && health.IsDead() {
			continue
		}
		if ecs.Has[stage.DeathComponent](s.ECS, p.EntityID) {
			continue
		}

		var disc progression.Disciplines
		if discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, p.EntityID); ok {
			disc = discCmp.Disciplines
		}

		progCmp, hasProg := ecs.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
		var totalFocusUpkeep float64
		var staminaRegenBonus float64
		var upkeepTechIDs []progression.TechniqueID
		if hasProg && r.Catalog != nil && len(progCmp.State.ActiveSustained) > 0 {
			for techID, active := range progCmp.State.ActiveSustained {
				if !active {
					continue
				}
				tech, ok := r.Catalog.Technique(techID)
				if !ok || tech.Effect == nil {
					continue
				}
				if tech.Effect.Kind == progression.EffectSustainedStaminaRegen {
					staminaRegenBonus += tech.Effect.StaminaRegenMultiplier
				}
				if upkeep := progression.EffectiveFocusUpkeepPerSec(tech, disc); upkeep > 0 {
					totalFocusUpkeep += upkeep
					upkeepTechIDs = append(upkeepTechIDs, techID)
				}
			}
		}

		if focus, ok := ecs.Get[stage.FocusComponent](s.ECS, p.EntityID); ok {
			if totalFocusUpkeep > 0 {
				netRate := focus.Regen - totalFocusUpkeep
				if netRate < 0 && focus.Current == 0 && focus.RegenAccum <= 0 {
					r.deactivateSustainedForEmptyFocus(s, p, progCmp, upkeepTechIDs)
					staminaRegenBonus = 0
				} else {
					focus.RegenAccum += netRate * dt
					if focus.RegenAccum >= 1 {
						whole := int32(math.Floor(focus.RegenAccum))
						focus.RegenAccum -= float64(whole)
						focus.Current += whole
						if focus.Current >= focus.Maximum {
							focus.Current = focus.Maximum
							focus.RegenAccum = 0
						}
					} else if focus.RegenAccum <= -1 {
						whole := int32(math.Floor(-focus.RegenAccum))
						focus.RegenAccum += float64(whole)
						focus.Current -= whole
						if focus.Current <= 0 {
							focus.Current = 0
							focus.RegenAccum = 0
							r.deactivateSustainedForEmptyFocus(s, p, progCmp, upkeepTechIDs)
							staminaRegenBonus = 0
						}
					}
					if focus.Current >= focus.Maximum && focus.RegenAccum > 0 {
						focus.RegenAccum = 0
					}
				}
			} else if focus.Current < focus.Maximum && focus.Regen > 0 {
				focus.RegenAccum += focus.Regen * dt
				if focus.RegenAccum >= 1 {
					whole := int32(math.Floor(focus.RegenAccum))
					focus.RegenAccum -= float64(whole)
					focus.Current += whole
					if focus.Current >= focus.Maximum {
						focus.Current = focus.Maximum
						focus.RegenAccum = 0
					}
				}
			} else {
				focus.RegenAccum = 0
			}
			p.Focus = *focus
		}

		if stamina, ok := ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID); ok {
			if stamina.Current < stamina.Maximum && stamina.Regen > 0 && !now.Before(stamina.RegenResumeAt) {
				rate := stamina.Regen * (1.0 + staminaRegenBonus)
				stamina.RegenAccum += rate * dt
				if stamina.RegenAccum >= 1 {
					whole := int32(math.Floor(stamina.RegenAccum))
					stamina.RegenAccum -= float64(whole)
					stamina.Current += whole
					if stamina.Current >= stamina.Maximum {
						stamina.Current = stamina.Maximum
						stamina.RegenAccum = 0
					}
				}
			} else if stamina.Current >= stamina.Maximum {
				stamina.RegenAccum = 0
			}
			p.Stamina = *stamina
		}
	}
}

func (r *ResourceRegen) deactivateSustainedForEmptyFocus(
	s *stage.Stage,
	p *stage.Player,
	progCmp *stage.ProgressionComponent,
	techIDs []progression.TechniqueID,
) {
	if progCmp == nil || len(techIDs) == 0 {
		return
	}
	slices.Sort(techIDs)
	for _, techID := range techIDs {
		if progCmp.State.ActiveSustained[techID] {
			delete(progCmp.State.ActiveSustained, techID)
			p.Progression = progCmp.State.Clone()
			if r.OnSustainedDeactivated != nil {
				r.OnSustainedDeactivated(s, p.EntityID, techID)
			}
		}
	}
}
