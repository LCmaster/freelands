package network

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var validCharacterSlugRe = regexp.MustCompile(`^[a-z0-9_-]+$`)

type characterAssetHandler struct {
	dataDir string
}

func newCharacterAssetHandler(dataDir string) http.Handler {
	return &characterAssetHandler{dataDir: strings.TrimSpace(dataDir)}
}

func (h *characterAssetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.dataDir == "" {
		http.NotFound(w, r)
		return
	}
	file := r.PathValue("file")
	if !strings.HasSuffix(file, ".glb") {
		http.NotFound(w, r)
		return
	}
	slug := strings.TrimSuffix(file, ".glb")
	if !validCharacterSlugRe.MatchString(slug) {
		writeJSONError(w, http.StatusBadRequest, "Invalid character slug.")
		return
	}

	resolvedDir, err := resolveDataDir(h.dataDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	charsRoot := filepath.Join(resolvedDir, "assets", "characters")
	assetPath := filepath.Clean(filepath.Join(charsRoot, slug+".glb"))
	rel, err := filepath.Rel(charsRoot, assetPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		writeJSONError(w, http.StatusBadRequest, "Invalid character slug.")
		return
	}

	info, err := os.Stat(assetPath)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "model/gltf-binary")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, assetPath)
}
