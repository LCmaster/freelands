package game_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

type probeCmd struct{}

func (probeCmd) CommandName() string { return "test.probe" }

func newTestWorld(t *testing.T) (*game.World, *game.Stage) {
	t.Helper()
	stage := game.NewStage(game.NewStageID(), "Town Square", 40, 40)
	stage.SetSpawnPoint(game.DefaultSpawnPoint, game.NewTransform(game.Vec3{X: 10, Y: 0, Z: 10}))

	w := game.NewWorld(config.GameConfig{TickRateHz: 20})
	w.AddStage(stage)
	w.SetDefaultStage(stage.ID)
	return w, stage
}

func drainReliable(c *game.Client) []protocol.Message {
	var out []protocol.Message
	for {
		select {
		case msg := <-c.Reliable:
			out = append(out, msg)
		default:
			return out
		}
	}
}

func mustMarshal(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return b
}

func TestWorldLifecycleCommandFlowAndCorrelation(t *testing.T) {
	w, stage := newTestWorld(t)
	client := game.NewClient(32)
	w.AddClient(client)

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "req-hs-1",
		Payload: mustMarshal(t, protocol.HandshakeRequestPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			ClientVersion:   "0.1.0",
			PlayerName:      "Aldric",
		}),
	})
	w.Step(0.05)

	msgs := drainReliable(client)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages (response + stage.load), got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionHandshake || msgs[0].RequestID != "req-hs-1" {
		t.Fatalf("unexpected handshake response: %+v", msgs[0])
	}
	if msgs[1].Type != protocol.MsgEvent || msgs[1].Action != protocol.ActionStageLoad {
		t.Fatalf("unexpected stage.load event: %+v", msgs[1])
	}

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionStageLoaded,
		RequestID: "req-sl-1",
		Payload:   mustMarshal(t, protocol.StageLoadedPayload{StageID: stage.ID.String()}),
	})
	w.Step(0.05)

	if stage.PlayerCount() != 1 {
		t.Fatalf("expected 1 player in stage, got %d", stage.PlayerCount())
	}
	msgs = drainReliable(client)
	if len(msgs) != 1 || msgs[0].Action != protocol.ActionSnapshot {
		t.Fatalf("expected initial snapshot event, got %+v", msgs)
	}
}

func TestWorldRejectsNonRequestAndUnknownActionWithRequestID(t *testing.T) {
	w, _ := newTestWorld(t)
	client := game.NewClient(16)
	w.AddClient(client)

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgEvent,
		Action:    protocol.ActionHandshake,
		RequestID: "req-bad-type",
		Payload:   json.RawMessage(`{}`),
	})
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    "unknown.action",
		RequestID: "req-unknown",
		Payload:   json.RawMessage(`{}`),
	})
	w.Step(0.05)

	msgs := drainReliable(client)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 error responses, got %d", len(msgs))
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionError || msgs[0].RequestID != "req-bad-type" {
		t.Fatalf("unexpected error for bad message type: %+v", msgs[0])
	}
	if msgs[1].Type != protocol.MsgResponse || msgs[1].Action != protocol.ActionError || msgs[1].RequestID != "req-unknown" {
		t.Fatalf("unexpected error for unknown action: %+v", msgs[1])
	}
}

func TestWorldShutdownFailsPendingCommandsWithoutBlocking(t *testing.T) {
	w, _ := newTestWorld(t)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()

	// Cancel simulation loop and verify graceful shutdown.
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Run did not exit after context cancellation")
	}

	reply := w.SubmitCommand(probeCmd{})
	select {
	case err := <-reply:
		if !errors.Is(err, command.ErrClosed) {
			t.Fatalf("expected command.ErrClosed after shutdown, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for post-shutdown command reply")
	}
}

func TestWorldCloseDeliversShutdownErrorToPendingClientRequests(t *testing.T) {
	w, _ := newTestWorld(t)
	client := game.NewClient(16)
	w.AddClient(client)
	w.Step(0.05)

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "req-pending-close",
		Payload: mustMarshal(t, protocol.HandshakeRequestPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			ClientVersion:   "0.1.0",
			PlayerName:      "Aldric",
		}),
	})

	// Close before next Step so the queued command is aborted cleanly.
	w.Close()

	msgs := drainReliable(client)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 shutdown error response, got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionError || msgs[0].RequestID != "req-pending-close" {
		t.Fatalf("unexpected shutdown response: %+v", msgs[0])
	}
}
