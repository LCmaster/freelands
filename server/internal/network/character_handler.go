package network

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/LCmaster/freelands/server/internal/character"
)

type CharacterService interface {
	Create(ctx context.Context, accountID character.AccountID, name string, attr character.CharacterAttributes) (character.Character, error)
	CreateWithAppearance(ctx context.Context, accountID character.AccountID, name string, attr character.CharacterAttributes, appearance character.CharacterAppearance) (character.Character, error)
	GetByIDAndAccount(ctx context.Context, id character.CharacterID, accountID character.AccountID) (character.Character, error)
	ListByAccount(ctx context.Context, accountID character.AccountID) ([]character.Character, error)
	DeleteByIDAndAccount(ctx context.Context, id character.CharacterID, accountID character.AccountID) error
}

type CharacterLifecycleGuard interface {
	TryBeginDelete(id character.CharacterID) bool
	EndDelete(id character.CharacterID)
}

type characterHandler struct {
	service           CharacterService
	lifecycleGuard    CharacterLifecycleGuard
	appearanceCatalog *character.AppearanceCatalog
}

func NewCharacterHandler(charSvc CharacterService, lifecycleGuard CharacterLifecycleGuard) *characterHandler {
	return &characterHandler{
		service:        charSvc,
		lifecycleGuard: lifecycleGuard,
	}
}

func (h *characterHandler) handleGetCharacters(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	characters, err := h.service.ListByAccount(r.Context(), character.AccountID(identity.AccountID))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to retrieve characters")
		return
	}

	if characters == nil {
		characters = []character.Character{}
	}

	writeJSON(w, http.StatusOK, characters)
}

func (h *characterHandler) handleCreateCharacter(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	descriptor := struct {
		Name       string                         `json:"name"`
		Attributes character.CharacterAttributes  `json:"attributes"`
		Appearance *character.CharacterAppearance `json:"appearance,omitempty"`
	}{}
	if err := decodeJSONBody(w, r, &descriptor); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(descriptor.Name) == "" {
		writeJSONError(w, http.StatusBadRequest, "Invalid name")
		return
	}
	if !descriptor.Attributes.IsValid() {
		writeJSONError(w, http.StatusBadRequest, "Invalid attributes")
		return
	}
	cat := h.appearanceCatalog
	if cat == nil {
		cat = character.DefaultAppearanceCatalog()
	}
	appearance := cat.Default
	if descriptor.Appearance != nil {
		appearance = *descriptor.Appearance
		if !cat.IsValid(appearance) {
			writeJSONError(w, http.StatusBadRequest, "Invalid appearance")
			return
		}
	}
	char, err := h.service.CreateWithAppearance(r.Context(), character.AccountID(identity.AccountID), descriptor.Name, descriptor.Attributes, appearance)
	if err != nil {
		if errors.Is(err, character.ErrNameTaken) {
			writeJSONError(w, http.StatusConflict, "name already taken")
			return
		}
		if errors.Is(err, character.ErrTooManyCharacters) {
			writeJSONError(w, http.StatusConflict, "maximum character slots reached")
			return
		}
		if errors.Is(err, character.ErrInvalidAppearance) {
			writeJSONError(w, http.StatusBadRequest, "Invalid appearance")
			return
		}

		writeJSONError(w, http.StatusInternalServerError, "failed to create character")
		return
	}
	writeJSON(w, http.StatusCreated, char)
}

func (h *characterHandler) handleDeleteCharacter(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	id, err := character.ParseCharacterID(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid character id")
		return
	}
	if h.lifecycleGuard != nil {
		if !h.lifecycleGuard.TryBeginDelete(id) {
			writeJSONError(w, http.StatusConflict, "cannot delete an active character")
			return
		}
		defer h.lifecycleGuard.EndDelete(id)
	}
	if err := h.service.DeleteByIDAndAccount(r.Context(), id, character.AccountID(identity.AccountID)); err != nil {
		if errors.Is(err, character.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "character not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to delete character")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
