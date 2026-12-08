package network

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
)

const maxAuthBodyBytes = 4096

type AuthService interface {
	Register(ctx context.Context, username, password string) (auth.Identity, error)
	Login(ctx context.Context, username, password string) (auth.Session, error)
	Logout(ctx context.Context, token string) (auth.Identity, error)
	ValidateToken(ctx context.Context, token string) (auth.Identity, error)
}

type AuthCredentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RegisterResponse struct {
	AccountID string `json:"account_id"`
	Username  string `json:"username"`
}

type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	AccountID string    `json:"account_id"`
	Username  string    `json:"username"`
}

type MeResponse struct {
	AccountID string `json:"account_id"`
	Username  string `json:"username"`
}

type HTTPErrorResponse struct {
	Error string `json:"error"`
}

type authHandler struct {
	auth AuthService
	hub  *hub
}

func newAuthHandler(authSvc AuthService, hub *hub) *authHandler {
	return &authHandler{
		auth: authSvc,
		hub:  hub,
	}
}

func (h *authHandler) handleRegister(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "authentication service unavailable")
		return
	}

	var req AuthCredentialsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	identity, err := h.auth.Register(r.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidUsername), errors.Is(err, auth.ErrInvalidPassword):
			writeJSONError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, auth.ErrUsernameTaken):
			writeJSONError(w, http.StatusConflict, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, "registration failed")
		}
		return
	}

	writeJSON(w, http.StatusCreated, RegisterResponse{
		AccountID: identity.AccountID.String(),
		Username:  identity.Username,
	})
}

func (h *authHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "authentication service unavailable")
		return
	}

	var req AuthCredentialsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	session, err := h.auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeJSONError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "login failed")
		return
	}

	writeJSON(w, http.StatusOK, LoginResponse{
		Token:     session.Token,
		ExpiresAt: session.ExpiresAt,
		AccountID: session.Identity.AccountID.String(),
		Username:  session.Identity.Username,
	})
}

func (h *authHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "authentication service unavailable")
		return
	}

	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "missing or invalid authorization header")
		return
	}

	identity, err := h.auth.Logout(r.Context(), token)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidToken) {
			writeJSONError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "logout failed")
		return
	}

	h.hub.DisconnectAccount(identity.AccountID)
	w.WriteHeader(http.StatusNoContent)
}

func (h *authHandler) handleMe(w http.ResponseWriter, r *http.Request) {
	if h.auth == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "authentication service unavailable")
		return
	}

	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "missing or invalid authorization header")
		return
	}

	identity, err := h.auth.ValidateToken(r.Context(), token)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidToken):
			writeJSONError(w, http.StatusUnauthorized, "invalid token")
		case errors.Is(err, auth.ErrTokenExpired):
			writeJSONError(w, http.StatusUnauthorized, "token expired")
		default:
			writeJSONError(w, http.StatusInternalServerError, "session validation failed")
		}
		return
	}

	writeJSON(w, http.StatusOK, MeResponse{
		AccountID: identity.AccountID.String(),
		Username:  identity.Username,
	})
}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	return token, true
}

type identityContextKey struct{}

func identityFromContext(ctx context.Context) (auth.Identity, bool) {
	identity, ok := ctx.Value(identityContextKey{}).(auth.Identity)
	return identity, ok
}

func authMiddleware(authSvc AuthService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Extract the bearer token.
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "missing or invalid authorization header")
			return
		}
		if authSvc == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "authentication service unavailable")
			return
		}

		// 2. Validate the token.
		identity, err := authSvc.ValidateToken(r.Context(), token)
		if err != nil {
			switch {
			case errors.Is(err, auth.ErrInvalidToken),
				errors.Is(err, auth.ErrTokenExpired):
				writeJSONError(w, http.StatusUnauthorized, "invalid or expired token")
			default:
				writeJSONError(w, http.StatusInternalServerError, "session validation failed")
			}
			return
		}

		// 3. Store the authenticated identity in the request context.
		ctx := context.WithValue(r.Context(), identityContextKey{}, identity)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
