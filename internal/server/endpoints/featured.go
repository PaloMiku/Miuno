/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// usersFeaturedNotes answers with the notes of an account that the instance
// highlights.
//
// The rules are the ones of the upstream users/featured-notes endpoint.
func usersFeaturedNotes(ctx context.Context, req *api.Request) (any, error) {
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	limit, err := featuredLimit(req)
	if err != nil {
		return nil, err
	}

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Featured

	noteIDs := service.PerUserNotes(userID, 50)

	// The upstream backend orders the notes by their identifier, from the
	// newest to the oldest one.
	sort.Slice(noteIDs, func(i, j int) bool { return noteIDs[i] > noteIDs[j] })

	if untilID != nil {
		kept := noteIDs[:0]
		for _, id := range noteIDs {
			if id < *untilID {
				kept = append(kept, id)
			}
		}
		noteIDs = kept
	}

	if len(noteIDs) > limit {
		noteIDs = noteIDs[:limit]
	}

	if len(noteIDs) == 0 {
		return []any{}, nil
	}

	notes, err := featuredNotes(ctx, req, noteIDs, me, true)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// notesFeatured answers with the notes that the instance highlights.
//
// The rules are the ones of the upstream notes/featured endpoint.
func notesFeatured(ctx context.Context, req *api.Request) (any, error) {
	limit, err := featuredLimit(req)
	if err != nil {
		return nil, err
	}

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Featured

	var noteIDs []string
	if channelID, ok := req.Params.String("channelId"); ok && channelID != "" {
		if !idPattern.MatchString(channelID) {
			return nil, apierr.NewInvalidParam()
		}
		noteIDs = service.InChannelNotes(channelID, 50)
	} else {
		noteIDs = service.GlobalNotes(100)
	}

	// The upstream backend orders the notes by their identifier, from the
	// newest to the oldest one.
	sort.Slice(noteIDs, func(i, j int) bool { return noteIDs[i] > noteIDs[j] })

	if untilID != nil {
		kept := noteIDs[:0]
		for _, id := range noteIDs {
			if id < *untilID {
				kept = append(kept, id)
			}
		}
		noteIDs = kept
	}

	if len(noteIDs) == 0 {
		return []any{}, nil
	}

	notes, err := featuredNotes(ctx, req, noteIDs, me, false)
	if err != nil {
		return nil, err
	}

	// The upstream backend keeps the number of notes the caller asked for
	// after it left the notes the caller may not see out.
	if len(notes) > limit {
		notes = notes[:limit]
	}

	return packNotes(ctx, req, notes, me)
}

// featuredLimit reads the number of notes the caller asks for.
//
// The rules are the ones of the upstream param definitions: the limit is
// between one and a hundred notes.
func featuredLimit(req *api.Request) (int, error) {
	limit := 10
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return 0, apierr.NewInvalidParam()
		}
		limit = int(value)
	}
	return limit, nil
}

// featuredNotes reads the notes of the rankings and leaves out the ones the
// caller may not see.
//
// The rules are the ones of the upstream users/featured-notes and
// notes/featured endpoints: the notes of an account that blocked the caller
// are left out, and so are the notes of an account the caller muted.
//
// The author of a note is only left out of the muted ones when
// ignoreMutedAuthor is true, the way the upstream users/featured-notes
// endpoint does.
//
// The three filters of the exploration are applied as well: the author of a
// note, of the note it replies to and of the note it renotes must not be
// suspended, the notes of an instance the instance blocks are left out, and a
// visitor sees the notes the instance lets a visitor see.
//
// Source: packages/backend/src/server/api/endpoints/notes/featured.ts
// Source: packages/backend/src/server/api/endpoints/users/featured-notes.ts
func featuredNotes(
	ctx context.Context,
	req *api.Request,
	noteIDs []string,
	me *sqlc.User,
	ignoreMutedAuthor bool,
) ([]*sqlc.Note, error) {
	blockers := map[string]struct{}{}
	mutees := map[string]struct{}{}
	if me != nil {
		reactions := req.Deps.UserReactions

		var err error
		blockers, err = reactions.Blockers(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		mutees, err = reactions.Mutees(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	notes, err := req.Deps.Notes.FindByIDs(ctx, noteIDs)
	if err != nil {
		return nil, err
	}

	instance, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	out := make([]*sqlc.Note, 0, len(notes))
	for _, item := range notes {
		if notequery.IsUserRelated(item, blockers, false) {
			continue
		}
		if notequery.IsUserRelated(item, mutees, ignoreMutedAuthor) {
			continue
		}
		visible, err := featuredAuthorIsVisible(ctx, req.Deps.Pool, item)
		if err != nil {
			return nil, err
		}
		if !visible {
			continue
		}
		if !featuredHostIsAllowed(instance.BlockedHosts, item) {
			continue
		}
		if me == nil && !notequery.VisitorMayRead(instance.UGCVisibilityForVisitor, item) {
			continue
		}
		out = append(out, item)
	}

	// The upstream backend orders the notes by their identifier, from the
	// newest to the oldest one.
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })

	return out, nil
}

// featuredAuthorIsVisible reports whether the authors of the note are visible.
//
// The rules are the ones of the upstream
// QueryService.generateSuspendedUserQueryForNote: the author of the note, of
// the note it replies to and of the note it renotes must not be suspended.
func featuredAuthorIsVisible(ctx context.Context, pool *db.Pool, n *sqlc.Note) (bool, error) {
	visible, err := sqlc.New(pool).FeaturedAuthorsVisible(ctx, sqlc.FeaturedAuthorsVisibleParams{
		UserID:       n.UserID,
		ReplyUserID:  n.ReplyUserID,
		RenoteUserID: n.RenoteUserID,
	})
	if err != nil {
		return false, fmt.Errorf("endpoints: read the authors of a note: %w", err)
	}
	return visible != nil && *visible, nil
}

// featuredHostIsAllowed reports whether the note is of an instance the
// instance federates with.
//
// The rules are the ones of the upstream
// QueryService.generateBlockedHostQueryForNote: a note of an instance the
// instance blocks is left out, and so are the notes it replies to and the
// notes it renotes.
func featuredHostIsAllowed(blockedHosts []string, n *sqlc.Note) bool {
	hosts := []*string{n.UserHost, n.ReplyUserHost, n.RenoteUserHost}
	for _, host := range hosts {
		if host == nil || *host == "" {
			continue
		}
		if featuredHostIsBlocked(blockedHosts, *host) {
			return false
		}
	}
	return true
}

// featuredHostIsBlocked reports whether the host is one of the instances the
// instance blocks.
//
// The rules are the ones of the upstream UtilityService.isBlockedHost: the
// blocked host may name the host itself or a domain that holds it.
func featuredHostIsBlocked(blockedHosts []string, host string) bool {
	host = strings.ToLower(host)
	for _, blocked := range blockedHosts {
		blocked = strings.ToLower(blocked)
		if blocked == "" {
			continue
		}
		if strings.HasSuffix("."+host, "."+blocked) {
			return true
		}
	}
	return false
}
