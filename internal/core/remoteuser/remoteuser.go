/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package remoteuser resolves the accounts of the other instances.
//
// The upstream backend resolves them with the service
// `RemoteUserResolveService`, which looks the account up in the database of
// the instance and asks the other instance for the document of the account
// when the instance does not know it yet.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
package remoteuser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/webfinger"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// ErrUserNotFound reports that the instance holds no account with the given
// name and host.
//
// The upstream backend throws the same failure when it finds no account.
var ErrUserNotFound = errors.New("remoteuser: user not found")

// The period after which the metadata of an account of another instance is
// read again.
//
// The upstream backend reads the document of the account again when it is
// older than a day.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
const refetchPeriod = 24 * time.Hour

// Service resolves the accounts of the other instances.
type Service struct {
	// Pool is the pool of the database of the instance.
	Pool *db.Pool

	// Queries are the queries of the compiler of the queries.
	Queries *sqlc.Queries
	// Host is the name of the host of the instance of the port.
	Host string
	// InstanceURL is the address of the instance of the port.
	InstanceURL string
	// WebFinger reads the addresses of the accounts of the other instances.
	WebFinger *webfinger.Client
	// Persons reads and writes the accounts of the other instances.
	Persons *activitypub.PersonService
}

// queries returns the compiled queries of the service.
//
// The composition root does not hand them to every service of the port, so
// the service builds them from its pool when they are missing.
func (s *Service) queries() *sqlc.Queries {
	if s.Queries != nil {
		return s.Queries
	}
	return sqlc.New(s.Pool)
}

// Resolve returns the account with the given name that lives on the given
// host.
//
// The upstream backend answers with the account of this instance when the
// host is the host of the instance, and it answers with the account of the
// other instance when the instance holds it already. Otherwise it asks the
// other instance for the document of the account and writes it into the
// database of the instance.
//
// The upstream backend reads an address that ends with an at sign as the
// address of an account of an instance whose name is empty, because the
// parser of the addresses splits the address at the at sign and keeps the
// empty text behind it. Such an address names no account.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) Resolve(ctx context.Context, username string, host *string) (*sqlc.User, error) {
	name := strings.ToLower(strings.TrimSpace(username))

	// The host of the instance of the port names an account of this
	// instance, because the accounts of this instance have no host.
	if host == nil || s.isLocalHost(*host) {
		account, err := s.localAccount(ctx, name)
		if err != nil {
			return nil, err
		}
		if account == nil {
			return nil, ErrUserNotFound
		}
		return account, nil
	}

	// An address that ends with an at sign names an account of an instance
	// whose name is empty, and no instance has such a name.
	//
	// The upstream backend asks the other instance for the document of the
	// account in that case, and the request fails, so the answer is the same.
	if *host == "" {
		return nil, ErrUserNotFound
	}

	puny := federatedinstance.ToPuny(*host)

	account, err := s.remoteAccount(ctx, name, puny)
	if err != nil {
		return nil, err
	}
	if account != nil {
		// The document of an account of another instance is read again when
		// it is older than a day, so that the instance does not answer with
		// an account that has been moved or that has been closed on the
		// other instance.
		//
		// The upstream backend reads the account again in the same place,
		// and it writes the moment of the attempt before it makes it, so
		// that an instance that does not answer is not asked again and
		// again in a row.
		if !s.isStale(account) {
			return account, nil
		}

		if err := s.markFetched(ctx, account); err != nil {
			return nil, err
		}

		refetched, err := s.refetch(ctx, name, puny, account)
		if err != nil {
			return nil, err
		}
		return refetched, nil
	}

	// The instance does not know the account yet, so it asks the other
	// instance for the address of it.
	link, err := s.selfLink(ctx, name+"@"+puny)
	if err != nil {
		return nil, err
	}

	created, err := s.Persons.CreatePerson(ctx, link, nil)
	if err != nil {
		return nil, fmt.Errorf("remoteuser: write the account of the other instance: %w", err)
	}
	if created == nil {
		return nil, ErrUserNotFound
	}

	return s.findByURI(ctx, link)
}

// isStale reports whether the document of an account of another instance is
// old enough to be read again.
//
// The rules are the ones of the upstream RemoteUserResolveService, which
// reads the account again when it was read more than a day ago.
func (s *Service) isStale(account *sqlc.User) bool {
	if !sqlc.HasMoment(account.LastFetchedAt) {
		return true
	}
	return time.Since(sqlc.Moment(account.LastFetchedAt)) > refetchPeriod
}

// RefreshStale reads the documents of the accounts of the other instances
// that are old enough to be read again, and it answers with the number of the
// accounts it read.
//
// The resolver reads an account again only when something of the instance
// asks for it, and an account of an instance that nothing of the instance
// names is never read again: its name, its profile and the question of
// whether the account still exists stay the ones of the day it was read. The
// walk reads them on a schedule instead, so that the answers of the instance
// hold what the other instance holds now.
//
// A document that the other instance does not answer with any more fails the
// account of it alone: the walk goes on to the next account, and the note of
// the result tells how many of them failed, so that an operator may read the
// hosts that went away from the log of the job.
func (s *Service) RefreshStale(ctx context.Context) (int, error) {
	rows, err := s.queries().FederationUsersStale(ctx, refreshBatch)
	if err != nil {
		return 0, fmt.Errorf("remoteuser: read the accounts to read again: %w", err)
	}

	accounts := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		accounts = append(accounts, &rows[i])
	}

	read := 0
	for _, account := range accounts {
		name, host, ok := accountOfRemote(account)
		if !ok {
			continue
		}

		// The moment of the attempt is written before the attempt, the way
		// the resolver writes it, so that an instance that does not answer
		// is not asked again and again in a row.
		if err := s.markFetched(ctx, account); err != nil {
			return read, err
		}

		if _, err := s.refetch(ctx, name, host, account); err != nil {
			// The account that failed keeps the moment of the attempt, so it
			// comes back with the walk of the day after, not with the next
			// account of this one.
			continue
		}
		read++
	}

	return read, nil
}

// refreshBatch is the number of the accounts that one walk reads again.
//
// The bound keeps a walk of an instance that holds many accounts of the other
// instances from holding the instance at the work of the reading for an
// hour: the walk runs every day, and the accounts it did not reach are the
// oldest ones of the next walk.
const refreshBatch = 100

// accountOfRemote returns the name and the host of an account of another
// instance.
//
// It reports that the account names no account of another instance when
// either of the two is missing, which is the state of an account that was
// written without its address.
func accountOfRemote(account *sqlc.User) (name, host string, ok bool) {
	if account.UsernameLower == "" || account.Host == nil || *account.Host == "" {
		return "", "", false
	}
	return account.UsernameLower, federatedinstance.ToPuny(*account.Host), true
}

// markFetched writes the moment of the attempt of reading the document of an
// account of another instance.
//
// The upstream backend writes it before the attempt, so that an instance that
// does not answer is not asked again and again in a row.
func (s *Service) markFetched(ctx context.Context, account *sqlc.User) error {
	if err := s.queries().FederationUserMarkFetched(ctx, account.ID); err != nil {
		return fmt.Errorf("remoteuser: write the moment of the reading of the account: %w", err)
	}
	return nil
}

// refetch reads the document of an account of another instance again.
//
// The rules are the ones of the upstream RemoteUserResolveService, which
// asks the other instance for the address of the account again, which
// writes the address of the account again, and which reads the account
// again.
func (s *Service) refetch(ctx context.Context, name, puny string, account *sqlc.User) (*sqlc.User, error) {
	link, err := s.selfLink(ctx, name+"@"+puny)
	if err != nil {
		return nil, err
	}

	// The address of the account of the other instance may have changed, and
	// the account of the instance is written under the address of it.
	if account.URI != nil && *account.URI != "" && *account.URI != link {
		parsed, err := url.Parse(link)
		if err != nil {
			return nil, fmt.Errorf("remoteuser: read the address of the account of the other instance: %w", err)
		}
		if !strings.EqualFold(parsed.Host, puny) {
			return nil, fmt.Errorf("remoteuser: the address of the account of the other instance names another host")
		}
	}

	if _, err := s.Persons.UpdatePerson(ctx, link, nil, nil); err != nil {
		return nil, fmt.Errorf("remoteuser: read the account of the other instance again: %w", err)
	}

	return s.findByURI(ctx, link)
}

// localAccount returns the account of this instance with the given name.
//
// It answers with nothing when the instance holds no such account.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) localAccount(ctx context.Context, name string) (*sqlc.User, error) {
	account, err := s.queries().UserOfUsernameLowerLocal(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("remoteuser: read the account of this instance: %w", err)
	}
	return &account, nil
}

// remoteAccount returns the account of another instance with the given name.
//
// It answers with nothing when the instance holds no such account.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) remoteAccount(ctx context.Context, name, host string) (*sqlc.User, error) {
	account, err := s.queries().UserOfUsernameLowerHost(ctx, sqlc.UserOfUsernameLowerHostParams{
		Username: name,
		Host:     &host,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("remoteuser: read the account of the other instance: %w", err)
	}
	return &account, nil
}

// findByURI returns the account with the given address.
//
// It answers with nothing when the instance holds no such account.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) findByURI(ctx context.Context, uri string) (*sqlc.User, error) {
	account, err := s.queries().FederationUserOfURI(ctx, &uri)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("remoteuser: read the account of the other instance: %w", err)
	}
	return &account, nil
}

// selfLink asks the other instance for the address of the account.
//
// The upstream backend asks for the document of the WebFinger of the account
// and reads the link of it that names the account.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) selfLink(ctx context.Context, account string) (string, error) {
	document, err := s.WebFinger.WebFinger(ctx, account)
	if err != nil {
		return "", fmt.Errorf("remoteuser: ask the other instance for the account: %w", err)
	}

	link, ok := document.SelfLink()
	if !ok {
		return "", fmt.Errorf("remoteuser: the account %s has no link that names it", account)
	}

	return link.HREF, nil
}

// isLocalHost reports whether the host with the given name is the host of the
// instance of the port.
//
// The upstream backend compares the hosts in the punycode, because the names
// of the hosts may be written in different ways.
//
// Source: packages/backend/src/core/RemoteUserResolveService.ts
func (s *Service) isLocalHost(host string) bool {
	if s.Host == "" {
		return false
	}
	return federatedinstance.ToPuny(host) == federatedinstance.ToPuny(s.Host)
}

// HostOf returns the name of the host of the instance of the port.
//
// The upstream backend reads it out of the settings of the instance, and the
// name holds the port of the address, because the accounts of the instance
// are known by the name the setting gives them, which is the name of the host
// of the address of the instance.
func HostOf(instanceURL, host string) string {
	if host != "" {
		return host
	}
	parsed, err := url.Parse(instanceURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}
