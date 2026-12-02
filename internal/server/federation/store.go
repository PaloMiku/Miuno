/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// The queries of the federation.
//
// The upstream backend reads the objects of the federation with the
// repositories of its database, and the port reads them with the queries of
// this file, because the models of the instance are still being ported.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts,
// packages/backend/src/server/WellKnownServerService.ts

// findLocalUser returns the account of the instance with the given
// identifier.
//
// It returns nil when no such account exists.
//
// The upstream backend reads the account with the query that names the
// identifier of it and the host of it, and the port reads the account of the
// instance only, because the port has no account of another instance yet.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findLocalUser(ctx context.Context, id string) (*sqlc.User, error) {
	user, err := s.queries().FederationLocalUserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account: %w", err)
	}
	return &user, nil
}

// findUser returns the account with the given identifier, local or not.
//
// It returns nil when no such account exists.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findUser(ctx context.Context, id string) (*sqlc.User, error) {
	user, err := s.queries().UserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account: %w", err)
	}
	return &user, nil
}

// findRemoteUser returns the account of another instance with the given
// identifier.
//
// It returns nil when no such account exists.
//
// The upstream backend reads the account of another instance with the query
// that names the identifier of it and that asks for an account with a host.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findRemoteUser(ctx context.Context, id string) (*sqlc.User, error) {
	user, err := s.queries().FederationRemoteUserOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account of the other instance: %w", err)
	}
	return &user, nil
}

// findUserByUsername returns the account of the instance with the given name.
//
// It returns nil when no such account exists.
//
// The upstream backend reads the account with the query that names the name of
// it in lower case and the host of it, and the port reads the account of the
// instance only.
//
// Source: packages/backend/src/server/WellKnownServerService.ts
func (s *Service) findUserByUsername(ctx context.Context, username string) (*sqlc.User, error) {
	user, err := s.queries().UserOfUsernameLowerLocal(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account by its name: %w", err)
	}
	return &user, nil
}

// findRemoteUserByUsername returns the account of another instance with the
// given name.
//
// It returns nil when no such account exists.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findRemoteUserByUsername(ctx context.Context, username, host string) (*sqlc.User, error) {
	user, err := s.queries().UserOfUsernameLowerHost(ctx, sqlc.UserOfUsernameLowerHostParams{
		Username: username,
		Host:     &host,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the account of the other instance by its name: %w", err)
	}
	return &user, nil
}

// findNote returns the note with the given identifier.
//
// It returns nil when no such note exists.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findNote(ctx context.Context, id string) (*sqlc.Note, error) {
	return findNote(ctx, s.queries(), id)
}

func findNote(ctx context.Context, q *sqlc.Queries, id string) (*sqlc.Note, error) {
	note, err := q.NoteOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the note: %w", err)
	}
	return &note, nil
}

// findReaction returns the reaction with the given identifier.
//
// It returns nil when no such reaction exists.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findReaction(ctx context.Context, id string) (*sqlc.NoteReaction, error) {
	reaction, err := s.queries().FederationNoteReactionOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the reaction: %w", err)
	}
	return &reaction, nil
}

// findEmoji returns the emoji of the instance with the given name.
//
// It returns nil when no such emoji exists.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findEmoji(ctx context.Context, name string) (*sqlc.Emoji, error) {
	emoji, err := s.queries().EmojiOfLocalName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the emoji: %w", err)
	}
	return &emoji, nil
}

// findFollowRequest returns the request of the following with the given
// identifier.
//
// It returns nil when no such request exists.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) findFollowRequest(ctx context.Context, id string) (*sqlc.FollowRequest, error) {
	request, err := s.queries().FederationFollowRequestOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("federation: look up the request of the following: %w", err)
	}
	return &request, nil
}

// publicKeyOf returns the public key of the account with the given
// identifier.
//
// It returns an empty text when the account holds no key.
//
// The upstream backend reads the key of the account out of the table of the
// key pairs of the accounts, and it renders it into the document of the key.
//
// The table of the public keys holds the keys of the accounts of the other
// instances only: the upstream backend writes a key into it when it reads
// the document of an account of another instance. The key of an account of
// this instance lives in the table of the key pairs of the accounts, next to
// its private half.
//
// Source: packages/backend/src/core/UserKeypairService.ts,
// packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) publicKeyOf(ctx context.Context, userID string) (string, error) {
	pem, err := s.queries().FederationUserKeypairPublicKeyOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("federation: read the public key of the account: %w", err)
	}
	return pem, nil
}

// pinnedNotesOf returns the notes that the account pinned, newest first.
//
// It returns the notes that the account pinned, and it leaves out the notes
// that are not there any more.
//
// The upstream backend reads the pins of the account with the query that asks
// for the notes of the pins, and it orders them by the moment of the pin.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) pinnedNotesOf(ctx context.Context, userID string) ([]*sqlc.Note, error) {
	notes, err := s.queries().FederationPinnedNotes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("federation: read the pinned notes of the account: %w", err)
	}

	out := make([]*sqlc.Note, 0, len(notes))
	for i := range notes {
		out = append(out, &notes[i])
	}
	return out, nil
}

// followedAccount is one account of a page of a collection of the follow
// relations, with the identifier of the relation that put it there.
type followedAccount struct {
	ID         string
	Host       *string
	URI        *string
	RelationID string
}

// followersOf returns the accounts that follow the account, newest first.
//
// The upstream backend reads the followers with the query that names the
// account that is followed, and it orders them by the identifier of the
// relation, which holds the moment of it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) followersOf(ctx context.Context, userID string, limit int, cursor string) ([]followedAccount, error) {
	rows, err := s.queries().FederationFollowersOf(ctx, sqlc.FederationFollowersOfParams{
		UserID: userID,
		Cursor: cursorOf(cursor),
		Limit:  int32(limit + 1),
	})
	if err != nil {
		return nil, fmt.Errorf("federation: read the accounts: %w", err)
	}

	out := make([]followedAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, followedAccount{
			ID:         row.UserID,
			Host:       row.Host,
			URI:        row.URI,
			RelationID: row.RelationID,
		})
	}
	return out, nil
}

// followingOf returns the accounts that the account follows, newest first.
//
// The upstream backend reads the accounts that are followed with the query
// that names the account that follows, and it orders them by the identifier
// of the relation, which holds the moment of it.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) followingOf(ctx context.Context, userID string, limit int, cursor string) ([]followedAccount, error) {
	rows, err := s.queries().FederationFollowingOf(ctx, sqlc.FederationFollowingOfParams{
		UserID: userID,
		Cursor: cursorOf(cursor),
		Limit:  int32(limit + 1),
	})
	if err != nil {
		return nil, fmt.Errorf("federation: read the accounts: %w", err)
	}

	out := make([]followedAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, followedAccount{
			ID:         row.UserID,
			Host:       row.Host,
			URI:        row.URI,
			RelationID: row.RelationID,
		})
	}
	return out, nil
}

// cursorOf returns the cursor of a page, and nothing when there is none.
func cursorOf(cursor string) *string {
	if cursor == "" {
		return nil
	}
	return &cursor
}

// notesOfUser returns the notes of the account that the other instances may
// read.
//
// The upstream backend reads the notes of the account with the query that
// names the account and that asks for the notes that are public or for the
// followers of the account, and it leaves out the notes that stay on the
// instance.
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) notesOfUser(ctx context.Context, userID string, limit int, sinceID, untilID string) ([]*sqlc.Note, error) {
	// The upstream backend reads the notes after the identifier of the
	// caller alone in the order of the oldest first, because the caller
	// that walks from one identifier forward holds the page that follows
	// the notes that it read, and it turns the page over after the read.
	// The read of the newest notes alone would hand the caller the page
	// that it holds over and over.
	if sinceID != "" && untilID == "" {
		rows, err := s.queries().FederationNotesOfUserSince(ctx, sqlc.FederationNotesOfUserSinceParams{
			UserID:  userID,
			SinceID: sinceID,
			Limit:   int32(limit),
		})
		if err != nil {
			return nil, fmt.Errorf("federation: read the notes of the account: %w", err)
		}

		out := make([]*sqlc.Note, 0, len(rows))
		for i := range rows {
			out = append(out, &rows[i])
		}
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out, nil
	}

	rows, err := s.queries().FederationNotesOfUser(ctx, sqlc.FederationNotesOfUserParams{
		UserID:  userID,
		SinceID: cursorOf(sinceID),
		UntilID: cursorOf(untilID),
		Limit:   int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("federation: read the notes of the account: %w", err)
	}

	out := make([]*sqlc.Note, 0, len(rows))
	for i := range rows {
		out = append(out, &rows[i])
	}
	return out, nil
}

// followersVisibilityOf returns the visibility of the followers of the
// account.
//
// The upstream backend reads the visibility out of the profile of the
// account, and it refuses the collection of the followers when the visibility
// is "private" or "followers".
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) followersVisibilityOf(ctx context.Context, userID string) (string, error) {
	profile, err := s.queries().UserProfileOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "public", nil
	}
	if err != nil {
		return "", fmt.Errorf("federation: read the visibility of the followers of the account: %w", err)
	}
	return string(profile.FollowersVisibility), nil
}

// followingVisibilityOf returns the visibility of the accounts that the
// account follows.
//
// The upstream backend reads the visibility out of the profile of the
// account, and it refuses the collection of the accounts that are followed
// when the visibility is "private" or "followers".
//
// Source: packages/backend/src/server/ActivityPubServerService.ts
func (s *Service) followingVisibilityOf(ctx context.Context, userID string) (string, error) {
	profile, err := s.queries().UserProfileOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "public", nil
	}
	if err != nil {
		return "", fmt.Errorf("federation: read the visibility of the accounts that are followed: %w", err)
	}
	return string(profile.FollowingVisibility), nil
}

// isSelfHost reports whether the given host is the host of the instance.
//
// The upstream backend tells the accounts of the instance apart from the
// accounts of the other instances by the name of the host of them, and it
// treats a host that it does not name as the host of the instance.
//
// Source: packages/backend/src/core/UtilityService.ts
func (s *Service) isSelfHost(host *string) bool {
	if host == nil || *host == "" {
		return true
	}
	return federatedinstance.ToPuny(*host) == federatedinstance.ToPuny(hostOf(s.cfg))
}
