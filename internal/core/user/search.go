/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The moment that tells an active account from an inactive one.
//
// The upstream backend calls an account active when it was updated within the
// last thirty days.
const activeThresholdDays = 30

// SearchOptions describes a search of the accounts.
type SearchOptions struct {
	// Query is the text that the accounts hold.
	Query string
	// Offset is the number of accounts that the search skips.
	Offset int
	// Limit is the number of accounts that the search returns.
	Limit int
	// Origin names the instances the accounts live on.
	//
	// It is `local`, `remote` or `combined`.
	Origin string
	// Me is the account that searches.
	//
	// The accounts it muted are left out of the result.
	Me *sqlc.User
}

// Directory returns the accounts of the instance.
//
// The directory of the network lists the accounts of the instance and the
// accounts of the other instances, and it lists them by the number of the
// accounts that follow them.
//
// The port has no directory of its own, so the accounts are read out of the
// table of the accounts, and they are the ones that were active lately, which
// is the rule the upstream backend holds for the accounts of its own search.
//
// Source: packages/backend/src/server/api/endpoints/users/directory.ts
func (s *Service) Directory(ctx context.Context, opts DirectoryOptions) ([]*sqlc.User, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 40
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	params := sqlc.UserDirectoryParams{
		Threshold: sqlc.At(time.Now().Add(-activeThresholdDays * 24 * time.Hour)),
		Limit:     int32(limit),
		Offset:    int32(offset),
	}

	// The directory of the network keeps the accounts of the other instances
	// apart from the accounts of this one.
	if opts.Origin == "local" || opts.Origin == "remote" {
		origin := opts.Origin
		params.Origin = &origin
	}

	if opts.Me != nil {
		params.MeID = &opts.Me.ID
	}

	accounts, err := s.queries.UserDirectory(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("user: read the directory: %w", err)
	}

	out := make([]*sqlc.User, 0, len(accounts))
	for i := range accounts {
		out = append(out, &accounts[i])
	}
	return out, nil
}

// DirectoryOptions holds the values of a directory.
type DirectoryOptions struct {
	// Limit is the number of accounts that the directory returns.
	Limit int
	// Offset is the number of accounts that the directory skips.
	Offset int
	// Origin names the instances the accounts live on.
	//
	// It is `local`, `remote` or `combined`.
	Origin string
	// Me is the account that reads the directory.
	//
	// The accounts it muted are left out of the result.
	Me *sqlc.User
}

// Search returns the accounts that hold the given text.
//
// The rules are the ones of the upstream UserSearchService.search.
func (s *Service) Search(ctx context.Context, opts SearchOptions) ([]*sqlc.User, error) {
	query := strings.TrimSpace(opts.Query)

	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	threshold := time.Now().Add(-activeThresholdDays * 24 * time.Hour)

	users, err := s.searchByName(ctx, query, threshold, opts, limit, offset)
	if err != nil {
		return nil, err
	}

	// The upstream backend looks for the accounts of the description of the
	// profile as well, when the accounts of the name did not fill the result.
	if len(users) < limit {
		profiles, err := s.searchByProfile(ctx, query, threshold, opts, limit, offset)
		if err != nil {
			return nil, err
		}
		users = append(users, profiles...)
	}

	return users, nil
}

// searchByName returns the accounts whose name holds the given text.
//
// The rules are the ones of the upstream nameQuery of the UserSearchService.
func (s *Service) searchByName(ctx context.Context, query string, threshold time.Time, opts SearchOptions, limit, offset int) ([]*sqlc.User, error) {
	params := sqlc.UserSearchByNameParams{
		Threshold:   sqlc.At(threshold),
		NamePattern: "%" + likeEscape(query) + "%",
		Limit:       int32(limit),
		Offset:      int32(offset),
	}

	// The upstream backend looks for the name of the account as well, when the
	// query is the name of an account.
	var usernamePattern *string
	switch {
	case isUsernameQuery(query):
		pattern := likeEscape(strings.ToLower(strings.TrimPrefix(query, "@"))) + "%"
		usernamePattern = &pattern
	case ValidateLocalUsername(query):
		pattern := "%" + likeEscape(strings.ToLower(query)) + "%"
		usernamePattern = &pattern
	}
	params.UsernamePattern = usernamePattern

	// The upstream backend keeps the accounts of the other instances apart
	// from the accounts of this one.
	if opts.Origin == "local" || opts.Origin == "remote" {
		origin := opts.Origin
		params.Origin = &origin
	}

	if opts.Me != nil {
		params.MeID = &opts.Me.ID
	}

	return s.readUsers(s.queries.UserSearchByName(ctx, params))
}

// searchByProfile returns the accounts whose description holds the given text.
//
// The rules are the ones of the upstream profQuery of the UserSearchService.
func (s *Service) searchByProfile(ctx context.Context, query string, threshold time.Time, opts SearchOptions, limit, offset int) ([]*sqlc.User, error) {
	params := sqlc.UserSearchByProfileParams{
		ProfilePattern: "%" + likeEscape(query) + "%",
		Threshold:      sqlc.At(threshold),
		Limit:          int32(limit),
		Offset:         int32(offset),
	}

	// The upstream backend keeps the accounts of the other instances apart
	// from the accounts of this one, and it filters them out of the profile
	// of the account as well.
	if opts.Origin == "local" || opts.Origin == "remote" {
		origin := opts.Origin
		params.Origin = &origin
	}

	if opts.Me != nil {
		params.MeID = &opts.Me.ID
	}

	return s.readUsers(s.queries.UserSearchByProfile(ctx, params))
}

// readUsers lays the rows of a search out as the pointers the domain answers.
func (s *Service) readUsers(rows []sqlc.User, err error) ([]*sqlc.User, error) {
	if err != nil {
		return nil, fmt.Errorf("user: search the accounts: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// UsernameAndHostOptions describes a search of the accounts by their name and
// their instance.
type UsernameAndHostOptions struct {
	// Username is the beginning of the name of the accounts.
	Username *string
	// Host is the beginning of the instance of the accounts.
	Host *string
	// Limit is the number of accounts the search returns.
	Limit int
	// Me is the account that searches.
	//
	// The accounts it follows come first in the result.
	Me *sqlc.User
}

// SearchByUsernameAndHost returns the accounts whose name and instance match.
//
// The rules are the ones of the upstream UserSearchService.searchByUsernameAndHost:
// the accounts that the caller follows come first, and the accounts that were
// updated recently come before the accounts that were not.
func (s *Service) SearchByUsernameAndHost(ctx context.Context, opts UsernameAndHostOptions) ([]*sqlc.User, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 10
	}

	params := sqlc.UserSearchByUsernameAndHostParams{
		Threshold: sqlc.At(time.Now().Add(-activeThresholdDays * 24 * time.Hour)),
		Limit:     int32(limit),
	}

	if opts.Username != nil {
		pattern := likeEscape(strings.ToLower(*opts.Username)) + "%"
		params.UsernamePattern = &pattern
	}

	// The upstream backend keeps the accounts of the other instances apart
	// from the accounts of this one. An empty host names no instance at all,
	// and the dot and the name of this instance name the accounts of this
	// instance, whose host is not set.
	if opts.Host != nil && *opts.Host != "" {
		if s.isLocalHost(*opts.Host) {
			params.LocalHost = true
		} else {
			// The name of an instance is written in the punycode in the
			// column, so a caller that names it in the text of its own
			// alphabet is read in the punycode as well.
			//
			// Source: packages/backend/src/core/UserSearchService.ts
			pattern := likeEscape(strings.ToLower(s.punyHost(*opts.Host))) + "%"
			params.HostPattern = &pattern
		}
	}

	if opts.Me != nil {
		params.MeID = &opts.Me.ID
	}

	rows, err := s.queries.UserSearchByUsernameAndHost(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("user: search the accounts: %w", err)
	}

	out := make([]*sqlc.User, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// punyHost writes the name of a host in the punycode.
//
// The upstream backend compares the names of the hosts in the punycode,
// because the names of them may be written in different ways.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *Service) punyHost(host string) string {
	return federatedinstance.ToPuny(host)
}

// isLocalHost reports whether the name names this instance.
//
// The upstream backend takes the dot and the name of the instance for the
// accounts of this instance.
func (s *Service) isLocalHost(host string) bool {
	if host == "." {
		return true
	}
	if s.cfg != nil {
		if s.cfg.Host != "" && strings.EqualFold(host, s.cfg.Host) {
			return true
		}
		if url := s.cfg.URL; url != "" {
			if trimmed := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"); trimmed != "" {
				if name, _, found := strings.Cut(trimmed, ":"); found && strings.EqualFold(host, name) {
					return true
				}
			}
		}
	}
	return false
}

// isUsernameQuery reports whether the query is the name of an account.
//
// The rules are the ones of the upstream search: a query that starts with an
// at sign and that holds no other one names an account.
func isUsernameQuery(query string) bool {
	return strings.HasPrefix(query, "@") && !strings.Contains(query, " ") &&
		!strings.Contains(query[1:], "@")
}

// likeEscape renders the text of a pattern of a search.
//
// The rules are the ones of the upstream sqlLikeEscape: the wildcards of the
// pattern are escaped, so that the query holds them as they are.
func likeEscape(value string) string {
	escaped := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	).Replace(value)
	return escaped
}
