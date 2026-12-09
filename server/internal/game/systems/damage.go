package systems

import (
	"math"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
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
	if evt.RawAmount <= 0 ||
		math.IsNaN(evt.RawAmount) ||
		math.IsInf(evt.RawAmount, 0) {
		return
	}

	health, ok := stage.Get[stage.HealthComponent](s.ECS, evt.Target)
	if !ok || health.IsDead() {
		return
	}
	wasAlive := !health.IsDead()

	mitigation := 0 // zero for now
	multiplier := float64(100) / float64(100+mitigation)
	damage := math.Max(1, math.Round(evt.RawAmount*multiplier))
	if damage > float64(health.Current) {
		damage = float64(health.Current)
	}
	health.Current -= uint8(damage)

	stage.Set(s.ECS, evt.Target, *health)

	if wasAlive && health.IsDead() {
		death := stage.DeathComponent{}
		death.RespawnAt = time.Now().Add(5 * time.Second)
		death.KilledBy = evt.Source
		death.SpawnPoint = stage.DefaultSpawnPoint
		death.RespawnStage = d.RespawnStageID

		stage.Set(s.ECS, evt.Target, death)

		s.Events.Emit(stage.EntityDiedEvent{
			StageID:        s.ID,
			EntityID:       evt.Target,
			KillerEntityID: evt.Source,
		})
	}
}
