package network

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

func TestMapInteractionActionAndAdapterTranslation(t *testing.T) {
	supported := []struct {
		domain gameevents.InteractionAction
		wire   string
	}{
		{domain: gameevents.InteractionDoorOpen, wire: protocol.ActionDoorOpen},
		{domain: gameevents.InteractionDoorClose, wire: protocol.ActionDoorClose},
		{domain: gameevents.InteractionNPCTalk, wire: protocol.ActionNPCTalk},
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
			CorrelationID: "req-" + tc.wire,
			Action:        tc.domain,
			TargetID:      target,
			Success:       true,
			Message:       "ok",
		})
		msg := <-c.reliable
		if msg.Type != protocol.MsgResponse || msg.Action != tc.wire || msg.RequestID != "req-"+tc.wire {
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
	bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients: []uuid.UUID{sid},
		StageID:    stageID,
		Tick:       1,
		Initial:    true,
	})
	initMsg := <-c.reliable
	if initMsg.Action != protocol.ActionSnapshot {
		t.Fatalf("expected initial snapshot on reliable channel, got %+v", initMsg)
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
}

func TestWSHandlerRejectsAdmissionAfterBeginShutdown(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	wsH := newWSHandler(wsConfig{
		allowedOrigins: []string{"*"},
		maxConns:       4,
	}, h, bus, adapter, authSvc, logger.Nop())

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
