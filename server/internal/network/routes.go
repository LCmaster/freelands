package network

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/LCmaster/freelands/server/internal/logger"
)

func buildHTTPMux(
	apiEndpoint string,
	wsEndpoint string,
	info *infoHandler,
	health *healthHandler,
	authH *authHandler,
	charH *characterHandler,
	authSvc AuthService,
	wsH *wsHandler,
	opts Options,
	log *logger.Logger,
) *http.ServeMux {
	apiPrefix := strings.TrimRight(apiEndpoint, "/")
	mux := http.NewServeMux()
	mux.Handle("GET "+apiPrefix+"/info", loggingMiddleware(log, info))
	mux.Handle("GET "+apiPrefix+"/health", loggingMiddleware(log, health))
	mux.Handle("POST "+apiPrefix+"/auth/register", loggingMiddleware(log, http.HandlerFunc(authH.handleRegister)))
	mux.Handle("POST "+apiPrefix+"/auth/login", loggingMiddleware(log, http.HandlerFunc(authH.handleLogin)))
	mux.Handle("POST "+apiPrefix+"/auth/logout", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(authH.handleLogout))))
	mux.Handle("GET "+apiPrefix+"/auth/me", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(authH.handleMe))))
	mux.Handle("GET "+apiPrefix+"/characters", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(charH.handleGetCharacters))))
	mux.Handle("GET "+apiPrefix+"/characters/appearance-catalog", loggingMiddleware(log, newAppearanceCatalogHandler(opts.AppearanceCatalog)))
	mux.Handle("POST "+apiPrefix+"/characters", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(charH.handleCreateCharacter))))
	mux.Handle("DELETE "+apiPrefix+"/characters/{id}", loggingMiddleware(log, authMiddleware(authSvc, http.HandlerFunc(charH.handleDeleteCharacter))))
	mux.Handle("GET "+apiPrefix+"/progression/catalog", loggingMiddleware(log, newProgressionCatalogHandler(opts.ProgressionCatalog)))
	mux.Handle("GET "+apiPrefix+"/stages/{slug}/visual.glb", loggingMiddleware(log, newStageVisualAssetHandler(opts.DataDir)))
	mux.Handle("GET "+apiPrefix+"/assets/characters/{file}", loggingMiddleware(log, newCharacterAssetHandler(opts.DataDir)))
	mux.Handle("GET "+wsEndpoint, wsH)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, HTTPErrorResponse{Error: msg})
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	return json.NewDecoder(r.Body).Decode(dst)
}
