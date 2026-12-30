package network

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type stubAuthService struct {
	identity auth.Identity
}

func (s stubAuthService) Register(_ context.Context, _, _ string) (auth.Identity, error) {
	return auth.Identity{}, nil
}
func (s stubAuthService) Login(_ context.Context, _, _ string) (auth.Session, error) {
	return auth.Session{}, nil
}
func (s stubAuthService) Logout(_ context.Context, _ string) (auth.Identity, error) {
	return auth.Identity{}, nil
}
func (s stubAuthService) ValidateToken(_ context.Context, _ string) (auth.Identity, error) {
	return s.identity, nil
}

func TestCharacterHandlerAppearanceAndDelete(t *testing.T) {
	accID := auth.NewAccountID()
	charSvc := character.New(character.NewMemoryCharacterStore())
	n := New(Options{
		AllowedOrigins: []string{"http://localhost:5173"},
	}, nil, stubAuthService{identity: auth.Identity{AccountID: accID, Username: "hero"}}, charSvc)
	h := n.httpServer.Handler

	// Invalid appearance -> 400.
	badBody := `{"name":"BadLook","attributes":{"vigor":15,"might":15,"quickness":15,"acuity":15,"resolve":15},"appearance":{"body":"dragon","skin_color":"warm","hair":"none","hair_color":"black","beard":false,"outfit":"ranger","outfit_color":"cobalt","accent_color":"umber","pauldron":true,"hood":false}}`
	reqBad := httptest.NewRequest(http.MethodPost, "/api/characters", bytes.NewBufferString(badBody))
	reqBad.Header.Set("Authorization", "Bearer tok")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid appearance, got %d (%s)", recBad.Code, recBad.Body.String())
	}

	// Valid appearance -> 201.
	goodBody := `{"name":"Lyra","attributes":{"vigor":15,"might":15,"quickness":15,"acuity":15,"resolve":15},"appearance":{"body":"female","skin_color":"olive","hair":"long","hair_color":"copper_red","beard":false,"outfit":"ranger","outfit_color":"forest","accent_color":"ochre","pauldron":true,"hood":false}}`
	reqGood := httptest.NewRequest(http.MethodPost, "/api/characters", bytes.NewBufferString(goodBody))
	reqGood.Header.Set("Authorization", "Bearer tok")
	recGood := httptest.NewRecorder()
	h.ServeHTTP(recGood, reqGood)
	if recGood.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid character, got %d (%s)", recGood.Code, recGood.Body.String())
	}
	var created character.Character
	if err := json.Unmarshal(recGood.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}
	if created.Appearance.Body != "female" || created.Appearance.OutfitColor != "forest" || created.Appearance.HairColor != "copper_red" {
		t.Fatalf("unexpected appearance: %+v", created.Appearance)
	}

	// Active character cannot be deleted -> 409; once removed from hub -> 204.
	activeClient := &client{
		id:        netevents.NewSessionID(),
		identity:  auth.Identity{AccountID: accID, Username: "hero"},
		character: created,
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 1),
		snapshots: make(chan protocol.Message, 1),
	}
	if !n.hub.Add(activeClient) {
		t.Fatal("hub.Add activeClient failed")
	}
	if !n.hub.IsCharacterActive(created.ID) {
		t.Fatal("expected character to be marked active in hub")
	}
	reqDelActive := httptest.NewRequest(http.MethodDelete, "/api/characters/"+created.ID.String(), nil)
	reqDelActive.Header.Set("Authorization", "Bearer tok")
	recDelActive := httptest.NewRecorder()
	h.ServeHTTP(recDelActive, reqDelActive)
	if recDelActive.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting active character, got %d (%s)", recDelActive.Code, recDelActive.Body.String())
	}
	n.hub.Remove(activeClient.id)
	if n.hub.IsCharacterActive(created.ID) {
		t.Fatal("expected character to be inactive after hub.Remove")
	}

	// Delete existing -> 204.
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/characters/"+created.ID.String(), nil)
	reqDel.Header.Set("Authorization", "Bearer tok")
	recDel := httptest.NewRecorder()
	h.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting character, got %d (%s)", recDel.Code, recDel.Body.String())
	}

	// Delete missing -> 404.
	reqDel404 := httptest.NewRequest(http.MethodDelete, "/api/characters/"+uuid.New().String(), nil)
	reqDel404.Header.Set("Authorization", "Bearer tok")
	recDel404 := httptest.NewRecorder()
	h.ServeHTTP(recDel404, reqDel404)
	if recDel404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing character, got %d (%s)", recDel404.Code, recDel404.Body.String())
	}

	// Delete invalid UUID -> 400.
	reqDelBad := httptest.NewRequest(http.MethodDelete, "/api/characters/not-a-uuid", nil)
	reqDelBad.Header.Set("Authorization", "Bearer tok")
	recDelBad := httptest.NewRecorder()
	h.ServeHTTP(recDelBad, reqDelBad)
	if recDelBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting invalid uuid, got %d", recDelBad.Code)
	}

	// Appearance catalog endpoint is public and returns JSON with no-store cache header.
	reqCat := httptest.NewRequest(http.MethodGet, "/api/characters/appearance-catalog", nil)
	recCat := httptest.NewRecorder()
	h.ServeHTTP(recCat, reqCat)
	if recCat.Code != http.StatusOK {
		t.Fatalf("expected 200 for appearance catalog, got %d (%s)", recCat.Code, recCat.Body.String())
	}
	if cc := recCat.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	var cat character.AppearanceCatalog
	if err := json.Unmarshal(recCat.Body.Bytes(), &cat); err != nil {
		t.Fatalf("unmarshal appearance catalog: %v", err)
	}
	if cat.Version != 1 || len(cat.Bodies) == 0 || len(cat.Outfits) == 0 || len(cat.SkinColors) == 0 {
		t.Fatalf("unexpected appearance catalog payload: %+v", cat)
	}
}
