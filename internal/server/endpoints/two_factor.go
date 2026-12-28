/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/webauthn"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The identifiers of the errors of the endpoints of the second factor.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errID2FAIncorrectPasswordRegister      = "78d6c839-20c9-4c66-b90a-fc0542168b48"
	errID2FAIncorrectPasswordUnregister    = "7add0395-9901-4098-82f9-4f67af65f775"
	errID2FAIncorrectPasswordKeyDone       = "0d7ec6d2-e652-443e-a7bf-9ee9a0cd77b0"
	errID2FAIncorrectPasswordRegisterKey   = "38769596-efe2-4faf-9bec-abbb3f2cd9ba"
	errID2FAIncorrectPasswordRemoveKey     = "141c598d-a825-44c8-9173-cfb9d92be493"
	errID2FATwoFactorNotEnabledKeyDone     = "798d6847-b1ed-4f9c-b1f9-163c42655995"
	errID2FATwoFactorNotEnabledRegisterKey = "bf32b864-449b-47b8-974e-f9a5468546f1"
	errID2FAUserNotFoundRegisterKey        = "652f899f-66d4-490e-993e-6606c8ec04c3"
	errID2FANoSecurityKey                  = "f9c54d7f-d4c2-4d3c-9a8g-a70daac86512"
	errID2FANoSuchKey                      = "f9c5467f-d492-4d3c-9a8g-a70dacc86512"
	errID2FAAccessDenied                   = "1fb7cb09-d46a-4fff-b8df-057708cce513"
	errID2FARegistrationNoChallenge        = "7dbfb66c-9216-4e2b-9c27-cef2ac8efb84"
	errID2FARegistrationFailed             = "5c1446f8-8ca7-4d31-9f39-656afe9c5d87"
)

// twoFactorBackupCodeCount is the number of the backup codes that the
// upstream implementation hands out when the second factor is set up.
const twoFactorBackupCodeCount = 5

// i2FARegister starts the setup of the second factor of the account of the
// caller.
//
// The rules are the ones of the upstream i/2fa/register endpoint.
func i2FARegister(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The account has a second factor already, so the caller has to prove
	// that it holds it.
	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newTwoFactorError("Incorrect password.", "INCORRECT_PASSWORD", errID2FAIncorrectPasswordRegister)
	}

	secret, err := user.NewTOTPSecret()
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Queries.UserProfileTwoFactorTempSecretSet(ctx, sqlc.UserProfileTwoFactorTempSecretSetParams{
		Secret: secret,
		UserID: me.ID,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: remember the secret of the second factor: %w", err)
	}

	address := user.TOTPURL(secret, me.Username, req.Deps.Config.Host)

	raw, err := qrcode.Encode(address, qrcode.Medium, 256)
	if err != nil {
		return nil, err
	}

	image := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)

	return map[string]any{
		"qr":     image,
		"url":    address,
		"secret": secret,
		"label":  me.Username,
		"issuer": req.Deps.Config.Host,
	}, nil
}

// i2FADone finishes the setup of the second factor of the account of the
// caller.
//
// The rules are the ones of the upstream i/2fa/done endpoint.
func i2FADone(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	token, ok := req.Params.String("token")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The setup of the second factor has to have been started.
	if profile.TwoFactorTempSecret == nil {
		return nil, newTwoFactorError("二段階認証の設定が開始されていません", "NOT_VERIFIED", "")
	}

	// The token has to be the one of the secret that was handed out.
	if !user.VerifyTOTPOnce(me.ID, *profile.TwoFactorTempSecret, token, time.Now()) {
		return nil, newTwoFactorError("not verified", "NOT_VERIFIED", "")
	}

	backupCodes := make([]string, 0, twoFactorBackupCodeCount)
	for i := 0; i < twoFactorBackupCodeCount; i++ {
		code, err := user.NewTOTPSecret()
		if err != nil {
			return nil, err
		}
		backupCodes = append(backupCodes, code)
	}

	enabled, err := req.Deps.Queries.UserProfileTwoFactorEnable(ctx, sqlc.UserProfileTwoFactorEnableParams{
		Secret:       *profile.TwoFactorTempSecret,
		BackupSecret: backupCodes,
		UserID:       me.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("endpoints: enable the second factor: %w", err)
	}
	if enabled == 0 {
		return nil, newTwoFactorError("not verified", "NOT_VERIFIED", "")
	}

	if err := publishMeUpdated(ctx, req, me); err != nil {
		return nil, err
	}

	return map[string]any{
		"backupCodes": backupCodes,
	}, nil
}

// i2FAUnregister takes the second factor of the account of the caller away.
//
// The rules are the ones of the upstream i/2fa/unregister endpoint.
func i2FAUnregister(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newTwoFactorError("Incorrect password.", "INCORRECT_PASSWORD", errID2FAIncorrectPasswordUnregister)
	}

	if err := req.Deps.Queries.UserMfaUnset(ctx, me.ID); err != nil {
		return nil, fmt.Errorf("endpoints: disable the second factor: %w", err)
	}

	if err := publishMeUpdated(ctx, req, me); err != nil {
		return nil, err
	}

	return nil, nil
}

// i2FAPasswordLess turns the sign in without a password on and off.
//
// The rules are the ones of the upstream i/2fa/password-less endpoint.
func i2FAPasswordLess(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	value, ok := req.Params.Bool("value")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	if value {
		// The sign in without a password needs a security key.
		count, err := securityKeyCount(ctx, req, me.ID)
		if err != nil {
			return nil, err
		}

		if count == 0 {
			if err := req.Deps.Queries.UserPasswordLessLoginOff(ctx, me.ID); err != nil {
				return nil, fmt.Errorf("endpoints: turn the sign in without a password off: %w", err)
			}

			return nil, newTwoFactorError("No security key.", "NO_SECURITY_KEY", errID2FANoSecurityKey)
		}
	}

	if err := req.Deps.Queries.UserPasswordLessLoginSet(ctx, sqlc.UserPasswordLessLoginSetParams{
		Value:  value,
		UserID: me.ID,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: turn the sign in without a password on: %w", err)
	}

	if err := publishMeUpdated(ctx, req, me); err != nil {
		return nil, err
	}

	return nil, nil
}

// i2FARemoveKey takes a security key of the account of the caller away.
//
// The rules are the ones of the upstream i/2fa/remove-key endpoint.
func i2FARemoveKey(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	credentialID, ok := req.Params.String("credentialId")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newTwoFactorError("Incorrect password.", "INCORRECT_PASSWORD", errID2FAIncorrectPasswordRemoveKey)
	}

	// Only the keys of the account of the caller are taken away.
	if err := req.Deps.Queries.UserSecurityKeyDelete(ctx, sqlc.UserSecurityKeyDeleteParams{
		UserID: me.ID,
		ID:     credentialID,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: take the security key away: %w", err)
	}

	// The sign in without a password is turned off when the last key of the
	// account is gone.
	count, err := securityKeyCount(ctx, req, me.ID)
	if err != nil {
		return nil, err
	}

	if count == 0 {
		if err := req.Deps.Queries.UserPasswordLessLoginOff(ctx, me.ID); err != nil {
			return nil, fmt.Errorf("endpoints: turn the sign in without a password off: %w", err)
		}
	}

	if err := publishMeUpdated(ctx, req, me); err != nil {
		return nil, err
	}

	return nil, nil
}

// i2FAUpdateKey renames a security key of the account of the caller.
//
// The rules are the ones of the upstream i/2fa/update-key endpoint.
func i2FAUpdateKey(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, ok := req.Params.String("name")
	if !ok || name == "" || len(name) > 30 {
		return nil, apierr.NewInvalidParam()
	}

	credentialID, ok := req.Params.String("credentialId")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	key, err := req.Deps.Queries.UserSecurityKeyOf(ctx, credentialID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newTwoFactorError("No such key.", "NO_SUCH_KEY", errID2FANoSuchKey)
	}
	if err != nil {
		return nil, fmt.Errorf("endpoints: look up the security key: %w", err)
	}

	if key.UserID != me.ID {
		return nil, newTwoFactorError("You do not have edit privilege of this key.", "ACCESS_DENIED", errID2FAAccessDenied)
	}

	if err := req.Deps.Queries.UserSecurityKeyRename(ctx, sqlc.UserSecurityKeyRenameParams{
		ID:   credentialID,
		Name: name,
	}); err != nil {
		return nil, fmt.Errorf("endpoints: rename the security key: %w", err)
	}

	if err := publishMeUpdated(ctx, req, me); err != nil {
		return nil, err
	}

	return nil, nil
}

// i2FARegisterKey starts the setup of a security key of the account of the
// caller.
//
// The rules are the ones of the upstream i/2fa/register-key endpoint: the
// account has to prove its password and its second factor, the second factor
// has to be on already, and the answer holds the options of a request of a
// credential.
func i2FARegisterKey(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, newTwoFactorError("User not found.", "USER_NOT_FOUND", errID2FAUserNotFoundRegisterKey)
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The account has a second factor already, so the caller has to prove
	// that it holds it.
	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newTwoFactorError("Incorrect password.", "INCORRECT_PASSWORD", errID2FAIncorrectPasswordRegisterKey)
	}

	// A security key is only a second factor of an account that already has
	// one.
	if !profile.TwoFactorEnabled {
		return nil, newTwoFactorError("2fa not enabled.", "TWO_FACTOR_NOT_ENABLED", errID2FATwoFactorNotEnabledRegisterKey)
	}

	displayName := ""
	if me.Name != nil {
		displayName = *me.Name
	}

	options, err := req.Deps.WebAuthns.
		InitiateRegistration(ctx, me.ID, me.Username, displayName)
	if err != nil {
		return nil, err
	}

	return options, nil
}

// i2FAKeyDone finishes the setup of a security key of the account of the
// caller.
//
// The rules are the ones of the upstream i/2fa/key-done endpoint: the account
// has to prove its password and its second factor, the answer of the browser
// has to be a valid proof of a credential, and the credential is written with
// the name that the caller gave it.
func i2FAKeyDone(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	profile, err := service.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewNoSuchUser()
	}

	password, ok := req.Params.String("password")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The account has a second factor already, so the caller has to prove
	// that it holds it.
	if profile.TwoFactorEnabled {
		if err := authenticateSecondFactor(ctx, req, profile); err != nil {
			return nil, err
		}
	}

	if !passwd.Verify(profileHash(profile), password) {
		return nil, newTwoFactorError("Incorrect password.", "INCORRECT_PASSWORD", errID2FAIncorrectPasswordKeyDone)
	}

	// A security key is only a second factor of an account that already has
	// one.
	if !profile.TwoFactorEnabled {
		return nil, newTwoFactorError("2fa not enabled.", "TWO_FACTOR_NOT_ENABLED", errID2FATwoFactorNotEnabledKeyDone)
	}

	name, ok := req.Params.String("name")
	if !ok || name == "" {
		return nil, apierr.NewInvalidParam()
	}

	raw, present := req.Params["credential"]
	if !present || raw == nil {
		return nil, apierr.NewInvalidParam()
	}
	registration, err := passkeyRegistration(raw)
	if err != nil {
		return nil, apierr.NewInvalidParam()
	}

	keys := req.Deps.WebAuthns

	result, err := keys.VerifyRegistration(ctx, me.ID, registration)
	if err != nil {
		if errors.Is(err, webauthn.ErrRegistrationChallengeNotFound) {
			return nil, newTwoFactorError("challenge not found", "CHALLENGE_NOT_FOUND", errID2FARegistrationNoChallenge)
		}
		return nil, newTwoFactorError("verification failed", "VERIFICATION_FAILED", errID2FARegistrationFailed)
	}

	if err := keys.WriteSecurityKey(ctx, me.ID, name, result); err != nil {
		return nil, err
	}

	if err := publishMeUpdated(ctx, req, me); err != nil {
		return nil, err
	}

	return map[string]any{
		"id":   result.CredentialID,
		"name": name,
	}, nil
}

// passkeyRegistration reads the answer of the browser to a request of a
// credential.
//
// The rules are the ones of the upstream RegistrationResponseJSON, which the
// browser sends to the instance.
func passkeyRegistration(raw any) (webauthn.Registration, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return webauthn.Registration{}, err
	}

	var registration webauthn.Registration
	if err := json.Unmarshal(encoded, &registration); err != nil {
		return webauthn.Registration{}, err
	}
	if registration.ID == "" {
		return webauthn.Registration{}, errors.New("endpoints: the answer of the browser holds no credential")
	}
	return registration, nil
}

// authenticateSecondFactor checks the token of the second factor of an
// account.
//
// The rules are the ones of the upstream i/2fa endpoints: a backup code is
// consumed when it matches, and a one time password is looked for in the
// secret of the account.
func authenticateSecondFactor(ctx context.Context, req *api.Request, profile *sqlc.UserProfile) error {
	token, ok := req.Params.String("token")
	if !ok || token == "" {
		return newTwoFactorError("authentication failed", "AUTHENTICATION_FAILED", "")
	}

	service := req.Deps.Users

	if err := service.AuthenticateSecondFactor(ctx, profile, token); err != nil {
		if errors.Is(err, user.ErrWrongToken) {
			return newTwoFactorError("authentication failed", "AUTHENTICATION_FAILED", "")
		}
		return err
	}

	return nil
}

// securityKeyCount returns the number of the security keys of an account.
func securityKeyCount(ctx context.Context, req *api.Request, userID string) (int, error) {
	count, err := req.Deps.Queries.UserSecurityKeyCount(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("endpoints: count the security keys: %w", err)
	}

	return int(count), nil
}

// profileHash returns the hash of the password of an account.
//
// The upstream implementation compares the password with the hash of the
// profile, and an account without a hash never matches.
func profileHash(profile *sqlc.UserProfile) string {
	if profile.Password == nil {
		return ""
	}

	return *profile.Password
}

// publishMeUpdated tells the account that it changed.
//
// The rules are the ones of the upstream i/2fa endpoints.
func publishMeUpdated(ctx context.Context, req *api.Request, me *sqlc.User) error {
	service := req.Deps.Users

	packed, err := service.Pack(ctx, me, user.PackOptions{
		Schema:         user.SchemaMeDetailed,
		IncludeSecrets: true,
		Me:             me,
	})
	if err != nil {
		return err
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: me.ID,
			Type:   "meUpdated",
			Body:   packed,
		},
	})

	return nil
}

// newTwoFactorError renders an error of the endpoints of the second factor.
func newTwoFactorError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
