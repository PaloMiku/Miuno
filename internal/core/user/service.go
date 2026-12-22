/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package user implements the user domain of the backend.
//
// The upstream implementation is spread over the SignupService, the
// SigninService and the UserEntityService
// (packages/backend/src/core and packages/backend/src/server/api). This
// package keeps the same behaviour, minus the parts that only exist for
// federation.
package user

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/captcha"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/hashtag"
	"github.com/PaloMiku/miuno/internal/core/keypair"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/webauthn"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/keyword"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/notificationstore"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/secure"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The reasons a sign in attempt can fail.
var (
	// ErrNoSuchUser is returned when no account has the given username.
	ErrNoSuchUser = errors.New("user: no such user")
	// ErrSuspended is returned when the account is suspended.
	ErrSuspended = errors.New("user: the account is suspended")
	// ErrWrongPassword is returned when the password does not match.
	ErrWrongPassword = errors.New("user: the password does not match")
	// ErrWrongToken is returned when the one time password does not match.
	ErrWrongToken = errors.New("user: the one time password does not match")
	// ErrWrongPasskey is returned when the credential of the account does
	// not prove that the caller holds it.
	ErrWrongPasskey = errors.New("user: the credential does not prove that the caller holds it")
)

// The reasons a signup attempt can fail.
//
// The names are the ones the upstream implementation puts into the message
// of the error it throws.
var (
	// ErrInvalidUsername is returned for a malformed username.
	ErrInvalidUsername = errors.New("INVALID_USERNAME")
	// ErrInvalidPassword is returned for a malformed password.
	ErrInvalidPassword = errors.New("INVALID_PASSWORD")
	// ErrDuplicatedUsername is returned when the username is taken.
	ErrDuplicatedUsername = errors.New("DUPLICATED_USERNAME")
	// ErrUsedUsername is returned when the username may not be used.
	ErrUsedUsername = errors.New("USED_USERNAME")
)

// Service provides the operations of the user domain.
type Service struct {
	queries  *sqlc.Queries
	pool     *db.Pool
	cfg      *config.Config
	hashtags *hashtag.Service
	// notifications holds the notifications of the accounts, so that the
	// account may count the ones it has not read.
	notifications *notificationstore.Store

	// pagePacker renders the page a profile pins. The page package owns the
	// pages and this package may not import it, because the moderation log
	// of the pages reads the accounts, so the composition root hands the
	// renderer in.
	pagePacker PagePacker

	// chatUnread tells whether the account holds an unread chat
	// conversation. The chat package owns the markers, and this package may
	// not import it, so the composition root hands the reader in.
	chatUnread func(userID string) bool

	// deliverer delivers the activities of the pins of the accounts to the
	// instances of the other networks.
	deliverer Deliverer
	// captchas asks the provider of the captcha of the instance whether the
	// answer of a client is a good one. It holds no state of its own, so one
	// service serves the whole process.
	captchas *captcha.Service
}

// ServiceOption configures a Service at construction.
type ServiceOption func(*Service)

// PagePacker renders the page a profile pins.
//
// The packed user is the author of the page in the light form, which the
// caller has packed already, so that the page does not pack the account
// again. A nil page packer leaves the pinned page of a profile empty.
type PagePacker interface {
	PackPinned(ctx context.Context, pageID string, me *sqlc.User, packedUser any) (any, error)
}

// WithPagePacker makes the profiles render the page they pin through the
// given packer.
//
// A nil packer is ignored, and a profile shows no pinned page.
func WithPagePacker(p PagePacker) ServiceOption {
	return func(s *Service) {
		if p != nil {
			s.pagePacker = p
		}
	}
}

// WithChatUnread makes the profiles count the unread chat conversations of
// the account through the given reader.
//
// A nil reader leaves the count empty, which is the count of an instance
// without chat.
func WithChatUnread(unread func(userID string) bool) ServiceOption {
	return func(s *Service) {
		s.chatUnread = unread
	}
}

// WithDeliverer makes the accounts deliver their activities through the
// given deliverer.
//
// A nil deliverer is ignored, and the accounts deliver nothing.
func WithDeliverer(d Deliverer) ServiceOption {
	return func(s *Service) {
		if d != nil {
			s.deliverer = d
		}
	}
}

// WithCaptchas makes the accounts ask the given service of the captcha.
//
// A nil service is ignored, and the accounts ask the provider of the captcha
// through a service of their own.
func WithCaptchas(s *captcha.Service) ServiceOption {
	return func(svc *Service) {
		if s != nil {
			svc.captchas = s
		}
	}
}

// NewService returns a Service that reads from the given pool and queries.
//
// The configuration holds the public address of the instance, which the
// packed form of a user refers to.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, opts ...ServiceOption) *Service {
	maxCount := 0
	if cfg != nil {
		maxCount = cfg.PerUserNotificationsMaxCount
	}

	s := &Service{
		queries:       queries,
		pool:          pool,
		cfg:           cfg,
		hashtags:      hashtag.NewService(pool, queries, cfg),
		notifications: notificationstore.NewStore(pool, maxCount),
		captchas:      captcha.NewService(),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// URIOf returns the address of an account of this instance.
//
// The rules are the ones of the genLocalUserUri of the upstream backend: the
// address of an account is the address of the instance with the identifier of
// the account at the end of it.
func (s *Service) URIOf(userID string) string {
	return s.cfg.URL + "/users/" + userID
}

// IDOfURI reads the identifier of an account out of its address.
//
// It reports false when the address is not the address of an account of this
// instance.
func (s *Service) IDOfURI(address string) (string, bool) {
	prefix := s.cfg.URL + "/users/"
	if !strings.HasPrefix(address, prefix) {
		return "", false
	}

	id := strings.TrimPrefix(address, prefix)
	if id == "" || strings.Contains(id, "/") {
		return "", false
	}

	return id, true
}

// FindByID returns the user with the given identifier.
//
// It returns nil when no such user exists.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.User, error) {
	user, err := s.queries.UserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the user: %w", err)
	}
	return &user, nil
}

// MovedTo returns the address of the account the account moved to.
//
// It returns nil when the account did not move.
func (s *Service) MovedTo(ctx context.Context, userID string) (*string, error) {
	moved, err := s.queries.UserMovedTo(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the account the account moved to: %w", err)
	}
	return moved, nil
}

// FindByUsername returns the local user with the given username.
//
// The lookup ignores the case of the username, the way the upstream
// implementation does.
//
// Another instance may hold an account of the same name, so the lookup is the
// one of the accounts of this instance: the name alone does not name an
// account of the federation.
func (s *Service) FindByUsername(ctx context.Context, username string) (*sqlc.User, error) {
	user, err := s.queries.UserOfUsernameLowerLocal(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the user: %w", err)
	}
	return &user, nil
}

// FindByUsernameAndHost returns the account with the given name that lives
// on the given instance.
//
// A nil host names an account of this instance, because the accounts of this
// instance hold no host.
//
// The rules are the ones of the upstream usersRepository.findOneBy of the
// page of an account, which looks the account up by its name and by the
// instance of it.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (s *Service) FindByUsernameAndHost(ctx context.Context, username string, host *string) (*sqlc.User, error) {
	var (
		account sqlc.User
		err     error
	)
	if host == nil {
		account, err = s.queries.UserOfUsernameLowerLocal(ctx, username)
	} else {
		account, err = s.queries.UserOfUsernameLowerHost(ctx, sqlc.UserOfUsernameLowerHostParams{
			Username: username,
			Host:     host,
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the account by its name and its instance: %w", err)
	}
	return &account, nil
}

// FindByIDs returns the users with the given identifiers.
//
// The result holds one entry per requested identifier that exists, in the
// order the identifiers were given.
func (s *Service) FindByIDs(ctx context.Context, ids []string) ([]*sqlc.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := s.queries.UsersOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("user: look up the users: %w", err)
	}

	found := make(map[string]*sqlc.User, len(rows))
	for i := range rows {
		found[rows[i].ID] = &rows[i]
	}

	out := make([]*sqlc.User, 0, len(ids))
	for _, id := range ids {
		if user, ok := found[id]; ok {
			out = append(out, user)
		}
	}
	return out, nil
}

// Profile returns the profile of a user.
//
// It returns nil when the profile does not exist.
func (s *Service) Profile(ctx context.Context, userID string) (*sqlc.UserProfile, error) {
	profile, err := s.queries.UserProfileOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the profile: %w", err)
	}
	return &profile, nil
}

// RecordLogin remembers that the user signed in today.
//
// The upstream backend stores the days a user signed in on, so that the
// frontend may show how long the user has been a member.
func (s *Service) RecordLogin(ctx context.Context, userID string, day time.Time) error {
	date := fmt.Sprintf("%d/%d/%d", day.Year(), int(day.Month()), day.Day())

	if err := s.queries.UserLoginRecord(ctx, sqlc.UserLoginRecordParams{
		Date:   date,
		UserID: userID,
	}); err != nil {
		return fmt.Errorf("user: record the login: %w", err)
	}
	return nil
}

// SignupOptions describes a signup.
type SignupOptions struct {
	// Username is the username of the new account.
	Username string
	// Password is the plain password of the new account.
	//
	// It is nil when the client does not send one. The upstream
	// implementation creates an account without a password in that case,
	// which can only be signed in to with a captcha.
	Password *string
	// PasswordHash is the bcrypt hash of the password of the new account.
	//
	// The upstream implementation uses it for the signup that waits for a
	// mail, because it hashes the password when it makes the pending
	// account and keeps the hash until the client answers with the code of
	// the mail. A hash and a plain password are never used at the same time.
	PasswordHash *string
	// IgnorePreservedUsernames lets the account use a name that the instance
	// keeps for itself.
	//
	// The upstream implementation uses it for the account that the
	// administration makes, because the administrator may use any name.
	IgnorePreservedUsernames bool
}

// CheckUsername refuses a name that no account may use.
//
// The rules are the ones of the upstream SignupApiService, which refuses a name
// that an account uses, a name that an account used before and a name that the
// instance keeps for itself.
//
// The upstream backend makes these checks when a signup waits for a mail, so
// that the name is refused before the mail goes out.
func (s *Service) CheckUsername(ctx context.Context, opts SignupOptions) error {
	if !ValidateLocalUsername(opts.Username) {
		return ErrInvalidUsername
	}

	usernameLower := strings.ToLower(opts.Username)

	taken, err := s.usernameTaken(ctx, usernameLower)
	if err != nil {
		return err
	}
	if taken {
		return ErrDuplicatedUsername
	}

	used, err := s.usernameUsed(ctx, usernameLower)
	if err != nil {
		return err
	}
	if used {
		return ErrUsedUsername
	}

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return err
	}

	// The first account of an instance may use any name, the ones after it
	// have to obey the preserved usernames and the prohibited words.
	if instance.RootUserID != nil && !opts.IgnorePreservedUsernames {
		if containsFold(instance.PreservedUsernames, usernameLower) {
			return ErrUsedUsername
		}
		if keyword.Included(usernameLower, instance.ProhibitedWordsForNameOfUser) {
			return ErrUsedUsername
		}
	}

	return nil
}

// Signup creates a local account.
//
// It returns the new account and the native application token of the account.
//
// The upstream implementation creates an RSA key pair for the account as
// well, and the port does the same, because the federation signs its
// requests with that key: an account without a key cannot sign anything,
// and the instances of the other networks cannot verify what it sends.
//
// Source: packages/backend/src/core/SignupService.ts
func (s *Service) Signup(ctx context.Context, opts SignupOptions) (*sqlc.User, string, error) {
	if err := s.CheckUsername(ctx, opts); err != nil {
		return nil, "", err
	}

	var hash *string
	switch {
	case opts.PasswordHash != nil:
		hash = opts.PasswordHash
	case opts.Password != nil:
		if !ValidatePassword(*opts.Password) {
			return nil, "", ErrInvalidPassword
		}
		sum, err := passwd.Hash(*opts.Password)
		if err != nil {
			return nil, "", fmt.Errorf("user: hash the password: %w", err)
		}
		hash = &sum
	}

	secret, err := secure.Lower(16)
	if err != nil {
		return nil, "", fmt.Errorf("user: generate the token: %w", err)
	}

	usernameLower := strings.ToLower(opts.Username)

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, "", err
	}

	id := mid.AID(time.Now())

	// The account signs the requests of the federation with the key pair of
	// it, and the instances of the other networks verify the signature with
	// the public half of it.
	//
	// The upstream backend generates the key pair before the transaction, and
	// it writes both halves of it into the table of the key pairs of the
	// accounts.
	//
	// Source: packages/backend/src/core/SignupService.ts
	pair, err := keypair.Generate()
	if err != nil {
		return nil, "", fmt.Errorf("user: generate the key pair of the account: %w", err)
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		// The username of a local user cannot be protected by a unique
		// index, because the host of a local user is null and null is
		// distinct from null. The advisory lock serialises the concurrent
		// signups of the same username.
		if err := q.SignupLockUsername(ctx, "signup:username:"+usernameLower); err != nil {
			return fmt.Errorf("user: lock the username: %w", err)
		}

		exists, err := q.LocalUsernameTaken(ctx, usernameLower)
		if err != nil {
			return fmt.Errorf("user: check the username: %w", err)
		}
		if exists {
			return ErrDuplicatedUsername
		}

		if err := q.SignupUserCreate(ctx, sqlc.SignupUserCreateParams{
			ID:            id,
			Username:      opts.Username,
			UsernameLower: usernameLower,
			Token:         &secret,
		}); err != nil {
			return fmt.Errorf("user: insert the user: %w", err)
		}

		if err := q.SignupKeypairCreate(ctx, sqlc.SignupKeypairCreateParams{
			UserID:     id,
			PublicKey:  pair.PublicKeyPEM,
			PrivateKey: pair.PrivateKeyPEM,
		}); err != nil {
			return fmt.Errorf("user: insert the key pair of the account: %w", err)
		}

		if err := q.SignupProfileCreate(ctx, sqlc.SignupProfileCreateParams{
			UserID:   id,
			Password: hash,
		}); err != nil {
			return fmt.Errorf("user: insert the profile: %w", err)
		}

		if err := q.SignupUsedUsernameCreate(ctx, usernameLower); err != nil {
			return fmt.Errorf("user: insert the used username: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, "", err
	}

	// The charts of the instance count the account.
	//
	// The account is one of this instance, so it counts towards the counters
	// of the local accounts.
	//
	// The account is written whatever happens here, so a failure of the chart
	// is a notice in the log rather than an answer to the caller: a client
	// that was told the sign up failed signs up again, and the account of the
	// first one is left behind with no way to sign in to it.
	if err := chart.UsersUpdated(ctx, s.pool, &sqlc.User{ID: id}, true); err != nil {
		slog.Default().Warn("a step after the sign up failed", "step", "count the account in the charts", "error", err)
	}

	// The first account of the instance becomes its root user.
	if instance.RootUserID == nil {
		if err := s.queries.UserRootSet(ctx, &id); err != nil {
			return nil, "", fmt.Errorf("user: set the root user: %w", err)
		}
		// The metadata read above may have cached a missing root user.
		meta.Forget()
	}

	account, err := s.FindByID(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if account == nil {
		return nil, "", errors.New("user: the new account disappeared")
	}

	return account, secret, nil
}

// EnsureKeypairs gives a key pair to every account of the instance that
// holds none.
//
// The port skipped the creation of the key pairs of the accounts while the
// federation was out of the port, and every account that was made in that
// time holds no key. Such an account cannot sign the requests of the
// federation, so the instances of the other networks cannot verify what it
// sends, and the delivery of its notes fails.
//
// The accounts of the other instances hold no key pair either, because the
// table of the key pairs holds the accounts of this instance only.
//
// Source: packages/backend/src/core/SignupService.ts
func (s *Service) EnsureKeypairs(ctx context.Context) (int, error) {
	ids, err := s.queries.UsersWithoutKeypair(ctx)
	if err != nil {
		return 0, fmt.Errorf("user: read the accounts that hold no key pair: %w", err)
	}

	for _, id := range ids {
		pair, err := keypair.Generate()
		if err != nil {
			return 0, fmt.Errorf("user: generate the key pair of the account: %w", err)
		}
		if err := s.queries.UserKeypairCreateIfAbsent(ctx, sqlc.UserKeypairCreateIfAbsentParams{
			UserID:     id,
			PublicKey:  pair.PublicKeyPEM,
			PrivateKey: pair.PrivateKeyPEM,
		}); err != nil {
			return 0, fmt.Errorf("user: insert the key pair of the account: %w", err)
		}
	}

	return len(ids), nil
}

// SigninRequest is a sign in attempt.
type SigninRequest struct {
	// Username is the username of the account.
	Username string
	// Password is the plain password. It is nil when the client only asks
	// which step comes next.
	Password *string
	// Token is the one time password of the account.
	Token *string
	// Credential is the answer of the browser to a request of a credential of
	// the account. It is nil when the client does not send one.
	Credential *webauthn.Assertion
	// Captcha holds the answers of the client to the captcha of the instance.
	Captcha captcha.Answers
	// RemoteAddr is the address of the caller.
	RemoteAddr string
	// Header holds the headers of the request.
	Header http.Header
}

// SigninOutcome describes the result of a sign in attempt.
type SigninOutcome struct {
	// Finished reports whether the sign in succeeded.
	Finished bool
	// Next names the step the client has to complete next. It is one of
	// `password`, `captcha`, `totp` and `passkey`.
	Next string
	// AuthRequest holds the request of a credential, when the next step is the
	// one of a passkey.
	AuthRequest map[string]any
	// ID is the identifier of the account.
	ID string
	// Token is the native application token of the account.
	Token string
}

// Signin authenticates an account.
//
// The flow mirrors the one of the upstream SigninApiService: a client that
// does not send a password is told which step comes next, a client that
// sends a password of an account with two factor authentication is told to
// send the one time password as well.
func (s *Service) Signin(ctx context.Context, req SigninRequest) (*SigninOutcome, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	captchaSettings := captcha.SettingsOf(instance)
	captchaEnabled := captchaSettings.Enabled()

	// An instance that asks a captcha answers the step query without looking
	// up the account, so a caller that names no password cannot tell whether
	// an account exists before it passes the captcha.
	if req.Password == nil && captchaEnabled {
		return &SigninOutcome{Next: "captcha"}, nil
	}

	// A request that carries a password passes the captcha before the account
	// is looked up and before the password or the second factor is checked.
	// The check covers every account, including the ones whose second factor
	// comes in a later step.
	if req.Password != nil {
		if err := s.captchas.Verify(ctx, captchaSettings, req.Captcha); err != nil {
			return nil, err
		}
	}

	account, err := s.FindByUsername(ctx, req.Username)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, ErrNoSuchUser
	}
	if account.IsSuspended {
		return nil, ErrSuspended
	}

	profile, err := s.Profile(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, ErrNoSuchUser
	}

	securityKeys, err := s.hasSecurityKeys(ctx, account.ID)
	if err != nil {
		return nil, err
	}

	if req.Password == nil {
		if profile.TwoFactorEnabled {
			return &SigninOutcome{Next: "password"}, nil
		}
		return &SigninOutcome{Next: "captcha"}, nil
	}

	same := profile.Password != nil && passwd.Verify(*profile.Password, *req.Password)

	// The hash of the account was made with a cost that is weaker than the one
	// this port writes now, and the account has just proved that it knows the
	// password. The hash is rewritten now, while the plain password is at hand
	// and the account is signing in.
	//
	// The rewrite is a hardening of the table, not a part of the sign in: a
	// failure of it leaves the old hash in place, which is the hash that was
	// working a moment ago, and the account is let in anyway. Failing the sign
	// in because the table could not be written would be a worse outcome than
	// the one the rewrite was meant to prevent.
	if same {
		s.upgradePasswordHash(ctx, account.ID, *profile.Password, *req.Password)
	}

	if !profile.TwoFactorEnabled {
		if same {
			return s.finishSignin(ctx, account, req)
		}
		return nil, s.failSignin(ctx, account, req, ErrWrongPassword)
	}

	if req.Token != nil {
		if !same {
			return nil, s.failSignin(ctx, account, req, ErrWrongPassword)
		}
		if err := s.verifyTwoFactor(ctx, profile, *req.Token); err != nil {
			return nil, s.failSignin(ctx, account, req, ErrWrongToken)
		}
		return s.finishSignin(ctx, account, req)
	}

	// The browser answers a request of a credential of the account.
	if req.Credential != nil {
		if !same && !profile.UsePasswordLessLogin {
			return nil, s.failSignin(ctx, account, req, ErrWrongPassword)
		}
		authorized, err := webauthn.NewService(s.pool, s.queries, s.cfg).
			VerifyAuthentication(ctx, account.ID, *req.Credential)
		if err != nil {
			return nil, s.failSignin(ctx, account, req, ErrWrongPasskey)
		}
		if !authorized {
			return nil, s.failSignin(ctx, account, req, ErrWrongPasskey)
		}
		return s.finishSignin(ctx, account, req)
	}

	// The account has a security key, so the client has to authenticate with
	// it instead of the one time password.
	if securityKeys {
		if !same && !profile.UsePasswordLessLogin {
			return nil, s.failSignin(ctx, account, req, ErrWrongPassword)
		}
		request, err := webauthn.NewService(s.pool, s.queries, s.cfg).
			InitiateAuthentication(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		return &SigninOutcome{Next: "passkey", AuthRequest: request}, nil
	}

	if !same {
		return nil, s.failSignin(ctx, account, req, ErrWrongPassword)
	}
	return &SigninOutcome{Next: "totp"}, nil
}

// FinishSignin records a successful sign in and returns its outcome.
//
// The rules are the ones of the upstream SigninService.signin, which records
// the sign in of an account that was authenticated with a credential.
func (s *Service) FinishSignin(ctx context.Context, account *sqlc.User, req SigninRequest) (*SigninOutcome, error) {
	return s.finishSignin(ctx, account, req)
}

// FailSignin records a failed sign in.
//
// The rules are the ones of the upstream SigninService, which records the
// failed sign ins of an account in its history.
func (s *Service) FailSignin(ctx context.Context, account *sqlc.User, req SigninRequest) error {
	return s.recordSignin(ctx, account.ID, req, false)
}

// finishSignin records a successful sign in and returns its outcome.
func (s *Service) finishSignin(ctx context.Context, account *sqlc.User, req SigninRequest) (*SigninOutcome, error) {
	if err := s.recordSignin(ctx, account.ID, req, true); err != nil {
		return nil, err
	}

	token := ""
	if account.Token != nil {
		token = *account.Token
	}
	return &SigninOutcome{Finished: true, ID: account.ID, Token: token}, nil
}

// failSignin records a failed sign in and returns the reason.
func (s *Service) failSignin(ctx context.Context, account *sqlc.User, req SigninRequest, reason error) error {
	if err := s.recordSignin(ctx, account.ID, req, false); err != nil {
		return err
	}
	return reason
}

// upgradePasswordHash rewrites the hash of an account whose hash is weaker than
// the hash that this port writes now.
//
// The account has signed in with the password that the hash holds, so the plain
// password is known to be right and the hash of it may be written again. The
// hash is written only when the stored one is weaker than the current cost
// (`passwd.NeedsRehash`), so a sign in of an account that is already at the
// current cost costs one read of the cost and no write at all.
//
// A failure of the write is not a failure of the sign in: the account is
// signing in with a password that was just verified, and the old hash is the
// hash that was working a moment ago. The hash is raised the next time the
// account signs in.
//
// Source: the plan of the hardening of the architecture, stage B1
// (../docs/plan/04-architecture-hardening.md).
func (s *Service) upgradePasswordHash(ctx context.Context, userID, stored, plain string) {
	if !passwd.NeedsRehash(stored) {
		return
	}

	hash, err := passwd.Rehash(plain)
	if err != nil {
		return
	}

	if err := s.queries.UserPasswordSet(ctx, sqlc.UserPasswordSetParams{
		Password: &hash,
		UserID:   userID,
	}); err != nil {
		return
	}
}

// recordSignin appends a row to the sign in history.
//
// The upstream backend tells the account that it signed in, so that the
// frontend of the upstream project hears of the sign in.
func (s *Service) recordSignin(ctx context.Context, userID string, req SigninRequest, success bool) error {
	// The history of the sign ins is read by the account it belongs to, and
	// the headers of the requests that carry the credentials of the account
	// in them hold those credentials: the record keeps them out.
	sanitized := make(map[string][]string, len(req.Header))
	for name, values := range req.Header {
		switch strings.ToLower(name) {
		case "authorization", "cookie":
			continue
		}
		sanitized[name] = values
	}

	headers, err := json.Marshal(sanitized)
	if err != nil {
		headers = []byte("{}")
	}

	id := mid.AID(time.Now())

	if err := s.queries.SigninCreate(ctx, sqlc.SigninCreateParams{
		ID:      id,
		UserID:  userID,
		IP:      req.RemoteAddr,
		Headers: headers,
		Success: success,
	}); err != nil {
		return fmt.Errorf("user: record the signin: %w", err)
	}

	if success {
		publishSignin(userID, id, req, headers)
	}

	return nil
}

// publishSignin tells the connections of an account that it signed in.
//
// The rules are the ones of the upstream SigninService, which packs the sign
// in the way the upstream frontend expects it.
func publishSignin(userID, id string, req SigninRequest, headers []byte) {
	parsed := map[string]any{}
	if err := json.Unmarshal(headers, &parsed); err != nil {
		parsed = map[string]any{}
	}

	moment, err := mid.ParseAID(id)
	if err != nil {
		return
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: userID,
			Type:   stream.EventSignin,
			Body: map[string]any{
				"id":        id,
				"createdAt": isoString(moment),
				"ip":        req.RemoteAddr,
				"headers":   parsed,
				"success":   true,
			},
		},
	})
}

// RecordSignin appends a row to the sign in history of an account.
//
// The upstream backend records a sign in whenever an account signs in, no
// matter whether the sign in came with a password or with the code of a mail.
func (s *Service) RecordSignin(ctx context.Context, userID, remoteAddr string, header http.Header, success bool) error {
	return s.recordSignin(ctx, userID, SigninRequest{RemoteAddr: remoteAddr, Header: header}, success)
}

// verifyTwoFactor checks the one time password of an account.
//
// A backup code is consumed when it matches, the way the upstream
// implementation does.
func (s *Service) verifyTwoFactor(ctx context.Context, profile *sqlc.UserProfile, token string) error {
	return s.AuthenticateSecondFactor(ctx, profile, token)
}

// AuthenticateSecondFactor checks the token of the second factor of an
// account.
//
// The rules are the ones of the upstream implementation: a backup code is
// consumed when it matches, and a one time password is looked for in the
// secret of the account. A one time password that was already used is
// refused.
func (s *Service) AuthenticateSecondFactor(ctx context.Context, profile *sqlc.UserProfile, token string) error {
	for _, secret := range profile.TwoFactorBackupSecret {
		if subtle.ConstantTimeCompare([]byte(secret), []byte(token)) != 1 {
			continue
		}

		remaining := make([]string, 0, len(profile.TwoFactorBackupSecret))
		for _, other := range profile.TwoFactorBackupSecret {
			if other != secret {
				remaining = append(remaining, other)
			}
		}
		if err := s.queries.UserBackupSecretSet(ctx, sqlc.UserBackupSecretSetParams{
			Secret: remaining,
			UserID: profile.UserID,
		}); err != nil {
			return fmt.Errorf("user: consume the backup code: %w", err)
		}
		return nil
	}

	if profile.TwoFactorSecret == nil {
		return ErrWrongToken
	}
	if !VerifyTOTPOnce(profile.UserID, *profile.TwoFactorSecret, token, time.Now()) {
		return ErrWrongToken
	}
	return nil
}

// hasSecurityKeys reports whether the account has a security key.
func (s *Service) hasSecurityKeys(ctx context.Context, userID string) (bool, error) {
	count, err := s.queries.UserSecurityKeyCount(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("user: count the security keys: %w", err)
	}
	return count >= 1, nil
}

// usernameTaken reports whether an account uses the username.
func (s *Service) usernameTaken(ctx context.Context, usernameLower string) (bool, error) {
	exists, err := s.queries.LocalUsernameTaken(ctx, usernameLower)
	if err != nil {
		return false, fmt.Errorf("user: check the username: %w", err)
	}
	return exists, nil
}

// usernameUsed reports whether the username belongs to a deleted account.
func (s *Service) usernameUsed(ctx context.Context, usernameLower string) (bool, error) {
	exists, err := s.queries.UsernameUsed(ctx, usernameLower)
	if err != nil {
		return false, fmt.Errorf("user: check the used username: %w", err)
	}
	return exists, nil
}

// containsFold reports whether the list holds the value, ignoring the case.
func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}
