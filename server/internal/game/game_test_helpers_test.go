package game

import (
	"context"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
	"sync"
	"testing"
)

type gameTestRecorder struct {
	mu             sync.Mutex
	stageLoads     []gameevents.StageLoadAssigned
	snapshots      []gameevents.StageSnapshotUpdated
	joined         []gameevents.PlayerJoinedStage
	left           []gameevents.PlayerLeftStage
	died           []gameevents.EntityDied
	respawned      []gameevents.PlayerRespawned
	moveRes        []gameevents.MoveResolved
	interactRes    []gameevents.InteractionResolved
	rejected       []gameevents.ActionRejected
	sessionRejects []gameevents.SessionRejected
	resources      []gameevents.PlayerResourcesUpdated
	inventories    []gameevents.PlayerInventoryUpdated
	containers     []gameevents.ContainerResolved
	merchants      []gameevents.MerchantResolved
	consumableUses []gameevents.InventoryUseResolved
	drops          []gameevents.InventoryDropResolved
}

func newRecorder(bus *events.Bus) (*gameTestRecorder, func()) {
	r := &gameTestRecorder{}
	unsubs := []func(){
		events.On(bus, func(e gameevents.StageLoadAssigned) {
			r.mu.Lock()
			r.stageLoads = append(r.stageLoads, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.StageSnapshotUpdated) {
			r.mu.Lock()
			r.snapshots = append(r.snapshots, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerJoinedStage) {
			r.mu.Lock()
			r.joined = append(r.joined, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerLeftStage) {
			r.mu.Lock()
			r.left = append(r.left, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.EntityDied) {
			r.mu.Lock()
			r.died = append(r.died, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerRespawned) {
			r.mu.Lock()
			r.respawned = append(r.respawned, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.MoveResolved) {
			r.mu.Lock()
			r.moveRes = append(r.moveRes, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.InteractionResolved) {
			r.mu.Lock()
			r.interactRes = append(r.interactRes, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.ActionRejected) {
			r.mu.Lock()
			r.rejected = append(r.rejected, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.SessionRejected) {
			r.mu.Lock()
			r.sessionRejects = append(r.sessionRejects, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerResourcesUpdated) {
			r.mu.Lock()
			r.resources = append(r.resources, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.PlayerInventoryUpdated) {
			r.mu.Lock()
			r.inventories = append(r.inventories, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.ContainerResolved) {
			r.mu.Lock()
			r.containers = append(r.containers, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.MerchantResolved) {
			r.mu.Lock()
			r.merchants = append(r.merchants, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.InventoryUseResolved) {
			r.mu.Lock()
			r.consumableUses = append(r.consumableUses, e)
			r.mu.Unlock()
		}),
		events.On(bus, func(e gameevents.InventoryDropResolved) {
			r.mu.Lock()
			r.drops = append(r.drops, e)
			r.mu.Unlock()
		}),
	}
	return r, func() {
		for _, u := range unsubs {
			u()
		}
	}
}

func newStartedTestGame(t *testing.T) (*Game, *events.Bus, *gameTestRecorder) {
	t.Helper()
	bus := events.NewBus()
	rec, unsub := newRecorder(bus)
	g := New(Options{
		TickRateHz:   20,
		DataDir:      "../../../data",
		DefaultStage: "town_square",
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
	return g, bus, rec
}

func makeTestCharacter(t *testing.T, name string, vigor int32) character.Character {
	t.Helper()
	resolve := int32(30 - vigor)
	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		name,
		character.CharacterAttributes{Vigor: vigor, Might: 15, Quickness: 15, Acuity: 15, Resolve: resolve},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	return ch
}

func connectAndEnterStage(t *testing.T, g *Game, bus *events.Bus, rec *gameTestRecorder, ch character.Character) netevents.SessionID {
	t.Helper()
	sid := netevents.NewSessionID()
	beforeLoads := len(rec.stageLoads)
	bus.Publish(netevents.SessionConnected{
		SessionID: sid,
		AccountID: uuid.UUID(ch.OwnerID),
		Character: ch,
	})
	g.step(0.05)

	if len(rec.stageLoads) <= beforeLoads {
		t.Fatalf("expected StageLoadAssigned for session %s", sid)
	}
	loadEvt := rec.stageLoads[len(rec.stageLoads)-1]
	bus.Publish(gameevents.StageLoadedRequested{
		SessionID:     sid,
		CorrelationID: "loaded-" + ch.Name,
		StageID:       loadEvt.StageID,
	})
	g.step(0.05)
	return sid
}

func findSnapshotEntity(snap gameevents.StageSnapshotUpdated, entityID uuid.UUID) (gameevents.EntityView, bool) {
	for _, e := range snap.Entities {
		if e.ID == entityID {
			return e, true
		}
	}
	return gameevents.EntityView{}, false
}

func latestStageSnapshot(snaps []gameevents.StageSnapshotUpdated, stageID stage.StageID, initial bool) (gameevents.StageSnapshotUpdated, bool) {
	for i := len(snaps) - 1; i >= 0; i-- {
		if snaps[i].StageID == uuid.UUID(stageID) && snaps[i].Initial == initial {
			return snaps[i], true
		}
	}
	return gameevents.StageSnapshotUpdated{}, false
}

func countPlayerStageRegistrations(g *Game, charID character.CharacterID) int {
	count := 0
	for _, s := range g.stages {
		if _, ok := s.Players[charID]; ok {
			count++
		}
	}
	return count
}
