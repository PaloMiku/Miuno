/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package avatardecoration reads and writes the decorations of the avatars of
// the instance.
//
// The rules are the ones of the upstream AvatarDecorationService
// (packages/backend/src/core/AvatarDecorationService.ts).
package avatardecoration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// ErrNoSuchDecoration is returned when there is no such decoration.
var ErrNoSuchDecoration = errors.New("avatardecoration: no such decoration")

// Service reads and writes the decorations of the avatars of the instance.
type Service struct {
	queries *sqlc.Queries
}

// New returns a service that works on the given queries.
func New(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// All returns every decoration of the instance.
//
// The rules are the ones of the upstream AvatarDecorationService.getAll: the
// decorations are not filtered.
func (s *Service) All(ctx context.Context) ([]sqlc.AvatarDecoration, error) {
	rows, err := s.queries.AvatarDecorationAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("avatardecoration: list the decorations: %w", err)
	}
	return rows, nil
}

// FindByID returns the decoration with the given identifier.
//
// It returns nil when there is no such decoration.
func (s *Service) FindByID(ctx context.Context, id string) (*sqlc.AvatarDecoration, error) {
	decoration, err := s.queries.AvatarDecorationOf(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("avatardecoration: look up the decoration: %w", err)
	}
	return &decoration, nil
}

// CreateOptions describes a decoration to make.
type CreateOptions struct {
	// Name is the name of the decoration.
	Name string
	// Description describes the decoration.
	Description string
	// URL is the address of the picture of the decoration.
	URL string
	// RoleIDs holds the identifiers of the roles whose accounts may use the
	// decoration.
	RoleIDs []string
	// Category is the group the decoration is shown in.
	Category *string
}

// Create makes a decoration.
//
// The rules are the ones of the upstream AvatarDecorationService.create: the
// decoration has no moment of a change yet.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (*sqlc.AvatarDecoration, error) {
	now := time.Now()
	id := mid.AID(now)

	roles := opts.RoleIDs
	if roles == nil {
		roles = []string{}
	}

	err := s.queries.AvatarDecorationCreate(ctx, sqlc.AvatarDecorationCreateParams{
		ID:          id,
		URL:         opts.URL,
		Name:        opts.Name,
		Description: opts.Description,
		RoleIDs:     roles,
		Category:    opts.Category,
	})
	if err != nil {
		return nil, fmt.Errorf("avatardecoration: insert the decoration: %w", err)
	}

	return s.FindByID(ctx, id)
}

// Update changes a decoration.
//
// The rules are the ones of the upstream AvatarDecorationService.update: only
// the properties that the caller names change, and the moment of the change is
// always written.
func (s *Service) Update(ctx context.Context, id string, sets map[string]any) (*sqlc.AvatarDecoration, error) {
	params := sqlc.AvatarDecorationUpdateParams{ID: id}
	if value, ok := sets["url"]; ok {
		text, _ := value.(string)
		params.URL = &text
	}
	if value, ok := sets["name"]; ok {
		text, _ := value.(string)
		params.Name = &text
	}
	if value, ok := sets["description"]; ok {
		text, _ := value.(string)
		params.Description = &text
	}
	if value, ok := sets["roleIdsThatCanBeUsedThisDecoration"]; ok {
		roles, _ := value.([]string)
		params.RoleIDs = roles
	}
	if value, ok := sets["category"]; ok {
		if text, isText := value.(string); isText {
			params.Category = &text
		} else {
			// The caller named the category as nothing, and a category
			// that is nothing clears the category.
			params.ClearCategory = true
		}
	}

	if err := s.queries.AvatarDecorationUpdate(ctx, params); err != nil {
		return nil, fmt.Errorf("avatardecoration: update the decoration: %w", err)
	}

	return s.FindByID(ctx, id)
}

// Delete takes a decoration away.
//
// The rules are the ones of the upstream AvatarDecorationService.delete.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.queries.AvatarDecorationDelete(ctx, id); err != nil {
		return fmt.Errorf("avatardecoration: delete the decoration: %w", err)
	}
	return nil
}
