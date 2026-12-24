package systems_test

import (
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestCombatMasteryAdditiveMightAndArmorPenetration(t *testing.T) {
	cat := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			"/weapons/axe": {
				ID:       "/weapons/axe",
				Name:     "Test Axe",
				Type:     item.ItemTypeEquipment,
				Slot:     item.EquipmentMainHandSlot,
				MaxStack: 1,
				Unique:   true,
				Weapon: &item.WeaponStats{
					Discipline:     progression.DisciplineHeavyArms,
					BaseDamage:     20,
					MightScaling:   1.5,
					AttackInterval: item.Duration(time.Second),
					Range:          2.5,
				},
			},
			"/armor/plate": {
				ID:       "/armor/plate",
				Name:     "Test Plate",
				Type:     item.ItemTypeEquipment,
				Slot:     item.EquipmentBodySlot,
				MaxStack: 1,
				Unique:   true,
				Armor: &item.ArmorStats{
					Mitigation: 40,
				},
			},
		},
	}

	s := stage.New(stage.NewStageID(), "arena", "Arena", 20, 20, nil, nil)
	s.ItemCatalog = cat
	s.Events = stage.NewEventBus()

	attacker := s.ECS.CreateEntity(uuid.Nil)
	stage.Set(s.ECS, attacker, stage.IdentityComponent{Kind: stage.EntityPlayer, Name: "Hero"})
	stage.Set(s.ECS, attacker, stage.Transform{Position: stage.Vec3{X: 5, Z: 5}})
	stage.Set(s.ECS, attacker, stage.AttributesComponent{Vigor: 10, Might: 20, Quickness: 10, Acuity: 10, Resolve: 10})
	stage.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{HeavyArms: 999}})
	eqAttacker := stage.NewEquipment()
	_ = eqAttacker.SetEntry(item.EquipmentMainHandSlot, stage.ItemEntry{
		DefinitionID: "/weapons/axe",
		InstanceID:   item.NewItemID(),
		Quantity:     1,
	}, cat)
	stage.Set(s.ECS, attacker, eqAttacker)

	target := s.ECS.CreateEntity(uuid.Nil)
	stage.Set(s.ECS, target, stage.IdentityComponent{Kind: stage.EntityCreature, Name: "Dummy"})
	stage.Set(s.ECS, target, stage.Transform{Position: stage.Vec3{X: 6, Z: 5}})
	stage.Set(s.ECS, target, stage.HealthComponent{Current: 100, Maximum: 100})
	stage.Set(s.ECS, target, stage.AttackableComponent{})
	stage.Set(s.ECS, target, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.0})
	eqTarget := stage.NewEquipment()
	_ = eqTarget.SetEntry(item.EquipmentBodySlot, stage.ItemEntry{
		DefinitionID: "/armor/plate",
		InstanceID:   item.NewItemID(),
		Quantity:     1,
	}, cat)
	stage.Set(s.ECS, target, eqTarget)

	atkSys := systems.NewAttack()
	if err := atkSys.Attack(s, attacker, target); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	atkCmp, ok := stage.Get[stage.AttackComponent](s.ECS, attacker)
	if !ok {
		t.Fatal("missing AttackComponent")
	}

	// Might 20 (W=1.5 => +0.30) + HeavyArms 999 (+0.40) => additive 1.70 * 20 = 34.0
	if math.Abs(atkCmp.Damage-34.0) > 1e-6 {
		t.Fatalf("AttackComponent.Damage = %.4f, want 34.0 (additive stacking)", atkCmp.Damage)
	}
	if math.Abs(atkCmp.ArmorPenetration-0.25) > 1e-6 {
		t.Fatalf("AttackComponent.ArmorPenetration = %.4f, want 0.25", atkCmp.ArmorPenetration)
	}

	// Effective mitigation = 40 * (1 - 0.25) = 30 => damage = round(34 * 100 / 130) = 26
	dmgSys := systems.NewDamage()
	dmgSys.Apply(s, stage.DamageEvent{
		StageID:          s.ID,
		Target:           target,
		Source:           attacker,
		RawAmount:        atkCmp.Damage,
		ArmorPenetration: atkCmp.ArmorPenetration,
		WeaponDiscipline: atkCmp.WeaponDiscipline,
		FromAttack:       true,
	})
	hp, _ := stage.Get[stage.HealthComponent](s.ECS, target)
	if hp.Current != 74 {
		t.Fatalf("target HP after 25%% armor pen = %d, want 74 (applied 26)", hp.Current)
	}

	// Unarmed scaling hook with configured endpoints applies Might afterward.
	atkSys.UnarmedNoviceBase = 10
	atkSys.UnarmedEliteBase = 20
	stage.Set(s.ECS, attacker, stage.NewEquipment())
	stage.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{Unarmed: 999}})
	atkSys.RefreshActiveAttackStats(s, attacker)
	// Base 20 * Might 20 Light (0.5 => 1.10) = 22.0
	if math.Abs(atkCmp.Damage-22.0) > 1e-6 {
		t.Fatalf("Unarmed scaled damage = %.4f, want 22.0", atkCmp.Damage)
	}
}
