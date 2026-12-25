package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	registrationCeremony = "registration"
	loginCeremony        = "authentication"
)

type PasskeyUserRepository interface {
	FindPrincipalByID(ctx context.Context, id int) (Principal, error)
}

type CredentialJSON json.RawMessage

func (c *CredentialJSON) UnmarshalJSON(data []byte) error {
	if !json.Valid(data) {
		return errors.New("invalid credential JSON")
	}
	*c = append((*c)[:0], data...)
	return nil
}

func (c CredentialJSON) MarshalJSON() ([]byte, error) {
	if !json.Valid(c) {
		return nil, errors.New("invalid credential JSON")
	}
	return c, nil
}

func (CredentialJSON) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: "object", AdditionalProperties: true}
}

type PasskeyHandler struct {
	webAuthn *webauthn.WebAuthn
	users    PasskeyUserRepository
	passkeys PasskeyRepository
	issuer   TokenIssuer
}

type passkeyUser struct {
	id          int
	name        string
	credentials []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte {
	return []byte(strconv.Itoa(u.id))
}

func (u passkeyUser) WebAuthnName() string {
	return u.name
}

func (u passkeyUser) WebAuthnDisplayName() string {
	return u.name
}

func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	return u.credentials
}

type RegistrationOptionsOutput struct {
	Body struct {
		SessionID string                                      `json:"sessionId" doc:"Opaque single-use ceremony identifier"`
		PublicKey protocol.PublicKeyCredentialCreationOptions `json:"publicKey" doc:"WebAuthn credential creation options"`
	}
}

type RegistrationVerifyInput struct {
	Body struct {
		SessionID  string         `json:"sessionId" doc:"Identifier returned by registration options"`
		Credential CredentialJSON `json:"credential" doc:"Credential returned by navigator.credentials.create()"`
		Label      string         `json:"label,omitempty" doc:"User-visible passkey label" maxLength:"100"`
	}
}

type PasskeyOutput struct {
	Body PasskeyOutputBody
}

type PasskeyListOutput struct {
	Body []PasskeyOutputBody
}

type PasskeyOutputBody struct {
	ID    string `json:"id" doc:"Base64URL credential identifier"`
	Label string `json:"label" doc:"User-visible passkey label"`
}

type PasskeyDeleteInput struct {
	CredentialID string `path:"credentialId" doc:"Base64URL credential identifier"`
}

type LoginOptionsOutput struct {
	Body struct {
		SessionID string                                     `json:"sessionId" doc:"Opaque single-use ceremony identifier"`
		PublicKey protocol.PublicKeyCredentialRequestOptions `json:"publicKey" doc:"WebAuthn assertion options"`
	}
}

type LoginVerifyInput struct {
	Body struct {
		SessionID  string         `json:"sessionId" doc:"Identifier returned by authentication options"`
		Credential CredentialJSON `json:"credential" doc:"Credential returned by navigator.credentials.get()"`
	}
}

type PasskeyLoginOutput struct {
	Body struct {
		AccessToken  string `json:"accessToken" doc:"JWT access token"`
		RefreshToken string `json:"refreshToken" doc:"JWT refresh token"`
	}
}

func NewPasskeyHandler(users PasskeyUserRepository, passkeys PasskeyRepository, issuer TokenIssuer, config *webauthn.Config) (*PasskeyHandler, error) {
	handler := &PasskeyHandler{
		users:    users,
		passkeys: passkeys,
		issuer:   issuer,
	}
	if config != nil {
		if err := validateWebAuthnConfig(config); err != nil {
			return nil, err
		}
		configCopy := *config
		requireResidentKey := true
		configCopy.AuthenticatorSelection = protocol.AuthenticatorSelection{
			RequireResidentKey: &requireResidentKey,
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		}
		instance, err := webauthn.New(&configCopy)
		if err != nil {
			return nil, fmt.Errorf("configure WebAuthn: %w", err)
		}
		handler.webAuthn = instance
	}
	return handler, nil
}

func RegisterPasskeyRoutes(api huma.API, handler *PasskeyHandler) {
	security := []map[string][]string{{"bearerAuth": {}}}
	huma.Register(api, huma.Operation{
		OperationID: "beginPasskeyRegistration",
		Method:      http.MethodPost,
		Path:        "/api/auth/passkeys/registration/options",
		Summary:     "Begin passkey registration for the authenticated user",
		Tags:        []string{"Authentication"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.registrationOptions)
	huma.Register(api, huma.Operation{
		OperationID:   "finishPasskeyRegistration",
		Method:        http.MethodPost,
		Path:          "/api/auth/passkeys/registration/verify",
		Summary:       "Verify and save a newly registered passkey",
		Tags:          []string{"Authentication"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{400, 401, 409, 500, 503},
		Security:      security,
	}, handler.registrationVerify)
	huma.Register(api, huma.Operation{
		OperationID: "listPasskeys",
		Method:      http.MethodGet,
		Path:        "/api/auth/passkeys/credentials",
		Summary:     "List passkeys for the authenticated user",
		Tags:        []string{"Authentication"},
		Errors:      []int{401, 500, 503},
		Security:    security,
	}, handler.list)
	huma.Register(api, huma.Operation{
		OperationID:   "deletePasskey",
		Method:        http.MethodDelete,
		Path:          "/api/auth/passkeys/credentials/{credentialId}",
		Summary:       "Delete a passkey owned by the authenticated user",
		Tags:          []string{"Authentication"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{400, 401, 404, 500, 503},
		Security:      security,
	}, handler.delete)
	huma.Register(api, huma.Operation{
		OperationID: "beginPasskeyAuthentication",
		Method:      http.MethodPost,
		Path:        "/api/auth/passkeys/authentication/options",
		Summary:     "Begin discoverable passkey authentication",
		Tags:        []string{"Authentication"},
		Errors:      []int{500, 503},
	}, handler.loginOptions)
	huma.Register(api, huma.Operation{
		OperationID: "finishPasskeyAuthentication",
		Method:      http.MethodPost,
		Path:        "/api/auth/passkeys/authentication/verify",
		Summary:     "Verify a passkey and issue access and refresh tokens",
		Tags:        []string{"Authentication"},
		Errors:      []int{400, 401, 500, 503},
	}, handler.loginVerify)
}

func (h *PasskeyHandler) registrationOptions(ctx context.Context, _ *struct{}) (*RegistrationOptionsOutput, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if err := h.ready(); err != nil {
		return nil, err
	}
	credentials, err := h.passkeys.ListCredentials(ctx, principal.ID)
	if err != nil {
		return nil, h.internalError("list passkey credentials", err)
	}
	user := passkeyUser{
		id:          principal.ID,
		name:        principal.Username,
		credentials: credentialValues(credentials),
	}
	options, session, err := h.webAuthn.BeginRegistration(user)
	if err != nil {
		return nil, h.internalError("begin passkey registration", err)
	}
	sessionID, err := newCeremonyID()
	if err != nil {
		return nil, h.internalError("create passkey ceremony", err)
	}
	if err := h.passkeys.SaveCeremony(ctx, sessionID, registrationCeremony, &principal.ID, *session); err != nil {
		return nil, h.internalError("save passkey ceremony", err)
	}

	output := &RegistrationOptionsOutput{}
	output.Body.SessionID = sessionID
	output.Body.PublicKey = options.Response
	return output, nil
}

func (h *PasskeyHandler) registrationVerify(ctx context.Context, request *RegistrationVerifyInput) (*PasskeyOutput, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if err := h.ready(); err != nil {
		return nil, err
	}
	session, err := h.passkeys.ConsumeCeremony(ctx, request.Body.SessionID, registrationCeremony, &principal.ID)
	if errors.Is(err, ErrCeremonyExpired) {
		return nil, huma.Error400BadRequest("passkey registration session is invalid or expired")
	}
	if err != nil {
		return nil, h.internalError("consume passkey ceremony", err)
	}
	credentials, err := h.passkeys.ListCredentials(ctx, principal.ID)
	if err != nil {
		return nil, h.internalError("list passkey credentials", err)
	}
	user := passkeyUser{
		id:          principal.ID,
		name:        principal.Username,
		credentials: credentialValues(credentials),
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", bytes.NewReader(request.Body.Credential))
	if err != nil {
		return nil, h.internalError("create registration request", err)
	}
	credential, err := h.webAuthn.FinishRegistration(user, session, httpRequest)
	if err != nil {
		return nil, huma.Error400BadRequest("passkey registration verification failed")
	}
	label := strings.TrimSpace(request.Body.Label)
	if label == "" {
		label = "Passkey"
	}
	if len([]rune(label)) > 100 {
		return nil, huma.Error400BadRequest("passkey label is too long")
	}
	if err := h.passkeys.SaveCredential(ctx, principal.ID, *credential, label); errors.Is(err, ErrCredentialExists) {
		return nil, huma.Error409Conflict("passkey is already registered")
	} else if err != nil {
		return nil, h.internalError("save passkey credential", err)
	}
	output := &PasskeyOutput{}
	output.Body.ID = base64.RawURLEncoding.EncodeToString(credential.ID)
	output.Body.Label = label
	return output, nil
}

func (h *PasskeyHandler) list(ctx context.Context, _ *struct{}) (*PasskeyListOutput, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if err := h.ready(); err != nil {
		return nil, err
	}
	credentials, err := h.passkeys.ListCredentials(ctx, principal.ID)
	if err != nil {
		return nil, h.internalError("list passkey credentials", err)
	}
	output := &PasskeyListOutput{Body: make([]PasskeyOutputBody, 0, len(credentials))}
	for _, record := range credentials {
		output.Body = append(output.Body, PasskeyOutputBody{
			ID:    base64.RawURLEncoding.EncodeToString(record.Credential.ID),
			Label: record.Label,
		})
	}
	return output, nil
}

func (h *PasskeyHandler) delete(ctx context.Context, request *PasskeyDeleteInput) (*struct{}, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("valid access token required")
	}
	if err := h.ready(); err != nil {
		return nil, err
	}
	credentialID, err := base64.RawURLEncoding.DecodeString(request.CredentialID)
	if err != nil || len(credentialID) == 0 {
		return nil, huma.Error400BadRequest("invalid passkey credential ID")
	}
	if err := h.passkeys.DeleteCredential(ctx, principal.ID, credentialID); errors.Is(err, ErrPasskeyNotFound) {
		return nil, huma.Error404NotFound("passkey not found")
	} else if err != nil {
		return nil, h.internalError("delete passkey credential", err)
	}
	return nil, nil
}

func (h *PasskeyHandler) loginOptions(ctx context.Context, _ *struct{}) (*LoginOptionsOutput, error) {
	if err := h.ready(); err != nil {
		return nil, err
	}
	options, session, err := h.webAuthn.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, h.internalError("begin passkey authentication", err)
	}
	sessionID, err := newCeremonyID()
	if err != nil {
		return nil, h.internalError("create passkey ceremony", err)
	}
	if err := h.passkeys.SaveCeremony(ctx, sessionID, loginCeremony, nil, *session); err != nil {
		return nil, h.internalError("save passkey ceremony", err)
	}
	output := &LoginOptionsOutput{}
	output.Body.SessionID = sessionID
	output.Body.PublicKey = options.Response
	return output, nil
}

func (h *PasskeyHandler) loginVerify(ctx context.Context, request *LoginVerifyInput) (*PasskeyLoginOutput, error) {
	if err := h.ready(); err != nil {
		return nil, err
	}
	if h.issuer == nil {
		return nil, huma.Error503ServiceUnavailable("token issuer is not configured")
	}
	session, err := h.passkeys.ConsumeCeremony(ctx, request.Body.SessionID, loginCeremony, nil)
	if errors.Is(err, ErrCeremonyExpired) {
		return nil, huma.Error401Unauthorized("passkey authentication session is invalid or expired")
	}
	if err != nil {
		return nil, h.internalError("consume passkey ceremony", err)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", bytes.NewReader(request.Body.Credential))
	if err != nil {
		return nil, h.internalError("create authentication request", err)
	}
	var authenticatedUser passkeyUser
	var userLookupError error
	failureStage := "WebAuthn assertion verification"
	credential, err := h.webAuthn.FinishDiscoverableLogin(
		func(rawID, userHandle []byte) (webauthn.User, error) {
			record, err := h.passkeys.FindCredential(ctx, rawID)
			if err != nil {
				if !errors.Is(err, ErrPasskeyNotFound) {
					userLookupError = err
				} else {
					failureStage = "credential ID not found"
				}
				return nil, err
			}
			if !bytes.Equal(userHandle, []byte(strconv.Itoa(record.UserID))) {
				failureStage = "user handle mismatch"
				return nil, ErrInvalidCredentials
			}
			principal, err := h.users.FindPrincipalByID(ctx, record.UserID)
			if err != nil {
				if !errors.Is(err, ErrUserNotFound) {
					userLookupError = err
				}
				return nil, err
			}
			if principal.Role != RoleAdmin && principal.Role != RoleGeneral {
				failureStage = "user role is not allowed for passkey authentication"
				return nil, ErrInvalidCredentials
			}
			authenticatedUser = passkeyUser{
				id:          principal.ID,
				name:        principal.Username,
				credentials: []webauthn.Credential{record.Credential},
			}
			return authenticatedUser, nil
		},
		session,
		httpRequest,
	)
	if err != nil {
		if userLookupError != nil {
			return nil, h.internalError("load passkey account", userLookupError)
		}
		slog.Warn("passkey authentication verification failed", "stage", failureStage, "err", err)
		return nil, huma.Error401Unauthorized("passkey authentication failed")
	}
	if err := h.passkeys.UpdateCredential(ctx, authenticatedUser.id, *credential); err != nil {
		if errors.Is(err, ErrPasskeyNotFound) {
			slog.Warn("passkey authentication verification failed", "stage", "credential disappeared before update", "err", err)
			return nil, huma.Error401Unauthorized("passkey authentication failed")
		}
		return nil, h.internalError("update passkey credential", err)
	}
	accessToken, err := h.issuer.GenerateAccessToken(authenticatedUser.name)
	if err != nil {
		return nil, h.internalError("generate access token", err)
	}
	refreshToken, err := h.issuer.GenerateRefreshToken(authenticatedUser.name)
	if err != nil {
		return nil, h.internalError("generate refresh token", err)
	}
	output := &PasskeyLoginOutput{}
	output.Body.AccessToken = accessToken
	output.Body.RefreshToken = refreshToken
	return output, nil
}

func (h *PasskeyHandler) ready() error {
	if h.webAuthn == nil || h.users == nil || h.passkeys == nil {
		return huma.Error503ServiceUnavailable("passkey authentication is not configured")
	}
	return nil
}

func (h *PasskeyHandler) internalError(operation string, err error) error {
	slog.Error(operation, "err", err)
	return huma.Error500InternalServerError("passkey authentication failed")
}

func credentialValues(records []PasskeyRecord) []webauthn.Credential {
	credentials := make([]webauthn.Credential, 0, len(records))
	for _, record := range records {
		credentials = append(credentials, record.Credential)
	}
	return credentials
}

func newCeremonyID() (string, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", fmt.Errorf("generate passkey ceremony ID: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(token), nil
}
