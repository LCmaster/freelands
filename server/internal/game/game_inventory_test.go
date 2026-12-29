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

func TestWorldItemsAppearInStageSnapshot(t *testing.T) {
	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "outfitter",
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(context.Background()); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	t.Cleanup(func() {
		_ = g.Stop(context.Background())
		unsub()
		bus.Close()
	})
	if g.catalogs.items == nil {
		t.Fatal("expected Game.items catalog to be loaded")
	}

	ch := makeTestCharacter(t, "Shopper", 15)
	_ = connectAndEnterStage(t, g, bus, rec, ch)

	outfitter := g.findStageBySlug("outfitter")
	if outfitter == nil {
		t.Fatal("expected outfitter stage loaded")
	}
	snap, ok := latestStageSnapshot(rec.snapshots, outfitter.ID, true)
	if !ok {
		t.Fatal("expected initial snapshot for outfitter")
	}

	daggerID := uuid.MustParse("55555555-0000-4000-8000-000000000007")
	daggerView, ok := findSnapshotEntity(snap, daggerID)
	if !ok {
		t.Fatalf("expected dagger item entity %s in snapshot", daggerID)
	}
	if daggerView.Kind != string(stage.EntityItem) ||
		daggerView.ItemID != "/weapons/rusty_dagger" ||
		daggerView.Quantity != 1 ||
		daggerView.Name != "Rusty Dagger" {
		t.Fatalf("unexpected dagger EntityView: %+v", daggerView)
	}
	if daggerView.Interactable == nil || daggerView.Interactable.Action != gameevents.InteractionItemPickup {
		t.Fatalf("expected dagger Interactable with InteractionItemPickup, got %+v", daggerView.Interactable)
	}

	capID := uuid.MustParse("55555555-0000-4000-8000-000000000008")
	capView, ok := findSnapshotEntity(snap, capID)
	if !ok {
		t.Fatalf("expected cap item entity %s in snapshot", capID)
	}
	if capView.Kind != string(stage.EntityItem) ||
		capView.ItemID != "/armor/leather_cap" ||
		capView.Quantity != 1 ||
		capView.Name != "Leather Cap" {
		t.Fatalf("unexpected cap EntityView: %+v", capView)
	}
	if capView.Interactable != nil {
		t.Fatalf("expected non-interactable display cap Interactable == nil, got %+v", capView.Interactable)
	}
}

func TestInventoryDropGathersNearbySplitsFarAndReLoots(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "drop-e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer db.Close()

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "drop_hero",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch := makeTestCharacter(t, "DropHero", 15)
	ch.OwnerID = character.AccountID(accID)
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch.ID, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/weapons/rusty_dagger",
			Quantity:     1,
		},
		{
			Container:    character.ContainerInventory,
			Slot:         "1",
			DefinitionID: string(item.GoldCoinDefinitionID),
			Quantity:     20,
		},
	}); err != nil {
		t.Fatalf("SaveCharacterState failed: %v", err)
	}

	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
		ItemStore:    db.CharacterItems(),
		Logger:       logger.Nop(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start failed: %v", err)
	}
	defer func() {
		_ = g.Stop(ctx)
		unsub()
		bus.Close()
	}()

	sid := connectAndEnterStage(t, g, bus, rec, ch)
	sess, _ := g.sessions.getBySession(sid)
	town := g.findStageBySlug("town_square")

	// Drop dagger (slot 0) and 5 coins (slot 1) at (20, 20) -> gathers into 1 bag.
	bus.Publish(gameevents.InventoryDropRequested{SessionID: sid, CorrelationID: "drop-1", Slot: 0})
	bus.Publish(gameevents.InventoryDropRequested{SessionID: sid, CorrelationID: "drop-2", Slot: 1, Quantity: 5})
	g.step(0.05)

	if len(rec.drops) != 2 || rec.drops[0].BagID == uuid.Nil || rec.drops[0].BagID != rec.drops[1].BagID {
		t.Fatalf("expected 2 drops gathered in same Loot Bag, got %+v", rec.drops)
	}
	bag1ID := rec.drops[0].BagID

	// Move across square to (30, 30) and drop remaining 15 coins -> distinct 2nd bag.
	ecs.Set(town.ECS, sess.player.EntityID, spatial.NewTransform(spatial.Vec3{X: 30, Z: 30}))
	bus.Publish(gameevents.InventoryDropRequested{SessionID: sid, CorrelationID: "drop-3", Slot: 1})
	g.step(0.05)

	if len(rec.drops) != 3 || rec.drops[2].BagID == uuid.Nil || rec.drops[2].BagID == bag1ID {
		t.Fatalf("expected 3rd drop at far location to spawn new bag, got %+v", rec.drops)
	}

	// Walk back to bag 1 and re-loot dagger -> persists cleanly as stackable equipment.
	ecs.Set(town.ECS, sess.player.EntityID, spatial.NewTransform(spatial.Vec3{X: 20, Z: 20}))
	bus.Publish(gameevents.ContainerOpenRequested{SessionID: sid, CorrelationID: "open-drop-bag", TargetID: bag1ID})
	bus.Publish(gameevents.ContainerTakeRequested{SessionID: sid, CorrelationID: "take-dagger", TargetID: bag1ID, Slot: 0})
	g.step(0.05)

	inv, _ := ecs.Get[stage.InventoryComponent](town.ECS, sess.player.EntityID)
	if inv.TotalQuantity("/weapons/rusty_dagger") != 1 {
		t.Fatalf("expected re-looted dagger in inventory, got %+v", inv.Slots)
	}
	persisted, err := db.CharacterItems().LoadCharacterItems(ctx, ch.ID)
	if err != nil || len(persisted) != 1 || persisted[0].DefinitionID != "/weapons/rusty_dagger" || persisted[0].InstanceID != "" {
		t.Fatalf("expected only re-looted stackable dagger persisted in SQLite, got %+v err=%v", persisted, err)
	}
}
