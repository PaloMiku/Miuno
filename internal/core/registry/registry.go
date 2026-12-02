/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package registry implements the registry of the instance.
//
// The upstream implementation lives in
// packages/backend/src/core/RegistryApiService.ts. It keeps the settings a
// client saves between the visits, for example the theme of the client, and
// separates the items of the instance from the items of an application by
// their domain.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ScopeAndDomain names the scopes of one domain.
//
// It mirrors the shape the upstream implementation answers the
// i/registry/scopes-with-domain endpoint with.
type ScopeAndDomain struct {
	// Domain names the application the scopes belong to. It is nil for the
	// scopes of the instance itself.
	Domain *string `json:"domain"`
	// Scopes holds the scopes, each of them a list of parts.
	Scopes [][]string `json:"scopes"`
}

// Service provides the operations of the registry.
type Service struct {
	pool    *db.Pool
	queries *sqlc.Queries
}

// NewService returns a Service that reads from the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries) *Service {
	return &Service{pool: pool, queries: queries}
}

// Set writes an item of the registry.
//
// The item is written when it is already there and inserted otherwise, the
// way the upstream implementation does it.
func (s *Service) Set(ctx context.Context, userID string, domain *string, scope []string, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("registry: read the value: %w", err)
	}

	if scope == nil {
		scope = []string{}
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)

		id, err := q.RegistryFindID(ctx, sqlc.RegistryFindIDParams{
			UserID: userID,
			Key:    key,
			Scope:  scope,
			Domain: domain,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("registry: look up the item: %w", err)
		}

		if err == nil {
			if err := q.RegistryUpdate(ctx, sqlc.RegistryUpdateParams{
				ID:    id,
				Value: encoded,
			}); err != nil {
				return fmt.Errorf("registry: write the item: %w", err)
			}
			return nil
		}

		if err := q.RegistryInsert(ctx, sqlc.RegistryInsertParams{
			ID:        mid.AID(time.Now()),
			UpdatedAt: sqlc.Now(),
			UserID:    userID,
			Key:       key,
			Scope:     scope,
			Domain:    domain,
			Value:     encoded,
		}); err != nil {
			return fmt.Errorf("registry: insert the item: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	return nil
}

// Item returns the item of the registry with the given key.
//
// It returns nil when no such item exists.
func (s *Service) Item(ctx context.Context, userID string, domain *string, scope []string, key string) (*sqlc.RegistryItem, error) {
	if scope == nil {
		scope = []string{}
	}

	item, err := s.queries.RegistryItem(ctx, sqlc.RegistryItemParams{
		UserID: userID,
		Key:    key,
		Scope:  scope,
		Domain: domain,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: look up the item: %w", err)
	}
	return &item, nil
}

// Items returns every item of the given scope.
//
// The items are ordered by their identifier, so that the order of the answer
// does not depend on the plan of the database. The upstream implementation
// leaves the order to the database.
func (s *Service) Items(ctx context.Context, userID string, domain *string, scope []string) ([]sqlc.RegistryItem, error) {
	if scope == nil {
		scope = []string{}
	}

	items, err := s.queries.RegistryItems(ctx, sqlc.RegistryItemsParams{
		UserID: userID,
		Scope:  scope,
		Domain: domain,
	})
	if err != nil {
		return nil, fmt.Errorf("registry: read the items: %w", err)
	}
	return items, nil
}

// Keys returns the keys of every item of the given scope.
func (s *Service) Keys(ctx context.Context, userID string, domain *string, scope []string) ([]string, error) {
	items, err := s.Items(ctx, userID, domain, scope)
	if err != nil {
		return nil, err
	}

	out := []string{}
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out, nil
}

// ScopesAndDomains returns the scopes of a user, grouped by their domain.
//
// The upstream implementation compares the scopes by their parts joined with
// a dot, so that two scopes with the same parts are the same scope.
func (s *Service) ScopesAndDomains(ctx context.Context, userID string) ([]ScopeAndDomain, error) {
	rows, err := s.queries.RegistryScopes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("registry: read the scopes: %w", err)
	}

	out := []ScopeAndDomain{}
	for _, row := range rows {
		found := false
		for i := range out {
			if !sameDomain(out[i].Domain, row.Domain) {
				continue
			}
			found = true
			if !hasScope(out[i].Scopes, row.Scope) {
				out[i].Scopes = append(out[i].Scopes, row.Scope)
			}
			break
		}
		if !found {
			out = append(out, ScopeAndDomain{
				Domain: row.Domain,
				Scopes: [][]string{row.Scope},
			})
		}
	}
	return out, nil
}

// Remove deletes the item of the registry with the given key.
//
// The upstream implementation deletes every item that matches, which is one
// item at most, because the key and the scope identify an item.
func (s *Service) Remove(ctx context.Context, userID string, domain *string, scope []string, key string) error {
	if scope == nil {
		scope = []string{}
	}

	if err := s.queries.RegistryRemove(ctx, sqlc.RegistryRemoveParams{
		UserID: userID,
		Key:    key,
		Scope:  scope,
		Domain: domain,
	}); err != nil {
		return fmt.Errorf("registry: delete the item: %w", err)
	}
	return nil
}

// sameDomain reports whether two domains are the same.
func sameDomain(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// hasScope reports whether the list of scopes holds the scope.
//
// The upstream implementation compares the scopes by their parts joined with
// a dot.
func hasScope(scopes [][]string, scope []string) bool {
	for _, other := range scopes {
		if joinScope(other) == joinScope(scope) {
			return true
		}
	}
	return false
}

// joinScope joins the parts of a scope.
func joinScope(scope []string) string {
	out := ""
	for i, part := range scope {
		if i > 0 {
			out += "."
		}
		out += part
	}
	return out
}
