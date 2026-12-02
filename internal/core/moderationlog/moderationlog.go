/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package moderationlog records the actions of the moderators of the instance.
//
// The upstream implementation lives in the ModerationLogService
// (packages/backend/src/core/ModerationLogService.ts). The port keeps the same
// table, so that the rows of the upstream backend stay readable.
package moderationlog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// Service writes the log of the moderators.
type Service struct {
	queries *sqlc.Queries
	// accounts packs the moderator of an action.
	//
	// It holds nothing in a service that only writes the log, because the
	// packing of an account needs the settings of the instance.
	accounts *user.Service
}

// New returns a service that writes to the given queries.
func New(queries *sqlc.Queries) *Service {
	return &Service{queries: queries}
}

// NewPacker returns a service that reads the log of the moderators.
//
// The accounts of the moderators are packed with the given service, because
// the packing of an account needs the settings of the instance.
func NewPacker(queries *sqlc.Queries, accounts *user.Service) *Service {
	return &Service{queries: queries, accounts: accounts}
}

// Log records an action of a moderator.
//
// The rules are the ones of the upstream ModerationLogService: the action has
// a kind and a document that holds the details of it.
func (s *Service) Log(ctx context.Context, moderatorID, kind string, info map[string]any) error {
	if info == nil {
		info = map[string]any{}
	}

	raw, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("moderationlog: read the details of the action: %w", err)
	}

	err = s.queries.ModerationLogCreate(ctx, sqlc.ModerationLogCreateParams{
		ID:     mid.AID(time.Now()),
		UserID: moderatorID,
		Type:   kind,
		Info:   raw,
	})
	if err != nil {
		return fmt.Errorf("moderationlog: write the action: %w", err)
	}

	return nil
}

// ListOptions describes a request for a list of the actions of the moderators.
type ListOptions struct {
	// Limit is the number of the actions of the list.
	Limit int
	// SinceID is the identifier of the newest action of the list.
	SinceID *string
	// UntilID is the identifier of the oldest action of the list.
	UntilID *string
	// SinceDate is the moment of the newest action of the list.
	SinceDate *time.Time
	// UntilDate is the moment of the oldest action of the list.
	UntilDate *time.Time
	// Type keeps only the actions of that kind.
	Type *string
	// UserID keeps only the actions of that moderator.
	UserID *string
	// Search keeps only the actions whose details hold that text.
	Search *string
}

// List returns the actions of the moderators that match the given options.
//
// The rules are the ones of the upstream admin/show-moderation-logs endpoint:
// the order of the list is the one of the pagination, and the kind of the
// action, the moderator and the text of the details narrow the list down.
func (s *Service) List(ctx context.Context, opts ListOptions) ([]sqlc.ModerationLog, error) {
	// The ends of the list are resolved by the shared rule of the
	// pagination, because a client that names an identifier and a moment
	// gets the list the identifier describes, which is the list the upstream
	// backend gives it.
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   opts.SinceID,
		UntilID:   opts.UntilID,
		SinceDate: opts.SinceDate,
		UntilDate: opts.UntilDate,
	})

	params := sqlc.ModerationLogListParams{
		Type:    opts.Type,
		UserID:  opts.UserID,
		Limit:   int32(opts.Limit),
		SinceID: bounds.SinceID,
		UntilID: bounds.UntilID,
	}
	if opts.Search != nil {
		search := "%" + escapeLike(*opts.Search) + "%"
		params.Search = &search
	}

	// The order of the list is the order of the pagination: a list that names
	// the newest row of it walks down the list, and a list that names the
	// oldest one walks up.
	var (
		logs []sqlc.ModerationLog
		err  error
	)
	if bounds.Ascending {
		asc := sqlc.ModerationLogListAscParams(params)
		logs, err = s.queries.ModerationLogListAsc(ctx, asc)
	} else {
		logs, err = s.queries.ModerationLogList(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("moderationlog: read the actions: %w", err)
	}
	return logs, nil
}

// Pack renders an action of a moderator in the packed form that the API
// returns.
//
// The rules are the ones of the upstream ModerationLogEntityService: the
// moderator is packed in the detailed schema of the upstream backend, and the
// moment of the action is the one of its identifier.
func (s *Service) Pack(ctx context.Context, log *sqlc.ModerationLog) (map[string]any, error) {
	packed, err := s.PackMany(ctx, []sqlc.ModerationLog{*log})
	if err != nil {
		return nil, err
	}
	return packed[0], nil
}

// PackMany renders a list of actions in one batch.
//
// The moderators of the actions are read and packed for the whole list rather
// than once per action, so a page costs one round of queries.
func (s *Service) PackMany(ctx context.Context, logs []sqlc.ModerationLog) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(logs))
	if len(logs) == 0 {
		return out, nil
	}

	var accounts map[string]map[string]any
	if s.accounts != nil {
		ids := make([]string, 0, len(logs))
		for i := range logs {
			ids = append(ids, logs[i].UserID)
		}

		found, err := s.accounts.FindByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		packed, err := s.accounts.PackMany(ctx, found, user.PackOptions{Schema: user.SchemaDetailed})
		if err != nil {
			return nil, err
		}
		accounts = make(map[string]map[string]any, len(found))
		for i := range found {
			accounts[found[i].ID] = packed[i]
		}
	}

	for i := range logs {
		log := &logs[i]

		createdAt, err := mid.ParseAID(log.ID)
		if err != nil {
			return nil, fmt.Errorf("moderationlog: read the moment of the action: %w", err)
		}

		info := map[string]any{}
		if len(log.Info) > 0 {
			if err := json.Unmarshal(log.Info, &info); err != nil {
				info = map[string]any{}
			}
		}

		var packedUser any
		if s.accounts != nil {
			packedUser = accounts[log.UserID]
		}

		out = append(out, map[string]any{
			"id":        log.ID,
			"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"type":      log.Type,
			"info":      info,
			"userId":    log.UserID,
			"user":      packedUser,
		})
	}

	return out, nil
}

// escapeLike escapes the characters that a pattern of the database holds
// apart.
//
// The rules are the ones of the upstream sql-like-escape.
func escapeLike(text string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(text)
}
