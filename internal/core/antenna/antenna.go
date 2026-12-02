/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package antenna holds the antennas of an account, the saved searches that
// watch the notes of the instance.
//
// The upstream implementation lives in
// packages/backend/src/core/AntennaService.ts and
// packages/backend/src/core/entities/AntennaEntityService.ts. The feature was
// retired and its table with it, so the table comes back with
// migrations/0056 and the package starts from it.
//
// The upstream backend pushes every note into the timelines of the antennas it
// matches, and the read of an antenna answers that stored timeline. This port
// reads the notes of the antenna out of the notes of the instance instead, the
// way it reads every other timeline, so an antenna watches the notes that came
// after it was made and holds no storage of its own.
//
// The package holds the rules and the table; the limits of a role are read by
// the endpoint and handed in, because a service that reads the policies of an
// account would need the role domain, and the role domain reads the accounts.
package antenna

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

// The sources of an antenna, named the way the schema names them.
const (
	// SrcHome watches the notes of the timeline of the owner.
	SrcHome = "home"
	// SrcAll watches the notes of the whole instance.
	SrcAll = "all"
	// SrcUsers watches the accounts the antenna names.
	SrcUsers = "users"
	// SrcList watches the members of a list of accounts of the owner.
	SrcList = "list"
	// SrcUsersBlacklist watches every account but the ones the antenna
	// names.
	SrcUsersBlacklist = "users_blacklist"
)

// The errors a caller reacts to.
var (
	// ErrNoSuchAntenna is returned when the antenna is not there or belongs
	// to another account.
	ErrNoSuchAntenna = errors.New("antenna: the antenna is not there")
	// ErrNoSuchUserList is returned when the list the antenna watches is not
	// there or belongs to another account.
	ErrNoSuchUserList = errors.New("antenna: the list of accounts is not there")
	// ErrTooManyAntennas is returned when the account owns as many antennas
	// as its role allows.
	ErrTooManyAntennas = errors.New("antenna: the account owns as many antennas as its role allows")
	// ErrEmptyKeyword is returned when neither the keywords nor the excluded
	// keywords hold a word.
	ErrEmptyKeyword = errors.New("antenna: the antenna holds no keyword")
)

// Service keeps the antennas of the accounts of the instance.
type Service struct {
	queries *sqlc.Queries
	pool    *db.Pool
	cfg     *config.Config
}

// NewService returns a Service that works on the given pool and queries.
func NewService(pool *db.Pool, queries *sqlc.Queries, cfg *config.Config) *Service {
	return &Service{queries: queries, pool: pool, cfg: cfg}
}

// Params is the description of an antenna a caller makes or changes.
type Params struct {
	// Name is the name the owner gives the antenna.
	Name string
	// Src is the source of the notes of the antenna.
	Src string
	// UserListID names the list the antenna watches, and it is nothing for
	// an antenna of another source.
	UserListID *string
	// Keywords holds the words a note must hold, as groups of words that
	// must all be in the note.
	Keywords [][]string
	// ExcludeKeywords holds the words that keep a note out, in the same
	// groups.
	ExcludeKeywords [][]string
	// Users holds the accounts the source names, as accts.
	Users []string
	// CaseSensitive compares the keywords with the case of the note.
	CaseSensitive bool
	// LocalOnly keeps only the notes of the accounts of this instance.
	LocalOnly bool
	// ExcludeBots leaves out the notes of the accounts marked as bots.
	ExcludeBots bool
	// WithReplies keeps the replies of the notes.
	WithReplies bool
	// WithFile keeps only the notes that hold a file.
	WithFile bool
	// ExcludeNotesInSensitiveChannel leaves out the notes of a channel
	// marked as sensitive.
	ExcludeNotesInSensitiveChannel bool
}

// Patch is the description of the changes of an antenna.
//
// A field that is nil is a field the caller did not name, and the value of the
// antenna stays as it was. The identifier of the list is the one field whose
// empty value is a value of its own: an empty string clears the list.
type Patch struct {
	Name                           *string
	Src                            *string
	UserListID                     *string
	Keywords                       [][]string
	ExcludeKeywords                [][]string
	Users                          []string
	CaseSensitive                  *bool
	LocalOnly                      *bool
	ExcludeBots                    *bool
	WithReplies                    *bool
	WithFile                       *bool
	ExcludeNotesInSensitiveChannel *bool
}

// NoteOptions describes a page of the notes of an antenna.
type NoteOptions struct {
	// Limit is the number of notes the page holds.
	Limit int
	// SinceID is the identifier the page starts at.
	SinceID *string
	// UntilID is the identifier the page stops at.
	UntilID *string
	// SinceDate is the moment the page starts at.
	SinceDate *time.Time
	// UntilDate is the moment the page stops at.
	UntilDate *time.Time
}

// Create makes an antenna of the account.
//
// The rules are the ones of the upstream antennas/create endpoint: an antenna
// holds a keyword somewhere, an account may not own more antennas than its
// role allows, and an antenna of a list watches a list of its own owner.
func (s *Service) Create(ctx context.Context, owner *sqlc.User, params Params, limit int) (*sqlc.Antenna, error) {
	if emptyKeywords(params.Keywords, params.ExcludeKeywords) {
		return nil, ErrEmptyKeyword
	}

	count, err := s.queries.AntennaCountOfOwner(ctx, owner.ID)
	if err != nil {
		return nil, fmt.Errorf("antenna: count the antennas: %w", err)
	}
	if count >= int64(limit) {
		return nil, ErrTooManyAntennas
	}

	listID, err := s.listOf(ctx, owner, params.Src, params.UserListID)
	if err != nil {
		return nil, err
	}

	keywords, err := encodeGroups(params.Keywords)
	if err != nil {
		return nil, err
	}
	excluded, err := encodeGroups(params.ExcludeKeywords)
	if err != nil {
		return nil, err
	}

	created, err := s.queries.AntennaCreate(ctx, sqlc.AntennaCreateParams{
		ID:                      mid.AID(time.Now()),
		UserID:                  owner.ID,
		Name:                    params.Name,
		Src:                     sqlc.AntennaSrcEnum(params.Src),
		UserListID:              listID,
		Keywords:                keywords,
		ExcludeKeywords:         excluded,
		Users:                   s.accts(params.Users),
		CaseSensitive:           params.CaseSensitive,
		LocalOnly:               params.LocalOnly,
		ExcludeBots:             params.ExcludeBots,
		WithReplies:             params.WithReplies,
		WithFile:                params.WithFile,
		ExcludeSensitiveChannel: params.ExcludeNotesInSensitiveChannel,
	})
	if err != nil {
		return nil, fmt.Errorf("antenna: write the antenna: %w", err)
	}
	return &created, nil
}

// Update changes the properties of an antenna of the account.
//
// The rules are the ones of the upstream antennas/update endpoint: the fields
// the caller does not name stay as they were, the keywords the caller names
// have to hold a word, and a list the antenna watches has to be a list of its
// owner.
func (s *Service) Update(ctx context.Context, owner *sqlc.User, antennaID string, patch Patch) (*sqlc.Antenna, error) {
	found, err := s.Show(ctx, owner.ID, antennaID)
	if err != nil {
		return nil, err
	}

	src := found.Src
	if patch.Src != nil {
		src = sqlc.AntennaSrcEnum(*patch.Src)
	}

	keywords := found.Keywords
	if patch.Keywords != nil {
		keywords, err = encodeGroups(patch.Keywords)
		if err != nil {
			return nil, err
		}
	}
	excluded := found.ExcludeKeywords
	if patch.ExcludeKeywords != nil {
		excluded, err = encodeGroups(patch.ExcludeKeywords)
		if err != nil {
			return nil, err
		}
	}

	// The upstream endpoint refuses the change only when the caller names the
	// two groups of words, because a change that touches one of them may keep
	// the other as the words of the antenna.
	if patch.Keywords != nil && patch.ExcludeKeywords != nil && emptyGroups(patch.Keywords, patch.ExcludeKeywords) {
		return nil, ErrEmptyKeyword
	}

	listID := found.UserListID
	if patch.UserListID != nil {
		var wanted *string
		if *patch.UserListID != "" {
			wanted = patch.UserListID
		}
		listID, err = s.listOf(ctx, owner, string(src), wanted)
		if err != nil {
			return nil, err
		}
	}

	name := found.Name
	if patch.Name != nil {
		name = *patch.Name
	}
	users := found.Users
	if patch.Users != nil {
		users = s.accts(patch.Users)
	}

	if err := s.queries.AntennaUpdate(ctx, sqlc.AntennaUpdateParams{
		Name:                    name,
		Src:                     src,
		UserListID:              listID,
		Keywords:                keywords,
		ExcludeKeywords:         excluded,
		Users:                   users,
		CaseSensitive:           flagOf(patch.CaseSensitive, found.CaseSensitive),
		LocalOnly:               flagOf(patch.LocalOnly, found.LocalOnly),
		ExcludeBots:             flagOf(patch.ExcludeBots, found.ExcludeBots),
		WithReplies:             flagOf(patch.WithReplies, found.WithReplies),
		WithFile:                flagOf(patch.WithFile, found.WithFile),
		ExcludeSensitiveChannel: flagOf(patch.ExcludeNotesInSensitiveChannel, found.ExcludeNotesInSensitiveChannel),
		ID:                      antennaID,
		UserID:                  owner.ID,
	}); err != nil {
		return nil, fmt.Errorf("antenna: change the antenna: %w", err)
	}

	return s.Show(ctx, owner.ID, antennaID)
}

// Delete takes an antenna of the account away.
//
// The rules are the ones of the upstream antennas/delete endpoint.
func (s *Service) Delete(ctx context.Context, ownerID, antennaID string) error {
	if _, err := s.Show(ctx, ownerID, antennaID); err != nil {
		return err
	}
	if err := s.queries.AntennaDelete(ctx, sqlc.AntennaDeleteParams{ID: antennaID, UserID: ownerID}); err != nil {
		return fmt.Errorf("antenna: delete the antenna: %w", err)
	}
	return nil
}

// List returns the antennas of an account.
//
// The rules are the ones of the upstream antennas/list endpoint: the antennas
// of the caller are the only ones it answers, newest first.
func (s *Service) List(ctx context.Context, ownerID string) ([]sqlc.Antenna, error) {
	rows, err := s.queries.AntennaListOfOwner(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("antenna: read the antennas: %w", err)
	}
	return rows, nil
}

// Count returns the number of antennas an account owns.
func (s *Service) Count(ctx context.Context, ownerID string) (int64, error) {
	count, err := s.queries.AntennaCountOfOwner(ctx, ownerID)
	if err != nil {
		return 0, fmt.Errorf("antenna: count the antennas: %w", err)
	}
	return count, nil
}

// Show returns an antenna of an account.
//
// The rules are the ones of the upstream antennas/show endpoint: an antenna
// belongs to one account, and another account that names it is told that it is
// not there.
func (s *Service) Show(ctx context.Context, ownerID, antennaID string) (*sqlc.Antenna, error) {
	found, err := s.queries.AntennaFindOfOwner(ctx, sqlc.AntennaFindOfOwnerParams{ID: antennaID, UserID: ownerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSuchAntenna
	}
	if err != nil {
		return nil, fmt.Errorf("antenna: read the antenna: %w", err)
	}
	return &found, nil
}

// Notes returns a page of the notes of an antenna.
//
// The read marks the antenna as used, which the upstream endpoint does before
// it answers, so that an antenna the owner reads stays active.
func (s *Service) Notes(ctx context.Context, owner *sqlc.User, found *sqlc.Antenna, opts NoteOptions) ([]*sqlc.Note, error) {
	// The notes of an antenna are the notes of its owner alone, and a caller
	// that hands in the antenna of another account is answered the way a
	// caller that names an antenna that is not there is.
	if found.UserID != owner.ID {
		return nil, ErrNoSuchAntenna
	}

	if err := s.queries.AntennaTouch(ctx, sqlc.AntennaTouchParams{ID: found.ID, UserID: owner.ID}); err != nil {
		return nil, fmt.Errorf("antenna: mark the antenna as used: %w", err)
	}

	muted, err := s.queries.TimelineMutedChannels(ctx, owner.ID)
	if err != nil {
		return nil, fmt.Errorf("antenna: read the muted channels: %w", err)
	}

	since, until, ascending := notequery.Page(opts.SinceID, opts.UntilID, opts.SinceDate, opts.UntilDate)
	params := sqlc.AntennaTimelineParams{
		AntennaID:     found.ID,
		LocalHost:     strings.ToLower(s.cfg.Host),
		Users:         s.accts(found.Users),
		MutedChannels: nonNil(muted),
		SinceID:       since,
		UntilID:       until,
		Limit:         notequery.Limit(opts.Limit),
	}

	var rows []sqlc.Note
	if ascending {
		rows, err = s.queries.AntennaTimelineAscending(ctx, sqlc.AntennaTimelineAscendingParams(params))
	} else {
		rows, err = s.queries.AntennaTimeline(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("antenna: read the notes: %w", err)
	}
	return notePointers(rows), nil
}

// listOf reads the list an antenna watches.
//
// The list of an antenna of another source is nothing, and a list the caller
// does not own is refused: the upstream endpoint refuses it with a message of
// its own, so that a caller learns that the list is not there rather than that
// the antenna is not.
func (s *Service) listOf(ctx context.Context, owner *sqlc.User, src string, listID *string) (*string, error) {
	if src != SrcList || listID == nil {
		return nil, nil
	}
	if _, err := s.queries.UserListOfOwner(ctx, sqlc.UserListOfOwnerParams{ID: *listID, UserID: owner.ID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNoSuchUserList
		}
		return nil, fmt.Errorf("antenna: read the list of accounts: %w", err)
	}
	return listID, nil
}

// accts renders the accounts of an antenna the way the statement compares
// them.
//
// The upstream backend compares the accounts as a full address, which names
// the instance of a local account as well: an account of this instance is the
// name of it and the host of the instance, and an account of another instance
// is the name of it and the host of that one.
func (s *Service) accts(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		username, host := user.ParseAcct(name)
		if username == "" {
			continue
		}
		if host == nil || *host == "" {
			out = append(out, strings.ToLower(username)+"@"+strings.ToLower(s.cfg.Host))
			continue
		}
		out = append(out, strings.ToLower(username)+"@"+strings.ToLower(*host))
	}
	return out
}

// emptyKeywords tells whether the two groups of words hold no word at all.
func emptyKeywords(keywords, excluded [][]string) bool {
	return emptyGroups(keywords, excluded)
}

// emptyGroups tells whether the groups of words hold no word at all.
//
// The upstream endpoint flattens the two groups and asks whether every word is
// empty, so no group at all is the same answer as a group of empty words.
func emptyGroups(keywords, excluded [][]string) bool {
	for _, group := range keywords {
		for _, word := range group {
			if word != "" {
				return false
			}
		}
	}
	for _, group := range excluded {
		for _, word := range group {
			if word != "" {
				return false
			}
		}
	}
	return true
}

// encodeGroups renders groups of words for the jsonb column.
func encodeGroups(groups [][]string) ([]byte, error) {
	if groups == nil {
		groups = [][]string{}
	}
	encoded, err := json.Marshal(groups)
	if err != nil {
		return nil, fmt.Errorf("antenna: encode the keywords: %w", err)
	}
	return encoded, nil
}

// flagOf takes the value of a flag, or the value it had.
func flagOf(value *bool, current bool) bool {
	if value == nil {
		return current
	}
	return *value
}

// nonNil turns a list of nothing into the empty list the statement reads.
func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// notePointers returns the notes of a page as pointers.
func notePointers(rows []sqlc.Note) []*sqlc.Note {
	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out
}
