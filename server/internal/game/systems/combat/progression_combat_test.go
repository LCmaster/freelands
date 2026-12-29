package combat_test

import (
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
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
	ecs.Set(s.ECS, attacker, stage.IdentityComponent{Kind: stage.EntityPlayer, Name: "Hero"})
	ecs.Set(s.ECS, attacker, spatial.Transform{Position: spatial.Vec3{X: 5, Z: 5}})
	ecs.Set(s.ECS, attacker, stage.AttributesComponent{Vigor: 10, Might: 20, Quickness: 10, Acuity: 10, Resolve: 10})
	ecs.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{HeavyArms: 999}})
	eqAttacker := stage.NewEquipment()
	_ = eqAttacker.SetEntry(item.EquipmentMainHandSlot, stage.ItemEntry{
		DefinitionID: "/weapons/axe",
		InstanceID:   item.NewItemID(),
		Quantity:     1,
	}, cat)
	ecs.Set(s.ECS, attacker, eqAttacker)

	target := s.ECS.CreateEntity(uuid.Nil)
	ecs.Set(s.ECS, target, stage.IdentityComponent{Kind: stage.EntityCreature, Name: "Dummy"})
	ecs.Set(s.ECS, target, spatial.Transform{Position: spatial.Vec3{X: 6, Z: 5}})
	ecs.Set(s.ECS, target, stage.HealthComponent{Current: 100, Maximum: 100})
	ecs.Set(s.ECS, target, stage.AttackableComponent{})
	ecs.Set(s.ECS, target, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.0})
	eqTarget := stage.NewEquipment()
	_ = eqTarget.SetEntry(item.EquipmentBodySlot, stage.ItemEntry{
		DefinitionID: "/armor/plate",
		InstanceID:   item.NewItemID(),
		Quantity:     1,
	}, cat)
	ecs.Set(s.ECS, target, eqTarget)

	atkSys := combat.NewAttack()
	if err := atkSys.Attack(s, attacker, target); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	atkCmp, ok := ecs.Get[stage.AttackComponent](s.ECS, attacker)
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
	dmgSys := combat.NewDamage()
	dmgSys.Apply(s, stage.DamageEvent{
		StageID:          s.ID,
		Target:           target,
		Source:           attacker,
		RawAmount:        atkCmp.Damage,
		ArmorPenetration: atkCmp.ArmorPenetration,
		WeaponDiscipline: atkCmp.WeaponDiscipline,
		FromAttack:       true,
	})
	hp, _ := ecs.Get[stage.HealthComponent](s.ECS, target)
	if hp.Current != 74 {
		t.Fatalf("target HP after 25%% armor pen = %d, want 74 (applied 26)", hp.Current)
	}

	// Unarmed scaling hook with configured endpoints applies Might afterward.
	atkSys.UnarmedNoviceBase = 10
	atkSys.UnarmedEliteBase = 20
	ecs.Set(s.ECS, attacker, stage.NewEquipment())
	ecs.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{Unarmed: 999}})
	atkSys.RefreshActiveAttackStats(s, attacker)
	// Base 20 * Might 20 Light (0.5 => 1.10) = 22.0
	if math.Abs(atkCmp.Damage-22.0) > 1e-6 {
		t.Fatalf("Unarmed scaled damage = %.4f, want 22.0", atkCmp.Damage)
	}
}

func TestUnarmedScalingIsolationAndFallback(t *testing.T) {
	s := stage.New(stage.NewStageID(), "arena", "Arena", 20, 20, nil, nil)
	s.ItemCatalog = &item.Catalog{ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{}}

	attacker := s.ECS.CreateEntity(uuid.Nil)
	ecs.Set(s.ECS, attacker, stage.IdentityComponent{Kind: stage.EntityPlayer, Name: "Monk"})
	ecs.Set(s.ECS, attacker, spatial.Transform{Position: spatial.Vec3{X: 5, Z: 5}})
	ecs.Set(s.ECS, attacker, stage.NewEquipment())

	target := s.ECS.CreateEntity(uuid.Nil)
	ecs.Set(s.ECS, target, stage.IdentityComponent{Kind: stage.EntityCreature, Name: "Dummy"})
	ecs.Set(s.ECS, target, spatial.Transform{Position: spatial.Vec3{X: 6, Z: 5}})
	ecs.Set(s.ECS, target, stage.AttackableComponent{})
	ecs.Set(s.ECS, target, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.0})

	atkSys := combat.NewAttack()
	if err := atkSys.Attack(s, attacker, target); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}
	atkCmp, _ := ecs.Get[stage.AttackComponent](s.ECS, attacker)

	// Unconfigured endpoints fall back to built-in 7.5 base * Might scaling.
	ecs.Set(s.ECS, attacker, stage.AttributesComponent{Might: 15})
	ecs.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{Unarmed: 999, HeavyArms: 999, Blades: 999}})
	atkSys.RefreshActiveAttackStats(s, attacker)
	// Fallback 7.5 * (1 + 0.5 * 0.02 * 5) = 7.5 * 1.05 = 7.875; zero armor pen.
	if math.Abs(atkCmp.Damage-7.875) > 1e-6 {
		t.Fatalf("Unarmed fallback damage = %.6f, want 7.875", atkCmp.Damage)
	}
	if atkCmp.ArmorPenetration != 0 {
		t.Fatalf("Unarmed must not inherit HeavyArms armor pen, got %v", atkCmp.ArmorPenetration)
	}

	// Configured endpoints scale linearly across 0, 500, 999 with Might applied afterward,
	// and never inherit HeavyArms/Blades mastery.
	atkSys.UnarmedNoviceBase = 8
	atkSys.UnarmedEliteBase = 20
	for _, tc := range []struct {
		prof  uint16
		might int32
	}{
		{0, 10},
		{500, 15},
		{999, 25},
	} {
		ecs.Set(s.ECS, attacker, stage.AttributesComponent{Might: tc.might})
		ecs.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{
			Unarmed:   tc.prof,
			HeavyArms: 999,
			Blades:    999,
		}})
		atkSys.RefreshActiveAttackStats(s, attacker)
		wantBase := 8.0 + 12.0*(float64(tc.prof)/999.0)
		wantDmg := wantBase * (1.0 + 0.5*0.02*float64(tc.might-10))
		if math.Abs(atkCmp.Damage-wantDmg) > 1e-6 {
			t.Fatalf("prof=%d might=%d: damage=%.6f, want %.6f", tc.prof, tc.might, atkCmp.Damage, wantDmg)
		}
		if atkCmp.ArmorPenetration != 0 {
			t.Fatalf("prof=%d: Unarmed inherited armor pen %v", tc.prof, atkCmp.ArmorPenetration)
		}
	}
}

func TestBladesAndMarksmanshipMasteryAdditiveAndNoArmorPen(t *testing.T) {
	cat := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			"/weapons/blade": {
				ID:       "/weapons/blade",
				Name:     "Test Blade",
				Type:     item.ItemTypeEquipment,
				Slot:     item.EquipmentMainHandSlot,
				MaxStack: 10,
				Weapon: &item.WeaponStats{
					Discipline:     progression.DisciplineBlades,
					BaseDamage:     20,
					MightScaling:   1.0,
					AttackInterval: item.Duration(time.Second),
					Range:          2.5,
				},
			},
			"/weapons/bow": {
				ID:       "/weapons/bow",
				Name:     "Test Bow",
				Type:     item.ItemTypeEquipment,
				Slot:     item.EquipmentMainHandSlot,
				MaxStack: 10,
				Weapon: &item.WeaponStats{
					Discipline:     progression.DisciplineMarksmanship,
					BaseDamage:     20,
					MightScaling:   0.5,
					AttackInterval: item.Duration(time.Second),
					Range:          12.0,
				},
			},
		},
	}

	s := stage.New(stage.NewStageID(), "arena", "Arena", 20, 20, nil, nil)
	s.ItemCatalog = cat
	attacker := s.ECS.CreateEntity(uuid.Nil)
	ecs.Set(s.ECS, attacker, stage.IdentityComponent{Kind: stage.EntityPlayer, Name: "Hero"})
	ecs.Set(s.ECS, attacker, spatial.Transform{Position: spatial.Vec3{X: 5, Z: 5}})
	ecs.Set(s.ECS, attacker, stage.AttributesComponent{Might: 20})
	ecs.Set(s.ECS, attacker, stage.DisciplinesComponent{Disciplines: progression.Disciplines{
		Blades:       999,
		Marksmanship: 999,
		HeavyArms:    999,
	}})

	target := s.ECS.CreateEntity(uuid.Nil)
	ecs.Set(s.ECS, target, spatial.Transform{Position: spatial.Vec3{X: 6, Z: 5}})
	ecs.Set(s.ECS, target, stage.AttackableComponent{})
	ecs.Set(s.ECS, target, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.0})

	eq := stage.NewEquipment()
	_ = eq.SetEntry(item.EquipmentMainHandSlot, stage.ItemEntry{DefinitionID: "/weapons/blade", Quantity: 1}, cat)
	ecs.Set(s.ECS, attacker, eq)

	atkSys := combat.NewAttack()
	if err := atkSys.Attack(s, attacker, target); err != nil {
		t.Fatalf("Attack blade failed: %v", err)
	}
	atkCmp, _ := ecs.Get[stage.AttackComponent](s.ECS, attacker)
	// Might 20 W=1.0 (+0.20) + Blades 999 (+0.30) = 1.50 * 20 = 30.0
	if math.Abs(atkCmp.Damage-30.0) > 1e-6 || atkCmp.ArmorPenetration != 0 {
		t.Fatalf("Blade mastery = (dmg=%.4f, pen=%.4f), want (30.0, 0)", atkCmp.Damage, atkCmp.ArmorPenetration)
	}

	eqBow := stage.NewEquipment()
	_ = eqBow.SetEntry(item.EquipmentMainHandSlot, stage.ItemEntry{DefinitionID: "/weapons/bow", Quantity: 1}, cat)
	ecs.Set(s.ECS, attacker, eqBow)
	atkSys.RefreshActiveAttackStats(s, attacker)
	// Might 20 W=0.5 (+0.10) + Marksmanship 999 (+0.30) = 1.40 * 20 = 28.0
	if math.Abs(atkCmp.Damage-28.0) > 1e-6 || atkCmp.ArmorPenetration != 0 {
		t.Fatalf("Marksmanship mastery = (dmg=%.4f, pen=%.4f), want (28.0, 0)", atkCmp.Damage, atkCmp.ArmorPenetration)
	}
}
