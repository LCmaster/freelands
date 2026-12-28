package network

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LCmaster/freelands/server/internal/game/stage"
)

var validStageSlugRe = regexp.MustCompile(`^[a-z0-9_-]+$`)

type stageVisualAssetHandler struct {
	dataDir string
}

func newStageVisualAssetHandler(dataDir string) http.Handler {
	return &stageVisualAssetHandler{dataDir: strings.TrimSpace(dataDir)}
}

func (h *stageVisualAssetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.dataDir == "" {
		http.NotFound(w, r)
		return
	}
	slug := r.PathValue("slug")
	if !validStageSlugRe.MatchString(slug) {
		writeJSONError(w, http.StatusBadRequest, "Invalid stage slug.")
		return
	}

	resolvedDir, err := stage.ResolveDataDir(h.dataDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	stagesRoot := filepath.Join(resolvedDir, "stages")
	visualPath := filepath.Clean(filepath.Join(stagesRoot, slug, "visual.glb"))
	rel, err := filepath.Rel(stagesRoot, visualPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		writeJSONError(w, http.StatusBadRequest, "Invalid stage slug.")
		return
	}

	info, err := os.Stat(visualPath)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "model/gltf-binary")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, visualPath)
}
