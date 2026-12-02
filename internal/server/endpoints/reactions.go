/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The errors of the reaction endpoints.
//
// The identifiers are the ones of the upstream backend, so that a client of
// the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchNoteCreate    = "033d0620-5bfe-4027-965d-980b0c85a3ea"
	errIDNoSuchNoteDelete    = "764d9fce-f9f2-4a0e-92b1-6ceac9a7ad37"
	errIDNoSuchNoteList      = "263fff3d-d0e1-4af4-bea7-8408059b451a"
	errIDAlreadyReacted      = "71efcf98-86d6-4e2b-b2ad-9d032369366b"
	errIDYouHaveBeenBlocked  = "20ef5475-9f38-4e4c-bd33-de6d979498ec"
	errIDCannotReactToRenote = "eaccdc08-ddef-43fe-908f-d108faad57f5"
	errIDNotReacted          = "92f4426d-4196-4125-aa5b-02943e2ec8fc"
)

// notesReactionCreate gives the reaction of the caller to a note.
//
// The rules are the ones of the upstream notes/reactions/create endpoint.
func notesReactionCreate(ctx context.Context, req *api.Request) (any, error) {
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
	value, ok := req.Params.String("reaction")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	target, err := findNote(ctx, req, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newReactionError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteCreate, http.StatusBadRequest)
	}

	service := req.Deps.Reactions

	err = service.Create(ctx, me, target, value)
	switch {
	case err == nil:
		return nil, nil
	case errors.Is(err, reaction.ErrAlreadyReacted):
		return nil, newReactionError("You are already reacting to that note.", "ALREADY_REACTED", errIDAlreadyReacted, http.StatusBadRequest)
	case errors.Is(err, reaction.ErrYouHaveBeenBlocked):
		return nil, newReactionError("You cannot react this note because you have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDYouHaveBeenBlocked, http.StatusForbidden)
	case errors.Is(err, reaction.ErrCannotReactToRenote):
		return nil, newReactionError("You cannot react to Renote.", "CANNOT_REACT_TO_RENOTE", errIDCannotReactToRenote, http.StatusBadRequest)
	case errors.Is(err, reaction.ErrNoteNotAccessible):
		// The upstream backend does not map this error, so it answers with
		// an internal error. The port keeps the same answer, so that a
		// client of the upstream backend behaves the same way.
		return nil, apierr.NewInternalError()
	default:
		return nil, err
	}
}

// notesReactionDelete takes the reaction of the caller back from a note.
//
// The rules are the ones of the upstream notes/reactions/delete endpoint.
func notesReactionDelete(ctx context.Context, req *api.Request) (any, error) {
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

	target, err := findNote(ctx, req, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newReactionError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteDelete, http.StatusBadRequest)
	}

	service := req.Deps.Reactions

	err = service.Delete(ctx, me, target)
	if err == nil {
		return nil, nil
	}

	if errors.Is(err, reaction.ErrNotReacted) {
		return nil, newReactionError("You are not reacting to that note.", "NOT_REACTED", errIDNotReacted, http.StatusBadRequest)
	}
	return nil, err
}

// notesReactions returns the reactions of a note.
//
// The rules are the ones of the upstream notes/reactions endpoint.
func notesReactions(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	target, err := findNote(ctx, req, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newReactionError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteList, http.StatusBadRequest)
	}

	// The reactions of a note the caller may not see are not given.
	visible, err := req.Deps.Reactions.VisibleForMe(ctx, target, me)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, newReactionError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteList, http.StatusBadRequest)
	}

	opts := reaction.ListOptions{Limit: 10}
	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Limit = int(limit)
	}
	if value, ok := req.Params.String("type"); ok {
		opts.Type = value
	}
	if value, ok := req.Params.String("sinceId"); ok {
		if !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		opts.SinceID = &value
	}
	if value, ok := req.Params.String("untilId"); ok {
		if !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		opts.UntilID = &value
	}

	service := req.Deps.Reactions
	reactions, err := service.List(ctx, target, opts)
	if err != nil {
		return nil, err
	}

	return packReactions(ctx, req, reactions, me)
}

// packReactions renders the reactions of a note.
func packReactions(ctx context.Context, req *api.Request, reactions []*sqlc.NoteReaction, me *sqlc.User) (any, error) {
	service := req.Deps.Users

	// The accounts of the reactions are read and packed for the whole page
	// rather than once per reaction.
	ids := make([]string, 0, len(reactions))
	for _, r := range reactions {
		ids = append(ids, r.UserID)
	}
	accounts, err := service.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	packed, err := service.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]map[string]any, len(accounts))
	for i, account := range accounts {
		byID[account.ID] = packed[i]
	}

	out := make([]any, 0, len(reactions))
	for _, r := range reactions {
		packedUser, ok := byID[r.UserID]
		if !ok {
			continue
		}

		createdAt, err := mid.ParseAID(r.ID)
		if err != nil {
			return nil, err
		}

		out = append(out, map[string]any{
			"id":        r.ID,
			"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"user":      packedUser,
			"type":      reaction.ConvertLegacy(r.Reaction),
		})
	}
	return out, nil
}

// findNote returns the note with the given identifier.
//
// It returns nil when the note does not exist.
func findNote(ctx context.Context, req *api.Request, id string) (*sqlc.Note, error) {
	service := req.Deps.Notes
	return service.FindByID(ctx, id)
}

// newReactionError renders an error of the reaction endpoints.
func newReactionError(message, code, id string, status int) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: status,
	}
}
