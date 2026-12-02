/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package app reads and writes the applications of the instance and the
// authorization sessions that belong to them.
//
// The rules are the ones of the upstream AppEntityService and
// AuthSessionEntityService
// (packages/backend/src/core/entities/AppEntityService.ts and
// packages/backend/src/core/entities/AuthSessionEntityService.ts), together
// with the ones of the endpoints of the applications
// (packages/backend/src/server/api/endpoints/app and
// packages/backend/src/server/api/endpoints/auth).
package apps

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/secure"
)

// secretLength is the number of the characters of the secret of an
// application.
//
// The rules are the ones of the upstream app/create endpoint.
const secretLength = 32

// tokenLength is the number of the characters of the token of an access token.
//
// The rules are the ones of the upstream auth/accept endpoint.
const tokenLength = 32

// permissionPattern matches the permissions of the old style.
//
// The rules are the ones of the upstream app/create endpoint, which rewrites
// "notes/read" into "read:notes" for the sake of the old clients.
var permissionPattern = regexp.MustCompile(`^(.+)(\/|-)(read|write)$`)

// Service reads and writes the applications of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{pool: pool, queries: queries, cfg: cfg}
}

// CreateOptions holds the values of a new application.
type CreateOptions struct {
	// Name is the name of the application.
	Name string
	// Description is the description of the application.
	Description string
	// Permission lists the permissions the application holds.
	Permission []string
	// CallbackURL is the address the application is called back at.
	CallbackURL *string
}

// Create records a new application.
//
// The rules are the ones of the upstream app/create endpoint: the secret of
// the application is drawn here, and the permissions of the old style are
// rewritten.
func (s *Service) Create(ctx context.Context, owner *sqlc.User, opts CreateOptions) (*sqlc.App, error) {
	secret, err := secure.Upper(secretLength)
	if err != nil {
		return nil, fmt.Errorf("app: draw the secret: %w", err)
	}

	var ownerID *string
	if owner != nil {
		id := owner.ID
		ownerID = &id
	}

	created := &sqlc.App{
		ID:          mid.AID(time.Now()),
		UserID:      ownerID,
		Secret:      secret,
		Name:        opts.Name,
		Description: opts.Description,
		Permission:  NormalizePermission(opts.Permission),
		CallbackURL: opts.CallbackURL,
	}

	if err := s.queries.AppCreate(ctx, sqlc.AppCreateParams{
		ID:          created.ID,
		UserID:      created.UserID,
		Secret:      created.Secret,
		Name:        created.Name,
		Description: created.Description,
		Permission:  created.Permission,
		CallbackURL: created.CallbackURL,
	}); err != nil {
		return nil, fmt.Errorf("app: write the application: %w", err)
	}

	return created, nil
}

// NormalizePermission rewrites the permissions of the old style and drops the
// duplicates.
//
// The rules are the ones of the upstream app/create endpoint, which rewrites
// "notes/read" into "read:notes" and keeps the first of every permission.
func NormalizePermission(permissions []string) []string {
	seen := make(map[string]struct{}, len(permissions))
	out := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		normalized := permissionPattern.ReplaceAllString(permission, "${3}:${1}")
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

// FindByID returns the application with the given identifier.
//
// It returns nil when there is no such application.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.App, error) {
	application, err := s.queries.AppOfIdentifier(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app: look up the application: %w", err)
	}
	return &application, nil
}

// FindBySecret returns the application with the given secret.
//
// It returns nil when there is no such application.
func (s *Service) FindBySecret(ctx context.Context, secret string) (*sqlc.App, error) {
	application, err := s.queries.AppOfSecret(ctx, secret)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app: look up the application by its secret: %w", err)
	}
	return &application, nil
}

// PackOptions configures the packing of an application.
type PackOptions struct {
	// IncludeSecret adds the secret of the application.
	IncludeSecret bool
	// Me is the authenticated caller, or nil for an anonymous request.
	Me *sqlc.User
}

// Pack renders an application in the packed form that the API returns.
//
// The rules are the ones of the upstream AppEntityService.
func (s *Service) Pack(ctx context.Context, application *sqlc.App, opts PackOptions) (map[string]any, error) {
	out := map[string]any{
		"id":          application.ID,
		"name":        application.Name,
		"callbackUrl": nullableString(application.CallbackURL),
		"permission":  application.Permission,
	}

	if opts.IncludeSecret {
		out["secret"] = application.Secret
	}

	if opts.Me != nil {
		authorized, err := s.IsAuthorized(ctx, application.ID, opts.Me.ID)
		if err != nil {
			return nil, err
		}
		out["isAuthorized"] = authorized
	}

	return out, nil
}

// IsAuthorized reports whether the user holds an access token of the
// application.
//
// The rules are the ones of the upstream AppEntityService.
func (s *Service) IsAuthorized(ctx context.Context, appID, userID string) (bool, error) {
	app := appID
	authorized, err := s.queries.AppIsAuthorized(ctx, sqlc.AppIsAuthorizedParams{
		AppID:  &app,
		UserID: userID,
	})
	if err != nil {
		return false, fmt.Errorf("app: count the access tokens: %w", err)
	}
	return authorized, nil
}

// AuthorizedAppsOptions describes a request for the applications an account
// authorized.
type AuthorizedAppsOptions struct {
	// Limit is the number of applications the list holds.
	Limit int
	// Offset is the number of applications the list leaves out.
	Offset int
	// Ascending orders the list by the age of the tokens, the oldest one
	// first.
	Ascending bool
}

// AuthorizedApps returns the applications an account authorized.
//
// The rules are the ones of the upstream i/authorized-apps endpoint: the list
// holds the applications of the access tokens of the account, and the order
// of the list follows the order of the tokens.
func (s *Service) AuthorizedApps(ctx context.Context, userID string, opts AuthorizedAppsOptions) ([]*sqlc.App, error) {
	// The order of the list follows the order of the tokens.
	params := sqlc.AppAuthorizedParams{
		UserID: userID,
		Limit:  int32(opts.Limit),
		Offset: int32(opts.Offset),
	}
	var rows []sqlc.App
	var err error
	if opts.Ascending {
		rows, err = s.queries.AppAuthorizedAsc(ctx, sqlc.AppAuthorizedAscParams(params))
	} else {
		rows, err = s.queries.AppAuthorized(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("app: list the authorized applications: %w", err)
	}

	out := make([]*sqlc.App, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// CreateSession records a new authorization session of an application.
//
// The rules are the ones of the upstream auth/session/generate endpoint.
func (s *Service) CreateSession(ctx context.Context, appID string) (*sqlc.AuthSession, error) {
	token, err := newUUID()
	if err != nil {
		return nil, fmt.Errorf("app: draw the token of the session: %w", err)
	}

	session := &sqlc.AuthSession{
		ID:    mid.AID(time.Now()),
		Token: token,
		AppID: appID,
	}

	if err := s.queries.AuthSessionCreate(ctx, sqlc.AuthSessionCreateParams{
		ID:     session.ID,
		Token:  session.Token,
		UserID: session.UserID,
		AppID:  session.AppID,
	}); err != nil {
		return nil, fmt.Errorf("app: write the session: %w", err)
	}

	return session, nil
}

// FindSessionByToken returns the session with the given token.
//
// It returns nil when there is no such session.
func (s *Service) FindSessionByToken(ctx context.Context, token string) (*sqlc.AuthSession, error) {
	session, err := s.queries.AuthSessionOfToken(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app: look up the session: %w", err)
	}
	return &session, nil
}

// FindSessionByTokenAndApp returns the session with the given token that
// belongs to the given application.
//
// It returns nil when there is no such session.
func (s *Service) FindSessionByTokenAndApp(ctx context.Context, token, appID string) (*sqlc.AuthSession, error) {
	session, err := s.queries.AuthSessionOfTokenAndApp(ctx, sqlc.AuthSessionOfTokenAndAppParams{
		Token: token,
		AppID: appID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app: look up the session: %w", err)
	}
	return &session, nil
}

// SetSessionUser records the user that authorized a session.
//
// The rules are the ones of the upstream auth/accept endpoint.
func (s *Service) SetSessionUser(ctx context.Context, sessionID, userID string) error {
	user := userID
	if err := s.queries.AuthSessionSetUser(ctx, sqlc.AuthSessionSetUserParams{
		ID:     sessionID,
		UserID: &user,
	}); err != nil {
		return fmt.Errorf("app: record the user of the session: %w", err)
	}
	return nil
}

// DeleteSession takes a session away.
//
// The rules are the ones of the upstream auth/session/userkey endpoint.
func (s *Service) DeleteSession(ctx context.Context, sessionID string) error {
	if err := s.queries.AuthSessionDelete(ctx, sessionID); err != nil {
		return fmt.Errorf("app: delete the session: %w", err)
	}
	return nil
}

// Accept records the authorization of a user for the application of a
// session.
//
// The rules are the ones of the upstream auth/accept endpoint: the access
// token of the application is drawn once, and it is reused for every later
// authorization of the same user.
func (s *Service) Accept(ctx context.Context, session *sqlc.AuthSession, userID string) error {
	existing, err := s.AccessTokenForApp(ctx, session.AppID, userID)
	if err != nil {
		return err
	}

	if existing == nil {
		application, err := s.FindByID(ctx, session.AppID)
		if err != nil {
			return err
		}
		if application == nil {
			return fmt.Errorf("app: the application %s is missing", session.AppID)
		}

		token, err := secure.Upper(tokenLength)
		if err != nil {
			return fmt.Errorf("app: draw the token: %w", err)
		}

		sum := sha256.Sum256([]byte(token + application.Secret))

		now := sqlc.Now()
		if err := s.queries.AccessTokenCreate(ctx, sqlc.AccessTokenCreateParams{
			ID:         mid.AID(now.Time),
			LastUsedAt: now,
			Token:      token,
			Hash:       hex.EncodeToString(sum[:]),
			UserID:     userID,
			AppID:      &session.AppID,
		}); err != nil {
			return fmt.Errorf("app: write the access token: %w", err)
		}
	}

	return s.SetSessionUser(ctx, session.ID, userID)
}

// AccessTokenForApp returns the access token that the user holds for the
// application.
//
// It returns nil when the user holds none.
func (s *Service) AccessTokenForApp(ctx context.Context, appID, userID string) (*sqlc.AccessToken, error) {
	app := appID
	token, err := s.queries.AccessTokenOfApp(ctx, sqlc.AccessTokenOfAppParams{
		AppID:  &app,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("app: look up the access token: %w", err)
	}
	return &token, nil
}

// momentPtr renders the moment a column holds, or nil when it holds
// nothing.
func momentPtr(column pgtype.Timestamptz) *time.Time {
	if !column.Valid {
		return nil
	}
	at := column.Time
	return &at
}

// entryRow is the row of a variant of the list of the access tokens. The
// rows of the four variants hold the same columns, so one shape reads them
// all.
type entryRow struct {
	ID             string
	Name           *string
	Description    *string
	IconURL        *string
	Permission     []string
	LastUsedAt     pgtype.Timestamptz
	AppID          *string
	AppName        *string
	AppDescription *string
	AppPermission  []string
}

// toEntries copies the rows of a variant of the list of the access tokens
// into the shape the reading of them holds.
func toEntries[T any](rows []T) []entryRow {
	out := make([]entryRow, 0, len(rows))
	for _, row := range rows {
		switch t := any(row).(type) {
		case sqlc.AccessTokenEntriesRow:
			out = append(out, entryRow(t))
		case sqlc.AccessTokenEntriesNewestRow:
			out = append(out, entryRow(t))
		case sqlc.AccessTokenEntriesByUseDescRow:
			out = append(out, entryRow(t))
		case sqlc.AccessTokenEntriesByUseAscRow:
			out = append(out, entryRow(t))
		}
	}
	return out
}

// TokenEntry is one access token of a user in the packed form that the API
// returns.
//
// The rules are the ones of the upstream i/apps endpoint.
type TokenEntry struct {
	// ID is the identifier of the access token.
	ID string
	// Name is the name of the access token, or the one of its application.
	Name *string
	// Description is the description of the access token, or the one of its
	// application.
	Description *string
	// IconURL is the icon of the access token.
	IconURL *string
	// Permission lists the permissions the access token holds.
	Permission []string
	// LastUsedAt is the moment the access token was used at.
	LastUsedAt *time.Time
	// CreatedAt is the moment the access token was created at.
	CreatedAt time.Time
}

// ListTokens returns the access tokens of a user.
//
// The rules are the ones of the upstream i/apps endpoint, including the order
// of the list, which the upstream implementation names in a way that does not
// match the order it sorts by.
func (s *Service) ListTokens(ctx context.Context, userID, sort string) ([]TokenEntry, error) {
	// The order of the list is a variant of its own, because the compiler of
	// the queries holds no order that changes at runtime. The rows of the
	// variants hold the same columns, so one reading reads them all.
	read := func(ts []entryRow) []entryRow { return ts }
	// The rows of the four variants hold the same columns; a variant that
	// the caller does not name is the oldest first.
	rowsOf := func(rows any) []entryRow {
		switch ts := rows.(type) {
		case []sqlc.AccessTokenEntriesRow:
			return read(toEntries(ts))
		case []sqlc.AccessTokenEntriesNewestRow:
			return read(toEntries(ts))
		case []sqlc.AccessTokenEntriesByUseDescRow:
			return read(toEntries(ts))
		case []sqlc.AccessTokenEntriesByUseAscRow:
			return read(toEntries(ts))
		}
		return nil
	}

	var rows any
	var err error
	switch sort {
	case "+createdAt":
		rows, err = s.queries.AccessTokenEntriesNewest(ctx, userID)
	case "+lastUsedAt":
		rows, err = s.queries.AccessTokenEntriesByUseDesc(ctx, userID)
	case "-lastUsedAt":
		rows, err = s.queries.AccessTokenEntriesByUseAsc(ctx, userID)
	default:
		rows, err = s.queries.AccessTokenEntries(ctx, userID)
	}
	if err != nil {
		return nil, fmt.Errorf("app: list the access tokens: %w", err)
	}

	out := []TokenEntry{}
	for _, row := range rowsOf(rows) {
		entry := TokenEntry{
			ID:          row.ID,
			Name:        row.Name,
			Description: row.Description,
			IconURL:     row.IconURL,
			Permission:  row.Permission,
			LastUsedAt:  momentPtr(row.LastUsedAt),
		}

		// The upstream implementation takes the name and the description of
		// the application when the access token holds none.
		if entry.Name == nil {
			entry.Name = row.AppName
		}
		if entry.Description == nil {
			entry.Description = row.AppDescription
		}
		// The permissions of the application take the place of the ones of
		// the access token when the token belongs to an application.
		if row.AppID != nil {
			if row.AppPermission == nil {
				row.AppPermission = []string{}
			}
			entry.Permission = row.AppPermission
		}

		createdAt, err := mid.ParseAID(entry.ID)
		if err != nil {
			return nil, fmt.Errorf("app: read the creation time of the token: %w", err)
		}
		entry.CreatedAt = createdAt

		out = append(out, entry)
	}

	return out, nil
}

// AuthURL returns the address of the page of the authorization of a session.
//
// The rules are the ones of the upstream auth/session/generate endpoint, which
// points at the /auth route of the frontend.
func (s *Service) AuthURL(token string) string {
	base := ""
	if s.cfg != nil {
		base = s.cfg.URL
	}
	return trimSlash(base) + "/auth/" + token
}

// newUUID draws an identifier in the form of the version 4 UUID.
//
// The rules are the ones of the upstream auth/session/generate endpoint, which
// uses the randomUUID of the runtime of Node.js.
func newUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}

// AppColumns lists the columns of the app table in the order that ScanApp
// expects them.
const AppColumns = `id, "userId", secret, name, description, permission, "callbackUrl"`

// ScanApp reads a row of the app table.
func ScanApp(row pgx.Row) (*sqlc.App, error) {
	var application sqlc.App
	err := row.Scan(
		&application.ID, &application.UserID, &application.Secret, &application.Name,
		&application.Description, &application.Permission, &application.CallbackURL,
	)
	if err != nil {
		return nil, err
	}
	return &application, nil
}

// nullableString returns the value of a nullable string, or nil.
func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// trimSlash takes the trailing slash of an address away.
func trimSlash(value string) string {
	for len(value) > 0 && value[len(value)-1] == '/' {
		value = value[:len(value)-1]
	}
	return value
}
