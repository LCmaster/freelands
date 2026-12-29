package systems

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
)

type WeaponProfile struct {
	Discipline     progression.DisciplineID
	BaseDamage     float64
	MightScaling   float64
	AttackInterval time.Duration
	AttackRange    float64
}

var unarmedProfile = WeaponProfile{
	Discipline:     progression.DisciplineUnarmed,
	BaseDamage:     7.5,
	MightScaling:   0.5,
	AttackInterval: 1500 * time.Millisecond,
	AttackRange:    2.0,
}

func resolveWeaponProfile(s *stage.Stage, attackerID ecs.EntityID) WeaponProfile {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return unarmedProfile
	}
	eq, ok := ecs.Get[stage.EquipmentComponent](s.ECS, attackerID)
	if !ok {
		return unarmedProfile
	}
	entry, ok := eq.Get(item.EquipmentMainHandSlot)
	if !ok {
		return unarmedProfile
	}
	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok || def.Weapon == nil {
		return unarmedProfile
	}
	return WeaponProfile{
		Discipline:     def.Weapon.Discipline,
		BaseDamage:     def.Weapon.BaseDamage,
		MightScaling:   def.Weapon.MightScaling,
		AttackInterval: time.Duration(def.Weapon.AttackInterval),
		AttackRange:    def.Weapon.Range,
	}
}
