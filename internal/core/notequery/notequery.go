/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package notequery keeps the rules the lists of notes share.
//
// The upstream backend keeps them in the QueryService
// (packages/backend/src/core/QueryService.ts), and every list of notes applies
// the same visibility rule, the same filters of the muted and blocked accounts
// and the same pagination. The rules that read a row are written in
// sql/notequery.sql; this package keeps the ones that read the caller and the
// settings of the instance, and the rule that tells whether a note is visible
// to a reader at all.
package notequery

import (
	"context"
	"fmt"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/pagination"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// VisitorFlags returns the two settings that tell which notes a visitor reads.
//
// A visitor is a caller without an identifier, and the instance decides
// whether the visitors read the notes it holds and whether they read the
// notes that came from another instance as well.
func VisitorFlags(ctx context.Context, pool *db.Pool) (none bool, local bool, err error) {
	instance, err := meta.Load(ctx, pool)
	if err != nil {
		return false, false, err
	}

	switch instance.UGCVisibilityForVisitor {
	case "none":
		return true, false, nil
	case "local":
		return false, true, nil
	default:
		return false, false, nil
	}
}

// VisitorMayRead reports whether a visitor may read the note under the
// setting of the instance.
//
// The setting "none" hides every note from a visitor, and the setting "local"
// hides the notes of the other instances. The lists of notes ask the same
// question of the flags of VisitorFlags in SQL; this rule is for the paths
// that read a note by its identifier.
func VisitorMayRead(ugcVisibilityForVisitor string, n *sqlc.Note) bool {
	switch ugcVisibilityForVisitor {
	case "none":
		return false
	case "local":
		return n != nil && (n.UserHost == nil || *n.UserHost == "")
	default:
		return true
	}
}

// MeID returns the identifier of the caller as the parameter of a list.
//
// A visitor is written as nothing, which the queries read as the visitor.
func MeID(me *sqlc.User) *string {
	if me == nil {
		return nil
	}
	return &me.ID
}

// Page answers the two ends of a list and the direction it walks in.
//
// The rules are the ones of the upstream QueryService.makePaginationQuery: an
// identifier wins over a moment, and a list that names only the row it starts
// at walks up rather than down.
func Page(sinceID, untilID *string, sinceDate, untilDate *time.Time) (since, until *string, ascending bool) {
	bounds := pagination.Resolve(pagination.Params{
		SinceID:   sinceID,
		UntilID:   untilID,
		SinceDate: sinceDate,
		UntilDate: untilDate,
	})
	return bounds.SinceID, bounds.UntilID, bounds.Ascending
}

// Limit answers the number of notes a list holds.
func Limit(limit int) int32 {
	if limit <= 0 {
		return 10
	}
	return int32(limit)
}

// VisibleForMe reports whether the caller may see the note.
//
// The rules are the ones of the upstream NoteEntityService.isVisibleForMe.
func VisibleForMe(ctx context.Context, queries *sqlc.Queries, n *sqlc.Note, me *sqlc.User) (bool, error) {
	meID := ""
	if me != nil {
		meID = me.ID
	}
	return VisibleForMeByID(ctx, queries, n, meID)
}

// VisibleForMeByID reports whether the caller may see the note, for a caller
// named by its identifier.
//
// An empty identifier is a visitor.
func VisibleForMeByID(ctx context.Context, queries *sqlc.Queries, n *sqlc.Note, meID string) (bool, error) {
	return visibleForMe(n, meID, func(userID string) (bool, error) {
		following, err := queries.FollowingExists(ctx, sqlc.FollowingExistsParams{
			FollowerID: meID,
			FolloweeID: userID,
		})
		if err != nil {
			return false, fmt.Errorf("notequery: read the followings: %w", err)
		}
		return following, nil
	})
}

// VisibleForMeWithFollowings reports whether the caller may see the note,
// with the followings of the caller held somewhere other than the database.
//
// The stream answers from the followings it holds for the connection, so that
// it does not read them for every note it hands to a channel - the way the
// upstream Channel.isNoteVisibleForMe reads this.following rather than the
// repository.
func VisibleForMeWithFollowings(n *sqlc.Note, meID string, follows func(userID string) (bool, error)) (bool, error) {
	return visibleForMe(n, meID, follows)
}

// visibleForMe is the rule of the two, over the followings it is given.
func visibleForMe(n *sqlc.Note, meID string, follows func(userID string) (bool, error)) (bool, error) {
	if n == nil {
		return false, nil
	}

	switch n.Visibility {
	case "specified":
		if meID == "" {
			return false, nil
		}
		if meID == n.UserID {
			return true, nil
		}
		for _, id := range n.VisibleUserIDs {
			if id == meID {
				return true, nil
			}
		}
		return false, nil
	case "followers":
		if meID == "" {
			return false, nil
		}
		if meID == n.UserID {
			return true, nil
		}
		// A reply of the caller.
		if n.ReplyUserID != nil && *n.ReplyUserID == meID {
			return true, nil
		}
		// A note that mentions the caller.
		for _, id := range n.Mentions {
			if id == meID {
				return true, nil
			}
		}
		return follows(n.UserID)
	}

	return true, nil
}

// IsUserRelated reports whether the note belongs to one of the accounts.
//
// The rules are the ones of the upstream isUserRelated: the author of the
// note, of the note it replies to and of the note it renotes are looked at.
//
// The author of the note is left out when ignoreAuthor is true, the way the
// upstream implementation does for the notes that are muted.
func IsUserRelated(n *sqlc.Note, ids map[string]struct{}, ignoreAuthor bool) bool {
	if n == nil {
		return false
	}

	if !ignoreAuthor {
		if _, ok := ids[n.UserID]; ok {
			return true
		}
	}

	if n.ReplyUserID != nil && *n.ReplyUserID != n.UserID {
		if _, ok := ids[*n.ReplyUserID]; ok {
			return true
		}
	}

	if n.RenoteUserID != nil && *n.RenoteUserID != n.UserID {
		if _, ok := ids[*n.RenoteUserID]; ok {
			return true
		}
	}

	return false
}
