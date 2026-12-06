package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type Handler struct {
	authenticator Authenticator
	tokenIssuer   TokenIssuer
}

type LoginInput struct {
	Body struct {
		Username string `json:"username" doc:"HMS username" example:"user"`
		Password string `json:"password" doc:"Account password" format:"password"`
	}
}

type LoginOutput struct {
	Body struct {
		AccessToken  string `json:"accessToken" doc:"JWT access token"`
		RefreshToken string `json:"refreshToken" doc:"JWT refresh token"`
	}
}

func NewHandler(authenticator Authenticator, tokenIssuer TokenIssuer) *Handler {
	return &Handler{
		authenticator: authenticator,
		tokenIssuer:   tokenIssuer,
	}
}

func RegisterRoutes(api huma.API, handler *Handler) {
	huma.Register(api, huma.Operation{
		OperationID: "login",
		Method:      http.MethodPost,
		Path:        "/api/auth/login",
		Summary:     "Authenticate a user and issue access and refresh tokens",
		Tags:        []string{"Auth"},
		Errors:      []int{400, 401, 500, 503},
	}, handler.login)
}

func (h *Handler) login(ctx context.Context, request *LoginInput) (*LoginOutput, error) {
	if h.authenticator == nil || h.tokenIssuer == nil {
		return nil, huma.Error503ServiceUnavailable("authentication is not configured")
	}

	username, err := h.authenticator.Authenticate(ctx, request.Body.Username, request.Body.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		return nil, huma.Error401Unauthorized("invalid credentials")
	}
	if err != nil {
		slog.Error("authenticate user", "err", err)
		return nil, huma.Error500InternalServerError("authentication failed")
	}

	accessToken, err := h.tokenIssuer.GenerateAccessToken(username)
	if err != nil {
		slog.Error("generate access token", "err", err)
		return nil, huma.Error500InternalServerError("token generation failed")
	}
	refreshToken, err := h.tokenIssuer.GenerateRefreshToken(username)
	if err != nil {
		slog.Error("generate refresh token", "err", err)
		return nil, huma.Error500InternalServerError("token generation failed")
	}

	response := &LoginOutput{}
	response.Body.AccessToken = accessToken
	response.Body.RefreshToken = refreshToken
	return response, nil
}
