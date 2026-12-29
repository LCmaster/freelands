package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"io"
	"net/http"
	"testing"
	"time"
)

func newTestModules(t *testing.T, port int, dataDir string) (*events.Bus, *network.Network, *game.Game) {
	t.Helper()
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           port,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)
	gameMod := game.New(game.Options{
		TickRateHz:   20,
		DataDir:      dataDir,
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, bus)
	return bus, netMod, gameMod
}

func newTestHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
	}
}

func createTestCharacter(t *testing.T, baseURL, token, name string) character.Character {
	t.Helper()
	body, err := json.Marshal(struct {
		Name       string                        `json:"name"`
		Attributes character.CharacterAttributes `json:"attributes"`
	}{
		Name:       name,
		Attributes: character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	})
	if err != nil {
		t.Fatalf("marshal character request: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/characters", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new character request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := newTestHTTPClient().Do(req)
	if err != nil {
		t.Fatalf("create character failed: %v", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating character %q, got %d", name, resp.StatusCode)
	}
	var ch character.Character
	if err := json.NewDecoder(resp.Body).Decode(&ch); err != nil {
		t.Fatalf("decode character response: %v", err)
	}
	return ch
}

func waitNetworkReady(t *testing.T, netMod *network.Network, cancel context.CancelFunc) {
	t.Helper()
	select {
	case <-netMod.Ready():
	case <-time.After(2 * time.Second):
		if cancel != nil {
			cancel()
		}
		t.Fatal("timed out waiting for network listener")
	}
}
