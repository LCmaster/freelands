package systems

import (
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func TestEquippedWeaponOverridesUnarmedCombatProfile(t *testing.T) {
	cat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.ItemCatalog = cat

	playerID := s.SpawnEntity(uuid.New(), "Fighter", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 10, Z: 10}))
	ecs.Set(s.ECS, playerID, stage.AttributesComponent{Vigor: 15, Might: 20, Quickness: 15, Acuity: 10, Resolve: 15})
	inv := stage.NewInventory(10)
	eq := stage.NewEquipment()
	ecs.Set(s.ECS, playerID, inv)
	ecs.Set(s.ECS, playerID, eq)

	targetID := s.SpawnEntity(uuid.New(), "Dummy", stage.EntityCreature, "/creatures/wildlife/rat", spatial.NewTransform(spatial.Vec3{X: 11, Z: 10}))
	ecs.Set(s.ECS, targetID, stage.HealthComponent{Current: 100, Maximum: 100})
	ecs.Set(s.ECS, targetID, stage.AttackableComponent{})
	ecs.Set(s.ECS, targetID, stage.InteractableComponent{Action: stage.ActionTargetAttack, Range: 3.5})

	atk := NewAttack()
	if err := atk.Attack(s, playerID, targetID); err != nil {
		t.Fatalf("Attack failed: %v", err)
	}

	unarmedCmp, ok := ecs.Get[stage.AttackComponent](s.ECS, playerID)
	if !ok {
		t.Fatal("expected AttackComponent")
	}
	unarmedDamage := unarmedCmp.Damage

	// Equip Worn Shortsword (base_damage 14, might_scaling 1.0, interval 1.4s, range 2.4).
	swordDef, ok := cat.Get("/weapons/worn_shortsword")
	if !ok {
		t.Fatal("expected worn_shortsword in catalog")
	}
	invPtr, _ := ecs.Get[stage.InventoryComponent](s.ECS, playerID)
	eqPtr, _ := ecs.Get[stage.EquipmentComponent](s.ECS, playerID)
	if _, _, err := invPtr.AddStack(swordDef, 1); err != nil {
		t.Fatalf("AddStack failed: %v", err)
	}
	if _, _, err := stage.EquipFromSlot(invPtr, eqPtr, cat, 0); err != nil {
		t.Fatalf("EquipFromSlot failed: %v", err)
	}
	atk.RefreshActiveAttackStats(s, playerID)

	armedCmp, _ := ecs.Get[stage.AttackComponent](s.ECS, playerID)
	// Might=20, scaling=1.0 -> 14 * (1 + 1.0*0.02*10) = 16.8 vs unarmed 7.5 * (1 + 0.5*0.02*10) = 8.25.
	if armedCmp.Damage <= unarmedDamage {
		t.Fatalf("expected equipped sword damage (%v) > unarmed damage (%v)", armedCmp.Damage, unarmedDamage)
	}
	if armedCmp.Range != swordDef.Weapon.Range {
		t.Fatalf("expected sword range %v, got %v", swordDef.Weapon.Range, armedCmp.Range)
	}

	// Unequip -> Refresh restores unarmed profile.
	if _, _, err := stage.UnequipToInventory(invPtr, eqPtr, cat, item.EquipmentMainHandSlot); err != nil {
		t.Fatalf("UnequipToInventory failed: %v", err)
	}
	atk.RefreshActiveAttackStats(s, playerID)
	restoredCmp, _ := ecs.Get[stage.AttackComponent](s.ECS, playerID)
	if restoredCmp.Damage != unarmedDamage || restoredCmp.Range != unarmedProfile.AttackRange {
		t.Fatalf("expected unarmed fallback restored (dmg=%v range=%v), got (%v, %v)",
			unarmedDamage, unarmedProfile.AttackRange, restoredCmp.Damage, restoredCmp.Range)
	}
	_ = time.Second
}

func TestEquippedArmorMitigatesIncomingDamage(t *testing.T) {
	cat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.ItemCatalog = cat

	defender := s.SpawnEntity(uuid.New(), "Defender", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 10, Z: 10}))
	ecs.Set(s.ECS, defender, stage.HealthComponent{Current: 100, Maximum: 100})
	inv := stage.NewInventory(10)
	eq := stage.NewEquipment()
	ecs.Set(s.ECS, defender, inv)
	ecs.Set(s.ECS, defender, eq)

	capDef, _ := cat.Get("/armor/leather_cap")              // mitigation 6
	jerkinDef, _ := cat.Get("/armor/boiled_leather_jerkin") // mitigation 18

	invPtr, _ := ecs.Get[stage.InventoryComponent](s.ECS, defender)
	eqPtr, _ := ecs.Get[stage.EquipmentComponent](s.ECS, defender)

	_, _, _ = invPtr.AddStack(capDef, 1)
	_, _, _ = invPtr.AddStack(jerkinDef, 1)
	slotCap, slotJerkin := 0, 1

	damage := NewDamage()

	// Unarmored hit of 20 -> 20 damage (HP 100 -> 80).
	damage.Apply(s, stage.DamageEvent{StageID: s.ID, Target: defender, RawAmount: 20, FromAttack: true})
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, defender)
	if hc.Current != 80 {
		t.Fatalf("expected unarmored HP 80, got %d", hc.Current)
	}

	// Equip cap + jerkin (total mitigation = 24): 20 * 100 / 124 = 16.129 -> rounds to 16 (HP 80 -> 64).
	_, _, _ = stage.EquipFromSlot(invPtr, eqPtr, cat, slotCap)
	_, _, _ = stage.EquipFromSlot(invPtr, eqPtr, cat, slotJerkin)
	damage.Apply(s, stage.DamageEvent{StageID: s.ID, Target: defender, RawAmount: 20, FromAttack: true})
	hc, _ = ecs.Get[stage.HealthComponent](s.ECS, defender)
	if hc.Current != 64 {
		t.Fatalf("expected armored HP 64 (16 mitigated dmg), got %d", hc.Current)
	}
}
