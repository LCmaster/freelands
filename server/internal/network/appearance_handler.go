package network

import (
	"net/http"

	"github.com/LCmaster/freelands/server/internal/character"
)

type appearanceCatalogHandler struct {
	catalog *character.AppearanceCatalog
}

func newAppearanceCatalogHandler(cat *character.AppearanceCatalog) *appearanceCatalogHandler {
	if cat == nil {
		cat = character.DefaultAppearanceCatalog()
	}
	return &appearanceCatalogHandler{catalog: cat}
}

func (h *appearanceCatalogHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, h.catalog)
}
