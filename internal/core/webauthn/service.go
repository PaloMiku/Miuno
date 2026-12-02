/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package webauthn holds the challenges and the credentials of the accounts.
//
// The upstream backend uses the package @simplewebauthn/server, which reads
// the data of the authenticator and checks the signature of the credential.
// This port reads the same data and checks the same signatures with the
// standard library of Go, so that the build keeps its dependencies small.
package webauthn

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The errors of the verification.
//
// The upstream backend raises them as identifiable errors, and the route of
// the sign in translates them into errors of their own.
var (
	// ErrChallengeNotFound reports that the challenge is not there.
	ErrChallengeNotFound = errors.New("webauthn: the challenge is not there")
	// ErrNoSuchCredential reports that the credential is not there.
	ErrNoSuchCredential = errors.New("webauthn: no such credential")
	// ErrVerificationFailed reports that the answer is not a valid one.
	ErrVerificationFailed = errors.New("webauthn: the verification failed")
	// ErrNotVerified reports that the answer is well made, but the signature
	// of it is not the one of the credential.
	//
	// The upstream backend tells this apart from a failure of the
	// verification, and it answers the two in two different ways.
	ErrNotVerified = errors.New("webauthn: the answer is not verified")
	// ErrRegistrationChallengeNotFound reports that the challenge of a
	// registration is not there.
	ErrRegistrationChallengeNotFound = errors.New("webauthn: the challenge of the registration is not there")
	// ErrRegistrationFailed reports that the answer of the browser is not a
	// valid one.
	ErrRegistrationFailed = errors.New("webauthn: the registration failed")
)

// challengeLife is the life of a challenge.
//
// The upstream backend keeps the challenges in Redis for ninety seconds.
const challengeLife = 90 * time.Second

// legacyPublicKeyLength is the length of the key of a credential of the old
// form.
//
// The upstream backend keeps the keys of the credentials that were made
// before the WebAuthn of the browser was in the form of a curve without its
// head, and it turns them into the form of COSE when it reads them.
const legacyPublicKeyLength = 65

// contextPattern matches the context of a challenge.
//
// The upstream backend names the context of a challenge with a random UUID of
// the version four, and it refuses the contexts that are not one. It reads the
// UUIDs without caring about the case of the letters.
var contextPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// challenges holds the challenges of the instance.
//
// The upstream backend keeps them in Redis, so that the instances of the
// instance share them. This build keeps them in process, which holds as long
// as the instance runs.
var challenges = newChallengeStore()

// challengeStore holds the challenges that the instance asked for.
type challengeStore struct {
	mu    sync.Mutex
	items map[string]challenge
}

// challenge is one challenge of the instance.
type challenge struct {
	// value is the challenge itself.
	value string
	// expires is the moment the challenge ends.
	expires time.Time
}

// newChallengeStore returns an empty store.
func newChallengeStore() *challengeStore {
	return &challengeStore{items: map[string]challenge{}}
}

// Put keeps a challenge for a while.
func (s *challengeStore) Put(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items[key] = challenge{value: value, expires: time.Now().Add(challengeLife)}
}

// Take reads a challenge and throws it away.
//
// The upstream backend reads the challenges with the command GETDEL of Redis,
// so that a challenge is only good once.
func (s *challengeStore) Take(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[key]
	if !ok {
		return "", false
	}
	delete(s.items, key)

	if time.Now().After(item.expires) {
		return "", false
	}
	return item.value, true
}

// Service holds the challenges of the instance and the credentials of the
// accounts.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// RelyingParty names the instance that the credentials belong to.
//
// The rules are the ones of the upstream WebAuthnService.getRelyingParty.
type RelyingParty struct {
	// Origin is the address of the instance.
	Origin string
	// RPID is the identifier of the instance.
	RPID string
	// RPName is the name of the instance.
	RPName string
	// RPIcon is the icon of the instance.
	RPIcon string
}

// RelyingParty reads the names of the instance.
func (s *Service) RelyingParty(ctx context.Context) (RelyingParty, error) {
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return RelyingParty{}, err
	}

	party := RelyingParty{
		Origin: s.cfg.URL,
		RPID:   Hostname(s.cfg.URL, s.cfg.Host),
		RPName: s.cfg.Host,
	}
	if settings.Name != nil && *settings.Name != "" {
		party.RPName = *settings.Name
	}
	if settings.IconURL != nil {
		party.RPIcon = *settings.IconURL
	}
	return party, nil
}

// SecurityKey is a row of the table of the security keys.
//
// The upstream backend keeps the credentials of the accounts in it.
type SecurityKey struct {
	// ID is the identifier of the credential.
	ID string
	// UserID is the account the credential belongs to.
	UserID string
	// PublicKey is the public key of the credential, in the form of COSE.
	PublicKey []byte
	// Counter is the counter of the last signature of the credential.
	Counter int64
	// Transports names the ways the credential is reached.
	Transports []string
}

// InitiateSignInWithPasskey asks the browser for a credential.
//
// The rules are the ones of the upstream WebAuthnService.initiateSignInWithPasskeyAuthentication:
// the challenge is random and it lives for ninety seconds, and no credential
// is named, because the browser picks the one of the account.
func (s *Service) InitiateSignInWithPasskey(ctx context.Context) (map[string]any, string, error) {
	party, err := s.RelyingParty(ctx)
	if err != nil {
		return nil, "", err
	}

	raw, err := randomBytes(32)
	if err != nil {
		return nil, "", err
	}
	challenge := base64.RawURLEncoding.EncodeToString(raw)

	contextID, err := newUUID()
	if err != nil {
		return nil, "", err
	}

	challenges.Put("passkey:"+contextID, challenge)

	options := map[string]any{
		"challenge":        challenge,
		"timeout":          60000,
		"rpId":             party.RPID,
		"userVerification": "preferred",
	}

	return options, contextID, nil
}

// VerifySignInWithPasskey checks the answer of the browser and returns the
// account the credential belongs to.
//
// The rules are the ones of the upstream WebAuthnService.verifySignInWithPasskeyAuthentication:
// the challenge is read once, the credential has to be known, and the counter
// of the credential is written back.
func (s *Service) VerifySignInWithPasskey(ctx context.Context, contextID string, assertion Assertion) (string, error) {
	challenge, ok := challenges.Take("passkey:" + contextID)
	if !ok {
		return "", ErrChallengeNotFound
	}

	credential, err := s.FindCredential(ctx, assertion.ID)
	if err != nil {
		return "", err
	}
	if credential == nil {
		return "", ErrNoSuchCredential
	}

	party, err := s.RelyingParty(ctx)
	if err != nil {
		return "", err
	}

	result, err := Verify(assertion, Options{
		ExpectedChallenge:       challenge,
		ExpectedOrigin:          party.Origin,
		ExpectedRPID:            party.RPID,
		Credential:              Credential{ID: credential.ID, PublicKey: credential.PublicKey, Counter: credential.Counter, Transports: credential.Transports},
		RequireUserVerification: true,
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrVerificationFailed, err)
	}
	if !result.Verified {
		return "", ErrNotVerified
	}

	if err := s.writeCredential(ctx, credential.ID, result); err != nil {
		return "", err
	}

	return credential.UserID, nil
}

// FindCredential returns the credential with the given identifier.
//
// It returns nil when there is no such credential.
func (s *Service) FindCredential(ctx context.Context, id string) (*SecurityKey, error) {
	if id == "" {
		return nil, nil
	}

	row, err := s.queries.UserSecurityKeyOf(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("webauthn: look up the credential: %w", err)
	}
	key := &SecurityKey{
		ID:         row.ID,
		UserID:     row.UserID,
		Counter:    row.Counter,
		Transports: row.Transports,
	}
	raw := row.PublicKey

	decoded, err := decodeBase64URL(raw)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the key of the credential is not a base64url: %w", err)
	}
	key.PublicKey = decoded

	if err := s.migratePublicKey(ctx, key); err != nil {
		return nil, err
	}

	return key, nil
}

// migratePublicKey turns the key of a credential of the old form into the
// form of COSE.
//
// The upstream backend keeps the keys of the credentials that were made
// before the WebAuthn of the browser was in the form of a curve without its
// head, and it turns them into the form of COSE when it reads them.
func (s *Service) migratePublicKey(ctx context.Context, key *SecurityKey) error {
	if key.Counter != 0 || len(key.PublicKey) != legacyPublicKeyLength {
		return nil
	}
	if key.PublicKey[0] != 0x04 {
		return nil
	}

	half := (len(key.PublicKey) - 1) / 2
	encoded, err := coseEncode(map[int64]cborValue{
		1:  {kind: cborUnsigned, number: coseKeyTypeEC2},
		3:  {kind: cborNegative, number: coseAlgES256},
		-1: {kind: cborUnsigned, number: coseCurveP256},
		-2: {kind: cborBytes, bytes: key.PublicKey[1 : half+1]},
		-3: {kind: cborBytes, bytes: key.PublicKey[half+1:]},
	})
	if err != nil {
		return fmt.Errorf("webauthn: turn the key of the credential into the form of COSE: %w", err)
	}

	raw := base64.RawURLEncoding.EncodeToString(encoded)
	err = s.queries.UserSecurityKeyWriteKey(ctx, sqlc.UserSecurityKeyWriteKeyParams{
		ID:        key.ID,
		PublicKey: raw,
	})
	if err != nil {
		return fmt.Errorf("webauthn: write the key of the credential: %w", err)
	}

	decoded, err := decodeBase64URL(raw)
	if err != nil {
		return fmt.Errorf("webauthn: the key of the credential is not a base64url: %w", err)
	}
	key.PublicKey = decoded

	return nil
}

// writeCredential writes the counter of the credential back.
//
// The upstream backend writes the moment of the last use of the credential and
// the counter of it, the way the port does it.
func (s *Service) writeCredential(ctx context.Context, id string, result *Result) error {
	err := s.queries.UserSecurityKeyWriteCounter(ctx, sqlc.UserSecurityKeyWriteCounterParams{
		ID:                   id,
		Counter:              result.NewCounter,
		CredentialDeviceType: &result.CredentialDeviceType,
		CredentialBackedUp:   &result.CredentialBackedUp,
	})
	if err != nil {
		return fmt.Errorf("webauthn: write the credential: %w", err)
	}
	return nil
}

// ValidContext reports whether the context of a challenge is one.
//
// The upstream backend refuses the contexts that are not a random UUID of the
// version four.
func ValidContext(contextID string) bool {
	return contextPattern.MatchString(contextID)
}

// SecurityKeys returns the credentials of an account.
//
// The upstream backend keeps them in the table of the security keys, and it
// names the credentials that the account already has, so that the browser does
// not offer them again.
func (s *Service) SecurityKeys(ctx context.Context, userID string) ([]SecurityKey, error) {
	rows, err := s.queries.UserSecurityKeyList(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("webauthn: look up the credentials: %w", err)
	}

	var keys []SecurityKey
	for _, row := range rows {
		decoded, err := decodeBase64URL(row.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("webauthn: the key of the credential is not a base64url: %w", err)
		}
		keys = append(keys, SecurityKey{
			ID:         row.ID,
			UserID:     row.UserID,
			PublicKey:  decoded,
			Counter:    row.Counter,
			Transports: row.Transports,
		})
	}

	return keys, nil
}

// InitiateRegistration asks the browser for a credential of an account.
//
// The rules are the ones of the upstream WebAuthnService.initiateRegistration:
// the challenge is random and it lives for ninety seconds, the credentials
// that the account already has are named, so that the browser does not offer
// them again, and the browser has to keep the credential in the device.
func (s *Service) InitiateRegistration(ctx context.Context, userID, username, displayName string) (map[string]any, error) {
	party, err := s.RelyingParty(ctx)
	if err != nil {
		return nil, err
	}

	raw, err := randomBytes(32)
	if err != nil {
		return nil, err
	}
	challenge := base64.RawURLEncoding.EncodeToString(raw)

	challenges.Put("registration:"+userID, challenge)

	keys, err := s.SecurityKeys(ctx, userID)
	if err != nil {
		return nil, err
	}

	exclude := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		entry := map[string]any{
			"id":   key.ID,
			"type": "public-key",
		}
		if len(key.Transports) > 0 {
			entry["transports"] = key.Transports
		}
		exclude = append(exclude, entry)
	}

	parameters := make([]map[string]any, 0, len(supportedAlgorithms))
	for _, algorithm := range supportedAlgorithms {
		parameters = append(parameters, map[string]any{
			"alg":  algorithm,
			"type": "public-key",
		})
	}

	return map[string]any{
		"challenge": challenge,
		"rp": map[string]any{
			"name": party.RPName,
			"id":   party.RPID,
		},
		"user": map[string]any{
			"id":          base64.RawURLEncoding.EncodeToString([]byte(userID)),
			"name":        username,
			"displayName": displayName,
		},
		"pubKeyCredParams":   parameters,
		"timeout":            60000,
		"attestation":        attestationFormatNone,
		"excludeCredentials": exclude,
		"authenticatorSelection": map[string]any{
			"residentKey":        "required",
			"requireResidentKey": true,
			"userVerification":   "preferred",
		},
		"extensions": map[string]any{
			"credProps": true,
		},
		"hints": []any{},
	}, nil
}

// VerifyRegistration checks the answer of the browser and returns the
// credential of it.
//
// The rules are the ones of the upstream WebAuthnService.verifyRegistration:
// the challenge is read once, the proof of the credential has to be a valid
// one, and the credential is not written before that.
func (s *Service) VerifyRegistration(ctx context.Context, userID string, registration Registration) (*RegistrationResult, error) {
	challenge, ok := challenges.Take("registration:" + userID)
	if !ok {
		return nil, ErrRegistrationChallengeNotFound
	}

	party, err := s.RelyingParty(ctx)
	if err != nil {
		return nil, err
	}

	result, err := VerifyRegistration(registration, RegistrationOptions{
		ExpectedChallenge:   challenge,
		ExpectedOrigin:      party.Origin,
		ExpectedRPID:        party.RPID,
		SupportedAlgorithms: supportedAlgorithms,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRegistrationFailed, err)
	}

	return result, nil
}

// WriteSecurityKey writes a credential of an account.
//
// The rules are the ones of the upstream i/2fa/key-done endpoint: the
// identifier of the credential is the one that the browser sent, and the key
// of it is written in the form of COSE.
func (s *Service) WriteSecurityKey(ctx context.Context, userID, name string, result *RegistrationResult) error {
	encoded := base64.RawURLEncoding.EncodeToString(result.PublicKey)

	err := s.queries.UserSecurityKeyCreate(ctx, sqlc.UserSecurityKeyCreateParams{
		ID:                   result.CredentialID,
		UserID:               userID,
		PublicKey:            encoded,
		Name:                 name,
		Counter:              result.Counter,
		CredentialDeviceType: &result.CredentialDeviceType,
		CredentialBackedUp:   &result.CredentialBackedUp,
		Transports:           result.Transports,
	})
	if err != nil {
		return fmt.Errorf("webauthn: write the credential: %w", err)
	}
	return nil
}

// InitiateAuthentication asks the browser for a credential of an account that
// is known.
//
// The rules are the ones of the upstream WebAuthnService.initiateAuthentication:
// the challenge is random and it lives for ninety seconds, and the credentials
// of the account are named, so that the browser offers them.
func (s *Service) InitiateAuthentication(ctx context.Context, userID string) (map[string]any, error) {
	party, err := s.RelyingParty(ctx)
	if err != nil {
		return nil, err
	}

	keys, err := s.SecurityKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errors.New("webauthn: the account holds no credential")
	}

	raw, err := randomBytes(32)
	if err != nil {
		return nil, err
	}
	challenge := base64.RawURLEncoding.EncodeToString(raw)

	challenges.Put("authentication:"+userID, challenge)

	allow := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		entry := map[string]any{
			"id":   key.ID,
			"type": "public-key",
		}
		if len(key.Transports) > 0 {
			entry["transports"] = key.Transports
		}
		allow = append(allow, entry)
	}

	return map[string]any{
		"challenge":        challenge,
		"timeout":          60000,
		"rpId":             party.RPID,
		"userVerification": "preferred",
		"allowCredentials": allow,
	}, nil
}

// VerifyAuthentication checks the answer of the browser for an account that is
// known.
//
// The rules are the ones of the upstream WebAuthnService.verifyAuthentication:
// the challenge is read once, the credential has to be one of the account, and
// the counter of the credential is written back.
func (s *Service) VerifyAuthentication(ctx context.Context, userID string, assertion Assertion) (bool, error) {
	challenge, ok := challenges.Take("authentication:" + userID)
	if !ok {
		return false, ErrChallengeNotFound
	}

	credential, err := s.findCredentialOfAccount(ctx, userID, assertion.ID)
	if err != nil {
		return false, err
	}
	if credential == nil {
		return false, ErrNoSuchCredential
	}

	party, err := s.RelyingParty(ctx)
	if err != nil {
		return false, err
	}

	result, err := Verify(assertion, Options{
		ExpectedChallenge:       challenge,
		ExpectedOrigin:          party.Origin,
		ExpectedRPID:            party.RPID,
		Credential:              Credential{ID: credential.ID, PublicKey: credential.PublicKey, Counter: credential.Counter, Transports: credential.Transports},
		RequireUserVerification: true,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrVerificationFailed, err)
	}
	if !result.Verified {
		return false, nil
	}

	if err := s.writeCredential(ctx, credential.ID, result); err != nil {
		return false, err
	}

	return true, nil
}

// findCredentialOfAccount returns the credential with the given identifier
// that belongs to the account.
//
// It returns nil when the account holds no such credential.
func (s *Service) findCredentialOfAccount(ctx context.Context, userID, id string) (*SecurityKey, error) {
	if id == "" {
		return nil, nil
	}

	row, err := s.queries.UserSecurityKeyOfAccount(ctx, sqlc.UserSecurityKeyOfAccountParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("webauthn: look up the credential: %w", err)
	}
	key := &SecurityKey{
		ID:         row.ID,
		UserID:     row.UserID,
		Counter:    row.Counter,
		Transports: row.Transports,
	}
	raw := row.PublicKey

	decoded, err := decodeBase64URL(raw)
	if err != nil {
		return nil, fmt.Errorf("webauthn: the key of the credential is not a base64url: %w", err)
	}
	key.PublicKey = decoded

	if err := s.migratePublicKey(ctx, key); err != nil {
		return nil, err
	}

	return key, nil
}

// Hostname returns the host of an address.
//
// The upstream backend names the identifier of the instance after the host of
// its address.
func Hostname(rawURL, fallback string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" {
		return fallback
	}
	return parsed.Hostname()
}

// randomBytes reads random bytes.
func randomBytes(length int) ([]byte, error) {
	raw := make([]byte, length)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("webauthn: read the random bytes: %w", err)
	}
	return raw, nil
}

// newUUID returns a random UUID of the version four.
//
// The upstream backend names the context of a challenge with one.
func newUUID() (string, error) {
	raw, err := randomBytes(16)
	if err != nil {
		return "", err
	}

	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}
