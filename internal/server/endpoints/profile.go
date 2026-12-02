/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/notequery"
	"github.com/PaloMiku/miuno/internal/core/reaction"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/userreaction"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the profile.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchNoteConversation = "e1035875-9551-45ec-afa8-1ded1fcb53c8"
	errIDNoSuchNoteState        = "24fcbfc6-2e37-42b6-8388-c29b3861a08d"
	errIDReactionsNotPublic     = "673a7dd2-6924-1093-e0c0-e68456ceae5c"
	errIDIsRemoteUser           = "6b95fa98-8cf9-2350-e284-f0ffdb54a805"
)

// usersRelation answers with the relations between the caller and the given
// users.
//
// The rules are the ones of the upstream users/relation endpoint: the answer
// holds one entry per user, even when the endpoint is asked about a single
// user.
func usersRelation(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	targets, err := relationTargets(req.Params)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Users

	relations, err := service.Relations(ctx, me.ID, targets)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(relations))
	for _, relation := range relations {
		out = append(out, packRelation(relation))
	}
	return out, nil
}

// relationTargets reads the users the caller asks about.
//
// The upstream endpoint takes one user or a list of them.
func relationTargets(params api.Params) ([]string, error) {
	raw, present := params["userId"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}

	switch value := raw.(type) {
	case string:
		if !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		return []string{value}, nil
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			id, ok := item.(string)
			if !ok || !idPattern.MatchString(id) {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, id)
		}
		return out, nil
	case []string:
		out := make([]string, 0, len(value))
		for _, id := range value {
			if !idPattern.MatchString(id) {
				return nil, apierr.NewInvalidParam()
			}
			out = append(out, id)
		}
		return out, nil
	default:
		return nil, apierr.NewInvalidParam()
	}
}

// packRelation renders a relation of the caller and a user.
//
// The rules are the ones of the upstream UserEntityService, which gives the
// relation of the follow itself as well.
func packRelation(relation user.Relation) map[string]any {
	out := map[string]any{
		"id":                             relation.ID,
		"following":                      nil,
		"isFollowing":                    relation.IsFollowing,
		"isFollowed":                     relation.IsFollowed,
		"hasPendingFollowRequestFromYou": relation.HasPendingFollowRequestFromYou,
		"hasPendingFollowRequestToYou":   relation.HasPendingFollowRequestToYou,
		"isBlocking":                     relation.IsBlocking,
		"isBlocked":                      relation.IsBlocked,
		"isMuted":                        relation.IsMuted,
		"isRenoteMuted":                  relation.IsRenoteMuted,
	}

	if relation.Following != nil {
		out["following"] = map[string]any{
			"id":                   relation.Following.ID,
			"followeeId":           relation.Following.FolloweeID,
			"followerId":           relation.Following.FollowerID,
			"isFollowerHibernated": relation.Following.IsFollowerHibernated,
			"withReplies":          relation.Following.WithReplies,
			"notify":               relation.Following.Notify,
		}
	}

	return out
}

// notesConversation answers with the notes a note replies to, and the notes
// they reply to, and so on.
//
// The rules are the ones of the upstream notes/conversation endpoint.
func notesConversation(ctx context.Context, req *api.Request) (any, error) {
	noteID, err := requiredIDParam(req.Params, "noteId")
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
		if !ok || value < 0 {
			return nil, apierr.NewInvalidParam()
		}
		offset = int(value)
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The upstream endpoint hides the content of the instance from the
	// visitors, so it answers with an empty list.
	if me == nil {
		instance, err := meta.Load(ctx, req.Deps.Pool)
		if err != nil {
			return nil, err
		}
		if instance.UGCVisibilityForVisitor == "none" {
			return []any{}, nil
		}
	}

	notes := req.Deps.Notes

	found, err := notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newProfileError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteConversation)
	}

	conversation, err := notes.Conversation(ctx, found, note.ConversationOptions{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, err
	}

	packed, err := notes.PackMany(ctx, conversation, me, note.PackOptions{Detail: true})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// notesState answers whether the caller marked a note as a favorite and
// whether the caller muted the thread of the note.
//
// The rules are the ones of the upstream notes/state endpoint.
//
// The upstream endpoint looks the note up with a query that fails when there is
// no such note, so it answers with an internal error. The port answers with the
// unknown note error of the upstream backend instead, because that is what a
// client of the upstream backend expects of an unknown note.
func notesState(ctx context.Context, req *api.Request) (any, error) {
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
		return nil, newProfileError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteState)
	}

	favorites := req.Deps.Favorites

	favorited, err := favorites.Exists(ctx, me.ID, found.ID)
	if err != nil {
		return nil, err
	}

	mutings := req.Deps.ThreadMutings

	muted, err := mutings.Exists(ctx, me.ID, threadOf(found))
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"isFavorited":   favorited,
		"isMutedThread": muted,
	}, nil
}

// usersReactions answers with the reactions an account gave to the notes.
//
// The rules are the ones of the upstream users/reactions endpoint.
func usersReactions(ctx context.Context, req *api.Request) (any, error) {
	userID, err := requiredIDParam(req.Params, "userId")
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

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return nil, err
	}

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return nil, err
	}

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return nil, err
	}

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.UserReactions

	// The accounts that blocked the caller, and the accounts the caller
	// muted.
	blockers := map[string]struct{}{}
	mutees := map[string]struct{}{}
	if me != nil {
		blockers, err = service.Blockers(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		mutees, err = service.Mutees(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	users := req.Deps.Users

	// A moderator sees the reactions of every account.
	iAmModerator := false
	if me != nil {
		iAmModerator, err = users.IsModerator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	if !iAmModerator {
		// The upstream backend refuses the reactions of the accounts of the
		// other instances, because the reactions of them are not held in the
		// database of the instance.
		//
		// Source: packages/backend/src/server/api/endpoints/users/reactions.ts
		target, err := users.FindByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if target != nil && !target.IsLocal() {
			return nil, newProfileError(
				"Currently unavailable to display reactions of remote users. "+
					"See https://github.com/misskey-dev/misskey/issues/12964",
				"IS_REMOTE_USER", errIDIsRemoteUser)
		}

		profile, err := users.Profile(ctx, userID)
		if err != nil {
			return nil, err
		}
		if profile == nil {
			return nil, apierr.NewNoSuchUser()
		}

		// The reactions of an account are private, unless the account says
		// that they are public.
		if (me == nil || me.ID != userID) && !profile.PublicReactions {
			return nil, newProfileError(
				"Reactions of the user is not public.", "REACTIONS_NOT_PUBLIC", errIDReactionsNotPublic)
		}

		// An account that blocked the caller sees nothing.
		if _, ok := blockers[userID]; ok {
			return []any{}, nil
		}
	}

	results, err := service.List(ctx, userID, me, userreaction.ListOptions{
		Limit:     limit,
		SinceID:   sinceID,
		UntilID:   untilID,
		SinceDate: sinceDate,
		UntilDate: untilDate,
	})
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(results))
	for _, result := range results {
		// The reactions to the notes of the account are always given.
		if result.Note.UserID != userID {
			if notequery.IsUserRelated(result.Note, blockers, false) {
				continue
			}
			if notequery.IsUserRelated(result.Note, mutees, false) {
				continue
			}
		}

		packed, err := packUserReaction(ctx, req, result, me)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// packUserReaction renders a reaction of an account together with its note.
//
// The rules are the ones of the upstream NoteReactionEntityService.
func packUserReaction(ctx context.Context, req *api.Request, result userreaction.Result, me *sqlc.User) (map[string]any, error) {
	users := req.Deps.Users

	author, err := users.FindByID(ctx, result.Reaction.UserID)
	if err != nil {
		return nil, err
	}
	if author == nil {
		return nil, fmt.Errorf("the account %s that gave the reaction is missing", result.Reaction.UserID)
	}

	packedUser, err := users.Pack(ctx, author, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	notes := req.Deps.Notes

	packedNote, err := notes.Pack(ctx, result.Note, me, note.PackOptions{Detail: true})
	if err != nil {
		return nil, err
	}

	createdAt, err := mid.ParseAID(result.Reaction.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id":        result.Reaction.ID,
		"createdAt": createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"user":      packedUser,
		"type":      reaction.ConvertLegacy(result.Reaction.Reaction),
		"note":      packedNote,
	}, nil
}

// newProfileError renders an error of the endpoints of the profile.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newProfileError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
