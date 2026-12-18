/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package backup exports the data of an account and imports it again.
//
// The upstream backend hands every export and every import to the queue of
// the database and lets its worker pick it up. The port does the same, and
// an instance that runs without a queue makes the export or the import at
// once. The account is told about the result with a notification, the way
// the upstream worker tells it.
//
// The accounts of the other instances are resolved with the service
// `RemoteUserResolveService`, the way the upstream backend resolves them in
// the workers of the import.
package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/core/clip"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/queue"
	"github.com/PaloMiku/miuno/internal/core/remoteuser"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The kinds of the data an export holds.
//
// The names are the ones the upstream backend puts into the body of the
// notification of an export.
const (
	// EntityFollowing holds the accounts the account follows.
	EntityFollowing = "following"
	// EntityBlocking holds the accounts the account blocks.
	EntityBlocking = "blocking"
	// EntityMuting holds the accounts the account mutes.
	EntityMuting = "muting"
	// EntityNote holds the notes of the account.
	EntityNote = "note"
	// EntityFavorite holds the notes the account marked as favorites.
	EntityFavorite = "favorite"
	// EntityUserList holds the lists of accounts of the account.
	EntityUserList = "userList"
	// EntityClip holds the clips of the account.
	//
	// The name is the one the upstream backend puts into the body of the
	// notification, which is not the name of the file of the export.
	EntityClip = "clip"
	// EntityAntenna holds the antennas of the account.
	EntityAntenna = "antenna"
)

// The kinds of the data an import reads.
//
// The names are the ones of the exports, so that a file that was exported may
// be imported again.
const (
	// ImportFollowing reads the accounts the account follows.
	ImportFollowing = EntityFollowing
	// ImportBlocking reads the accounts the account blocks.
	ImportBlocking = EntityBlocking
	// ImportMuting reads the accounts the account mutes.
	ImportMuting = EntityMuting
	// ImportUserList reads the lists of accounts of the account.
	ImportUserList = EntityUserList
	// ImportAntenna reads the antennas of the account.
	ImportAntenna = EntityAntenna
)

// ErrTooManyAntennas is returned when the antennas of an import do not fit in
// the antennas the role of the account allows.
var ErrTooManyAntennas = errors.New("backup: the import holds more antennas than the role allows")

// Service exports the data of the accounts and imports it again.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
	storage *drive.StorageRegistry

	// Resolver resolves the accounts of the other instances.
	//
	// The upstream backend resolves them with the service
	// `RemoteUserResolveService` in the workers of the import.
	//
	// A nil value means that the port resolves no account of another
	// instance.
	Resolver *remoteuser.Service

	// queue holds the jobs of the exports and of the imports of the instance.
	queue queue.Backend
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config, registries ...*drive.StorageRegistry) *Service {
	var registry *drive.StorageRegistry
	if len(registries) != 0 {
		registry = registries[0]
	}
	return &Service{pool: pool, queries: queries, cfg: cfg, storage: registry}
}

// WithQueue makes the service put its exports and imports into the given
// queue.
//
// A nil queue is ignored, and the service makes the work at once then.
func (s *Service) WithQueue(backend queue.Backend) *Service {
	if backend != nil {
		s.queue = backend
	}
	return s
}

// drive returns the drive of the instance.
func (s *Service) drive() *drive.Service {
	return drive.NewServiceWithStorageRegistry(s.pool, s.queries, s.cfg, user.NewService(s.pool, s.queries, s.cfg), s.storage)
}

// notifications returns the notifications of the instance.
func (s *Service) notifications() *notification.Service {
	return notification.NewService(s.pool, s.queries, s.cfg)
}

// users returns the accounts of the instance.
func (s *Service) users() *user.Service {
	return user.NewService(s.pool, s.queries, s.cfg)
}

// clips returns the clips of the instance.
func (s *Service) clips() *clip.Service {
	return clip.NewService(s.pool, s.queries, s.cfg)
}

// antennas returns the antennas of the instance.
func (s *Service) antennas() *antenna.Service {
	return antenna.NewService(s.pool, s.queries, s.cfg)
}

// userlists returns the lists of accounts of the instance.
func (s *Service) userlists() *userlist.Service {
	return userlist.NewService(s.pool, s.queries, s.cfg)
}

// acct renders the name of an account the way the upstream backend writes it
// into an export.
//
// The upstream backend writes the accounts of the other instances as
// `name@host`, the host being the host of the instance of the account, and it
// writes the accounts of this instance as `name@host` as well, the host being
// the host of this instance, so that a client of another instance may tell
// them apart.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *Service) acct(username string, host *string) string {
	if host != nil && *host != "" {
		return username + "@" + *host
	}
	return username + "@" + s.cfg.Host
}

// parseAcct reads the name of an account out of an export.
//
// The rules are the ones of the upstream Acct.parse: the name may begin with
// an `@`, and the host of the account follows the name after an `@`.
func parseAcct(acct string) (username string, host string) {
	acct = strings.TrimPrefix(strings.TrimSpace(acct), "@")
	if index := strings.Index(acct, "@"); index >= 0 {
		return acct[:index], acct[index+1:]
	}
	return acct, ""
}

// isLocalHost reports whether the host of an account is the host of this
// instance.
//
// The upstream backend compares the hosts the same way, with the punycode of
// the host on both sides.
func (s *Service) isLocalHost(host string) bool {
	return strings.EqualFold(host, s.cfg.Host)
}

// localAccount returns the account of this instance with the given name.
//
// It returns nil when there is no such account.
//
// The upstream backend asks the other instance for an account it does not
// know. This port has no other instance, so the accounts of another instance
// are not found and are left out of an import.
func (s *Service) localAccount(ctx context.Context, username string) (*sqlc.User, error) {
	return s.users().FindByUsername(ctx, username)
}

// writeTemp writes the contents of an export to a temporary file.
//
// The upstream backend writes its exports to a temporary file as well and
// hands the path of it to the drive.
func writeTemp(body []byte) (string, error) {
	file, err := os.CreateTemp("", "miuno-export-*")
	if err != nil {
		return "", fmt.Errorf("backup: make the temporary file: %w", err)
	}
	defer file.Close()

	if _, err := file.Write(body); err != nil {
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("backup: write the temporary file: %w", err)
	}

	return file.Name(), nil
}

// isoString renders a moment the way the upstream backend renders it.
func isoString(moment time.Time) string {
	return moment.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// isoStringOf renders the moment an identifier was made at.
//
// The rules are the ones of the upstream IdService.parse: the moment is the
// one the identifier holds.
func isoStringOf(id string) string {
	moment, err := mid.ParseAID(id)
	if err != nil {
		return ""
	}
	return isoString(moment)
}

// stringList renders a list of strings as a list of JSON values.
//
// An empty list stays an empty list, the way the upstream backend writes it.
func stringList(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

// hiddenBefore reports whether the note made at the given moment is hidden
// by the account.
//
// The rules are the ones of the upstream shouldHideNoteByTime.
func hiddenBefore(account *sqlc.User, createdAt, now time.Time) bool {
	if account == nil || account.MakeNotesHiddenBefore == nil {
		return false
	}

	limit := int(*account.MakeNotesHiddenBefore)
	if limit <= 0 {
		return now.Sub(createdAt).Seconds() >= float64(-limit)
	}
	return createdAt.Unix() <= int64(limit)
}
