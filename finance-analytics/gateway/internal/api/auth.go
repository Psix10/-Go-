package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"gateway/internal/auth"
)

const maxAuthBodyBytes = 4096

type AuthService interface {
	Register(ctx context.Context, username, password string) (auth.User, error)
	Login(ctx context.Context, username, password string) (string, time.Time, error)
}

type AuthHandler struct {
	service             AuthService
	registrationEnabled bool
}

func NewAuthHandler(service AuthService, registrationEnabled bool) *AuthHandler {
	return &AuthHandler{
		service:             service,
		registrationEnabled: registrationEnabled,
	}
}

func (h *AuthHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/register", h.Register)
	mux.HandleFunc("POST /api/auth/login", h.Login)

	return RequestTimeout(DefaultRequestTimeout, mux)
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func decodeCredentials(
	w http.ResponseWriter,
	r *http.Request,
) (credentialsRequest, bool) {
	var req credentialsRequest

	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return credentialsRequest{}, false
	}

	return req, true
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if !h.registrationEnabled {
		writeError(w, http.StatusForbidden, "registration is disabled")
		return
	}

	req, ok := decodeCredentials(w, r)
	if !ok {
		return
	}

	user, err := h.service.Register(r.Context(), req.Username, req.Password)
	if err != nil {
		var validationErr *auth.ValidationError

		switch {
		case errors.As(err, &validationErr):
			writeError(w, http.StatusBadRequest, validationErr.Error())

		case errors.Is(err, auth.ErrUserExists):
			writeError(w, http.StatusConflict, "username already taken")

		case errors.Is(err, context.DeadlineExceeded),
			errors.Is(err, context.Canceled):
			writeError(w, http.StatusGatewayTimeout, "request canceled or timed out")

		default:
			log.Printf("Register: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
		}

		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       user.ID,
		"username": user.Username,
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeCredentials(w, r)
	if !ok {
		return
	}

	token, expiresAt, err := h.service.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, "invalid username or password")

		case errors.Is(err, context.DeadlineExceeded),
			errors.Is(err, context.Canceled):
			writeError(w, http.StatusGatewayTimeout, "request canceled or timed out")

		default:
			log.Printf("Login: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
		}

		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"token":      token,
		"token_type": "Bearer",
		"expires_at": expiresAt.UTC().Format(time.RFC3339),
	})
}
