/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/favorite"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/poll"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the notes.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchNoteFavoriteCreate = "6dd26674-e060-4816-909a-45ba3f4da458"
	errIDAlreadyFavorited         = "a402c12b-34dd-41d2-97d8-4d2ffd96a1a6"
	errIDNoSuchNoteFavoriteDelete = "80848a2c-398f-4343-baa9-df1d57696c56"
	errIDNotFavorited             = "b625fc69-635e-45e9-86f4-dbefbef35af5"
	errIDNoSuchNoteThreadCreate   = "5ff67ada-ed3b-2e71-8e87-a1a421e177d2"
	errIDAlreadyMutingThread      = "c146e22d-1141-4b31-b28d-176371014d18"
	errIDNoSuchNoteThreadDelete   = "bddd57ac-ceb3-b29d-4334-86ea5fae481a"
	errIDNoSuchNotePollVote       = "ecafbd2e-c283-4d6d-aecb-1a0a33b75396"
	errIDNoPoll                   = "5f979967-52d9-4314-a911-1c673727f92f"
	errIDInvalidChoice            = "e0cc9a04-f2e8-41e4-a5f1-4127293260cc"
	errIDInvalidURI               = "e0cc9a04-f2e8-41e4-a5f1-4127293260ca"
	errIDAlreadyVoted             = "0963fc77-efac-419b-9424-b391608dc6d8"
	errIDAlreadyExpired           = "1022a357-b085-4054-9083-8f8de358337e"
	errIDYouHaveBeenBlockedPoll   = "85a5377e-b1e9-4617-b0b9-5bea73331e49"
)

// notesFavoritesCreate marks a note as a favorite of the caller.
//
// The rules are the ones of the upstream notes/favorites/create endpoint.
func notesFavoritesCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteFavoriteCreate)
	}

	visible, err := notes.VisibleForMe(ctx, found, me.ID)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteFavoriteCreate)
	}

	service := req.Deps.Favorites

	exists, err := service.Exists(ctx, me.ID, found.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, newNoteError("The note has already been marked as a favorite.", "ALREADY_FAVORITED", errIDAlreadyFavorited)
	}

	if err := service.Create(ctx, me.ID, found.ID); err != nil {
		return nil, err
	}

	return nil, nil
}

// notesFavoritesDelete takes the favorite of a note away.
//
// The rules are the ones of the upstream notes/favorites/delete endpoint.
func notesFavoritesDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteFavoriteDelete)
	}

	service := req.Deps.Favorites

	exists, err := service.Exists(ctx, me.ID, found.ID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, newNoteError("You have not marked that note a favorite.", "NOT_FAVORITED", errIDNotFavorited)
	}

	if err := service.Delete(ctx, me.ID, found.ID); err != nil {
		return nil, err
	}

	return nil, nil
}

// notesThreadMutingCreate mutes a thread for the caller.
//
// The rules are the ones of the upstream notes/thread-muting/create endpoint.
func notesThreadMutingCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteThreadCreate)
	}

	service := req.Deps.ThreadMutings

	threadID := threadOf(found)

	exists, err := service.Exists(ctx, me.ID, threadID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, newNoteError("You are already muting that thread.", "ALREADY_MUTING", errIDAlreadyMutingThread)
	}

	if err := service.Create(ctx, me.ID, threadID); err != nil {
		return nil, err
	}

	return nil, nil
}

// notesThreadMutingDelete unmutes a thread for the caller.
//
// The rules are the ones of the upstream notes/thread-muting/delete endpoint.
func notesThreadMutingDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteThreadDelete)
	}

	service := req.Deps.ThreadMutings

	if err := service.Delete(ctx, me.ID, threadOf(found)); err != nil {
		return nil, err
	}

	return nil, nil
}

// notesPollsRecommendation answers with the notes that hold a poll the caller
// may vote for.
//
// The rules are the ones of the upstream notes/polls/recommendation endpoint.
func notesPollsRecommendation(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit := 10
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		limit = int(value)
	}

	offset := 0
	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || !validOffset(value) {
			return nil, apierr.NewInvalidParam()
		}
		offset = int(value)
	}

	excludeChannels := false
	if raw, present := req.Params["excludeChannels"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		excludeChannels = value
	}

	service := req.Deps.Polls

	notes, err := service.Recommendation(ctx, me, poll.RecommendationOptions{
		Limit:           limit,
		Offset:          offset,
		ExcludeChannels: excludeChannels,
	})
	if err != nil {
		return nil, err
	}

	packed, err := service.Pack(ctx, notes, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// notesPollsVote votes for a choice of the poll of a note.
//
// The rules are the ones of the upstream notes/polls/vote endpoint.
func notesPollsVote(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	choice, ok := req.Params.Int("choice")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNotePollVote)
	}

	visible, err := notes.VisibleForMe(ctx, found, me.ID)
	if err != nil {
		return nil, err
	}
	if !visible {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNotePollVote)
	}

	service := req.Deps.Polls

	if err := service.Vote(ctx, me, found, choice); err != nil {
		switch {
		case errors.Is(err, poll.ErrNoPoll):
			return nil, newNoteError("The note does not attach a poll.", "NO_POLL", errIDNoPoll)
		case errors.Is(err, poll.ErrInvalidChoice):
			return nil, newNoteError("Choice ID is invalid.", "INVALID_CHOICE", errIDInvalidChoice)
		case errors.Is(err, poll.ErrAlreadyVoted):
			return nil, newNoteError("You have already voted.", "ALREADY_VOTED", errIDAlreadyVoted)
		case errors.Is(err, poll.ErrAlreadyExpired):
			return nil, newNoteError("The poll is already expired.", "ALREADY_EXPIRED", errIDAlreadyExpired)
		case errors.Is(err, poll.ErrYouHaveBeenBlocked):
			return nil, newNoteError("You cannot vote this poll because you have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDYouHaveBeenBlockedPoll)
		default:
			return nil, err
		}
	}

	return nil, nil
}

// notesPollsRefresh refreshes the counts of the votes of a poll of another
// instance.
//
// The rules are the ones of the upstream notes/polls/refresh endpoint.
func notesPollsRefresh(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNotePollVote)
	}
	if !found.HasPoll {
		return nil, newNoteError("The note does not attach a poll.", "NO_POLL", errIDNoPoll)
	}

	if found.UserID != me.ID {
		blocked, err := notes.Blocked(ctx, found.UserID, me.ID)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, newNoteError("You cannot refresh this poll because you have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDYouHaveBeenBlockedPoll)
		}
	}

	if found.URI == nil || *found.URI == "" {
		return nil, newNoteError("The note has no URI defined.", "INVALID_URI", errIDInvalidURI)
	}

	service := activitypub.QuestionService{
		Host:     hostOfConfig(req),
		Resolver: newFederationResolver(req),
	}
	store := &activitypub.SQLNoteStore{
		Pool:    req.Deps.Pool,
		Queries: req.Deps.Queries,
		Config:  req.Deps.Config,
	}
	if _, err := service.UpdateQuestion(ctx, *found.URI, nil, nil, store); err != nil {
		if errors.Is(err, activitypub.ErrQuestionIsLocal) {
			return nil, newNoteError("The note has no URI defined.", "INVALID_URI", errIDInvalidURI)
		}
		return nil, newAPError(err)
	}

	packed, err := notes.Pack(ctx, found, me, note.PackOptions{Detail: true})
	if err != nil {
		return nil, err
	}
	return packed, nil
}

// iFavorites answers with the notes the caller marked as favorites.
//
// The rules are the ones of the upstream i/favorites endpoint.
func iFavorites(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readListPage(req, 10)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Favorites

	favorites, err := service.List(ctx, me.ID, favorite.ListOptions{
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Limit:     page.limit,
	})
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, favorites, me)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// threadOf returns the thread a note belongs to.
//
// The rules are the ones of the upstream notes/thread-muting endpoints, which
// mute the thread of a note and not the note itself.
func threadOf(n *sqlc.Note) string {
	return n.Thread()
}
