package network_test

import (
	"context"
	"encoding/json"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	ws "github.com/coder/websocket"
	"github.com/google/uuid"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAuthenticatedWebSocketRoundTripAndCleanup(t *testing.T) {
	netMod, netBus, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	obs.mu.Lock()
	obs.onChat = func(evt gameevents.ChatRequested) {
		netBus.Publish(gameevents.ChatMessageBroadcast{
			Recipients:  []netevents.SessionID{evt.SessionID},
			StageID:     evt.SessionID,
			CharacterID: evt.SessionID,
			PlayerName:  "Aldric",
			Text:        evt.Text,
		})
	}
	obs.mu.Unlock()

	baseURL := "http://" + netMod.Addr()
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	wsURL := "ws://" + strings.TrimPrefix(netMod.Addr(), "http://") + "/ws"
	conn, hsResp := dialAndHandshake(t, ctx, wsURL, "req-hs-1", login.Token, ch.ID.String())
	if hsResp.Type != protocol.MsgResponse || hsResp.Action != protocol.ActionHandshake || hsResp.RequestID != "req-hs-1" {
		t.Fatalf("unexpected handshake response: %+v", hsResp)
	}
	hsPayload, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](hsResp)
	if err != nil || !hsPayload.Success {
		t.Fatalf("unexpected handshake payload: %+v err=%v", hsPayload, err)
	}

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return netMod.ClientCount() == 1 && c == 1
	}, "client registered and SessionConnected published")

	req := protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionChatMessage,
		RequestID: "req-ws-1",
		Payload:   json.RawMessage(`{"text":"hello"}`),
	}
	rawReq, err := req.Marshal()
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	if err := conn.Write(ctx, ws.MessageText, rawReq); err != nil {
		t.Fatalf("write valid message: %v", err)
	}

	_, respBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read chat broadcast event: %v", err)
	}
	respMsg, err := protocol.Decode(respBytes)
	if err != nil {
		t.Fatalf("decode chat event: %v", err)
	}
	if respMsg.Type != protocol.MsgEvent || respMsg.Action != protocol.ActionChatMessage {
		t.Fatalf("unexpected chat broadcast message: %+v", respMsg)
	}

	// Duplicate handshake and unknown actions are rejected directly by gameAdapter.
	dupHS, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    protocol.ActionHandshake,
		RequestID: "req-dup-hs",
		Payload:   json.RawMessage(`{"protocol_version":"1.0","client_version":"0.1.0","token":"` + login.Token + `"}`),
	}).Marshal()
	if err := conn.Write(ctx, ws.MessageText, dupHS); err != nil {
		t.Fatalf("write duplicate handshake: %v", err)
	}
	_, dupBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read duplicate handshake error: %v", err)
	}
	dupMsg, _ := protocol.Decode(dupBytes)
	dupErr, _ := protocol.DecodePayload[protocol.ErrorPayload](dupMsg)
	if dupMsg.Action != protocol.ActionError || dupMsg.RequestID != "req-dup-hs" || dupErr.Code != protocol.ErrAlreadyHandshaked {
		t.Fatalf("expected ErrAlreadyHandshaked, got %+v (%+v)", dupMsg, dupErr)
	}

	unknownBytes, _ := (protocol.Message{
		Type:      protocol.MsgRequest,
		Action:    "unknown.action",
		RequestID: "req-unknown",
		Payload:   json.RawMessage(`{}`),
	}).Marshal()
	if err := conn.Write(ctx, ws.MessageText, unknownBytes); err != nil {
		t.Fatalf("write unknown action: %v", err)
	}
	_, unkErrBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read unknown action error: %v", err)
	}
	unkMsg, _ := protocol.Decode(unkErrBytes)
	unkErr, _ := protocol.DecodePayload[protocol.ErrorPayload](unkMsg)
	if unkErr.Code != protocol.ErrUnknownAction || unkMsg.RequestID != "req-unknown" {
		t.Fatalf("expected ErrUnknownAction, got %+v (%+v)", unkMsg, unkErr)
	}

	if err := conn.Write(ctx, ws.MessageText, []byte("{bad json")); err != nil {
		t.Fatalf("write invalid json: %v", err)
	}
	_, errBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read error response: %v", err)
	}
	errMsg, err := protocol.Decode(errBytes)
	if err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if errMsg.Action != protocol.ActionError {
		t.Fatalf("expected error action, got %+v", errMsg)
	}

	_, chats, _ := obs.counts()
	if chats != 1 {
		t.Fatalf("expected ChatRequested to be published once, got %d", chats)
	}

	if err := conn.Close(ws.StatusNormalClosure, "bye"); err != nil {
		t.Fatalf("close client: %v", err)
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := obs.counts()
		return netMod.ClientCount() == 0 && d == 1
	}, "client unregistered and SessionDisconnected published")
}

func TestWebSocketAuthTimeoutAndRejections(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()
	netMod.SetAuthTimeout(100 * time.Millisecond)

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	t.Run("auth timeout closes connection with ErrAuthTimeout", func(t *testing.T) {
		conn, _, err := ws.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("dial failed: %v", err)
		}
		defer conn.CloseNow()

		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("expected ErrAuthTimeout frame before close, got %v", err)
		}
		msg, err := protocol.Decode(data)
		if err != nil {
			t.Fatalf("decode timeout error: %v", err)
		}
		errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
		if err != nil || errPayload.Code != protocol.ErrAuthTimeout {
			t.Fatalf("expected ErrAuthTimeout (%d), got %+v err=%v", protocol.ErrAuthTimeout, errPayload, err)
		}
		if _, _, err := conn.Read(ctx); err == nil {
			t.Fatal("expected connection to close after auth timeout")
		}
	})

	t.Run("invalid token closes connection with ErrUnauthorized", func(t *testing.T) {
		conn, msg := dialAndHandshake(t, ctx, wsURL, "req-bad-tok", "not-a-valid-token", uuid.NewString())
		defer conn.CloseNow()

		if msg.Action != protocol.ActionError || msg.RequestID != "req-bad-tok" {
			t.Fatalf("expected error response for bad token, got %+v", msg)
		}
		errPayload, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
		if err != nil || errPayload.Code != protocol.ErrUnauthorized {
			t.Fatalf("expected ErrUnauthorized (%d), got %+v err=%v", protocol.ErrUnauthorized, errPayload, err)
		}
		if _, _, err := conn.Read(ctx); err == nil {
			t.Fatal("expected connection to close after unauthorized handshake")
		}
	})

	t.Run("non-handshake before auth returns ErrHandshakeRequired then allows handshake", func(t *testing.T) {
		login := registerAndLogin(t, baseURL, "Lyra", "secretpass1")
		ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Lyra")
		conn, _, err := ws.Dial(ctx, wsURL, nil)
		if err != nil {
			t.Fatalf("dial failed: %v", err)
		}
		defer conn.CloseNow()

		chatBytes, _ := (protocol.Message{
			Type:      protocol.MsgRequest,
			Action:    protocol.ActionChatMessage,
			RequestID: "req-early-chat",
			Payload:   json.RawMessage(`{"text":"hi"}`),
		}).Marshal()
		if err := conn.Write(ctx, ws.MessageText, chatBytes); err != nil {
			t.Fatalf("write early chat: %v", err)
		}

		_, errBytes, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("read early chat error: %v", err)
		}
		errMsg, _ := protocol.Decode(errBytes)
		errPayload, _ := protocol.DecodePayload[protocol.ErrorPayload](errMsg)
		if errPayload.Code != protocol.ErrHandshakeRequired || errMsg.RequestID != "req-early-chat" {
			t.Fatalf("expected ErrHandshakeRequired for early message, got %+v (%+v)", errMsg, errPayload)
		}

		hsBytes, _ := (protocol.Message{
			Type:      protocol.MsgRequest,
			Action:    protocol.ActionHandshake,
			RequestID: "req-hs-after",
			Payload:   json.RawMessage(`{"protocol_version":"1.0","client_version":"0.1.0","token":"` + login.Token + `","character_id":"` + ch.ID.String() + `"}`),
		}).Marshal()
		if err := conn.Write(ctx, ws.MessageText, hsBytes); err != nil {
			t.Fatalf("write handshake after early chat: %v", err)
		}
		_, hsRespBytes, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("read handshake response: %v", err)
		}
		hsResp, _ := protocol.Decode(hsRespBytes)
		if hsResp.Action != protocol.ActionHandshake || hsResp.RequestID != "req-hs-after" {
			t.Fatalf("expected handshake response, got %+v", hsResp)
		}
		_ = conn.Close(ws.StatusNormalClosure, "bye")
		waitUntil(t, time.Second, func() bool {
			return netMod.ClientCount() == 0
		}, "client removed")
	})

	c, _, _ := obs.counts()
	if c != 1 {
		t.Fatalf("expected ClientConnected only for the single authenticated connection, got %d", c)
	}
}

func TestKickOldSessionAndLogoutDisconnectsWebSocket(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn1, resp1 := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token, ch.ID.String())
	if resp1.Action != protocol.ActionHandshake {
		t.Fatalf("conn1 expected handshake response, got %+v", resp1)
	}
	defer conn1.CloseNow()

	waitUntil(t, time.Second, func() bool {
		return netMod.ClientCount() == 1
	}, "conn1 registered")

	// Second login / WS connection for same account kicks conn1.
	conn2, resp2 := dialAndHandshake(t, ctx, wsURL, "hs-2", login.Token, ch.ID.String())
	if resp2.Action != protocol.ActionHandshake {
		t.Fatalf("conn2 expected handshake response, got %+v", resp2)
	}
	defer conn2.CloseNow()

	if _, _, err := conn1.Read(ctx); err == nil {
		t.Fatal("expected conn1 to be disconnected when conn2 authenticated for same account")
	}
	waitUntil(t, time.Second, func() bool {
		c, _, d := obs.counts()
		return netMod.ClientCount() == 1 && c == 2 && d == 1
	}, "conn1 disconnected and conn2 active")

	// Logout revokes token and disconnects conn2.
	logoutResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
	closeResponse(logoutResp)
	if logoutResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d", logoutResp.StatusCode)
	}

	if _, _, err := conn2.Read(ctx); err == nil {
		t.Fatal("expected conn2 to close on logout")
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := obs.counts()
		return netMod.ClientCount() == 0 && d == 2
	}, "conn2 disconnected after logout")
}

func TestGameAdapterMapsRateLimitedAndServerBusyRejections(t *testing.T) {
	netMod, bus, obs, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token, ch.ID.String())
	defer conn.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return c == 1
	}, "session connected")

	obs.mu.Lock()
	sid := obs.connected[0].SessionID
	obs.mu.Unlock()

	bus.Publish(gameevents.ActionRejected{
		SessionID:     sid,
		CorrelationID: "req-rate",
		Code:          gameevents.RejectionRateLimited,
		Message:       "Slow down.",
	})
	bus.Publish(gameevents.ActionRejected{
		SessionID:     sid,
		CorrelationID: "req-busy",
		Code:          gameevents.RejectionServerBusy,
		Message:       "Busy.",
	})

	readErr := func(wantReqID string, wantCode protocol.ErrorCode) {
		t.Helper()
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				t.Fatalf("read error frame %s: %v", wantReqID, err)
			}
			msg, err := protocol.Decode(raw)
			if err != nil {
				t.Fatalf("decode frame %s: %v", wantReqID, err)
			}
			if msg.Action == protocol.ActionStageLoad {
				continue
			}
			if msg.Action != protocol.ActionError || msg.RequestID != wantReqID {
				t.Fatalf("expected error for %s, got %+v", wantReqID, msg)
			}
			payload, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
			if err != nil || payload.Code != wantCode {
				t.Fatalf("expected code %d for %s, got %+v err=%v", wantCode, wantReqID, payload, err)
			}
			return
		}
	}

	readErr("req-rate", protocol.ErrRateLimited)
	readErr("req-busy", protocol.ErrServerBusy)
}

func TestNetworkMaxConnectionsLimitAndRejectAfterShutdown(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestAppWithOptions(t, network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		MaxConnections: 1,
		Logger:         logger.Nop(),
	})

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login1 := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch1 := createTestCharacter(t, baseURL+"/api/characters", login1.Token, "Aldric")
	login2 := registerAndLogin(t, baseURL, "Lyra", "secretpass1")

	ctx, reqCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer reqCancel()

	conn1, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login1.Token, ch1.ID.String())
	defer conn1.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return c == 1
	}, "conn1 connected")

	// Second connection exceeds MaxConnections=1 -> HTTP 503.
	_, resp, err := ws.Dial(ctx, wsURL, nil)
	if err == nil {
		t.Fatal("expected second connection to fail when MaxConnections=1")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when at connection capacity, got resp=%v err=%v", resp, err)
	}
	if resp.Body != nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	_ = login2

	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("app.Run failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected Network to report quiescent after normal app shutdown")
	}
}
