package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/webauthn"
)

type passkeyUsersStub struct {
	principal Principal
}

func (s passkeyUsersStub) FindPrincipalByID(context.Context, int) (Principal, error) {
	return s.principal, nil
}

type passkeyRepositoryStub struct {
	credentials []PasskeyRecord
	ceremonies  map[string]webauthn.SessionData
	userIDs     map[string]*int
	types       map[string]string
	deleted     []byte
	deletedUser int
}

func newPasskeyRepositoryStub() *passkeyRepositoryStub {
	return &passkeyRepositoryStub{
		ceremonies: make(map[string]webauthn.SessionData),
		userIDs:    make(map[string]*int),
		types:      make(map[string]string),
	}
}

func (s *passkeyRepositoryStub) ListCredentials(context.Context, int) ([]PasskeyRecord, error) {
	return s.credentials, nil
}

func (s *passkeyRepositoryStub) FindCredential(context.Context, []byte) (PasskeyRecord, error) {
	return PasskeyRecord{}, ErrPasskeyNotFound
}

func (s *passkeyRepositoryStub) SaveCredential(context.Context, int, webauthn.Credential, string) error {
	return nil
}

func (s *passkeyRepositoryStub) UpdateCredential(context.Context, int, webauthn.Credential) error {
	return nil
}

func (s *passkeyRepositoryStub) DeleteCredential(_ context.Context, userID int, credentialID []byte) error {
	s.deletedUser = userID
	s.deleted = append([]byte(nil), credentialID...)
	return nil
}

func (s *passkeyRepositoryStub) SaveCeremony(_ context.Context, sessionID, ceremonyType string, userID *int, data webauthn.SessionData) error {
	s.ceremonies[sessionID] = data
	s.types[sessionID] = ceremonyType
	s.userIDs[sessionID] = userID
	return nil
}

func (s *passkeyRepositoryStub) ConsumeCeremony(_ context.Context, sessionID, ceremonyType string, userID *int) (webauthn.SessionData, error) {
	data, ok := s.ceremonies[sessionID]
	if !ok {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	delete(s.ceremonies, sessionID)
	if s.types[sessionID] != ceremonyType {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	if userID != nil && (s.userIDs[sessionID] == nil || *s.userIDs[sessionID] != *userID) {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	return data, nil
}

func TestPasskeyRegistrationOptionsRequireAuthenticatedUser(t *testing.T) {
	handler := newTestPasskeyHandler(t, newPasskeyRepositoryStub())
	request := httptest.NewRequest(http.MethodPost, "/api/auth/passkeys/registration/options", nil)
	response := httptest.NewRecorder()

	newPasskeyTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestPasskeyRegistrationOptionsCreateDiscoverableCredential(t *testing.T) {
	repository := newPasskeyRepositoryStub()
	handler := newTestPasskeyHandler(t, repository)
	request := authenticatedPasskeyRequest(http.MethodPost, "/api/auth/passkeys/registration/options", "")
	response := httptest.NewRecorder()

	newPasskeyTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	var body struct {
		SessionID string `json:"sessionId"`
		PublicKey struct {
			RP struct {
				ID string `json:"id"`
			} `json:"rp"`
			AuthenticatorSelection struct {
				ResidentKey      string `json:"residentKey"`
				RequireResident  bool   `json:"requireResidentKey"`
				UserVerification string `json:"userVerification"`
			} `json:"authenticatorSelection"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode options: %v", err)
	}
	if body.SessionID == "" || body.PublicKey.RP.ID != "localhost" {
		t.Fatalf("unexpected options: %+v", body)
	}
	if body.PublicKey.AuthenticatorSelection.ResidentKey != "required" ||
		!body.PublicKey.AuthenticatorSelection.RequireResident ||
		body.PublicKey.AuthenticatorSelection.UserVerification != "required" {
		t.Fatalf("registration options do not require a discoverable, user-verified credential: %+v", body.PublicKey.AuthenticatorSelection)
	}
	if repository.types[body.SessionID] != registrationCeremony || repository.userIDs[body.SessionID] == nil || *repository.userIDs[body.SessionID] != 7 {
		t.Fatal("registration ceremony was not saved for the authenticated account")
	}
}

func TestPasskeyRegistrationVerifyConsumesSessionBeforeVerification(t *testing.T) {
	repository := newPasskeyRepositoryStub()
	_ = repository.SaveCeremony(
		context.Background(),
		"session",
		registrationCeremony,
		intPointer(7),
		webauthn.SessionData{Challenge: "challenge", Expires: time.Now().Add(time.Minute)},
	)
	handler := newTestPasskeyHandler(t, repository)
	request := authenticatedPasskeyRequest(
		http.MethodPost,
		"/api/auth/passkeys/registration/verify",
		`{"sessionId":"session","credential":{"id":"AQ","rawId":"AQ","type":"public-key","response":{"clientDataJSON":"AQ","attestationObject":"AQ"}}}`,
	)
	response := httptest.NewRecorder()

	newPasskeyTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusBadRequest, response.Body)
	}
	if _, ok := repository.ceremonies["session"]; ok {
		t.Fatal("registration ceremony was not consumed")
	}
}

func TestPasskeyLoginOptionsAreDiscoverable(t *testing.T) {
	repository := newPasskeyRepositoryStub()
	handler := newTestPasskeyHandler(t, repository)
	request := httptest.NewRequest(http.MethodPost, "/api/auth/passkeys/authentication/options", nil)
	response := httptest.NewRecorder()

	newPasskeyTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	var body struct {
		SessionID string `json:"sessionId"`
		PublicKey struct {
			Challenge        string `json:"challenge"`
			AllowCredentials []any  `json:"allowCredentials"`
			UserVerification string `json:"userVerification"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode options: %v", err)
	}
	if body.SessionID == "" || body.PublicKey.Challenge == "" || len(body.PublicKey.AllowCredentials) != 0 {
		t.Fatalf("unexpected discoverable login options: %+v", body)
	}
	if body.PublicKey.UserVerification != "required" || repository.types[body.SessionID] != loginCeremony || repository.userIDs[body.SessionID] != nil {
		t.Fatalf("unexpected login ceremony state: %+v", body)
	}
}

func TestPasskeyEndpointsReturnUnavailableWhenDisabled(t *testing.T) {
	handler, err := NewPasskeyHandler(nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/auth/passkeys/authentication/options", nil)
	response := httptest.NewRecorder()

	newPasskeyTestMux(handler).ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestPasskeyManagementListsAndDeletesOnlyAuthenticatedUserCredentials(t *testing.T) {
	repository := newPasskeyRepositoryStub()
	repository.credentials = []PasskeyRecord{{
		UserID:     7,
		Credential: webauthn.Credential{ID: []byte{1, 2}},
		Label:      "Laptop",
	}}
	handler := newTestPasskeyHandler(t, repository)
	mux := newPasskeyTestMux(handler)

	listResponse := httptest.NewRecorder()
	mux.ServeHTTP(listResponse, authenticatedPasskeyRequest(http.MethodGet, "/api/auth/passkeys/credentials", ""))
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body: %s", listResponse.Code, http.StatusOK, listResponse.Body)
	}
	var credentials []PasskeyOutputBody
	if err := json.Unmarshal(listResponse.Body.Bytes(), &credentials); err != nil {
		t.Fatalf("decode credential list: %v", err)
	}
	if len(credentials) != 1 || credentials[0].ID != "AQI" || credentials[0].Label != "Laptop" {
		t.Fatalf("unexpected credential list: %+v", credentials)
	}

	deleteResponse := httptest.NewRecorder()
	mux.ServeHTTP(deleteResponse, authenticatedPasskeyRequest(http.MethodDelete, "/api/auth/passkeys/credentials/AQI", ""))
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d; body: %s", deleteResponse.Code, http.StatusNoContent, deleteResponse.Body)
	}
	if repository.deletedUser != 7 || string(repository.deleted) != string([]byte{1, 2}) {
		t.Fatalf("deleted credential user=%d id=%v", repository.deletedUser, repository.deleted)
	}
}

func TestPasskeyRegistrationOptionsRejectInvalidConfiguration(t *testing.T) {
	_, err := NewPasskeyHandler(nil, nil, nil, &webauthn.Config{RPID: "localhost"})
	if err == nil {
		t.Fatal("NewPasskeyHandler accepted incomplete WebAuthn configuration")
	}
}

func TestPasskeyCORSAllowsConfiguredFrontendOriginOnly(t *testing.T) {
	handler := CORS([]string{"http://localhost:3000"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	allowedRequest := httptest.NewRequest(http.MethodOptions, "/api/auth/passkeys/authentication/options", nil)
	allowedRequest.Header.Set("Origin", "http://localhost:3000")
	allowed := httptest.NewRecorder()
	handler.ServeHTTP(allowed, allowedRequest)
	if allowed.Code != http.StatusNoContent || allowed.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("allowed origin response = %d, headers %v", allowed.Code, allowed.Header())
	}

	blockedRequest := httptest.NewRequest(http.MethodOptions, "/api/auth/passkeys/authentication/options", nil)
	blockedRequest.Header.Set("Origin", "https://attacker.example")
	blocked := httptest.NewRecorder()
	handler.ServeHTTP(blocked, blockedRequest)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("blocked origin status = %d, want %d", blocked.Code, http.StatusForbidden)
	}
}

func TestWebAuthnConfigFromEnv(t *testing.T) {
	t.Setenv("WEBAUTHN_RP_ID", "localhost")
	t.Setenv("WEBAUTHN_RP_NAME", "HMS")
	t.Setenv("WEBAUTHN_ALLOWED_ORIGINS", "http://localhost:3000, http://localhost:3000")
	config, origins, err := WebAuthnConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if config == nil || config.RPID != "localhost" || len(origins) != 1 || origins[0] != "http://localhost:3000" {
		t.Fatalf("unexpected WebAuthn config: %+v, origins=%v", config, origins)
	}

	t.Setenv("WEBAUTHN_ALLOWED_ORIGINS", "")
	if _, _, err := WebAuthnConfigFromEnv(); err == nil {
		t.Fatal("incomplete WebAuthn environment was accepted")
	}
}

func TestPasskeyCeremonyRejectsDifferentUserAndConsumesSession(t *testing.T) {
	repository := newPasskeyRepositoryStub()
	repository.ceremonies["session"] = webauthn.SessionData{Challenge: "challenge", Expires: time.Now().Add(time.Minute)}
	registeredUserID := 7
	requestingUserID := 8
	repository.userIDs["session"] = &registeredUserID
	repository.types["session"] = registrationCeremony

	_, err := repository.ConsumeCeremony(context.Background(), "session", registrationCeremony, &requestingUserID)
	if !errors.Is(err, ErrCeremonyExpired) {
		t.Fatalf("ConsumeCeremony error = %v, want invalid ceremony", err)
	}
	if _, ok := repository.ceremonies["session"]; ok {
		t.Fatal("invalid passkey ceremony was not consumed")
	}
}

func TestCredentialFromEntityRestoresSpringCredentialFields(t *testing.T) {
	wantID := []byte{1, 2, 3}
	wantPublicKey := []byte{4, 5, 6}
	rawAuthData := make([]byte, 37)
	rawAuthData[32] = byte(protocol.FlagUserPresent | protocol.FlagUserVerified | protocol.FlagBackupEligible | protocol.FlagBackupState)
	wantAttestation, err := webauthncbor.Marshal(map[string]any{
		"fmt":      "none",
		"authData": rawAuthData,
		"attStmt":  map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	record, err := credentialFromEntity("AQID", wantPublicKey, 12, wantAttestation)
	if err != nil {
		t.Fatal(err)
	}
	if string(record.ID) != string(wantID) ||
		string(record.PublicKey) != string(wantPublicKey) ||
		record.Authenticator.SignCount != 12 ||
		string(record.Attestation.Object) != string(wantAttestation) ||
		!record.Flags.UserPresent ||
		!record.Flags.UserVerified ||
		!record.Flags.BackupEligible ||
		!record.Flags.BackupState {
		t.Fatalf("unexpected credential mapping: %+v", record)
	}
}

func newTestPasskeyHandler(t *testing.T, repository PasskeyRepository) *PasskeyHandler {
	t.Helper()
	handler, err := NewPasskeyHandler(
		passkeyUsersStub{
			principal: Principal{ID: 7, Username: "alice", Role: RoleGeneral},
		},
		repository,
		&tokenIssuerStub{},
		&webauthn.Config{RPID: "localhost", RPDisplayName: "HMS", RPOrigins: []string{"http://localhost:3000"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func newPasskeyTestMux(handler *PasskeyHandler) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterPasskeyRoutes(humago.New(mux, huma.DefaultConfig("Test API", "1.0.0")), handler)
	return mux
}

func authenticatedPasskeyRequest(method, path, body string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	ctx := context.WithValue(request.Context(), principalContextKey{}, Principal{
		ID:       7,
		Username: "alice",
		Role:     RoleGeneral,
	})
	return request.WithContext(ctx)
}

func intPointer(value int) *int {
	return &value
}
