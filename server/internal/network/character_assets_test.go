package network

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestCharacterAssetHandler(t *testing.T) {
	n := New(Options{
		DataDir:        "../../../data",
		AllowedOrigins: []string{"http://localhost:5173"},
	}, nil, nil, nil)
	handler := n.httpServer.Handler

	for _, slug := range []string{"player_hero", "town_guard", "animations"} {
		req := httptest.NewRequest(http.MethodGet, "/api/assets/characters/"+slug+".glb", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s.glb, got %d (%s)", slug, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "model/gltf-binary" {
			t.Fatalf("expected Content-Type model/gltf-binary for %s.glb, got %q", slug, ct)
		}
		if cors := rec.Header().Get("Access-Control-Allow-Origin"); cors != "http://localhost:5173" {
			t.Fatalf("expected CORS Allow-Origin header for %s.glb, got %q", slug, cors)
		}
		expectedBytes, err := os.ReadFile("../../../data/assets/characters/" + slug + ".glb")
		if err != nil {
			t.Fatalf("read expected %s.glb: %v", slug, err)
		}
		body := rec.Body.Bytes()
		if len(body) <= 4 || !bytes.Equal(body[:4], []byte("glTF")) {
			t.Fatalf("expected valid glTF binary header for %s.glb, got len=%d", slug, len(body))
		}
		if !bytes.Equal(body, expectedBytes) {
			t.Fatalf("served %s.glb bytes differ from disk (got %d, want %d)", slug, len(body), len(expectedBytes))
		}
	}

	// Unknown slug returns 404.
	req404 := httptest.NewRequest(http.MethodGet, "/api/assets/characters/nonexistent_npc.glb", nil)
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown character slug, got %d", rec404.Code)
	}

	// Path traversal attempts must never return 200.
	for _, forbidden := range []string{
		"/api/assets/characters/../town_guard.glb",
		"/api/assets/characters/bad%2E%2Eslug.glb",
		"/api/assets/characters/../../stages/inn/collision.glb",
	} {
		reqF := httptest.NewRequest(http.MethodGet, forbidden, nil)
		recF := httptest.NewRecorder()
		handler.ServeHTTP(recF, reqF)
		if recF.Code == http.StatusOK {
			t.Errorf("forbidden path %s unexpectedly returned 200", forbidden)
		}
	}
}
