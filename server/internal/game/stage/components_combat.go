package stage

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/progression"
)

type HealthComponent struct {
	Current int32 `json:"current"`
	Maximum int32 `json:"maximum"`
}

func (HealthComponent) ComponentName() string { return "health" }
func (c HealthComponent) IsDead() bool        { return c.Current == 0 }

type StaminaComponent struct {
	Current       int32     `json:"current"`
	Maximum       int32     `json:"maximum"`
	Regen         float64   `json:"regen"`
	RegenResumeAt time.Time `json:"-"`
	RegenAccum    float64   `json:"-"`
}

func (StaminaComponent) ComponentName() string { return "stamina" }

type FocusComponent struct {
	Current    int32   `json:"current"`
	Maximum    int32   `json:"maximum"`
	Regen      float64 `json:"regen"`
	RegenAccum float64 `json:"-"`
}

func (FocusComponent) ComponentName() string { return "focus" }

type AttributesComponent struct {
	Vigor     int32 `json:"vigor"`
	Might     int32 `json:"might"`
	Quickness int32 `json:"quickness"`
	Acuity    int32 `json:"acuity"`
	Resolve   int32 `json:"resolve"`
}

func (AttributesComponent) ComponentName() string { return "attributes" }

type DeathComponent struct {
	KilledBy         ecs.EntityID
	RespawnAt        time.Time
	RespawnStage     StageID
	SpawnPoint       SpawnPointID
	RespawnRequested bool
}

func (DeathComponent) ComponentName() string { return "death" }

type AttackableComponent struct{}

func (AttackableComponent) ComponentName() string { return "attackable" }

type AttackComponent struct {
	Cooldown           time.Duration
	ChaseRadius        int32
	LastAttackPosition spatial.Vec3
	Range              float64
	Damage             float64
	ArmorPenetration   float64
	WeaponDiscipline   progression.DisciplineID
}

func (AttackComponent) ComponentName() string { return "attack" }

type AttackCooldownComponent struct {
	LastAttackedAt time.Time
}

func (AttackCooldownComponent) ComponentName() string { return "attack_cooldown" }

type ConsumableCooldownComponent struct {
	ReadyAt time.Time
}

func (ConsumableCooldownComponent) ComponentName() string { return "consumable_cooldown" }

type AttackStatsComponent struct {
	Damage   float64  `json:"damage,omitempty"`
	Range    float64  `json:"range,omitempty"`
	Cooldown Duration `json:"cooldown,omitempty"`
}

func (AttackStatsComponent) ComponentName() string { return "attack_stats" }

type TargetComponent struct {
	TargetID ecs.EntityID
}

func (TargetComponent) ComponentName() string { return "target" }
