package game_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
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

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Run did not exit after context cancellation")
	}
	w.Wait()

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

	// Close before Run starts so queued commands are finalized cleanly.
	w.Close()
	w.Wait()

	msgs := drainReliable(client)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 shutdown error response, got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].Action != protocol.ActionError || msgs[0].RequestID != "req-pending-close" {
		t.Fatalf("unexpected shutdown response: %+v", msgs[0])
	}
}

func TestWorldCloseWhileRunningCoordinatesShutdownAndWait(t *testing.T) {
	stage := game.NewStage(game.NewStageID(), "Town Square", 40, 40)
	w := game.NewWorld(config.GameConfig{TickRateHz: 100})
	w.AddStage(stage)
	w.SetDefaultStage(stage.ID)

	client := game.NewClient(16)
	w.AddClient(client)

	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		w.Run(context.Background())
	}()

	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "req-hs-run",
		Payload: mustMarshal(t, protocol.HandshakeRequestPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			ClientVersion:   "0.1.0",
			PlayerName:      "Aldric",
		}),
	})

	select {
	case msg := <-client.Reliable:
		if msg.Action != protocol.ActionHandshake || msg.RequestID != "req-hs-run" {
			t.Fatalf("unexpected message before Close: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for handshake response while World.Run was active")
	}

	w.Close()

	select {
	case <-w.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for World.Done()")
	}

	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Run did not exit after World.Close()")
	}
	w.Wait()
}

func TestWorldCloseBeforeRunExitsImmediately(t *testing.T) {
	w, _ := newTestWorld(t)
	w.Close()

	select {
	case <-w.Done():
	case <-time.After(time.Second):
		t.Fatal("expected Done() to be closed after Close() before Run()")
	}

	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		w.Run(context.Background())
	}()

	select {
	case <-runDone:
	case <-time.After(time.Second):
		t.Fatal("Run() should return immediately if Close() was already called")
	}
}

func TestWorldRepeatedCloseIsIdempotent(t *testing.T) {
	w, _ := newTestWorld(t)
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		w.Run(context.Background())
	}()

	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Close()
		}()
	}
	wg.Wait()
	w.Wait()
	w.Close()

	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Run did not exit after repeated Close() calls")
	}
}

func TestWorldConcurrentWorkloadAndCloseNoRace(t *testing.T) {
	stage := game.NewStage(game.NewStageID(), "Town Square", 40, 40)
	w := game.NewWorld(config.GameConfig{TickRateHz: 100})
	w.AddStage(stage)
	w.SetDefaultStage(stage.ID)

	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		w.Run(context.Background())
	}()

	const workers = 6
	const ops = 25
	replies := make(chan (<-chan error), workers*ops)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := game.NewClient(64)
			w.AddClient(c)
			for range ops {
				w.EnqueueMessage(c.ID, protocol.Message{
					Type:      protocol.MsgRequest,
					Action:    protocol.ActionHandshake,
					RequestID: "req-concurrent",
					Payload: mustMarshal(t, protocol.HandshakeRequestPayload{
						ProtocolVersion: protocol.ProtocolVersion,
						ClientVersion:   "0.1.0",
						PlayerName:      "Aldric",
					}),
				})
				replies <- w.SubmitCommand(probeCmd{})
			}
			w.RemoveClient(c.ID)
		}()
	}

	time.Sleep(10 * time.Millisecond)
	w.Close()

	wg.Wait()
	close(replies)

	select {
	case <-w.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for World.Done() during concurrent workload")
	}
	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Run did not exit during concurrent workload")
	}

	for ch := range replies {
		select {
		case err := <-ch:
			if !errors.Is(err, command.ErrUnhandled) && !errors.Is(err, command.ErrClosed) {
				t.Fatalf("unexpected command reply error: %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("pending command reply remained blocked after shutdown")
		}
	}
}

func TestWorldCloseWhileRunningResolvesPendingClientRequest(t *testing.T) {
	stage := game.NewStage(game.NewStageID(), "Town Square", 40, 40)
	w := game.NewWorld(config.GameConfig{TickRateHz: 1})
	w.AddStage(stage)
	w.SetDefaultStage(stage.ID)

	client := game.NewClient(16)
	w.AddClient(client)

	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		w.Run(context.Background())
	}()

	// Enqueue handshake and immediately request shutdown before the 1Hz tick fires.
	w.EnqueueMessage(client.ID, protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "req-shutdown-hs",
		Payload: mustMarshal(t, protocol.HandshakeRequestPayload{
			ProtocolVersion: protocol.ProtocolVersion,
			ClientVersion:   "0.1.0",
			PlayerName:      "Aldric",
		}),
	})
	w.Close()

	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("World.Run did not exit after Close()")
	}
	w.Wait()

	msgs := drainReliable(client)
	if len(msgs) == 0 {
		t.Fatal("expected pending client request to receive either a response or shutdown error, got nothing")
	}
	if msgs[0].Type != protocol.MsgResponse || msgs[0].RequestID != "req-shutdown-hs" {
		t.Fatalf("unexpected correlated response during shutdown: %+v", msgs[0])
	}

	postClose := w.SubmitCommand(probeCmd{})
	if err := <-postClose; !errors.Is(err, command.ErrClosed) {
		t.Fatalf("expected command.ErrClosed after shutdown, got %v", err)
	}
}
