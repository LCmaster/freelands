package systems

import (
	"math"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

const (
	playerRespawnDelay = 5 * time.Second
	corpseDespawnDelay = 7 * time.Second // 5s resting + 2s sinking
)

type Damage struct {
	RespawnStageID stage.StageID
}

func NewDamage() *Damage {
	return &Damage{
		RespawnStageID: stage.StageID(uuid.Nil),
	}
}

func (d *Damage) Name() string {
	return "damage"
}

func (d *Damage) Apply(s *stage.Stage, evt stage.DamageEvent) {
	if s == nil || s.ECS == nil {
		return
	}
	if evt.RawAmount <= 0 ||
		math.IsNaN(evt.RawAmount) ||
		math.IsInf(evt.RawAmount, 0) {
		return
	}

	health, ok := ecs.Get[stage.HealthComponent](s.ECS, evt.Target)
	if !ok || health.IsDead() {
		return
	}

	mitigation := resolveArmorMitigation(s, evt.Target)
	effectiveMitigation := progression.ApplyArmorPenetration(mitigation, evt.ArmorPenetration)
	multiplier := float64(100) / (float64(100) + effectiveMitigation)
	damage := math.Max(1, math.Round(evt.RawAmount*multiplier))
	if damage > float64(health.Current) {
		damage = float64(health.Current)
	}
	applied := int32(damage)
	health.Current -= applied

	ecs.Set(s.ECS, evt.Target, *health)
	isPlayer := false
	for _, p := range s.Players {
		if p != nil && p.EntityID == evt.Target {
			p.Health = *health
			isPlayer = true
			break
		}
	}
	if !isPlayer {
		if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, evt.Target); ok && ident.Kind == stage.EntityPlayer {
			isPlayer = true
		}
	}

	lethal := health.IsDead()
	if evt.FromAttack && s.Events != nil {
		s.Events.Emit(stage.AttackExecutedEvent{
			ActionID:         evt.ActionID,
			StageID:          s.ID,
			SourceID:         evt.Source,
			TargetID:         evt.Target,
			Damage:           applied,
			WeaponDiscipline: evt.WeaponDiscipline,
			Lethal:           lethal,
		})
	}

	if lethal {
		if targetCmp, hasTarget := ecs.Get[stage.TargetComponent](s.ECS, evt.Target); hasTarget {
			targetID := targetCmp.TargetID
			ecs.Remove[stage.TargetComponent](s.ECS, evt.Target)
			ecs.Remove[stage.AttackComponent](s.ECS, evt.Target)
			if s.Events != nil {
				s.Events.Emit(stage.AttackStoppedEvent{
					StageID:  s.ID,
					SourceID: evt.Target,
					TargetID: targetID,
				})
			}
		} else {
			ecs.Remove[stage.AttackComponent](s.ECS, evt.Target)
		}

		if mc, ok := ecs.Get[stage.MovementComponent](s.ECS, evt.Target); ok {
			mc.Path = nil
			mc.NextWaypoint = 0
		}

		respawnStage := d.RespawnStageID
		if respawnStage.IsNil() {
			respawnStage = s.ID
		}

		delay := corpseDespawnDelay
		if isPlayer {
			delay = playerRespawnDelay
		}

		death := stage.DeathComponent{
			RespawnAt:    time.Now().Add(delay),
			KilledBy:     evt.Source,
			SpawnPoint:   stage.DefaultSpawnPoint,
			RespawnStage: respawnStage,
		}
		ecs.Set(s.ECS, evt.Target, death)

		if s.Events != nil {
			var archID string
			var kind stage.EntityKind
			if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, evt.Target); ok {
				archID = ident.ArchetypeID
				kind = ident.Kind
			}
			s.Events.Emit(stage.EntityDiedEvent{
				ActionID:         evt.ActionID,
				StageID:          s.ID,
				EntityID:         evt.Target,
				KillerEntityID:   evt.Source,
				WeaponDiscipline: evt.WeaponDiscipline,
				ArchetypeID:      archID,
				Kind:             kind,
			})
		}
	} else if s.Events != nil {
		s.Events.Emit(stage.EntityDamagedEvent{
			StageID:  s.ID,
			EntityID: evt.Target,
			SourceID: evt.Source,
			Damage:   applied,
		})
	}
}

func resolveArmorMitigation(s *stage.Stage, targetID ecs.EntityID) int32 {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return 0
	}
	eq, ok := ecs.Get[stage.EquipmentComponent](s.ECS, targetID)
	if !ok {
		return 0
	}
	var total int32
	for _, entry := range eq.Slots {
		if entry.IsEmpty() {
			continue
		}
		def, ok := s.ItemCatalog.Get(entry.DefinitionID)
		if !ok || def.Armor == nil {
			continue
		}
		if def.Armor.Mitigation > 0 {
			total += def.Armor.Mitigation
		}
	}
	return total
}
