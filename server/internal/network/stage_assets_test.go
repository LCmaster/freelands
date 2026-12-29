package network

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestStageVisualAssetHandler(t *testing.T) {
	n := New(Options{
		DataDir:        "../../../data",
		AllowedOrigins: []string{"http://localhost:5173"},
	}, nil, nil, nil)
	handler := n.httpServer.Handler

	// Valid stage visual.glb with CORS origin.
	req := httptest.NewRequest(http.MethodGet, "/api/stages/coastal_town_square/visual.glb", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for coastal_town_square/visual.glb, got %d (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "model/gltf-binary" {
		t.Fatalf("expected Content-Type model/gltf-binary, got %q", ct)
	}
	if cors := rec.Header().Get("Access-Control-Allow-Origin"); cors != "http://localhost:5173" {
		t.Fatalf("expected CORS Allow-Origin header, got %q", cors)
	}
	expectedBytes, err := os.ReadFile("../../../data/stages/coastal_town_square/visual.glb")
	if err != nil {
		t.Fatalf("read expected visual.glb: %v", err)
	}
	body := rec.Body.Bytes()
	if len(body) <= 4 || !bytes.Equal(body[:4], []byte("glTF")) {
		t.Fatalf("expected valid glTF binary header, got len=%d", len(body))
	}
	if !bytes.Equal(body, expectedBytes) {
		t.Fatalf("served visual.glb bytes differ from disk (got %d bytes, want %d bytes)", len(body), len(expectedBytes))
	}

	// Unknown stage returns 404.
	req404 := httptest.NewRequest(http.MethodGet, "/api/stages/nonexistent_stage/visual.glb", nil)
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown stage, got %d", rec404.Code)
	}

	// Server-only stage files must NEVER be exposed.
	for _, forbidden := range []string{
		"/api/stages/coastal_town_square/collision.glb",
		"/api/stages/coastal_town_square/traversal.glb",
		"/api/stages/coastal_town_square/stage.json",
		"/api/stages/../town_square/visual.glb",
		"/api/stages/bad%2E%2Eslug/visual.glb",
	} {
		reqF := httptest.NewRequest(http.MethodGet, forbidden, nil)
		recF := httptest.NewRecorder()
		handler.ServeHTTP(recF, reqF)
		if recF.Code == http.StatusOK {
			t.Errorf("forbidden path %s unexpectedly returned 200", forbidden)
		}
	}
}
