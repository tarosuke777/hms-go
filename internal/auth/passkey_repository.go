package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

var (
	ErrPasskeyNotFound  = errors.New("passkey not found")
	ErrCeremonyExpired  = errors.New("passkey ceremony expired or invalid")
	ErrCredentialExists = errors.New("passkey credential already exists")
)

type PasskeyRecord struct {
	UserID     int
	Credential webauthn.Credential
	Label      string
}

type PasskeyRepository interface {
	ListCredentials(ctx context.Context, userID int) ([]PasskeyRecord, error)
	FindCredential(ctx context.Context, credentialID []byte) (PasskeyRecord, error)
	SaveCredential(ctx context.Context, userID int, credential webauthn.Credential, label string) error
	UpdateCredential(ctx context.Context, userID int, credential webauthn.Credential) error
	DeleteCredential(ctx context.Context, userID int, credentialID []byte) error
	SaveCeremony(ctx context.Context, sessionID, ceremonyType string, userID *int, data webauthn.SessionData) error
	ConsumeCeremony(ctx context.Context, sessionID, ceremonyType string, userID *int) (webauthn.SessionData, error)
}

type SQLPasskeyRepository struct {
	db *sql.DB
}

func NewSQLPasskeyRepository(db *sql.DB) *SQLPasskeyRepository {
	return &SQLPasskeyRepository{db: db}
}

func (r *SQLPasskeyRepository) ListCredentials(ctx context.Context, userID int) ([]PasskeyRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id, credential_id, public_key, `+"`count`"+`, COALESCE(label, ''), attestation_object
		FROM webauthn_credentials
		WHERE user_id = ?
		ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list passkey credentials: %w", err)
	}
	defer rows.Close()

	credentials := make([]PasskeyRecord, 0)
	for rows.Next() {
		var record PasskeyRecord
		var credentialID string
		var publicKey, attestationObject []byte
		var count int64
		if err := rows.Scan(
			&record.UserID,
			&credentialID,
			&publicKey,
			&count,
			&record.Label,
			&attestationObject,
		); err != nil {
			return nil, fmt.Errorf("scan passkey credential: %w", err)
		}
		record.Credential, err = credentialFromEntity(credentialID, publicKey, count, attestationObject)
		if err != nil {
			return nil, fmt.Errorf("decode passkey credential: %w", err)
		}
		credentials = append(credentials, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate passkey credentials: %w", err)
	}
	return credentials, nil
}

func (r *SQLPasskeyRepository) FindCredential(ctx context.Context, credentialID []byte) (PasskeyRecord, error) {
	var record PasskeyRecord
	var encodedID string
	var publicKey, attestationObject []byte
	var count int64
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, credential_id, public_key, `+"`count`"+`, COALESCE(label, ''), attestation_object
		FROM webauthn_credentials
		WHERE BINARY credential_id = BINARY ?`, base64.RawURLEncoding.EncodeToString(credentialID)).Scan(
		&record.UserID,
		&encodedID,
		&publicKey,
		&count,
		&record.Label,
		&attestationObject,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PasskeyRecord{}, ErrPasskeyNotFound
	}
	if err != nil {
		return PasskeyRecord{}, fmt.Errorf("find passkey credential: %w", err)
	}
	record.Credential, err = credentialFromEntity(encodedID, publicKey, count, attestationObject)
	if err != nil {
		return PasskeyRecord{}, fmt.Errorf("decode passkey credential: %w", err)
	}
	return record, nil
}

func (r *SQLPasskeyRepository) SaveCredential(ctx context.Context, userID int, credential webauthn.Credential, label string) error {
	if len(credential.ID) == 0 || len(credential.PublicKey) == 0 || len(credential.Attestation.Object) == 0 {
		return errors.New("passkey credential is missing stored WebAuthn data")
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO webauthn_credentials
			(user_id, credential_id, public_key, `+"`count`"+`, label, attestation_object)
		VALUES (?, ?, ?, ?, ?, ?)`,
		userID,
		base64.RawURLEncoding.EncodeToString(credential.ID),
		credential.PublicKey,
		int64(credential.Authenticator.SignCount),
		label,
		credential.Attestation.Object,
	)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return ErrCredentialExists
		}
		return fmt.Errorf("save passkey credential: %w", err)
	}
	return nil
}

func (r *SQLPasskeyRepository) UpdateCredential(ctx context.Context, userID int, credential webauthn.Credential) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE webauthn_credentials
		SET `+"`count`"+` = ?
		WHERE BINARY credential_id = BINARY ? AND user_id = ?`,
		int64(credential.Authenticator.SignCount),
		base64.RawURLEncoding.EncodeToString(credential.ID),
		userID,
	)
	if err != nil {
		return fmt.Errorf("update passkey credential: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read updated passkey credential count: %w", err)
	}
	if affected == 0 {
		var exists int
		err := r.db.QueryRowContext(ctx, `
			SELECT 1
			FROM webauthn_credentials
			WHERE BINARY credential_id = BINARY ? AND user_id = ?`,
			base64.RawURLEncoding.EncodeToString(credential.ID), userID,
		).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrPasskeyNotFound
		}
		if err != nil {
			return fmt.Errorf("check passkey credential after update: %w", err)
		}
	}
	return nil
}

func (r *SQLPasskeyRepository) DeleteCredential(ctx context.Context, userID int, credentialID []byte) error {
	result, err := r.db.ExecContext(ctx, `
		DELETE FROM webauthn_credentials
		WHERE BINARY credential_id = BINARY ? AND user_id = ?`,
		base64.RawURLEncoding.EncodeToString(credentialID), userID)
	if err != nil {
		return fmt.Errorf("delete passkey credential: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted passkey credential count: %w", err)
	}
	if affected == 0 {
		return ErrPasskeyNotFound
	}
	return nil
}

func (r *SQLPasskeyRepository) SaveCeremony(ctx context.Context, sessionID, ceremonyType string, userID *int, data webauthn.SessionData) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode passkey ceremony: %w", err)
	}
	expiresAt := data.Expires
	if expiresAt.IsZero() {
		expiresAt = time.Now().Add(5 * time.Minute)
	}
	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM webauthn_sessions
		WHERE expires_at <= CURRENT_TIMESTAMP(6)`); err != nil {
		return fmt.Errorf("delete expired passkey ceremonies: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO webauthn_sessions (session_id_hash, user_id, ceremony_type, session_data, expires_at)
		VALUES (?, ?, ?, ?, ?)`, ceremonyHash(sessionID), userID, ceremonyType, encoded, expiresAt)
	if err != nil {
		return fmt.Errorf("save passkey ceremony: %w", err)
	}
	return nil
}

func (r *SQLPasskeyRepository) ConsumeCeremony(ctx context.Context, sessionID, ceremonyType string, userID *int) (webauthn.SessionData, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return webauthn.SessionData{}, fmt.Errorf("begin passkey ceremony: %w", err)
	}
	defer tx.Rollback()

	var storedUserID sql.NullInt64
	var storedType string
	var encoded []byte
	var expiresAt time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, ceremony_type, session_data, expires_at
		FROM webauthn_sessions
		WHERE session_id_hash = ?
		FOR UPDATE`, ceremonyHash(sessionID)).Scan(
		&storedUserID, &storedType, &encoded, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	if err != nil {
		return webauthn.SessionData{}, fmt.Errorf("load passkey ceremony: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM webauthn_sessions
		WHERE session_id_hash = ?`, ceremonyHash(sessionID)); err != nil {
		return webauthn.SessionData{}, fmt.Errorf("consume passkey ceremony: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return webauthn.SessionData{}, fmt.Errorf("commit passkey ceremony: %w", err)
	}

	if time.Now().After(expiresAt) || storedType != ceremonyType {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	if userID != nil && (!storedUserID.Valid || int(storedUserID.Int64) != *userID) {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	var data webauthn.SessionData
	if err := json.Unmarshal(encoded, &data); err != nil {
		return webauthn.SessionData{}, fmt.Errorf("decode passkey ceremony: %w", err)
	}
	return data, nil
}

func ceremonyHash(sessionID string) []byte {
	sum := sha256.Sum256([]byte(sessionID))
	return sum[:]
}

func credentialFromEntity(credentialID string, publicKey []byte, count int64, attestationObject []byte) (webauthn.Credential, error) {
	id, err := base64.RawURLEncoding.DecodeString(credentialID)
	if err != nil {
		return webauthn.Credential{}, fmt.Errorf("decode credential ID: %w", err)
	}
	if count < 0 || uint64(count) > uint64(^uint32(0)) {
		return webauthn.Credential{}, fmt.Errorf("credential counter is outside the WebAuthn range: %d", count)
	}
	if len(id) == 0 || len(publicKey) == 0 {
		return webauthn.Credential{}, errors.New("credential ID or public key is empty")
	}
	var attestation protocol.AttestationObject
	if err := attestation.UnmarshalCBOR(attestationObject); err != nil {
		return webauthn.Credential{}, fmt.Errorf("decode attestation object: %w", err)
	}
	if err := attestation.AuthData.Unmarshal(attestation.RawAuthData); err != nil {
		return webauthn.Credential{}, fmt.Errorf("decode attestation authenticator data: %w", err)
	}
	return webauthn.Credential{
		ID:        id,
		PublicKey: publicKey,
		Flags:     webauthn.NewCredentialFlags(attestation.AuthData.Flags),
		Authenticator: webauthn.Authenticator{
			SignCount: uint32(count),
		},
		Attestation: webauthn.CredentialAttestation{
			Object: attestationObject,
		},
	}, nil
}
