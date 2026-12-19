package auth

import (
	"errors"
	"os"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

func WebAuthnConfigFromEnv() (*webauthn.Config, []string, error) {
	rpID := strings.TrimSpace(os.Getenv("WEBAUTHN_RP_ID"))
	rpName := strings.TrimSpace(os.Getenv("WEBAUTHN_RP_NAME"))
	originValues := strings.TrimSpace(os.Getenv("WEBAUTHN_ALLOWED_ORIGINS"))
	if rpID == "" && rpName == "" && originValues == "" {
		return nil, nil, nil
	}
	if rpID == "" || rpName == "" || originValues == "" {
		return nil, nil, errors.New("WEBAUTHN_RP_ID, WEBAUTHN_RP_NAME, and WEBAUTHN_ALLOWED_ORIGINS must all be configured")
	}
	origins := make([]string, 0)
	seenOrigins := make(map[string]struct{})
	for _, value := range strings.Split(originValues, ",") {
		origin := strings.TrimSpace(value)
		if origin == "" {
			continue
		}
		if _, exists := seenOrigins[origin]; exists {
			continue
		}
		seenOrigins[origin] = struct{}{}
		origins = append(origins, origin)
	}
	if len(origins) == 0 {
		return nil, nil, errors.New("WEBAUTHN_ALLOWED_ORIGINS must contain at least one origin")
	}
	requireResidentKey := true
	config := &webauthn.Config{
		RPID:          rpID,
		RPDisplayName: rpName,
		RPOrigins:     origins,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: &requireResidentKey,
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		},
	}
	return config, origins, nil
}

func validateWebAuthnConfig(config *webauthn.Config) error {
	if config == nil {
		return nil
	}
	if strings.TrimSpace(config.RPID) == "" || strings.TrimSpace(config.RPDisplayName) == "" || len(config.RPOrigins) == 0 {
		return errors.New("RP ID, RP name, and at least one allowed origin are required")
	}
	return nil
}
