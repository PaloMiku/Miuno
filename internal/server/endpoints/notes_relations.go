/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the note relation endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchNoteRemoval       = "490be23f-8c1f-4796-819f-94cb4f9d1630"
	errIDAccessDeniedDelete      = "fe8d7103-0ea8-4ec3-814d-f8b401dc69e9"
	errIDNoSuchNoteUnrenote      = "efd4a259-2442-496b-8dd7-b255aa1a160f"
	errIDNoSuchNoteRenotes       = "12908022-2e21-46cd-ba6a-3edaf6093f46"
	errIDNoSuchUserNotes         = "27e494ba-2ac2-48e8-893b-10d4d8c2387b"
	errIDBothWithRepliesAndFiles = "91c8cb9f-36ed-46e7-9ca2-7df96ed6e222"
)

// notesDelete deletes a note.
//
// The rules are the ones of the upstream notes/delete endpoint: the author of
// the note may delete it, and so may a moderator.
func notesDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Notes

	target, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteRemoval)
	}

	// A moderator may delete the note of anybody.
	isModerator, err := service.Users().IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !isModerator && target.UserID != me.ID {
		return nil, newNoteError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedDelete)
	}

	if err := service.Delete(ctx, target, false); err != nil {
		return nil, err
	}

	return nil, nil
}

// notesUnrenote takes the renotes of the caller back from a note.
//
// The rules are the ones of the upstream notes/unrenote endpoint.
func notesUnrenote(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Notes

	target, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteUnrenote)
	}

	if err := service.Unrenote(ctx, target, me); err != nil {
		return nil, err
	}

	return nil, nil
}

// notesReplies returns the replies of a note.
//
// The rules are the ones of the upstream notes/replies endpoint.
func notesReplies(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	opts, err := noteListOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes

	notes, err := service.Replies(ctx, noteID, me, opts)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// notesRenotes returns the renotes of a note.
//
// The rules are the ones of the upstream notes/renotes endpoint.
func notesRenotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Notes

	target, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteRenotes)
	}

	opts, err := noteListOptions(req)
	if err != nil {
		return nil, err
	}

	notes, err := service.Renotes(ctx, noteID, me, opts)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// notesChildren returns the replies and the quotes of a note.
//
// The rules are the ones of the upstream notes/children endpoint.
func notesChildren(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	opts, err := noteListOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Notes

	notes, err := service.Children(ctx, noteID, me, opts)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// notesMentions returns the notes that mention the caller.
//
// The rules are the ones of the upstream notes/mentions endpoint.
func notesMentions(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	opts, err := noteListOptions(req)
	if err != nil {
		return nil, err
	}

	if value, ok := req.Params.String("visibility"); ok {
		opts.Visibility = value
	}

	following, err := boolParam(req.Params, "following")
	if err != nil {
		return nil, err
	}
	if following != nil {
		opts.Following = *following
	}

	service := req.Deps.Notes

	notes, err := service.Mentions(ctx, me, opts)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// usersNotes returns the notes of a user.
//
// The rules are the ones of the upstream users/notes endpoint.
func usersNotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, ok := req.Params.String("userId")
	if !ok || !idPattern.MatchString(userID) {
		return nil, apierr.NewInvalidParam()
	}

	withReplies, err := boolParam(req.Params, "withReplies")
	if err != nil {
		return nil, err
	}
	withFiles, err := boolParam(req.Params, "withFiles")
	if err != nil {
		return nil, err
	}
	if withReplies != nil && *withReplies && withFiles != nil && *withFiles {
		return nil, newNoteError(
			"Specifying both withReplies and withFiles is not supported",
			"BOTH_WITH_REPLIES_AND_WITH_FILES", errIDBothWithRepliesAndFiles)
	}

	withRenotes, err := boolParam(req.Params, "withRenotes")
	if err != nil {
		return nil, err
	}
	withChannelNotes, err := boolParam(req.Params, "withChannelNotes")
	if err != nil {
		return nil, err
	}

	opts, err := noteListOptions(req)
	if err != nil {
		return nil, err
	}
	opts.WithFiles = withFiles != nil && *withFiles
	opts.WithRenotes = withRenotes == nil || *withRenotes
	opts.WithChannelNotes = withChannelNotes != nil && *withChannelNotes

	// A user that blocks the caller hides the notes of the caller from it.
	if me != nil {
		blocked, err := blockedBy(ctx, req, userID, me.ID)
		if err != nil {
			return nil, err
		}
		if blocked {
			return []any{}, nil
		}
	}

	service := req.Deps.Notes

	notes, err := service.UserNotes(ctx, userID, me, opts)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// blockedBy reports whether the first user blocks the second one.
func blockedBy(ctx context.Context, req *api.Request, blockerID, blockeeID string) (bool, error) {
	blocked, err := req.Deps.Queries.BlockingExists(ctx, sqlc.BlockingExistsParams{
		BlockerID: blockerID,
		BlockeeID: blockeeID,
	})
	if err != nil {
		return false, err
	}
	return blocked, nil
}

// noteListOptions reads the pagination of a list of notes.
//
// The rules are the ones of the upstream param definitions.
func noteListOptions(req *api.Request) (note.RelationOptions, error) {
	out := note.RelationOptions{Limit: 10}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	return out, nil
}
