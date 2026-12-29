package network_test

import (
	"context"
	"encoding/json"
	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestHTTPHealthInfoAndCORS(t *testing.T) {
	netMod, _, _, cancel, runDone := startTestApp(t, []string{"https://example.com"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()

	healthResp := doHTTP(t, http.MethodGet, baseURL+"/api/health", "", nil)
	defer closeResponse(healthResp)
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/health, got %d", healthResp.StatusCode)
	}
	var health network.HealthResponse
	if err := json.NewDecoder(healthResp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if health.Status != "ok" {
		t.Fatalf("expected health status ok, got %q", health.Status)
	}

	infoResp := doHTTP(t, http.MethodGet, baseURL+"/api/info", "", nil)
	defer closeResponse(infoResp)
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /api/info, got %d", infoResp.StatusCode)
	}
	var info network.InfoResponse
	if err := json.NewDecoder(infoResp.Body).Decode(&info); err != nil {
		t.Fatalf("decode info response: %v", err)
	}
	if info.Protocol.Version != protocol.ProtocolVersion || info.Endpoints.Websocket != "/ws" {
		t.Fatalf("unexpected info payload: %+v", info)
	}

	corsResp := doHTTP(t, http.MethodOptions, baseURL+"/api/info", "", map[string]string{"Origin": "https://example.com"})
	defer closeResponse(corsResp)
	if corsResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on OPTIONS preflight, got %d", corsResp.StatusCode)
	}
	if got := corsResp.Header.Get("Access-Control-Allow-Origin"); got != "https://example.com" {
		t.Fatalf("expected Access-Control-Allow-Origin https://example.com, got %q", got)
	}

	postResp := doHTTP(t, http.MethodPost, baseURL+"/api/health", "", nil)
	defer closeResponse(postResp)
	if postResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /api/health, got %d", postResp.StatusCode)
	}
}

func TestHTTPAuthRegisterLoginLogoutEndpoints(t *testing.T) {
	netMod, _, _, cancel, runDone := startTestApp(t, []string{"*"})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()

	// Invalid registration (short password) -> 400.
	badReg := postJSON(t, baseURL+"/api/auth/register", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "123",
	})
	closeResponse(badReg)
	if badReg.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on short password, got %d", badReg.StatusCode)
	}

	// Valid registration -> 201, duplicate -> 409.
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	if login.Token == "" || login.Username != "Aldric" || login.AccountID == "" {
		t.Fatalf("unexpected login response: %+v", login)
	}
	dupReg := postJSON(t, baseURL+"/api/auth/register", network.AuthCredentialsRequest{
		Username: "aldric",
		Password: "secretpass2",
	})
	closeResponse(dupReg)
	if dupReg.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate username, got %d", dupReg.StatusCode)
	}

	// Bad credentials -> 401.
	badLogin := postJSON(t, baseURL+"/api/auth/login", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "wrongpassword",
	})
	closeResponse(badLogin)
	if badLogin.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", badLogin.StatusCode)
	}

	// Missing auth header -> 401, valid logout -> 204, second logout -> 401.
	noAuthLogout := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", "", nil)
	closeResponse(noAuthLogout)
	if noAuthLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on logout without bearer token, got %d", noAuthLogout.StatusCode)
	}

	logoutResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
	closeResponse(logoutResp)
	if logoutResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on logout, got %d", logoutResp.StatusCode)
	}

	logoutAgainResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
	closeResponse(logoutAgainResp)
	if logoutAgainResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on second logout, got %d", logoutAgainResp.StatusCode)
	}
}

func TestHTTPAuthMeEndpoint(t *testing.T) {
	t.Run("valid, missing, invalid, and logged-out tokens", func(t *testing.T) {
		netMod, _, _, cancel, runDone := startTestApp(t, []string{"*"})
		defer func() {
			cancel()
			if err := <-runDone; err != nil {
				t.Fatalf("app.Run returned error: %v", err)
			}
		}()

		baseURL := "http://" + netMod.Addr()

		missingResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", "", nil)
		closeResponse(missingResp)
		if missingResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 without Authorization header, got %d", missingResp.StatusCode)
		}

		invalidResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", "not-a-valid-token", nil)
		closeResponse(invalidResp)
		if invalidResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for invalid token, got %d", invalidResp.StatusCode)
		}

		login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")

		okResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", login.Token, nil)
		if okResp.StatusCode != http.StatusOK {
			closeResponse(okResp)
			t.Fatalf("expected 200 on valid token, got %d", okResp.StatusCode)
		}
		var me network.MeResponse
		if err := json.NewDecoder(okResp.Body).Decode(&me); err != nil {
			closeResponse(okResp)
			t.Fatalf("decode MeResponse: %v", err)
		}
		okResp.Body.Close()
		if me.AccountID != login.AccountID || me.Username != login.Username {
			t.Fatalf("unexpected MeResponse %+v, want AccountID=%s Username=%s", me, login.AccountID, login.Username)
		}

		logoutResp := doHTTP(t, http.MethodPost, baseURL+"/api/auth/logout", login.Token, nil)
		closeResponse(logoutResp)
		if logoutResp.StatusCode != http.StatusNoContent {
			t.Fatalf("expected 204 on logout, got %d", logoutResp.StatusCode)
		}

		afterLogoutResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", login.Token, nil)
		closeResponse(afterLogoutResp)
		if afterLogoutResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 after logout, got %d", afterLogoutResp.StatusCode)
		}
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		var mu sync.Mutex
		now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
		nowFn := func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		}

		bus := events.NewBus()
		authSvc := auth.New(
			auth.Options{
				TokenTTL: time.Minute,
				Logger:   logger.Nop(),
				Now:      nowFn,
			},
			auth.NewMemoryAccountStore(),
			auth.NewMemoryTokenStore(),
			auth.NewBcryptHasher(bcrypt.MinCost),
		)
		netMod := network.New(network.Options{
			Host:           "127.0.0.1",
			AllowedOrigins: []string{"*"},
			Logger:         logger.Nop(),
		}, bus, authSvc, nil)
		gameMod := game.New(game.Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, nil)
		application, err := app.New(app.Options{
			ShutdownTimeout: 2 * time.Second,
			Logger:          logger.Nop(),
		}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan error, 1)
		go func() {
			runDone <- application.Run(ctx)
		}()
		select {
		case <-netMod.Ready():
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatal("timed out waiting for network listener")
		}
		defer func() {
			cancel()
			if err := <-runDone; err != nil {
				t.Fatalf("app.Run returned error: %v", err)
			}
		}()

		baseURL := "http://" + netMod.Addr()
		login := registerAndLogin(t, baseURL, "Lyra", "secretpass1")

		mu.Lock()
		now = now.Add(2 * time.Minute)
		mu.Unlock()

		expiredResp := doHTTP(t, http.MethodGet, baseURL+"/api/auth/me", login.Token, nil)
		closeResponse(expiredResp)
		if expiredResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for expired token, got %d", expiredResp.StatusCode)
		}
	})
}

func TestCustomEndpointsAndAppInfo(t *testing.T) {
	netMod, _, _, cancel, runDone := startTestAppWithOptions(t, network.Options{
		Name:              "Freelands Test",
		Version:           "1.2.3",
		Host:              "127.0.0.1",
		Port:              0,
		AllowedOrigins:    []string{"*"},
		APIEndpoint:       "/v1",
		WebsocketEndpoint: "/realtime",
		TickRateHz:        30,
		Logger:            logger.Nop(),
	})
	defer func() {
		cancel()
		if err := <-runDone; err != nil {
			t.Fatalf("app.Run returned error: %v", err)
		}
	}()

	baseURL := "http://" + netMod.Addr()
	infoResp := doHTTP(t, http.MethodGet, baseURL+"/v1/info", "", nil)
	defer closeResponse(infoResp)
	if infoResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/info, got %d", infoResp.StatusCode)
	}
	var info network.InfoResponse
	if err := json.NewDecoder(infoResp.Body).Decode(&info); err != nil {
		t.Fatalf("decode info: %v", err)
	}
	if info.Name != "Freelands Test" || info.Version != "1.2.3" || info.Endpoints.Http != "/v1" || info.Endpoints.Websocket != "/realtime" {
		t.Fatalf("unexpected info payload: %+v", info)
	}

	healthResp := doHTTP(t, http.MethodGet, baseURL+"/v1/health", "", nil)
	closeResponse(healthResp)
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/health, got %d", healthResp.StatusCode)
	}

	regResp := postJSON(t, baseURL+"/v1/auth/register", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "secretpass1",
	})
	closeResponse(regResp)
	if regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on /v1/auth/register, got %d", regResp.StatusCode)
	}
	loginResp := postJSON(t, baseURL+"/v1/auth/login", network.AuthCredentialsRequest{
		Username: "Aldric",
		Password: "secretpass1",
	})
	defer closeResponse(loginResp)
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/auth/login, got %d", loginResp.StatusCode)
	}
	var login network.LoginResponse
	if err := json.NewDecoder(loginResp.Body).Decode(&login); err != nil {
		t.Fatalf("decode login: %v", err)
	}

	ch := createTestCharacter(t, baseURL+"/v1/characters", login.Token, "Aldric")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()
	wsURL := "ws://" + netMod.Addr() + "/realtime"
	conn, hsResp := dialAndHandshake(t, ctx, wsURL, "hs-custom", login.Token, ch.ID.String())
	defer conn.CloseNow()

	hsPayload, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](hsResp)
	if err != nil || !hsPayload.Success || hsPayload.TickRateHz != 30 {
		t.Fatalf("expected TickRateHz=30 in handshake response, got %+v err=%v", hsPayload, err)
	}
}
