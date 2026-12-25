package network

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
)

func TestMapInteractionActionAndAdapterTranslation(t *testing.T) {
	supported := []struct {
		domain gameevents.InteractionAction
		wire   protocol.Action
	}{
		{domain: gameevents.InteractionDoorOpen, wire: protocol.ActionDoorOpen},
		{domain: gameevents.InteractionDoorClose, wire: protocol.ActionDoorClose},
		{domain: gameevents.InteractionNPCTalk, wire: protocol.ActionNPCTalk},
		{domain: gameevents.InteractionTargetAttack, wire: protocol.ActionTargetAttack},
		{domain: gameevents.InteractionItemPickup, wire: protocol.ActionItemPickup},
		{domain: gameevents.InteractionContainerOpen, wire: protocol.ActionContainerOpen},
		{domain: gameevents.InteractionMerchantOpen, wire: protocol.ActionMerchantOpen},
		{domain: gameevents.InteractionContemplationOpen, wire: protocol.ActionContemplationOpen},
	}
	for _, tc := range supported {
		got, ok := mapInteractionAction(tc.domain)
		if !ok || got != tc.wire {
			t.Fatalf("mapInteractionAction(%v) = (%q, %v), want (%q, true)", tc.domain, got, ok, tc.wire)
		}
	}

	for _, bad := range []gameevents.InteractionAction{0, gameevents.InteractionAction(99)} {
		if got, ok := mapInteractionAction(bad); ok || got != "" {
			t.Fatalf("expected unsupported action %v to fail safely, got (%q, %v)", bad, got, ok)
		}
	}

	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	target := uuid.New()
	for _, tc := range supported {
		bus.Publish(gameevents.InteractionResolved{
			SessionID:     sid,
			CorrelationID: "req-" + tc.wire.String(),
			Action:        tc.domain,
			TargetID:      target,
			Success:       true,
			Message:       "ok",
		})
		msg := <-c.reliable
		if msg.Type != protocol.MsgResponse || msg.Action != tc.wire || msg.RequestID != "req-"+tc.wire.String() {
			t.Fatalf("unexpected wire interaction message for %v: %+v", tc.domain, msg)
		}
	}

	// Unsupported action with CorrelationID returns ErrInternal rather than an arbitrary wire action.
	bus.Publish(gameevents.InteractionResolved{
		SessionID:     sid,
		CorrelationID: "req-bad",
		Action:        gameevents.InteractionAction(42),
		TargetID:      target,
		Success:       true,
	})
	errMsg := <-c.reliable
	if errMsg.Action != protocol.ActionError || errMsg.RequestID != "req-bad" {
		t.Fatalf("expected ErrInternal error frame for unsupported correlated action, got %+v", errMsg)
	}
	errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](errMsg)
	if err != nil || errPayload.Code != protocol.ErrInternal {
		t.Fatalf("expected ErrInternal (%d), got %+v err=%v", protocol.ErrInternal, errPayload, err)
	}

	// Unsupported action without CorrelationID is dropped without writing arbitrary wire frames.
	bus.Publish(gameevents.InteractionResolved{
		SessionID: sid,
		Action:    gameevents.InteractionAction(0),
		TargetID:  target,
	})
	select {
	case unexpected := <-c.reliable:
		t.Fatalf("expected no message for uncorrelated unsupported action, got %+v", unexpected)
	default:
	}

	// StageSnapshotUpdated delivery class is a network decision based on domain fact Initial.
	stageID := uuid.New()
	localEntityID := uuid.New()
	bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients:    []uuid.UUID{sid},
		StageID:       stageID,
		Tick:          1,
		Initial:       true,
		LocalEntityID: localEntityID,
	})
	initMsg := <-c.reliable
	if initMsg.Action != protocol.ActionSnapshot {
		t.Fatalf("expected initial snapshot on reliable channel, got %+v", initMsg)
	}
	initPayload, err := protocol.DecodePayload[protocol.StageSnapshotPayload](initMsg)
	if err != nil || initPayload.LocalEntityID != localEntityID.String() {
		t.Fatalf("expected initial snapshot LocalEntityID %s, got %+v err=%v", localEntityID, initPayload, err)
	}

	bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		Tick:       2,
		Initial:    false,
	})
	tickMsg := <-c.snapshots
	if tickMsg.Action != protocol.ActionSnapshot {
		t.Fatalf("expected periodic snapshot on droppable channel, got %+v", tickMsg)
	}
	tickPayload, err := protocol.DecodePayload[protocol.StageSnapshotPayload](tickMsg)
	if err != nil || tickPayload.LocalEntityID != "" {
		t.Fatalf("expected periodic snapshot to omit LocalEntityID, got %+v err=%v", tickPayload, err)
	}

	// InteractableView.Action maps domain InteractionAction -> wire string, and drops invalid values safely.
	for _, tc := range supported {
		snap := adapter.encodeEntityView(gameevents.EntityView{
			ID:          target,
			Kind:        "object",
			ArchetypeID: "test",
			Interactable: &gameevents.InteractableView{
				Action: tc.domain,
				Label:  "Interact",
				Range:  3.0,
			},
		})
		if snap.Interactable == nil || snap.Interactable.Action != tc.wire {
			t.Fatalf("encodeEntityView(%v) interactable = %+v, want action %q", tc.domain, snap.Interactable, tc.wire)
		}
	}
	for _, bad := range []gameevents.InteractionAction{0, gameevents.InteractionAction(99)} {
		snap := adapter.encodeEntityView(gameevents.EntityView{
			ID:   target,
			Kind: "object",
			Interactable: &gameevents.InteractableView{
				Action: bad,
				Label:  "Invalid",
				Range:  1.0,
			},
		})
		if snap.Interactable != nil {
			t.Fatalf("expected unsupported InteractableView action %v omitted, got %+v", bad, snap.Interactable)
		}
	}

	// Name and Health map onto protocol.EntitySnapshot, and nil Health stays omitted.
	playerSnap := adapter.encodeEntityView(gameevents.EntityView{
		ID:     target,
		Kind:   "player",
		Name:   "Aldric",
		Health: &gameevents.HealthView{Current: 95, Maximum: 125},
	})
	if playerSnap.Name != "Aldric" || playerSnap.Health == nil || playerSnap.Health.Current != 95 || playerSnap.Health.Maximum != 125 {
		t.Fatalf("expected Name and Health mapped onto EntitySnapshot, got %+v", playerSnap)
	}
	noHealthSnap := adapter.encodeEntityView(gameevents.EntityView{
		ID:   target,
		Kind: "object",
	})
	if noHealthSnap.Health != nil || noHealthSnap.Name != "" || noHealthSnap.ItemID != "" || noHealthSnap.Quantity != 0 {
		t.Fatalf("expected nil Health and empty Name/ItemID/Quantity when unset, got %+v", noHealthSnap)
	}

	itemSnap := adapter.encodeEntityView(gameevents.EntityView{
		ID:       target,
		Kind:     "item",
		ItemID:   "/weapons/rusty_dagger",
		Quantity: 1,
		Name:     "Rusty Dagger",
		Interactable: &gameevents.InteractableView{
			Action: gameevents.InteractionItemPickup,
			Label:  "Pick up Rusty Dagger",
			Range:  2.5,
		},
	})
	if itemSnap.Kind != "item" || itemSnap.ItemID != "/weapons/rusty_dagger" || itemSnap.Quantity != 1 ||
		itemSnap.Interactable == nil || itemSnap.Interactable.Action != protocol.ActionItemPickup {
		t.Fatalf("expected item fields mapped onto EntitySnapshot, got %+v", itemSnap)
	}

	// Private PlayerInventoryUpdated translates cleanly.
	bus.Publish(gameevents.PlayerInventoryUpdated{
		SessionID: sid,
		StageID:   stageID,
		EntityID:  target,
		Capacity:  20,
		Slots: []gameevents.InventorySlotView{
			{Slot: 0, Item: gameevents.ItemSummaryView{DefinitionID: "/weapons/rusty_dagger", InstanceID: target.String(), Name: "Rusty Dagger", Quantity: 1, Weight: 1000, MaxStack: 1, Slot: "main_hand", Type: "equipment"}},
		},
		Equipment: map[string]gameevents.ItemSummaryView{},
	})
	invMsg := <-c.reliable
	if invMsg.Action != protocol.ActionPlayerInventory {
		t.Fatalf("expected player.inventory event, got %+v", invMsg)
	}
	invPayload, err := protocol.DecodePayload[protocol.PlayerInventoryPayload](invMsg)
	if err != nil || len(invPayload.Slots) != 1 || invPayload.Slots[0].Item.Weight != 1000 {
		t.Fatalf("unexpected player.inventory payload: %+v err=%v", invPayload, err)
	}

	// EntityDied broadcasts reliably with optional KillerID.
	killerID := uuid.New()
	bus.Publish(gameevents.EntityDied{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		EntityID:   target,
		KillerID:   killerID,
	})
	diedMsg := <-c.reliable
	if diedMsg.Action != protocol.ActionEntityDied || diedMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected reliable entity.died event, got %+v", diedMsg)
	}
	diedPayload, err := protocol.DecodePayload[protocol.EntityDiedPayload](diedMsg)
	if err != nil || diedPayload.StageID != stageID.String() || diedPayload.EntityID != target.String() || diedPayload.KillerID != killerID.String() {
		t.Fatalf("unexpected entity.died payload: %+v err=%v", diedPayload, err)
	}

	bus.Publish(gameevents.EntityDied{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		EntityID:   target,
	})
	envDiedMsg := <-c.reliable
	envDiedPayload, err := protocol.DecodePayload[protocol.EntityDiedPayload](envDiedMsg)
	if err != nil || envDiedPayload.StageID != stageID.String() || envDiedPayload.EntityID != target.String() || envDiedPayload.KillerID != "" {
		t.Fatalf("expected environmental entity.died with empty KillerID, got %+v err=%v", envDiedPayload, err)
	}

	// PlayerRespawned broadcasts reliably with transform.
	charID := uuid.New()
	bus.Publish(gameevents.PlayerRespawned{
		Recipients:  []uuid.UUID{sid},
		StageID:     stageID,
		CharacterID: charID,
		EntityID:    target,
		Position:    gameevents.Vec3{X: 20, Y: 0, Z: 20},
		Rotation:    gameevents.Quat{X: 0, Y: 0, Z: 0, W: 1},
	})
	respawnMsg := <-c.reliable
	if respawnMsg.Action != protocol.ActionPlayerRespawned || respawnMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected reliable player.respawned event, got %+v", respawnMsg)
	}
	respawnPayload, err := protocol.DecodePayload[protocol.PlayerRespawnedPayload](respawnMsg)
	if err != nil ||
		respawnPayload.StageID != stageID.String() ||
		respawnPayload.CharacterID != charID.String() ||
		respawnPayload.EntityID != target.String() ||
		respawnPayload.Position.X != 20 {
		t.Fatalf("unexpected player.respawned payload: %+v err=%v", respawnPayload, err)
	}

	// PlayerResourcesUpdated maps to owner-only player.resources on reliable or snapshot channel.
	bus.Publish(gameevents.PlayerResourcesUpdated{
		SessionID: sid,
		StageID:   stageID,
		EntityID:  target,
		Stamina:   &gameevents.ResourceView{Current: 110, Maximum: 110},
		Reliable:  true,
	})
	resRelMsg := <-c.reliable
	if resRelMsg.Action != protocol.ActionPlayerResources || resRelMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected reliable player.resources event, got %+v", resRelMsg)
	}
	resRelPayload, err := protocol.DecodePayload[protocol.PlayerResourcesPayload](resRelMsg)
	if err != nil || resRelPayload.StageID != stageID.String() || resRelPayload.EntityID != target.String() ||
		resRelPayload.Stamina == nil || resRelPayload.Stamina.Current != 110 || resRelPayload.Stamina.Maximum != 110 {
		t.Fatalf("unexpected reliable player.resources payload: %+v err=%v", resRelPayload, err)
	}

	bus.Publish(gameevents.PlayerResourcesUpdated{
		SessionID: sid,
		StageID:   stageID,
		EntityID:  target,
		Stamina:   &gameevents.ResourceView{Current: 85, Maximum: 110},
		Reliable:  false,
	})
	resSnapMsg := <-c.snapshots
	if resSnapMsg.Action != protocol.ActionPlayerResources || resSnapMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected snapshot-channel player.resources event, got %+v", resSnapMsg)
	}
	resSnapPayload, err := protocol.DecodePayload[protocol.PlayerResourcesPayload](resSnapMsg)
	if err != nil || resSnapPayload.Stamina == nil || resSnapPayload.Stamina.Current != 85 || resSnapPayload.Stamina.Maximum != 110 {
		t.Fatalf("unexpected snapshot-channel player.resources payload: %+v err=%v", resSnapPayload, err)
	}

	// AttackStarted, AttackExecuted, and AttackStopped broadcast reliably.
	bus.Publish(gameevents.AttackStarted{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		AttackerID: killerID,
		TargetID:   target,
	})
	atkStartMsg := <-c.reliable
	if atkStartMsg.Action != protocol.ActionAttackStarted || atkStartMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected reliable attack.started event, got %+v", atkStartMsg)
	}
	atkStartPayload, err := protocol.DecodePayload[protocol.AttackStartedPayload](atkStartMsg)
	if err != nil ||
		atkStartPayload.StageID != stageID.String() ||
		atkStartPayload.AttackerID != killerID.String() ||
		atkStartPayload.TargetID != target.String() {
		t.Fatalf("unexpected attack.started payload: %+v err=%v", atkStartPayload, err)
	}

	bus.Publish(gameevents.AttackExecuted{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		AttackerID: killerID,
		TargetID:   target,
		Damage:     5,
	})
	atkExecMsg := <-c.reliable
	if atkExecMsg.Action != protocol.ActionAttackExecuted || atkExecMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected reliable attack.executed event, got %+v", atkExecMsg)
	}
	atkExecPayload, err := protocol.DecodePayload[protocol.AttackExecutedPayload](atkExecMsg)
	if err != nil ||
		atkExecPayload.StageID != stageID.String() ||
		atkExecPayload.AttackerID != killerID.String() ||
		atkExecPayload.TargetID != target.String() ||
		atkExecPayload.Damage != 5 {
		t.Fatalf("unexpected attack.executed payload: %+v err=%v", atkExecPayload, err)
	}

	bus.Publish(gameevents.AttackStopped{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		AttackerID: killerID,
		TargetID:   target,
	})
	atkStopMsg := <-c.reliable
	if atkStopMsg.Action != protocol.ActionAttackStopped || atkStopMsg.Type != protocol.MsgEvent {
		t.Fatalf("expected reliable attack.stopped event, got %+v", atkStopMsg)
	}
	atkStopPayload, err := protocol.DecodePayload[protocol.AttackStoppedPayload](atkStopMsg)
	if err != nil ||
		atkStopPayload.StageID != stageID.String() ||
		atkStopPayload.AttackerID != killerID.String() ||
		atkStopPayload.TargetID != target.String() {
		t.Fatalf("unexpected attack.stopped payload: %+v err=%v", atkStopPayload, err)
	}
}

func TestWSHandlerRejectsAdmissionAfterBeginShutdown(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	wsH := newWSHandler(wsConfig{
		allowedOrigins: []string{"*"},
		maxConns:       4,
	}, h, bus, adapter, authSvc, charSvc, logger.Nop())

	if wsH.isQuiescent() {
		t.Fatal("expected handler not quiescent before shutdown")
	}

	wsH.beginShutdown()
	if err := wsH.waitQuiescent(t.Context()); err != nil {
		t.Fatalf("waitQuiescent failed: %v", err)
	}
	if !wsH.isQuiescent() {
		t.Fatal("expected handler quiescent after waitQuiescent with zero active conns")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	wsH.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for WebSocket request after shutdown begins, got %d", rec.Code)
	}

	// Repeated wait/beginShutdown calls stay idempotent.
	wsH.beginShutdown()
	if err := wsH.waitQuiescent(t.Context()); err != nil {
		t.Fatalf("second waitQuiescent failed: %v", err)
	}
	_ = time.Second
}

type spyCloseListener struct {
	net.Listener
	closed atomic.Bool
}

func (l *spyCloseListener) Close() error {
	l.closed.Store(true)
	return l.Listener.Close()
}

func TestNetworkStartLosesRaceToConcurrentStopClosesListener(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	netMod := New(Options{
		Host:   "127.0.0.1",
		Port:   0,
		Logger: logger.Nop(),
	}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	spy := &spyCloseListener{Listener: rawLn}

	listenEntered := make(chan struct{})
	releaseListen := make(chan struct{})
	netMod.listen = func(_, _ string) (net.Listener, error) {
		close(listenEntered)
		<-releaseListen
		return spy, nil
	}

	startErrCh := make(chan error, 1)
	go func() {
		startErrCh <- netMod.Start(context.Background())
	}()

	<-listenEntered

	// A concurrent second Start while already starting is rejected deterministically.
	if err := netMod.Start(context.Background()); !errors.Is(err, ErrAlreadyStarted) {
		close(releaseListen)
		t.Fatalf("expected ErrAlreadyStarted during concurrent Start, got %v", err)
	}

	// Stop wins the race before listener registration completes.
	if err := netMod.Stop(context.Background()); err != nil {
		close(releaseListen)
		t.Fatalf("Stop during concurrent Start failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		close(releaseListen)
		t.Fatal("expected IsQuiescent=true after Stop")
	}

	close(releaseListen)
	if err := <-startErrCh; !errors.Is(err, ErrAlreadyStopped) {
		t.Fatalf("expected Start losing race to Stop to return ErrAlreadyStopped, got %v", err)
	}
	if !spy.closed.Load() {
		t.Fatal("expected listener acquired during losing Start race to be closed")
	}
	if netMod.Addr() != "" {
		t.Fatalf("expected empty Addr after losing Start race, got %q", netMod.Addr())
	}
	select {
	case <-netMod.Ready():
		t.Fatal("expected Ready() NOT to close when Start lost race to Stop")
	default:
	}
	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("repeated Stop failed: %v", err)
	}
}

func TestNetworkStartFailureResetsIdleAndAllowsCleanupStop(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	netMod := New(Options{
		Host:   "127.0.0.1",
		Port:   0,
		Logger: logger.Nop(),
	}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

	errListen := errors.New("bind failed")
	netMod.listen = func(_, _ string) (net.Listener, error) {
		return nil, errListen
	}

	if err := netMod.Start(context.Background()); !errors.Is(err, errListen) {
		t.Fatalf("expected errListen from Start, got %v", err)
	}
	netMod.mu.Lock()
	st := netMod.state
	netMod.mu.Unlock()
	if st != networkStateIdle {
		t.Fatalf("expected state reset to networkStateIdle on listen failure, got %v", st)
	}

	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("cleanup Stop after failed Start failed: %v", err)
	}
	if err := netMod.Start(context.Background()); !errors.Is(err, ErrAlreadyStopped) {
		t.Fatalf("expected ErrAlreadyStopped after cleanup Stop, got %v", err)
	}
}

func TestContainerResolvedTranslation(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	target := uuid.New()
	cases := []struct {
		domain gameevents.ContainerAction
		wire   protocol.Action
		reqID  string
	}{
		{domain: gameevents.ContainerActionOpen, wire: protocol.ActionContainerOpen, reqID: "req-open"},
		{domain: gameevents.ContainerActionTake, wire: protocol.ActionContainerTake, reqID: "req-take"},
	}
	for _, tc := range cases {
		bus.Publish(gameevents.ContainerResolved{
			SessionID:     sid,
			CorrelationID: tc.reqID,
			Action:        tc.domain,
			TargetID:      target,
			Name:          "Wolf Loot Bag",
			Items: []gameevents.InventorySlotView{
				{
					Slot: 0,
					Item: gameevents.ItemSummaryView{
						DefinitionID: "/materials/wolf_pelt",
						Name:         "Wolf Pelt",
						Category:     "materials",
						Type:         "material",
						Slot:         "none",
						Weight:       500,
						MaxStack:     20,
						Value:        15,
						Quantity:     1,
					},
				},
			},
		})

		msg := <-c.reliable
		if msg.Type != protocol.MsgResponse || msg.Action != tc.wire || msg.RequestID != tc.reqID {
			t.Fatalf("unexpected container wire message for %v: %+v", tc.domain, msg)
		}
		payload, err := protocol.DecodePayload[protocol.ContainerResponsePayload](msg)
		if err != nil {
			t.Fatalf("DecodePayload[ContainerResponsePayload] failed: %v", err)
		}
		if payload.TargetID != target.String() || payload.Name != "Wolf Loot Bag" || len(payload.Items) != 1 || payload.Items[0].Item.DefinitionID != "/materials/wolf_pelt" {
			t.Fatalf("unexpected decoded ContainerResponsePayload: %+v", payload)
		}
	}
}

func TestSessionRejectedClosesClientWithError(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	bus.Publish(gameevents.SessionRejected{
		SessionID: sid,
		Code:      gameevents.RejectionInternal,
		Message:   "Failed to load character inventory.",
	})

	if h.Count() != 0 {
		t.Fatalf("expected rejected session removed from hub, got count=%d", h.Count())
	}
	code, reason, finalMsg, closed := c.closeStatus()
	if !closed || code != ws.StatusInternalError || reason != "Failed to load character inventory." {
		t.Fatalf("unexpected client close status: closed=%v code=%v reason=%q", closed, code, reason)
	}
	if finalMsg == nil || finalMsg.Action != protocol.ActionError {
		t.Fatalf("expected final error frame before close, got %+v", finalMsg)
	}
	errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](*finalMsg)
	if err != nil || errPayload.Code != protocol.ErrInternal || errPayload.Message != "Failed to load character inventory." {
		t.Fatalf("unexpected error payload: %+v err=%v", errPayload, err)
	}
}

func TestInventoryUseResolvedTranslation(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	bus.Publish(gameevents.InventoryUseResolved{
		SessionID:       sid,
		CorrelationID:   "req-use-1",
		Slot:            2,
		ItemID:          "/consumables/hearty_bread",
		HealthRestored:  20,
		StaminaRestored: 25,
		CooldownMs:      3000,
	})

	msg := <-c.reliable
	if msg.Type != protocol.MsgResponse || msg.Action != protocol.ActionInventoryUse || msg.RequestID != "req-use-1" {
		t.Fatalf("unexpected inventory.use response frame: %+v", msg)
	}
	payload, err := protocol.DecodePayload[protocol.InventoryUseResponsePayload](msg)
	if err != nil {
		t.Fatalf("DecodePayload[InventoryUseResponsePayload] failed: %v", err)
	}
	if payload.Slot != 2 || payload.ItemID != "/consumables/hearty_bread" || payload.HealthRestored != 20 || payload.StaminaRestored != 25 || payload.CooldownMs != 3000 {
		t.Fatalf("unexpected InventoryUseResponsePayload: %+v", payload)
	}
}

func TestMerchantAndInventoryDropTranslation(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	merchantID := uuid.New()
	for _, tc := range []struct {
		action gameevents.MerchantAction
		wire   protocol.Action
		reqID  string
	}{
		{action: gameevents.MerchantActionOpen, wire: protocol.ActionMerchantOpen, reqID: "req-mopen"},
		{action: gameevents.MerchantActionBuy, wire: protocol.ActionMerchantBuy, reqID: "req-mbuy"},
	} {
		bus.Publish(gameevents.MerchantResolved{
			SessionID:     sid,
			CorrelationID: tc.reqID,
			Action:        tc.action,
			TargetID:      merchantID,
			Name:          "Shop Keeper",
			Offers: []gameevents.MerchantOfferView{
				{
					Item: gameevents.ItemSummaryView{
						DefinitionID: "/weapons/rusty_dagger",
						Name:         "Rusty Dagger",
						Category:     "weapons",
						Type:         "equipment",
						Slot:         "main_hand",
						Weight:       1000,
						MaxStack:     1,
						Value:        10,
						Quantity:     1,
					},
					Price: 10,
					Stock: -1,
				},
			},
		})
		msg := <-c.reliable
		if msg.Type != protocol.MsgResponse || msg.Action != tc.wire || msg.RequestID != tc.reqID {
			t.Fatalf("unexpected merchant response frame for %v: %+v", tc.action, msg)
		}
		payload, err := protocol.DecodePayload[protocol.MerchantResponsePayload](msg)
		if err != nil || payload.TargetID != merchantID.String() || len(payload.Offers) != 1 {
			t.Fatalf("unexpected MerchantResponsePayload: %+v err=%v", payload, err)
		}
	}

	bagID := uuid.New()
	bus.Publish(gameevents.InventoryDropResolved{
		SessionID:     sid,
		CorrelationID: "req-drop-1",
		Slot:          3,
		ItemID:        "/materials/rat_tail",
		Quantity:      2,
		BagID:         bagID,
	})
	dropMsg := <-c.reliable
	if dropMsg.Type != protocol.MsgResponse || dropMsg.Action != protocol.ActionInventoryDrop || dropMsg.RequestID != "req-drop-1" {
		t.Fatalf("unexpected inventory.drop response frame: %+v", dropMsg)
	}
	dropPayload, err := protocol.DecodePayload[protocol.InventoryDropResponsePayload](dropMsg)
	if err != nil || dropPayload.Slot != 3 || dropPayload.Quantity != 2 || dropPayload.BagID != bagID.String() {
		t.Fatalf("unexpected InventoryDropResponsePayload: %+v err=%v", dropPayload, err)
	}
}

func TestDialogueAdapterTranslation(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	npcID := uuid.New()
	bus.Publish(gameevents.DialogueStateUpdated{
		SessionID:         sid,
		DialogueSessionID: "dlg-1",
		NPCID:             npcID,
		NPCName:           "Town Guard",
		NodeID:            "greeting",
		Text:              "Stay safe.",
		Responses:         nil,
		IsTerminal:        true,
	})
	stMsg := <-c.reliable
	if stMsg.Type != protocol.MsgEvent || stMsg.Action != protocol.ActionDialogueState {
		t.Fatalf("unexpected dialogue.state frame: %+v", stMsg)
	}
	stPayload, err := protocol.DecodePayload[protocol.DialogueStatePayload](stMsg)
	if err != nil || stPayload.Responses == nil || len(stPayload.Responses) != 0 || !stPayload.IsTerminal {
		t.Fatalf("expected non-nil empty responses and terminal flag, got %+v err=%v", stPayload, err)
	}

	bus.Publish(gameevents.DialogueEnded{
		SessionID:         sid,
		DialogueSessionID: "dlg-1",
		Reason:            "completed",
	})
	endMsg := <-c.reliable
	if endMsg.Type != protocol.MsgEvent || endMsg.Action != protocol.ActionDialogueEnded {
		t.Fatalf("unexpected dialogue.ended frame: %+v", endMsg)
	}

	var gotChoose gameevents.DialogueChooseRequested
	var gotClose gameevents.DialogueCloseRequested
	events.On(bus, func(e gameevents.DialogueChooseRequested) { gotChoose = e })
	events.On(bus, func(e gameevents.DialogueCloseRequested) { gotClose = e })

	chooseMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"dialogue.choose","request_id":"d1","payload":{"session_id":"dlg-1","npc_id":"` + npcID.String() + `","node_id":"greeting","response_id":"ask"}}`))
	adapter.handleInbound(sid, chooseMsg)
	if gotChoose.DialogueSessionID != "dlg-1" || gotChoose.NPCID != npcID || gotChoose.ResponseID != "ask" {
		t.Fatalf("unexpected decoded DialogueChooseRequested: %+v", gotChoose)
	}

	closeMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"dialogue.close","request_id":"d2","payload":{"session_id":"dlg-1"}}`))
	adapter.handleInbound(sid, closeMsg)
	if gotClose.DialogueSessionID != "dlg-1" {
		t.Fatalf("unexpected decoded DialogueCloseRequested: %+v", gotClose)
	}
}

func TestQuestAdapterTranslation(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	var gotAccept gameevents.QuestAcceptRequested
	var gotAbandon gameevents.QuestAbandonRequested
	var gotComplete gameevents.QuestCompleteRequested
	events.On(bus, func(e gameevents.QuestAcceptRequested) { gotAccept = e })
	events.On(bus, func(e gameevents.QuestAbandonRequested) { gotAbandon = e })
	events.On(bus, func(e gameevents.QuestCompleteRequested) { gotComplete = e })

	acceptMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"quest.accept","request_id":"q1","payload":{"quest_id":"forest_wolf_cull"}}`))
	adapter.handleInbound(sid, acceptMsg)
	abandonMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"quest.abandon","request_id":"q2","payload":{"quest_id":"forest_wolf_cull"}}`))
	adapter.handleInbound(sid, abandonMsg)
	completeMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"quest.complete","request_id":"q3","payload":{"quest_id":"pelt_shipment"}}`))
	adapter.handleInbound(sid, completeMsg)

	if gotAccept.QuestID != "forest_wolf_cull" || gotAbandon.QuestID != "forest_wolf_cull" || gotComplete.QuestID != "pelt_shipment" {
		t.Fatalf("unexpected decoded quest requests: accept=%+v abandon=%+v complete=%+v", gotAccept, gotAbandon, gotComplete)
	}

	entry := gameevents.QuestEntryView{
		QuestID:     "forest_wolf_cull",
		Title:       "Timberline Wolf Cull",
		Description: "Slay two wolves.",
		Status:      "active",
		Objectives: []gameevents.QuestObjectiveView{
			{ID: "kill_wolves", Type: "kill", Description: "Slay wolves", Current: 1, Required: 2, Completed: false},
		},
		Rewards: []gameevents.QuestRewardView{
			{ItemDefID: "/currency/gold_coin", Name: "Gold Coin", Quantity: 25},
		},
	}
	bus.Publish(gameevents.QuestStateUpdated{SessionID: sid, Quests: []gameevents.QuestEntryView{entry}})
	bus.Publish(gameevents.QuestUpdated{SessionID: sid, Quest: entry})
	bus.Publish(gameevents.QuestCompleted{SessionID: sid, Quest: entry})
	bus.Publish(gameevents.QuestAbandoned{SessionID: sid, QuestID: entry.QuestID, Quest: entry})

	for _, want := range []protocol.Action{
		protocol.ActionQuestState,
		protocol.ActionQuestUpdated,
		protocol.ActionQuestCompleted,
		protocol.ActionQuestAbandoned,
	} {
		msg := <-c.reliable
		if msg.Type != protocol.MsgEvent || msg.Action != want {
			t.Fatalf("expected wire action %q, got %+v", want, msg)
		}
	}
}
