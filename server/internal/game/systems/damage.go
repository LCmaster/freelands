package systems

import (
	"math"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

var timedDamageQuery = stage.NewQuery(
	stage.Comp[stage.TimedDamageComponent](),
	stage.Comp[stage.HealthComponent](),
).Without(
	stage.Comp[stage.DeathComponent](),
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

func (r *Damage) Tick(s *stage.Stage, dt float64) {
	if dt <= 0 {
		return
	}
	now := time.Now()

	for id := range timedDamageQuery.Iter(s.ECS) {
		health, ok := stage.Get[stage.HealthComponent](s.ECS, id)
		if !ok || health.IsDead() {
			continue
		}

		timedDamage, ok := stage.Get[stage.TimedDamageComponent](s.ECS, id)
		if !ok || timedDamage.Interval <= 0 ||
			timedDamage.Damage <= 0 ||
			math.IsNaN(timedDamage.Damage) ||
			math.IsInf(timedDamage.Damage, 0) ||
			now.Before(timedDamage.NextDamage) {
			continue
		}

		if timedDamage.Damage >= float64(health.Current) {
			stage.Remove[stage.TimedDamageComponent](s.ECS, id)
		} else {
			timedDamage.NextDamage = now.Add(timedDamage.Interval)
			stage.Set(s.ECS, id, *timedDamage)
		}

		s.Events.Emit(stage.DamageEvent{
			StageID:   s.ID,
			Target:    id,
			Source:    stage.EntityID{},
			RawAmount: timedDamage.Damage,
		})
	}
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

	mitigation := 0 // zero for now
	multiplier := float64(100) / float64(100+mitigation)
	damage := math.Max(1, math.Round(evt.RawAmount*multiplier))
	if damage > float64(health.Current) {
		damage = float64(health.Current)
	}
	health.Current -= uint8(damage)

	stage.Set(s.ECS, evt.Target, *health)

	if health.IsDead() {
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
