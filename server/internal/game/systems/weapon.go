package systems

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
)

type WeaponProfile struct {
	BaseDamage     float64
	MightScaling   float64
	AttackInterval time.Duration
	AttackRange    float64
}

var unarmedProfile = WeaponProfile{
	BaseDamage:     7.5,
	MightScaling:   0.5,
	AttackInterval: 1500 * time.Millisecond,
	AttackRange:    2.0,
}

func resolveWeaponProfile(_ *stage.Stage, _ stage.EntityID) WeaponProfile {
	return unarmedProfile
}
