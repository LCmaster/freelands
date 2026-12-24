package item

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadCatalog(t *testing.T) {
	cat, err := LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}

	if got := len(cat.ItemDefinitions); got != 13 {
		t.Fatalf("ItemDefinitions count = %d, want 13", got)
	}

	dagger, ok := cat.Get("/weapons/rusty_dagger")
	if !ok {
		t.Fatal("expected /weapons/rusty_dagger in catalog")
	}
	if dagger.ID != "/weapons/rusty_dagger" || dagger.Weight != 1000 || dagger.MaxStack != 10 || !dagger.IsStackable() || dagger.IsUnique() || !dagger.IsEquippable() {
		t.Fatalf("unexpected dagger definition: %+v", dagger)
	}
	if dagger.Weapon == nil || dagger.Weapon.BaseDamage != 10 || time.Duration(dagger.Weapon.AttackInterval) != 1100*time.Millisecond || dagger.Weapon.Range != 2.2 {
		t.Fatalf("unexpected dagger weapon stats: %+v", dagger.Weapon)
	}

	capDef, ok := cat.Get("/armor/leather_cap")
	if !ok {
		t.Fatal("expected /armor/leather_cap in catalog")
	}
	if capDef.ID != "/armor/leather_cap" || capDef.Weight != 1200 || capDef.MaxStack != 10 || !capDef.IsStackable() || capDef.IsUnique() || !capDef.IsEquippable() {
		t.Fatalf("unexpected cap definition: %+v", capDef)
	}
	if capDef.Armor == nil || capDef.Armor.Mitigation != 6 {
		t.Fatalf("unexpected cap armor stats: %+v", capDef.Armor)
	}

	ratTail, ok := cat.Get("/materials/rat_tail")
	if !ok {
		t.Fatal("expected /materials/rat_tail in catalog")
	}
	if !ratTail.IsStackable() || ratTail.IsEquippable() || ratTail.MaxStack != 20 || ratTail.Weight != 150 {
		t.Fatalf("unexpected rat_tail definition: %+v", ratTail)
	}

	goldCoin, ok := cat.Get(GoldCoinDefinitionID)
	if !ok {
		t.Fatalf("expected %s in catalog", GoldCoinDefinitionID)
	}
	if !goldCoin.IsCurrency() || !goldCoin.IsStackable() || goldCoin.IsEquippable() || goldCoin.Weight != 0 || goldCoin.MaxStack != math.MaxInt32 || goldCoin.Value != 1 {
		t.Fatalf("unexpected gold_coin definition: %+v", goldCoin)
	}

	potion, ok := cat.Get("/consumables/minor_healing_potion")
	if !ok {
		t.Fatal("expected /consumables/minor_healing_potion in catalog")
	}
	if !potion.IsConsumable() || !potion.IsStackable() || potion.IsEquippable() || potion.Consumable.RestoreHealth != 35 || time.Duration(potion.Consumable.Cooldown) != 5*time.Second {
		t.Fatalf("unexpected minor_healing_potion definition: %+v", potion)
	}

	bread, ok := cat.Get("/consumables/hearty_bread")
	if !ok {
		t.Fatal("expected /consumables/hearty_bread in catalog")
	}
	if !bread.IsConsumable() || bread.Consumable.RestoreHealth != 20 || bread.Consumable.RestoreStamina != 25 || time.Duration(bread.Consumable.Cooldown) != 3*time.Second {
		t.Fatalf("unexpected hearty_bread definition: %+v", bread)
	}
}

func TestNilCatalogGet(t *testing.T) {
	var cat *Catalog
	if _, ok := cat.Get("/weapons/rusty_dagger"); ok {
		t.Fatal("expected nil catalog Get to return false")
	}
}

func TestNewItemInstance(t *testing.T) {
	dagger := ItemDefinition{
		ID:       "/weapons/rusty_dagger",
		Name:     "Rusty Dagger",
		Type:     ItemTypeEquipment,
		MaxStack: 1,
		Unique:   true,
		Slot:     EquipmentMainHandSlot,
	}
	inst, err := NewItemInstance(dagger)
	if err != nil {
		t.Fatalf("NewItemInstance failed: %v", err)
	}
	if inst.ID.IsNil() || inst.DefinitionID != dagger.ID {
		t.Fatalf("unexpected instance: %+v", inst)
	}

	stackable := ItemDefinition{
		ID:       "/materials/rat_tail",
		Name:     "Rat Tail",
		Type:     ItemTypeMaterial,
		MaxStack: 20,
		Slot:     EquipmentNoSlot,
	}
	if _, err := NewItemInstance(stackable); err == nil {
		t.Fatal("expected NewItemInstance to reject stackable definition")
	}
}

func TestItemIDParsingAndZeroValue(t *testing.T) {
	var zero ItemID
	if !zero.IsNil() {
		t.Fatal("expected zero ItemID to be nil")
	}
	if _, err := ParseItemID("not-a-uuid"); err == nil {
		t.Fatal("expected ParseItemID to reject invalid UUID")
	}
	id := NewItemID()
	parsed, err := ParseItemID(id.String())
	if err != nil || parsed != id {
		t.Fatalf("expected round-tripped ItemID %s, got %s err=%v", id, parsed, err)
	}
}

func TestItemDefinitionValidateErrors(t *testing.T) {
	validWeapon := func() ItemDefinition {
		return ItemDefinition{
			ID:       "/weapons/test_sword",
			Name:     "Test Sword",
			Type:     ItemTypeEquipment,
			Category: "weapons",
			Weight:   1500,
			MaxStack: 10,
			Value:    10,
			Slot:     EquipmentMainHandSlot,
			Weapon: &WeaponStats{
				BaseDamage:     12,
				MightScaling:   1.0,
				AttackInterval: Duration(time.Second),
				Range:          2.2,
			},
		}
	}

	uniqueWeapon := validWeapon()
	uniqueWeapon.Unique = true
	uniqueWeapon.MaxStack = 1
	if err := uniqueWeapon.Validate(); err != nil {
		t.Fatalf("expected unique weapon with max_stack=1 to be valid, got %v", err)
	}
	if err := validWeapon().Validate(); err != nil {
		t.Fatalf("expected stackable non-unique weapon with max_stack=10 to be valid, got %v", err)
	}

	tests := []struct {
		name    string
		mutate  func(d *ItemDefinition)
		wantErr string
	}{
		{
			name:    "empty id",
			mutate:  func(d *ItemDefinition) { d.ID = "" },
			wantErr: "item id cannot be empty",
		},
		{
			name:    "empty name",
			mutate:  func(d *ItemDefinition) { d.Name = " " },
			wantErr: "name cannot be empty",
		},
		{
			name:    "invalid type",
			mutate:  func(d *ItemDefinition) { d.Type = "invalid" },
			wantErr: "invalid type",
		},
		{
			name:    "invalid slot",
			mutate:  func(d *ItemDefinition) { d.Slot = "ears" },
			wantErr: "invalid equipment slot",
		},
		{
			name:    "negative weight",
			mutate:  func(d *ItemDefinition) { d.Weight = -5 },
			wantErr: "weight cannot be negative",
		},
		{
			name:    "negative value",
			mutate:  func(d *ItemDefinition) { d.Value = -1 },
			wantErr: "value cannot be negative",
		},
		{
			name:    "zero max_stack",
			mutate:  func(d *ItemDefinition) { d.MaxStack = 0 },
			wantErr: "max_stack must be >= 1",
		},
		{
			name:    "unique item with max_stack > 1",
			mutate:  func(d *ItemDefinition) { d.Unique = true; d.MaxStack = 5 },
			wantErr: "unique item",
		},
		{
			name:    "non-unique item with max_stack == 1",
			mutate:  func(d *ItemDefinition) { d.Unique = false; d.MaxStack = 1 },
			wantErr: "non-unique item",
		},
		{
			name:    "equipment with none slot",
			mutate:  func(d *ItemDefinition) { d.Slot = EquipmentNoSlot },
			wantErr: "must have an equippable slot",
		},
		{
			name: "non-equipment with equip slot",
			mutate: func(d *ItemDefinition) {
				d.Type = ItemTypeMaterial
				d.Category = "materials"
				d.Weapon = nil
			},
			wantErr: "non-equipment item",
		},
		{
			name:    "weapon stats on head slot",
			mutate:  func(d *ItemDefinition) { d.Slot = EquipmentHeadSlot },
			wantErr: "must use main_hand or off_hand slot",
		},
		{
			name:    "invalid weapon base damage",
			mutate:  func(d *ItemDefinition) { d.Weapon.BaseDamage = 0 },
			wantErr: "base_damage must be > 0",
		},
		{
			name:    "invalid weapon attack interval",
			mutate:  func(d *ItemDefinition) { d.Weapon.AttackInterval = 0 },
			wantErr: "attack_interval must be > 0",
		},
		{
			name:    "invalid weapon range",
			mutate:  func(d *ItemDefinition) { d.Weapon.Range = 0 },
			wantErr: "range must be > 0",
		},
		{
			name: "armor category missing armor stats",
			mutate: func(d *ItemDefinition) {
				d.Category = "armor"
				d.Slot = EquipmentBodySlot
				d.Weapon = nil
			},
			wantErr: "armor category item",
		},
		{
			name: "armor negative or zero mitigation",
			mutate: func(d *ItemDefinition) {
				d.Category = "armor"
				d.Slot = EquipmentBodySlot
				d.Weapon = nil
				d.Armor = &ArmorStats{Mitigation: 0}
			},
			wantErr: "mitigation must be > 0",
		},
		{
			name: "armor in main hand",
			mutate: func(d *ItemDefinition) {
				d.Category = "armor"
				d.Slot = EquipmentMainHandSlot
				d.Weapon = nil
				d.Armor = &ArmorStats{Mitigation: 5}
			},
			wantErr: "cannot use main_hand slot",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			def := validWeapon()
			tc.mutate(&def)
			err := def.Validate()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestLoadCatalogValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "empty item id",
			content: `{"version":1,"category":"weapons","items":[{"id":"","name":"Broken","type":"equipment","category":"weapons","weight":100,"max_stack":10,"slot":"main_hand"}]}`,
			wantErr: "item id cannot be empty",
		},
		{
			name:    "duplicate item id",
			content: `{"version":1,"category":"weapons","items":[{"id":"dup","name":"A","type":"equipment","category":"weapons","weight":100,"max_stack":10,"slot":"main_hand","weapon":{"base_damage":5,"might_scaling":0.5,"attack_interval":"1s","range":2}},{"id":"dup","name":"B","type":"equipment","category":"weapons","weight":100,"max_stack":10,"slot":"main_hand","weapon":{"base_damage":5,"might_scaling":0.5,"attack_interval":"1s","range":2}}]}`,
			wantErr: "duplicate item id",
		},
		{
			name:    "negative weight",
			content: `{"version":1,"category":"materials","items":[{"id":"feather","name":"Feather","type":"material","weight":-1,"max_stack":10,"slot":"none"}]}`,
			wantErr: "weight cannot be negative",
		},
		{
			name:    "unsupported version",
			content: `{"version":99,"category":"weapons","items":[]}`,
			wantErr: "unsupported version 99",
		},
		{
			name:    "unknown json field",
			content: `{"version":1,"category":"materials","items":[{"id":"odd","name":"Odd","type":"material","weight":10,"max_stack":1,"slot":"none","mystery":true}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "consumable missing stats",
			content: `{"version":1,"category":"consumables","items":[{"id":"water","name":"Water","type":"consumable","category":"consumables","weight":100,"max_stack":5,"slot":"none"}]}`,
			wantErr: "must define consumable stats",
		},
		{
			name:    "consumable zero restoration",
			content: `{"version":1,"category":"consumables","items":[{"id":"empty_vial","name":"Empty Vial","type":"consumable","category":"consumables","weight":100,"max_stack":5,"slot":"none","consumable":{"cooldown":"3s"}}]}`,
			wantErr: "must restore health or stamina",
		},
		{
			name:    "consumable negative cooldown",
			content: `{"version":1,"category":"consumables","items":[{"id":"tonic","name":"Tonic","type":"consumable","category":"consumables","weight":100,"max_stack":5,"slot":"none","consumable":{"restore_stamina":20,"cooldown":"-1s"}}]}`,
			wantErr: "cooldown cannot be negative",
		},
		{
			name:    "non-consumable with consumable stats",
			content: `{"version":1,"category":"materials","items":[{"id":"weird","name":"Weird","type":"material","weight":100,"max_stack":5,"slot":"none","consumable":{"restore_health":10}}]}`,
			wantErr: "cannot have consumable stats",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			itemsDir := filepath.Join(root, "items")
			if err := os.MkdirAll(itemsDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}
			if err := os.WriteFile(filepath.Join(itemsDir, "weapons.json"), []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile failed: %v", err)
			}

			_, err := LoadCatalog(root)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}
