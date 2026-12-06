package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"hms/internal/shared"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Authenticator interface {
	Authenticate(r *http.Request, username, password string) (string, error)
}

type TokenIssuer interface {
	GenerateAccessToken(username string) (string, error)
	GenerateRefreshToken(username string) (string, error)
}

type Handler struct {
	authenticator Authenticator
	tokenIssuer   TokenIssuer
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func NewHandler(authenticator Authenticator, tokenIssuer TokenIssuer) *Handler {
	return &Handler{
		authenticator: authenticator,
		tokenIssuer:   tokenIssuer,
	}
}

func RegisterRoutes(mux *http.ServeMux, handler *Handler) {
	mux.Handle("POST /api/auth/login", handler)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(&request); err != nil {
		shared.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		shared.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if h.authenticator == nil || h.tokenIssuer == nil {
		shared.WriteError(w, http.StatusServiceUnavailable, "authentication is not configured")
		return
	}

	username, err := h.authenticator.Authenticate(r, request.Username, request.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		shared.WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		slog.Error("authenticate user", "err", err)
		shared.WriteError(w, http.StatusInternalServerError, "authentication failed")
		return
	}

	accessToken, err := h.tokenIssuer.GenerateAccessToken(username)
	if err != nil {
		slog.Error("generate access token", "err", err)
		shared.WriteError(w, http.StatusInternalServerError, "token generation failed")
		return
	}
	refreshToken, err := h.tokenIssuer.GenerateRefreshToken(username)
	if err != nil {
		slog.Error("generate refresh token", "err", err)
		shared.WriteError(w, http.StatusInternalServerError, "token generation failed")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(loginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}); err != nil {
		slog.Error("write login response", "err", err)
	}
}
