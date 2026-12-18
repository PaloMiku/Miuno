/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package systemaccount holds the accounts of the system.
//
// The upstream implementation lives in the SystemAccountService
// (packages/backend/src/core/SystemAccountService.ts). The upstream backend
// holds three kinds of accounts: the account of the instance, the account of
// the relay and the account of the proxy.
//
// The account of the actor signs the documents the instance fetches from the
// other instances, the account of the proxy fetches the files of them, and the
// account of the relay follows the relay servers that the moderator added to
// the instance. The administration of the instance shows the description of
// the proxy, so that account has to be there as well.
package systemaccount

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/keypair"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/passwd"
	"github.com/PaloMiku/miuno/internal/secure"
)

// The kinds of the accounts of the system.
const (
	// KindActor is the account that signs the documents the instance fetches
	// from the other instances.
	//
	// Source: packages/backend/src/core/SystemAccountService.ts
	KindActor = "actor"

	// KindProxy is the account that fetches the files of the other instances.
	KindProxy = "proxy"

	// KindRelay is the account that follows the relay servers of the instance.
	//
	// The upstream backend follows a relay with an account of its own, so that
	// the relay knows the following of the instance from the following of an
	// account.
	//
	// Source: packages/backend/src/core/SystemAccountService.ts
	KindRelay = "relay"
)

// ErrNoSuchAccount is returned when the account of a kind is not there.
var ErrNoSuchAccount = errors.New("systemaccount: no such account")

// Service holds the accounts of the system.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
	cfg     *config.Config
	// accounts reads the accounts of the instance.
	accounts *user.Service
}

// NewService returns a service that works on the given pool.
//
// The configuration holds the public address of the instance, which the
// packed form of an account refers to.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{
		pool:     pool,
		queries:  queries,
		cfg:      cfg,
		accounts: user.NewService(pool, queries, cfg),
	}
}

// Fetch returns the account of the kind.
//
// The rules are the ones of the upstream SystemAccountService.fetch: the
// account is made when it is not there yet.
func (s *Service) Fetch(ctx context.Context, kind string) (*sqlc.User, error) {
	account, err := s.find(ctx, kind)
	if err != nil {
		return nil, err
	}
	if account != nil {
		return account, nil
	}

	account, err = s.create(ctx, kind)
	if err != nil {
		// Another request may have made the account of the kind first.
		var pgErr *pgconn.PgError
		if errors.Is(err, ErrNoSuchAccount) || (errors.As(err, &pgErr) && pgErr.Code == "23505") {
			created, findErr := s.find(ctx, kind)
			if findErr != nil {
				return nil, findErr
			}
			if created != nil {
				return created, nil
			}
		}
		return nil, err
	}
	return account, nil
}

// UpdateProfile changes the description of the account of the kind.
//
// The rules are the ones of the upstream
// SystemAccountService.updateCorrespondingUserProfile: the account is made
// when it is not there yet, a description that was not sent leaves the one of
// the account alone, a description that was sent as null clears it, and a
// description that was sent with a value changes it.
func (s *Service) UpdateProfile(ctx context.Context, kind string, description user.Optional[string]) (*sqlc.User, error) {
	account, err := s.Fetch(ctx, kind)
	if err != nil {
		return nil, err
	}

	if description.Set {
		var value any
		if !description.Null {
			value = description.Value
		}
		var description *string
		if value != nil {
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("systemaccount: the description is not a text")
			}
			description = &text
		}
		err := s.queries.SystemAccountUpdateDescription(ctx, sqlc.SystemAccountUpdateDescriptionParams{
			UserID:      account.ID,
			Description: description,
		})
		if err != nil {
			return nil, fmt.Errorf("systemaccount: change the description: %w", err)
		}
	}

	return s.find(ctx, kind)
}

// find returns the account of the kind.
//
// It returns nil when the account is not there.
func (s *Service) find(ctx context.Context, kind string) (*sqlc.User, error) {
	userID, err := s.queries.SystemAccountOfKind(ctx, kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("systemaccount: look up the account: %w", err)
	}

	account, err := s.accounts.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, nil
	}
	return account, nil
}

// create makes the account of the kind.
//
// The rules are the ones of the upstream
// SystemAccountService.createCorrespondingUser: the name of the account holds
// a point, so that the backend knows it is an account of the system, the
// account is locked, a bot and out of the reach of a search, and it holds a
// key pair of its own.
//
// Source: packages/backend/src/core/SystemAccountService.ts
func (s *Service) create(ctx context.Context, kind string) (*sqlc.User, error) {
	username := "system." + kind
	usernameLower := strings.ToLower(username)

	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}

	// The upstream backend gives the account a password that nobody knows, so
	// that nobody may sign in with it.
	password, err := secure.Upper(32)
	if err != nil {
		return nil, fmt.Errorf("systemaccount: generate the password: %w", err)
	}
	hash, err := passwd.Hash(password)
	if err != nil {
		return nil, fmt.Errorf("systemaccount: hash the password: %w", err)
	}

	// The upstream backend gives the account a token of its own.
	secret, err := secure.Lower(16)
	if err != nil {
		return nil, fmt.Errorf("systemaccount: generate the token: %w", err)
	}

	// The upstream backend gives the account a key pair of its own, so that
	// the account signs the documents of the instance. An account of the
	// system without a key signs nothing, and every delivery of it fails with
	// an account that holds no key.
	//
	// Source: packages/backend/src/core/SystemAccountService.ts
	pair, err := keypair.Generate()
	if err != nil {
		return nil, fmt.Errorf("systemaccount: generate the key pair: %w", err)
	}

	id := mid.AID(time.Now())

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		exists, err := q.SystemAccountUsernameTaken(ctx, usernameLower)
		if err != nil {
			return fmt.Errorf("systemaccount: check the username: %w", err)
		}
		if exists {
			return ErrNoSuchAccount
		}

		err = q.SystemAccountCreate(ctx, sqlc.SystemAccountCreateParams{
			ID:            id,
			Username:      username,
			UsernameLower: usernameLower,
			Name:          instance.Name,
			Token:         &secret,
		})
		if err != nil {
			return fmt.Errorf("systemaccount: insert the account: %w", err)
		}

		err = q.SystemAccountCreateKeypair(ctx, sqlc.SystemAccountCreateKeypairParams{
			UserID:     id,
			PublicKey:  pair.PublicKeyPEM,
			PrivateKey: pair.PrivateKeyPEM,
		})
		if err != nil {
			return fmt.Errorf("systemaccount: insert the key pair of the account: %w", err)
		}

		err = q.SystemAccountCreateProfile(ctx, sqlc.SystemAccountCreateProfileParams{
			UserID:   id,
			Password: &hash,
		})
		if err != nil {
			return fmt.Errorf("systemaccount: insert the profile: %w", err)
		}

		err = q.SystemAccountCreateUsedUsername(ctx, usernameLower)
		if err != nil {
			return fmt.Errorf("systemaccount: insert the used username: %w", err)
		}

		err = q.SystemAccountCreateRow(ctx, sqlc.SystemAccountCreateRowParams{
			ID:     mid.AID(time.Now()),
			UserID: id,
			Type:   kind,
		})
		if err != nil {
			return fmt.Errorf("systemaccount: insert the account of the system: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.accounts.FindByID(ctx, id)
}
