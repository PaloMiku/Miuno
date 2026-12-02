/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package instance holds the rules of the endpoints of the instance itself.
//
// The rules come from the upstream endpoints that tell about the instance
// (packages/backend/src/server/api/endpoints) and from the upstream services
// they use.
package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/apps"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/emailcheck"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The errors of the domain of the instance.
var (
	// ErrNoSuchEmoji is returned when the instance holds no emoji with that
	// name.
	ErrNoSuchEmoji = fmt.Errorf("instance: no such emoji")
	// ErrNoSuchNote is returned when there is no such note.
	ErrNoSuchNote = fmt.Errorf("instance: no such note")
)

// emailPattern matches the shape of an address of mail.
//
// The rules are the ones of the upstream UtilityService.validateEmailFormat.
var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

// usernamePattern matches the shape of the name of an account.
//
// The rules are the ones of the upstream localUsernameSchema
// (packages/backend/src/models/User.ts).
var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// Service holds the rules of the endpoints of the instance itself.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	users   *user.Service
	apps    *apps.Service
	emojis  *emoji.Service
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		pool:    pool,
		queries: queries,
		cfg:     cfg,
		users:   user.NewService(pool, queries, cfg),
		apps:    apps.NewService(pool, queries, cfg),
		emojis:  emoji.NewService(pool, queries),
	}
}

// OnlineUsersCount tells how many accounts were active a moment ago.
//
// The rules are the ones of the upstream get-online-users-count endpoint.
func (s *Service) OnlineUsersCount(ctx context.Context) (int, error) {
	count, err := s.queries.InstanceOnlineUsersCount(ctx)
	if err != nil {
		return 0, fmt.Errorf("instance: count the accounts: %w", err)
	}
	return int(count), nil
}

// UsernameAvailable tells whether a name of an account is free.
//
// The rules are the ones of the upstream username/available endpoint: the name
// is free when no account holds it, when no account held it before and when
// the instance does not reserve it.
//
// The upstream backend refuses a name that is not shaped like a name of an
// account, which is the error of a parameter.
func (s *Service) UsernameAvailable(ctx context.Context, username string) (bool, error) {
	if len(username) < 1 || len(username) > 128 || !usernamePattern.MatchString(username) {
		return false, ErrInvalidUsername
	}

	lower := strings.ToLower(username)

	count, err := s.queries.InstanceUsernameTaken(ctx, lower)
	if err != nil {
		return false, fmt.Errorf("instance: look up the name: %w", err)
	}
	if count > 0 {
		return false, nil
	}

	count, err = s.queries.InstanceUsedUsernameTaken(ctx, lower)
	if err != nil {
		return false, fmt.Errorf("instance: look up the name: %w", err)
	}
	if count > 0 {
		return false, nil
	}

	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return false, err
	}
	for _, reserved := range settings.PreservedUsernames {
		if strings.ToLower(reserved) == lower {
			return false, nil
		}
	}

	return true, nil
}

// ErrInvalidUsername is returned when a name of an account is not shaped like
// one.
var ErrInvalidUsername = fmt.Errorf("instance: invalid username")

// EmailAvailable tells whether an address of mail is free.
//
// The rules are the ones of the upstream EmailService.validateEmailForAccount:
// the address has to be shaped like one, no account may have it, the services
// of the mail may not refuse it, and the instance may not ban the domain of
// it.
//
// The upstream backend asks the services of the mail about the address when
// the instance asks for it, and the port asks them in the same way.
func (s *Service) EmailAvailable(ctx context.Context, address string) (bool, *string, error) {
	if !emailPattern.MatchString(address) {
		return false, reasonOf("format"), nil
	}

	count, err := s.queries.InstanceEmailTaken(ctx, &address)
	if err != nil {
		return false, nil, fmt.Errorf("instance: look up the address: %w", err)
	}
	if count > 0 {
		return false, reasonOf("used"), nil
	}

	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return false, nil, err
	}

	// The upstream backend asks the services of the mail about the address
	// before it looks the domain of it up.
	if settings.EnableActiveEmailValidation {
		reason, valid, err := s.checkEmail(ctx, address, settings)
		if err != nil {
			return false, nil, err
		}
		if !valid {
			return false, reasonOf(reason), nil
		}
	}

	domain := address
	if index := strings.LastIndex(address, "@"); index >= 0 {
		domain = address[index+1:]
	}
	for _, banned := range settings.BannedEmailDomains {
		if blockedHost(banned, domain) {
			return false, reasonOf("banned"), nil
		}
	}

	return true, nil, nil
}

// Checker asks the services of the mail about an address of mail.
//
// The upstream backend asks the service of verifymail.io or the service of
// trueMail about the address of an account, and it looks the mail exchanger of
// the domain of the address up when it names no service at all.
type Checker interface {
	// Check tells whether an address of mail may be used.
	//
	// The second answer holds the reason why the address may not be used, and
	// it holds nothing when the address may be used.
	Check(ctx context.Context, address string, settings *meta.Meta) (string, bool, error)
}

// The checker of the addresses of mail of the instance.
//
// The port takes the checker from the outside, so that the tests of the port
// may put another one in the place of the one of the instance.
var (
	emailCheckMu sync.RWMutex
	emailCheck   Checker
)

// SetEmailChecker puts the checker of the addresses of mail in the place of the
// one of the instance.
//
// The upstream backend asks the services of the mail about the addresses, and
// the port asks them in the same way. The port takes the checker from the
// outside, so that the tests of the port may put another one in its place.
func SetEmailChecker(checker Checker) {
	emailCheckMu.Lock()
	defer emailCheckMu.Unlock()

	emailCheck = checker
}

// checkEmail asks the services of the mail about an address of mail.
//
// The rules are the ones of the active validation of the EmailService of the
// upstream backend.
func (s *Service) checkEmail(ctx context.Context, address string, settings *meta.Meta) (string, bool, error) {
	emailCheckMu.RLock()
	checker := emailCheck
	emailCheckMu.RUnlock()

	if checker != nil {
		return checker.Check(ctx, address, settings)
	}

	result, err := emailcheck.Check(ctx, address, emailcheck.Settings{
		EnableVerifymailAPI: settings.EnableVerifymailAPI,
		VerifymailAuthKey:   settings.VerifymailAuthKey,
		EnableTruemailAPI:   settings.EnableTruemailAPI,
		TruemailInstance:    settings.TruemailInstance,
		TruemailAuthKey:     settings.TruemailAuthKey,
	}, emailcheck.Options{
		UserAgent: appinfo.UserAgent(s.cfg.URL),
		Timeout:   emailcheck.DefaultTimeout,
	})
	if err != nil {
		return "", false, err
	}

	return result.Reason, result.Valid, nil
}

// reasonOf names the reason why an address of mail is not free.
//
// The upstream backend names no reason when the address is free, which its
// framework answers with null.
func reasonOf(value string) *string {
	return &value
}

// blockedHost reports whether the host is the domain or a domain of it.
//
// The rules are the ones of the upstream UtilityService.isBlockedHost.
func blockedHost(blocked, host string) bool {
	blocked = strings.ToLower(blocked)
	host = strings.ToLower(host)
	return strings.HasSuffix("."+host, "."+blocked)
}

// Apps returns the applications of an account.
//
// The rules are the ones of the upstream my/apps endpoint.
func (s *Service) Apps(ctx context.Context, userID string, limit, offset int) ([]sqlc.App, error) {
	rows, err := s.queries.InstanceAppsOfUser(ctx, sqlc.InstanceAppsOfUserParams{
		UserID: &userID,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("instance: read the applications: %w", err)
	}
	return rows, nil
}

// PinnedUsers returns the accounts the instance pins.
//
// The rules are the ones of the upstream pinned-users endpoint: the list holds
// the accounts the settings of the instance name.
func (s *Service) PinnedUsers(ctx context.Context) ([]*sqlc.User, error) {
	settings, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	ids := []string{}
	for _, acct := range settings.PinnedUsers {
		name, _, _ := strings.Cut(acct, "@")
		if name == "" {
			continue
		}
		account, err := s.users.FindByUsername(ctx, name)
		if err != nil {
			return nil, err
		}
		if account == nil {
			continue
		}
		ids = append(ids, account.ID)
	}

	return s.users.FindByIDs(ctx, ids)
}

// Stats tells what the instance holds.
//
// The rules are the ones of the upstream stats endpoint: the numbers are the
// ones of the instance as it stands, not only of the notes and the accounts
// of a recent period. The counts that the endpoint calls original are the
// counts of the notes and of the accounts of this instance, and the others
// hold the notes and the accounts of the other instances as well.
func (s *Service) Stats(ctx context.Context) (map[string]any, error) {
	stats, err := s.queries.InstanceStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("instance: count what the instance holds: %w", err)
	}

	return map[string]any{
		"notesCount":         int(stats.Notes),
		"originalNotesCount": int(stats.OriginalNotes),
		"usersCount":         int(stats.Users),
		"originalUsersCount": int(stats.OriginalUsers),
		"reactionsCount":     int(stats.Reactions),
		"instances":          int(stats.Instances),
		"driveUsageLocal":    stats.DriveLocal,
		"driveUsageRemote":   stats.DriveRemote,
	}, nil
}

// PromoRead tells that the caller has read the note of a promotion.
//
// The rules are the ones of the upstream promo/read endpoint: the note has to
// be there, and the read is only written once.
func (s *Service) PromoRead(ctx context.Context, me *sqlc.User, noteID string) error {
	count, err := s.queries.InstanceNoteExists(ctx, noteID)
	if err != nil {
		return fmt.Errorf("instance: look up the note: %w", err)
	}
	if count == 0 {
		return ErrNoSuchNote
	}

	read, err := s.queries.InstancePromoReadExists(ctx, sqlc.InstancePromoReadExistsParams{
		NoteID: noteID,
		UserID: me.ID,
	})
	if err != nil {
		return fmt.Errorf("instance: look up the read: %w", err)
	}
	if read > 0 {
		return nil
	}

	if err := s.queries.InstancePromoReadCreate(ctx, sqlc.InstancePromoReadCreateParams{
		ID:     mid.AID(time.Now()),
		NoteID: noteID,
		UserID: me.ID,
	}); err != nil {
		return fmt.Errorf("instance: write the read: %w", err)
	}
	return nil
}

// AvatarDecorations returns the decorations of the avatars of the instance.
//
// The rules are the ones of the upstream get-avatar-decorations endpoint: a
// visitor only sees the decorations of the public roles.
func (s *Service) AvatarDecorations(ctx context.Context, me *sqlc.User) ([]any, error) {
	roles, err := s.users.AllRoles(ctx)
	if err != nil {
		return nil, err
	}

	visible := map[string]bool{}
	for _, role := range roles {
		if me != nil || role.IsPublic {
			visible[role.ID] = true
		}
	}

	rows, err := s.queries.InstanceAvatarDecorations(ctx)
	if err != nil {
		return nil, fmt.Errorf("instance: read the decorations: %w", err)
	}

	out := []any{}
	for _, row := range rows {
		allowed := []string{}
		for _, roleID := range row.RoleIDsThatCanBeUsedThisDecoration {
			if visible[roleID] {
				allowed = append(allowed, roleID)
			}
		}

		out = append(out, map[string]any{
			"id":                                 row.ID,
			"name":                               row.Name,
			"description":                        row.Description,
			"url":                                row.URL,
			"roleIdsThatCanBeUsedThisDecoration": allowed,
			"category":                           row.Category,
		})
	}
	return out, nil
}

// Retention returns the aggregations of the retention of the instance.
//
// The rules are the ones of the upstream retention endpoint: the list holds
// the thirty latest aggregations.
func (s *Service) Retention(ctx context.Context) ([]any, error) {
	rows, err := s.queries.InstanceRetention(ctx)
	if err != nil {
		return nil, fmt.Errorf("instance: read the aggregations: %w", err)
	}

	out := []any{}
	for _, row := range rows {
		data := map[string]any{}
		if len(row.Data) > 0 {
			if err := json.Unmarshal(row.Data, &data); err != nil {
				return nil, fmt.Errorf("instance: read the aggregations: %w", err)
			}
		}

		out = append(out, map[string]any{
			"createdAt": sqlc.Moment(row.CreatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"users":     int(row.UsersCount),
			"data":      data,
		})
	}
	return out, nil
}

// Emoji returns a custom emoji of the instance in the detailed form.
//
// The rules are the ones of the upstream emoji endpoint.
//
// The upstream implementation looks the emoji up with a method that throws
// when there is none, which its framework answers with an internal error.
func (s *Service) Emoji(ctx context.Context, name string) (map[string]any, error) {
	found, err := s.emojis.FindByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrNoSuchEmoji
	}

	return s.emojis.Detailed(found), nil
}
