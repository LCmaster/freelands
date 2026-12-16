package systems

import (
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func setupConsumableTestPlayer(t *testing.T) (*stage.Catalog, *item.Catalog, *stage.Stage, *stage.Player) {
	t.Helper()
	itemCat, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCat, err := stage.LoadCatalog("../../../../data", itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	inn, err := stageCat.ResolveStage("inn")
	if err != nil {
		t.Fatalf("ResolveStage(inn) failed: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Consumer",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	p := &stage.Player{Character: ch, Inventory: stage.NewInventory(6)}
	inn.AddPlayer(p, stage.DefaultSpawnPoint)
	return stageCat, itemCat, inn, p
}

func TestConsumableUseRestoreGuardsAndCooldown(t *testing.T) {
	_, itemCat, inn, p := setupConsumableTestPlayer(t)

	potionDef, _ := itemCat.Get("/consumables/minor_healing_potion")
	breadDef, _ := itemCat.Get("/consumables/hearty_bread")
	tonicDef, _ := itemCat.Get("/consumables/travelers_tonic")
	daggerDef, _ := itemCat.Get("/weapons/rusty_dagger")
	goldDef, _ := itemCat.Get(item.GoldCoinDefinitionID)

	inv, _ := stage.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	health, _ := stage.Get[stage.HealthComponent](inn.ECS, p.EntityID)
	stamina, _ := stage.Get[stage.StaminaComponent](inn.ECS, p.EntityID)

	_, _, _ = inv.AddStack(potionDef, 2) // slot 0
	_, _, _ = inv.AddStack(breadDef, 1)  // slot 1
	_, _, _ = inv.AddStack(tonicDef, 1)  // slot 2
	daggerInst, _ := item.NewItemInstance(daggerDef)
	_, _ = inv.AddInstance(daggerInst, daggerDef) // slot 3
	_, _, _ = inv.AddStack(goldDef, 10)           // slot 4

	now := time.Unix(1000, 0).UTC()
	cons := &Consumable{Now: func() time.Time { return now }}

	// Non-consumable items (weapon, currency) and empty slots fail cleanly.
	if _, err := cons.Use(inn, p, 3, nil); !errors.Is(err, ErrNotConsumable) {
		t.Fatalf("expected ErrNotConsumable for dagger, got %v", err)
	}
	if _, err := cons.Use(inn, p, 4, nil); !errors.Is(err, ErrNotConsumable) {
		t.Fatalf("expected ErrNotConsumable for currency, got %v", err)
	}
	if _, err := cons.Use(inn, p, 5, nil); !errors.Is(err, stage.ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound for empty slot, got %v", err)
	}

	// Full resources prevent wasting a consumable.
	if _, err := cons.Use(inn, p, 0, nil); !errors.Is(err, ErrResourceAlreadyFull) {
		t.Fatalf("expected ErrResourceAlreadyFull at full HP, got %v", err)
	}
	if inv.Slots[0].Quantity != 2 {
		t.Fatalf("expected potion stack preserved on full-resource rejection, got %d", inv.Slots[0].Quantity)
	}

	// Damage health by 15 -> Minor Healing Potion (+35) clamps to Maximum (healed=15), decrements stack, starts 5s cooldown.
	health.Current = health.Maximum - 15
	p.Health = *health
	res, err := cons.Use(inn, p, 0, nil)
	if err != nil {
		t.Fatalf("Use(potion) failed: %v", err)
	}
	if res.HealthRestored != 15 || res.StaminaRestored != 0 || res.Cooldown != 5*time.Second {
		t.Fatalf("unexpected potion result: %+v", res)
	}
	if health.Current != health.Maximum || p.Health.Current != health.Maximum || inv.Slots[0].Quantity != 1 {
		t.Fatalf("expected clamped full health and 1 potion left, health=%+v slot0=%+v", health, inv.Slots[0])
	}

	// Shared cooldown blocks another consumable even for stamina.
	stamina.Current = stamina.Maximum - 40
	p.Stamina = *stamina
	now = now.Add(4 * time.Second)
	if _, err := cons.Use(inn, p, 2, nil); !errors.Is(err, ErrConsumableOnCooldown) {
		t.Fatalf("expected ErrConsumableOnCooldown before 5s elapsed, got %v", err)
	}

	// Cooldown persists across stage exit/entry (RemovePlayer -> AddPlayer).
	inn.RemovePlayer(p.ID)
	inn.AddPlayer(p, stage.DefaultSpawnPoint)
	inv, _ = stage.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	health, _ = stage.Get[stage.HealthComponent](inn.ECS, p.EntityID)
	stamina, _ = stage.Get[stage.StaminaComponent](inn.ECS, p.EntityID)
	stamina.Current = stamina.Maximum - 40
	p.Stamina = *stamina
	if _, err := cons.Use(inn, p, 2, nil); !errors.Is(err, ErrConsumableOnCooldown) {
		t.Fatalf("expected cooldown preserved across AddPlayer/RemovePlayer, got %v", err)
	}

	// Advance past cooldown -> Traveler's Tonic restores stamina and clears slot 2.
	now = now.Add(2 * time.Second)
	res, err = cons.Use(inn, p, 2, nil)
	if err != nil || res.StaminaRestored != 40 || !inv.Slots[2].IsEmpty() || stamina.Current != stamina.Maximum {
		t.Fatalf("Use(tonic) = (%+v, %v), slot2=%+v stamina=%+v", res, err, inv.Slots[2], stamina)
	}

	// Advance past tonic cooldown (4s); Hearty Bread works when ONLY Health (or only Stamina) is low.
	now = now.Add(5 * time.Second)
	health.Current = health.Maximum - 10
	p.Health = *health
	res, err = cons.Use(inn, p, 1, nil)
	if err != nil || res.HealthRestored != 10 || res.StaminaRestored != 0 || !inv.Slots[1].IsEmpty() {
		t.Fatalf("Use(bread with only HP missing) = (%+v, %v), slot1=%+v", res, err, inv.Slots[1])
	}

	// Dead player cannot consume items.
	now = now.Add(10 * time.Second)
	stage.Set(inn.ECS, p.EntityID, stage.DeathComponent{KilledBy: uuid.New()})
	if _, err := cons.Use(inn, p, 0, nil); !errors.Is(err, ErrActorDead) {
		t.Fatalf("expected ErrActorDead when dead, got %v", err)
	}
}

func TestConsumableUsePersistenceRollback(t *testing.T) {
	_, itemCat, inn, p := setupConsumableTestPlayer(t)
	breadDef, _ := itemCat.Get("/consumables/hearty_bread")

	inv, _ := stage.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	health, _ := stage.Get[stage.HealthComponent](inn.ECS, p.EntityID)
	stamina, _ := stage.Get[stage.StaminaComponent](inn.ECS, p.EntityID)

	_, _, _ = inv.AddStack(breadDef, 1)
	health.Current = health.Maximum - 30
	stamina.Current = stamina.Maximum - 30
	p.Health = *health
	p.Stamina = *stamina

	cons := &Consumable{Now: func() time.Time { return time.Unix(2000, 0).UTC() }}
	errBoom := errors.New("sqlite write failed")
	if _, err := cons.Use(inn, p, 0, func() error { return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("expected persist error returned, got %v", err)
	}

	if inv.Slots[0].Quantity != 1 || p.Inventory.Slots[0].Quantity != 1 {
		t.Fatalf("expected bread stack rolled back, slot0=%+v player=%+v", inv.Slots[0], p.Inventory.Slots[0])
	}
	if health.Current != health.Maximum-30 || p.Health.Current != health.Maximum-30 {
		t.Fatalf("expected health rolled back, health=%+v player=%+v", health, p.Health)
	}
	if stamina.Current != stamina.Maximum-30 || p.Stamina.Current != stamina.Maximum-30 {
		t.Fatalf("expected stamina rolled back, stamina=%+v player=%+v", stamina, p.Stamina)
	}
	if stage.Has[stage.ConsumableCooldownComponent](inn.ECS, p.EntityID) || !p.ConsumableReadyAt.IsZero() {
		t.Fatal("expected cooldown cleared on persistence rollback")
	}
}
