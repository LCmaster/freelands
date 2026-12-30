package game

import (
	"context"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/storage"
	"github.com/google/uuid"
	"path/filepath"
	"testing"
	"time"
)

func TestItemInventoryEquipmentLootMerchantSQLiteLoop(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "inventory_e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("storage.Open failed: %v", err)
	}
	defer db.Close()

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "inventoryhero",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		"InventoryHero",
		character.CharacterAttributes{Vigor: 15, Might: 20, Quickness: 15, Acuity: 10, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch.ID, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "5",
			DefinitionID: string(item.GoldCoinDefinitionID),
			Quantity:     50,
		},
	}); err != nil {
		t.Fatalf("seed Gold Coins failed: %v", err)
	}

	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "inn_cellar",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}

	// Deterministic 100% loot drops for test reliability.
	g.sys.loot.RandFloat = func() float64 { return 0.0 }
	g.sys.loot.RandIntN = func(int) int { return 0 }

	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	cellar := g.findStageBySlug("inn_cellar")

	// Find a living rat, kill it, locate its spawned loot bag, open it, and take rat_tail.
	var ratID ecs.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == "/creatures/wildlife/rat" {
			ratID = id
			break
		}
	}
	if ratID == uuid.Nil {
		t.Fatal("expected cellar rat")
	}
	ratTr, _ := ecs.Get[spatial.Transform](cellar.ECS, ratID)
	ecs.Set(cellar.ECS, sess.player.EntityID, spatial.NewTransform(ratTr.Position))

	g.events.Emit(stage.DamageEvent{StageID: cellar.ID, Target: ratID, Source: sess.player.EntityID, RawAmount: 50, FromAttack: true})
	g.step(0.05)

	var lootBagID ecs.EntityID
	for id := range cellar.ECS.Entities() {
		if ident, ok := ecs.Get[stage.IdentityComponent](cellar.ECS, id); ok && ident.ArchetypeID == stage.ArchetypeLootBag {
			lootBagID = id
			break
		}
	}
	if lootBagID == uuid.Nil {
		t.Fatal("expected loot bag spawned near defeated rat")
	}

	bus.Publish(gameevents.ContainerOpenRequested{SessionID: sid, CorrelationID: "open-bag", TargetID: lootBagID})
	g.step(0.05)
	if len(rec.containers) == 0 || rec.containers[len(rec.containers)-1].Action != gameevents.ContainerActionOpen || len(rec.containers[len(rec.containers)-1].Items) == 0 {
		t.Fatalf("expected container.open contents for loot bag, got %+v", rec.containers)
	}

	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-tail", TargetID: lootBagID, Slot: 0})
	g.step(0.05)
	if rec.containers[len(rec.containers)-1].Action != gameevents.ContainerActionTake {
		t.Fatalf("expected container.take action on take response, got %+v", rec.containers[len(rec.containers)-1])
	}
	if cellar.ECS.HasEntity(lootBagID) {
		t.Fatal("expected loot bag despawned once empty")
	}

	// Open static Supply Crate (slot 1 has rusty_dagger) and take both rat_tail (merges!) and dagger.
	crateID := uuid.MustParse("33333333-0000-4000-8000-000000000006")
	crateTr, _ := ecs.Get[spatial.Transform](cellar.ECS, crateID)
	ecs.Set(cellar.ECS, sess.player.EntityID, spatial.NewTransform(crateTr.Position))
	bus.Publish(gameevents.ContainerOpenRequested{SessionID: sid, CorrelationID: "open-crate", TargetID: crateID})
	g.step(0.05)
	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-crate-tail", TargetID: crateID, Slot: 0})
	g.step(0.05)
	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-crate-dagger", TargetID: crateID, Slot: 0})
	g.step(0.05)

	// Player inventory now has slot 0 = 3x /materials/rat_tail, slot 1 = 1x stackable Rusty Dagger.
	inv, _ := ecs.Get[stage.InventoryComponent](cellar.ECS, sess.player.EntityID)
	if inv.Slots[0].Quantity != 3 || inv.Slots[1].DefinitionID != "/weapons/rusty_dagger" || !inv.Slots[1].InstanceID.IsNil() || inv.Slots[1].Quantity != 1 {
		t.Fatalf("expected 3x rat_tail + stackable dagger in inventory, got slots %+v", inv.Slots[:2])
	}

	// Equip Rusty Dagger in slot 1 -> moves out of slot 1 into EquipmentComponent[main_hand].
	bus.Publish(gameevents.InventoryEquipRequested{SessionID: sid, CorrelationID: "equip-dagger", Slot: 1})
	g.step(0.05)
	eq, _ := ecs.Get[stage.EquipmentComponent](cellar.ECS, sess.player.EntityID)
	if got, ok := eq.Get("/weapons/rusty_dagger"); ok {
		t.Fatalf("unexpected key %+v", got)
	}
	if eqDagger, ok := eq.Get("main_hand"); !ok || eqDagger.DefinitionID != "/weapons/rusty_dagger" || !eqDagger.InstanceID.IsNil() || eqDagger.Quantity != 1 {
		t.Fatalf("expected stackable dagger equipped in main_hand, got %+v ok=%v", eqDagger, ok)
	}

	// Simulate travel to Outfitter: place player directly into outfitter via stage transition event + StageLoaded.
	outfitter := g.findStageBySlug("outfitter")
	g.events.Emit(stage.StageTransitionEvent{
		FromStage:     cellar,
		CharacterID:   sess.player.ID,
		TargetID:      sess.player.EntityID,
		TargetStageID: outfitter.ID,
		TargetSpawn:   stage.DefaultSpawnPoint,
	})
	g.step(0.05)
	bus.Publish(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load-outfitter", StageID: uuid.UUID(outfitter.ID)})
	g.step(0.05)

	// In Outfitter: pick up world Rusty Dagger -> slot 1 gets unique InstanceID != equipped dagger.
	worldDaggerID := uuid.MustParse("55555555-0000-4000-8000-000000000007")
	ecs.Set(outfitter.ECS, sess.player.EntityID, spatial.NewTransform(spatial.Vec3{X: 8.8, Z: 7.6}))
	bus.Publish(gameevents.ItemPickupRequested{SessionID: sid, CorrelationID: "pickup-world-dagger", TargetID: worldDaggerID})
	g.step(0.05)

	// Walk to Shop Keeper at (10, 5): sell 3x rat_tail in slot 0 (+9 gold -> 59 gold) and buy Leather Cap (-15 gold -> 44 gold).
	shopkeeperID := uuid.MustParse("55555555-0000-4000-8000-000000000002")
	ecs.Set(outfitter.ECS, sess.player.EntityID, spatial.NewTransform(spatial.Vec3{X: 10, Z: 6.5}))
	bus.Publish(gameevents.MerchantOpenRequested{SessionID: sid, CorrelationID: "open-shop", TargetID: shopkeeperID})
	g.step(0.05)
	if len(rec.merchants) == 0 || rec.merchants[len(rec.merchants)-1].Action != gameevents.MerchantActionOpen || len(rec.merchants[len(rec.merchants)-1].Offers) != 6 {
		t.Fatalf("expected merchant.open with 6 offers, got %+v", rec.merchants)
	}
	bus.Publish(gameevents.MerchantSellRequested{SessionID: sid, CorrelationID: "sell-tails", TargetID: shopkeeperID, Slot: 0, Quantity: 3})
	g.step(0.05)
	bus.Publish(gameevents.MerchantBuyRequested{SessionID: sid, CorrelationID: "buy-cap", TargetID: shopkeeperID, ItemID: "/armor/leather_cap", Quantity: 1})
	g.step(0.05)

	// Equip bought Leather Cap from slot 0 (freed after selling tails).
	bus.Publish(gameevents.InventoryEquipRequested{SessionID: sid, CorrelationID: "equip-cap", Slot: 0})
	g.step(0.05)

	outInv, _ := ecs.Get[stage.InventoryComponent](outfitter.ECS, sess.player.EntityID)
	outEq, _ := ecs.Get[stage.EquipmentComponent](outfitter.ECS, sess.player.EntityID)
	capEq, hasCap := outEq.Get("head")
	if !hasCap || outInv.TotalQuantity64(item.GoldCoinDefinitionID) != 44 || outInv.Slots[1].DefinitionID != "/weapons/rusty_dagger" {
		t.Fatalf("unexpected pre-restart state: gold=%d eqCap=%+v invSlot1=%+v", outInv.TotalQuantity64(item.GoldCoinDefinitionID), capEq, outInv.Slots[1])
	}

	// Shut down first Game instance (simulating server restart).
	_ = g.Stop(ctx)
	unsub()
	bus.Close()

	// Boot fresh Game against same SQLite DB -> reconnect player -> verify equipped weapon/armor, inventory, InstanceIDs, and gold survived!
	bus2 := events.NewBus()
	rec2, unsub2 := newRecorder(bus2)
	g2 := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "outfitter",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus2)
	if err := g2.Start(ctx); err != nil {
		t.Fatalf("Game2.Start failed: %v", err)
	}
	defer func() {
		_ = g2.Stop(ctx)
		unsub2()
		bus2.Close()
	}()

	sid2 := connectAndEnterStage(t, g2, bus2, rec2, ch)
	if len(rec2.inventories) == 0 {
		t.Fatal("expected private PlayerInventoryUpdated emitted on login/stage load")
	}
	latestInv := rec2.inventories[len(rec2.inventories)-1]
	if latestInv.SessionID != sid2 || len(latestInv.Slots) != 2 || len(latestInv.Equipment) != 2 {
		t.Fatalf("unexpected restored PlayerInventoryUpdated after restart: %+v", latestInv)
	}
	var restoredCoins int32
	for _, slot := range latestInv.Slots {
		if slot.Item.DefinitionID == string(item.GoldCoinDefinitionID) && slot.Slot == 5 {
			restoredCoins = slot.Item.Quantity
		}
	}
	if restoredCoins != 44 {
		t.Fatalf("expected 44 Gold Coins in slot 5 after restart, got slots %+v", latestInv.Slots)
	}
	if latestInv.Equipment["main_hand"].DefinitionID != "/weapons/rusty_dagger" || latestInv.Equipment["main_hand"].InstanceID != "" {
		t.Fatalf("expected equipped stackable dagger preserved, got %+v", latestInv.Equipment["main_hand"])
	}
	if latestInv.Equipment["head"].DefinitionID != "/armor/leather_cap" || latestInv.Equipment["head"].InstanceID != "" {
		t.Fatalf("expected equipped stackable cap preserved, got %+v", latestInv.Equipment["head"])
	}
}

type failingItemStore struct {
	records []character.ItemRecord
	loadErr error
	saves   int
}

func (s *failingItemStore) LoadCharacterItems(_ context.Context, _ character.CharacterID) ([]character.ItemRecord, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	out := make([]character.ItemRecord, len(s.records))
	copy(out, s.records)
	return out, nil
}

func (s *failingItemStore) SaveCharacterState(_ context.Context, _ character.CharacterID, _ []character.ItemRecord) error {
	s.saves++
	return nil
}

func TestInnkeeperConsumablesBuyUseCooldownAndPersistence(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "consumables-e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer db.Close()

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "inn_hero",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		"InnPatron",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch.ID, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: string(item.GoldCoinDefinitionID),
			Quantity:     30,
		},
	}); err != nil {
		t.Fatalf("seed Gold Coins failed: %v", err)
	}

	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "inn",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	now := time.Unix(5000, 0).UTC()
	g.sys.consumable.Now = func() time.Time { return now }

	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	inn := g.findStageBySlug("inn")

	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	ecs.Set(inn.ECS, sess.player.EntityID, spatial.NewTransform(spatial.Vec3{X: 0.9, Z: -4.8}))

	bus.Publish(gameevents.MerchantOpenRequested{SessionID: sid, CorrelationID: "open-inn", TargetID: innkeeperID})
	g.step(0.05)
	if len(rec.merchants) == 0 || len(rec.merchants[len(rec.merchants)-1].Offers) != 3 {
		t.Fatalf("expected 3 Innkeeper consumable offers, got %+v", rec.merchants)
	}

	// Buy 2 Minor Healing Potions (24g -> 6g remaining in slot 0, 2 potions in slot 1).
	bus.Publish(gameevents.MerchantBuyRequested{
		SessionID:     sid,
		CorrelationID: "buy-potions",
		TargetID:      innkeeperID,
		ItemID:        "/consumables/minor_healing_potion",
		Quantity:      2,
	})
	g.step(0.05)

	inv, _ := ecs.Get[stage.InventoryComponent](inn.ECS, sess.player.EntityID)
	if inv.Slots[1].DefinitionID != "/consumables/minor_healing_potion" || inv.Slots[1].Quantity != 2 || inv.TotalQuantity64(item.GoldCoinDefinitionID) != 6 {
		t.Fatalf("unexpected inventory after buying potions: %+v", inv.Slots[:2])
	}

	// Using at full HP rejects cleanly without consuming a potion.
	beforeRej := len(rec.rejected)
	bus.Publish(gameevents.InventoryUseRequested{SessionID: sid, CorrelationID: "use-full", Slot: 1})
	g.step(0.05)
	if len(rec.rejected) != beforeRej+1 || inv.Slots[1].Quantity != 2 {
		t.Fatalf("expected rejection at full HP without consuming potion, rejected=%+v qty=%d", rec.rejected, inv.Slots[1].Quantity)
	}

	// Apply 50 damage -> use 1 potion -> heals +35 HP, consumes 1 potion, sets 5s cooldown.
	health, _ := ecs.Get[stage.HealthComponent](inn.ECS, sess.player.EntityID)
	startHP := health.Current - 50
	health.Current = startHP
	sess.player.Health = *health

	bus.Publish(gameevents.InventoryUseRequested{SessionID: sid, CorrelationID: "use-heal", Slot: 1})
	g.step(0.05)

	if len(rec.consumableUses) != 1 || rec.consumableUses[0].HealthRestored != 35 || rec.consumableUses[0].CooldownMs != 5000 {
		t.Fatalf("unexpected consumable use response: %+v", rec.consumableUses)
	}
	if health.Current != startHP+35 || inv.Slots[1].Quantity != 1 {
		t.Fatalf("expected HP=%d and 1 potion left, got HP=%d qty=%d", startHP+35, health.Current, inv.Slots[1].Quantity)
	}

	// Immediate second use hits shared consumable cooldown.
	beforeCDRej := len(rec.rejected)
	bus.Publish(gameevents.InventoryUseRequested{SessionID: sid, CorrelationID: "use-cd", Slot: 1})
	g.step(0.05)
	if len(rec.rejected) != beforeCDRej+1 || inv.Slots[1].Quantity != 1 {
		t.Fatalf("expected cooldown rejection without consuming 2nd potion, rejected=%+v qty=%d", rec.rejected, inv.Slots[1].Quantity)
	}

	// Reboot Game against same SQLite DB -> verify remaining 1 potion & 6 gold coins persisted.
	_ = g.Stop(ctx)
	unsub()
	bus.Close()

	bus2 := events.NewBus()
	rec2, unsub2 := newRecorder(bus2)
	g2 := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "inn",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus2)
	if err := g2.Start(ctx); err != nil {
		t.Fatalf("Game2.Start failed: %v", err)
	}
	defer func() {
		_ = g2.Stop(ctx)
		unsub2()
		bus2.Close()
	}()

	connectAndEnterStage(t, g2, bus2, rec2, ch)
	if len(rec2.inventories) == 0 {
		t.Fatal("expected restored PlayerInventoryUpdated after restart")
	}
	restored := rec2.inventories[len(rec2.inventories)-1]
	var restoredPotions int32
	for _, s := range restored.Slots {
		if s.Item.DefinitionID == "/consumables/minor_healing_potion" {
			restoredPotions += s.Item.Quantity
		}
	}
	if restoredPotions != 1 {
		t.Fatalf("expected 1 potion persisted across restart, got slots %+v", restored.Slots)
	}
}
