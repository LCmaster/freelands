package systems_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/event"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

type eventRecorder struct {
	moved      []game.MovementStartedEvent
	doorOpened []game.DoorOpenedEvent
	doorClosed []game.DoorClosedEvent
	doorLocked []game.DoorLockedEvent
	npcSpoke   []game.NPCSpokeEvent
}

func (r *eventRecorder) Name() string { return "test-event-recorder" }

func (r *eventRecorder) RegisterEvents(d *event.Dispatcher) {
	event.On(d, func(evt game.MovementStartedEvent) {
		r.moved = append(r.moved, evt)
	})
	event.On(d, func(evt game.DoorOpenedEvent) {
		r.doorOpened = append(r.doorOpened, evt)
	})
	event.On(d, func(evt game.DoorClosedEvent) {
		r.doorClosed = append(r.doorClosed, evt)
	})
	event.On(d, func(evt game.DoorLockedEvent) {
		r.doorLocked = append(r.doorLocked, evt)
	})
	event.On(d, func(evt game.NPCSpokeEvent) {
		r.npcSpoke = append(r.npcSpoke, evt)
	})
}

func (r *eventRecorder) Reset() {
	r.moved = nil
	r.doorOpened = nil
	r.doorClosed = nil
	r.doorLocked = nil
	r.npcSpoke = nil
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	return b
}

func drainClientReliable(c *game.Client) []protocol.Message {
	var msgs []protocol.Message
	for {
		select {
		case m := <-c.Reliable:
			msgs = append(msgs, m)
		default:
			return msgs
		}
	}
}

func setupStageAndClient(t *testing.T) (*game.World, *game.Stage, *game.Client, *eventRecorder) {
	t.Helper()

	stage := game.NewStage(game.NewStageID(), "Town Square", 40, 40)
	stage.SetSpawnPoint(game.DefaultSpawnPoint, game.NewTransform(game.Vec3{X: 10, Y: 0, Z: 10}))

	rec := &eventRecorder{}
	w := game.NewWorld(config.GameConfig{TickRateHz: 20})
	w.AddSystem(&systems.MovementSystem{})
	w.AddSystem(&systems.DoorSystem{})
	w.AddSystem(&systems.DialogueSystem{})
	w.AddSystem(rec)
	w.AddStage(stage)
	w.SetDefaultStage(stage.ID)

	client := game.NewClient(64)
	w.AddClient(client)
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "hs-1",
		Payload: mustJSON(t, protocol.HandshakeRequestPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			ClientVersion:   "0.1.0",
			PlayerName:      "Aldric",
		}),
	})
	w.Step(0.05)
	drainClientReliable(client)

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionStageLoaded,
		RequestID: "sl-1",
		Payload:   mustJSON(t, protocol.StageLoadedPayload{StageID: stage.ID.String()}),
	})
	w.Step(0.05)
	drainClientReliable(client)
	rec.Reset()

	return w, stage, client, rec
}

func TestMovementSuccessResponseAndEvent(t *testing.T) {
	w, stage, client, rec := setupStageAndClient(t)

	x, z := 25.0, 10.0
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-move-1",
		Payload:   mustJSON(t, protocol.MoveRequestPayload{X: &x, Z: &z}),
	})
	w.Step(0.5)

	msgs := drainClientReliable(client)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 response message, got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionPlayerMove || msgs[0].RequestID != "req-move-1" {
		t.Fatalf("unexpected move response envelope: %+v", msgs[0])
	}
	payload, err := protocol.DecodePayload[protocol.MoveResponsePayload](msgs[0])
	if err != nil {
		t.Fatalf("decode move response payload: %v", err)
	}
	if !payload.Success {
		t.Fatal("expected MoveResponsePayload.Success to be true")
	}

	if len(rec.moved) != 1 {
		t.Fatalf("expected 1 MovementStartedEvent, got %d", len(rec.moved))
	}
	evt := rec.moved[0]
	if evt.StageID != stage.ID || evt.EntityID != client.Player.EntityID {
		t.Fatalf("unexpected event metadata: %+v", evt)
	}
	if evt.Destination != (game.Vec3{X: 25, Y: 0, Z: 10}) {
		t.Fatalf("unexpected destination: %+v", evt.Destination)
	}
	if len(evt.Path) != 1 || evt.Path[0] != evt.Destination {
		t.Fatalf("unexpected path: %+v", evt.Path)
	}

	tr, ok := ecs.Get[game.Transform](stage.ECS, client.Player.EntityID)
	if !ok {
		t.Fatal("player transform missing")
	}
	if tr.Position.X <= 10.0 {
		t.Fatalf("expected player to advance toward destination, position=%+v", tr.Position)
	}
}

func TestMovementFailureEmitsErrorResponseAndNoEvent(t *testing.T) {
	w, stage, client, rec := setupStageAndClient(t)

	// Remove MovementComponent so MovementSystem rejects movement.
	ecs.Remove[game.MovementComponent](stage.ECS, client.Player.EntityID)

	x, z := 15.0, 15.0
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-move-fail",
		Payload:   mustJSON(t, protocol.MoveRequestPayload{X: &x, Z: &z}),
	})
	w.Step(0.05)

	msgs := drainClientReliable(client)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 error response, got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionError || msgs[0].RequestID != "req-move-fail" {
		t.Fatalf("unexpected error envelope: %+v", msgs[0])
	}
	errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](msgs[0])
	if err != nil {
		t.Fatalf("decode error payload: %v", err)
	}
	if errPayload.Code != protocol.ErrCannotMove {
		t.Fatalf("expected ErrCannotMove (%d), got %d", protocol.ErrCannotMove, errPayload.Code)
	}
	if len(rec.moved) != 0 {
		t.Fatalf("expected 0 MovementStartedEvents on failure, got %d", len(rec.moved))
	}
}

func TestMovementInvalidPayloadPreservesRequestIDAndEmitsNoEvent(t *testing.T) {
	w, _, client, rec := setupStageAndClient(t)

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-move-bad-payload",
		Payload:   json.RawMessage(`{"x":12}`),
	})
	w.Step(0.05)

	msgs := drainClientReliable(client)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 error response, got %d", len(msgs))
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionError || msgs[0].RequestID != "req-move-bad-payload" {
		t.Fatalf("unexpected error response: %+v", msgs[0])
	}
	errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](msgs[0])
	if err != nil {
		t.Fatalf("decode error payload: %v", err)
	}
	if errPayload.Code != protocol.ErrInvalidPayload {
		t.Fatalf("expected ErrInvalidPayload (%d), got %d", protocol.ErrInvalidPayload, errPayload.Code)
	}
	if len(rec.moved) != 0 {
		t.Fatalf("expected no MovementStartedEvent on invalid payload, got %d", len(rec.moved))
	}
}

func TestMultipleMovementCommandsProcessedInOrderWithDistinctRequestIDs(t *testing.T) {
	w, _, client, rec := setupStageAndClient(t)

	x1, z1 := 14.0, 12.0
	x2, z2 := 30.0, 22.0
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-m-1",
		Payload:   mustJSON(t, protocol.MoveRequestPayload{X: &x1, Z: &z1}),
	})
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-m-2",
		Payload:   mustJSON(t, protocol.MoveRequestPayload{X: &x2, Z: &z2}),
	})
	w.Step(0.05)

	msgs := drainClientReliable(client)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(msgs))
	}
	if msgs[0].RequestID != "req-m-1" || msgs[1].RequestID != "req-m-2" {
		t.Fatalf("expected correlated request IDs in order, got %q then %q", msgs[0].RequestID, msgs[1].RequestID)
	}
	if len(rec.moved) != 2 {
		t.Fatalf("expected 2 MovementStartedEvents, got %d", len(rec.moved))
	}
	if rec.moved[0].Destination.X != 14 || rec.moved[1].Destination.X != 30 {
		t.Fatalf("unexpected event order: %+v", rec.moved)
	}
}

func TestDisconnectedRequesterBeforeStepIsHandledSafely(t *testing.T) {
	w, _, client, rec := setupStageAndClient(t)

	x, z := 18.0, 18.0
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-disconnect",
		Payload:   mustJSON(t, protocol.MoveRequestPayload{X: &x, Z: &z}),
	})
	w.RemoveClient(client.ID)
	w.Step(0.05)

	if msgs := drainClientReliable(client); len(msgs) != 0 {
		t.Fatalf("expected no response delivered after disconnect, got %+v", msgs)
	}
	if len(rec.moved) != 0 {
		t.Fatalf("expected no MovementStartedEvent after disconnect, got %d", len(rec.moved))
	}
}

func TestInteractResponsesAndDomainEvents(t *testing.T) {
	w, stage, client, rec := setupStageAndClient(t)

	doorID := stage.SpawnEntity(ecs.EntityID{}, game.EntityObject, "door", game.NewTransform(game.Vec3{X: 11, Y: 0, Z: 10}))
	ecs.Set(stage.ECS, doorID, game.InteractableComponent{Action: protocol.ActionDoorOpen, Label: "Open", Range: 3.5})
	ecs.Set(stage.ECS, doorID, game.DoorComponent{})

	npcID := stage.SpawnEntity(ecs.EntityID{}, game.EntityNPC, "guard", game.NewTransform(game.Vec3{X: 10, Y: 0, Z: 11}))
	ecs.Set(stage.ECS, npcID, game.InteractableComponent{Action: protocol.ActionNPCTalk, Label: "Talk", Range: 3.5})
	ecs.Set(stage.ECS, npcID, game.DialogueComponent{Greeting: "Hail, traveler."})

	// Open door -> response + DoorOpenedEvent.
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionDoorOpen,
		RequestID: "req-door-open",
		Payload:   mustJSON(t, protocol.InteractRequestPayload{TargetID: doorID.String()}),
	})
	w.Step(0.05)

	msgs := drainClientReliable(client)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionDoorOpen || msgs[0].RequestID != "req-door-open" {
		t.Fatalf("unexpected door.open response: %+v", msgs)
	}
	openResp, err := protocol.DecodePayload[protocol.InteractResponsePayload](msgs[0])
	if err != nil || !openResp.Success {
		t.Fatalf("expected door.open success=true, got %+v err=%v", openResp, err)
	}
	if len(rec.doorOpened) != 1 || rec.doorOpened[0].DoorID != doorID {
		t.Fatalf("expected DoorOpenedEvent, got %+v", rec.doorOpened)
	}

	// Close door -> response + DoorClosedEvent.
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionDoorClose,
		RequestID: "req-door-close",
		Payload:   mustJSON(t, protocol.InteractRequestPayload{TargetID: doorID.String()}),
	})
	w.Step(0.05)

	msgs = drainClientReliable(client)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionDoorClose || msgs[0].RequestID != "req-door-close" {
		t.Fatalf("unexpected door.close response: %+v", msgs)
	}
	if len(rec.doorClosed) != 1 || rec.doorClosed[0].DoorID != doorID {
		t.Fatalf("expected DoorClosedEvent, got %+v", rec.doorClosed)
	}

	// Lock door and attempt open -> success=false response with message + DoorLockedEvent.
	ecs.Set(stage.ECS, doorID, game.LockComponent{Locked: true, LockedMessage: "The inn door is locked."})
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionDoorOpen,
		RequestID: "req-door-locked",
		Payload:   mustJSON(t, protocol.InteractRequestPayload{TargetID: doorID.String()}),
	})
	w.Step(0.05)

	msgs = drainClientReliable(client)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionDoorOpen || msgs[0].RequestID != "req-door-locked" {
		t.Fatalf("unexpected locked door response: %+v", msgs)
	}
	lockedResp, err := protocol.DecodePayload[protocol.InteractResponsePayload](msgs[0])
	if err != nil || lockedResp.Success || lockedResp.Message != "The inn door is locked." {
		t.Fatalf("expected locked response with message, got %+v err=%v", lockedResp, err)
	}
	if len(rec.doorLocked) != 1 || rec.doorLocked[0].Message != "The inn door is locked." {
		t.Fatalf("expected DoorLockedEvent, got %+v", rec.doorLocked)
	}

	// Talk to NPC -> response with greeting + NPCSpokeEvent.
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionNPCTalk,
		RequestID: "req-npc-talk",
		Payload:   mustJSON(t, protocol.InteractRequestPayload{TargetID: npcID.String()}),
	})
	w.Step(0.05)

	msgs = drainClientReliable(client)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionNPCTalk || msgs[0].RequestID != "req-npc-talk" {
		t.Fatalf("unexpected npc.talk response: %+v", msgs)
	}
	talkResp, err := protocol.DecodePayload[protocol.InteractResponsePayload](msgs[0])
	if err != nil || !talkResp.Success || talkResp.Message != "Hail, traveler." {
		t.Fatalf("expected npc.talk greeting, got %+v err=%v", talkResp, err)
	}
	if len(rec.npcSpoke) != 1 || rec.npcSpoke[0].NPCID != npcID {
		t.Fatalf("expected NPCSpokeEvent, got %+v", rec.npcSpoke)
	}
}

func TestPortalDoorResponseAndStageTransition(t *testing.T) {
	w, stage, client, _ := setupStageAndClient(t)

	destStage := game.NewStage(game.NewStageID(), "Inn", 20, 20)
	destStage.SetSpawnPoint(game.DefaultSpawnPoint, game.NewTransform(game.Vec3{X: 5, Y: 0, Z: 5}))
	w.AddStage(destStage)

	portalDoorID := stage.SpawnEntity(ecs.EntityID{}, game.EntityObject, "portal_door", game.NewTransform(game.Vec3{X: 11, Y: 0, Z: 10}))
	ecs.Set(stage.ECS, portalDoorID, game.InteractableComponent{Action: protocol.ActionDoorOpen, Label: "Enter Inn", Range: 3.5})
	ecs.Set(stage.ECS, portalDoorID, game.DoorComponent{})
	ecs.Set(stage.ECS, portalDoorID, game.PortalComponent{TargetStageID: destStage.ID})

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionDoorOpen,
		RequestID: "req-portal-1",
		Payload:   mustJSON(t, protocol.InteractRequestPayload{TargetID: portalDoorID.String()}),
	})
	w.Step(0.05)

	msgs := drainClientReliable(client)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages (door.open response + stage.load event), got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionDoorOpen || msgs[0].RequestID != "req-portal-1" {
		t.Fatalf("unexpected door.open response: %+v", msgs[0])
	}
	if msgs[1].Type != protocol.MsgEvent || msgs[1].Action != protocol.ActionStageLoad {
		t.Fatalf("expected stage.load event, got %+v", msgs[1])
	}
	if client.State != game.ClientStateStageLoading || client.PendingStageID != destStage.ID {
		t.Fatalf("expected client transitioning to dest stage, state=%s pending=%s", client.State, client.PendingStageID)
	}
}

func TestMovementRejectsNonFiniteCoordinates(t *testing.T) {
	w, stage, client, rec := setupStageAndClient(t)

	cases := []struct {
		name string
		x, z float64
	}{
		{name: "NaN X", x: math.NaN(), z: 10},
		{name: "NaN Z", x: 10, z: math.NaN()},
		{name: "+Inf X", x: math.Inf(1), z: 10},
		{name: "-Inf Z", x: 10, z: math.Inf(-1)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reply := w.SubmitCommand(game.MoveCommand{
				Stage:    stage,
				EntityID: client.Player.EntityID,
				X:        tc.x,
				Z:        tc.z,
			})
			w.Step(0.05)

			err := <-reply
			if !errors.Is(err, game.ErrCannotMove) {
				t.Fatalf("expected ErrCannotMove for %s, got %v", tc.name, err)
			}
			if len(rec.moved) != 0 {
				t.Fatalf("expected no MovementStartedEvent for %s, got %d", tc.name, len(rec.moved))
			}
		})
	}
}

func TestMovementClampsOutOfBoundsDestinationToFiniteStageBounds(t *testing.T) {
	w, stage, client, rec := setupStageAndClient(t)

	x, z := -50.0, 999.0
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionPlayerMove,
		RequestID: "req-move-clamp",
		Payload:   mustJSON(t, protocol.MoveRequestPayload{X: &x, Z: &z}),
	})
	w.Step(0.05)

	msgs := drainClientReliable(client)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionPlayerMove || msgs[0].RequestID != "req-move-clamp" {
		t.Fatalf("unexpected clamped move response: %+v", msgs)
	}
	if len(rec.moved) != 1 {
		t.Fatalf("expected 1 MovementStartedEvent, got %d", len(rec.moved))
	}
	dest := rec.moved[0].Destination
	if dest.X != 0 || dest.Z != float64(stage.Height) {
		t.Fatalf("expected clamped destination (0, 0, %v), got %+v", stage.Height, dest)
	}
	if math.IsNaN(dest.X) || math.IsInf(dest.X, 0) || math.IsNaN(dest.Z) || math.IsInf(dest.Z, 0) {
		t.Fatalf("expected finite clamped destination, got %+v", dest)
	}
}
