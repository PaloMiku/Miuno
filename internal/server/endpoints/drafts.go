/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/draft"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the drafts.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchNoteDraft         = "49cd6b9d-848e-41ee-b0b9-adaca711a6b1"
	errIDTooManyDrafts           = "9ee33bbe-fde3-4c71-9b51-e50492c6b9c8"
	errIDTooManyScheduledNew     = "22ae69eb-09e3-4541-a850-773cfa45e693"
	errIDExpiredPoll             = "04da457d-b083-4055-9082-955525eda5a5"
	errIDNoSuchFile              = "b6992544-63e7-67f0-fa7f-32444b1b5306"
	errIDNoSuchRenoteTarget      = "b5c90186-4ab0-49c8-9bba-a1f76c282ba4"
	errIDCannotReRenote          = "fd4cc33e-2a37-48dd-99cc-9b806eb2031a"
	errIDDraftYouHaveBeenBlocked = "b390d7e1-8a5e-46ed-b625-06271cafd3d3"
	errIDCannotRenoteVisibil     = "be9529e9-fe72-4de0-ae43-0b363c4938af"
	errIDNoSuchChannel           = "b1653923-5453-4edc-b786-7c4f39bb0bbb"
	errIDDraftNoSuchChannelTag   = "cf9a6d53-145d-45a2-a613-481d076bb478"
	errIDCannotRenoteExternal    = "ed1952ac-2d26-4957-8b30-2deda76bedf7"
	errIDNoSuchReplyTarget       = "749ee0f6-d3da-459a-bf02-282e2da4292c"
	errIDCannotReplyInvisible    = "b98980fa-3780-406c-a935-b6d0eeee10d1"
	errIDCannotReplyPureReno     = "3ac74a84-8fd5-4bb0-870f-01804f82ce15"
	errIDCannotReplySpecified    = "ed940410-535c-4d5e-bfa3-af798671e93c"
	errIDScheduledAtRequired     = "15e28a55-e74c-4d65-89b7-8880cdaaa87d"
	errIDScheduledAtFuture       = "e4bed6c9-017e-4934-aed0-01c22cc60ec1"

	errIDUpdateNoSuchDraft      = "49cd6b9d-848e-41ee-b0b9-adaca711a6b1"
	errIDUpdateTooManySchedule  = "02f5df79-08ae-4a33-8524-f1503c8f6212"
	errIDUpdateNoSuchRenote     = "64929870-2540-4d11-af41-3b484d78c956"
	errIDUpdateCannotRenote     = "76cc5583-5a14-4ad3-8717-0298507e32db"
	errIDUpdateNoSuchReply      = "c4721841-22fc-4bb7-ad3d-897ef1d375b5"
	errIDUpdateScheduledNeeded  = "fe9737d5-cc41-498c-af9d-149207307530"
	errIDUpdateScheduledFuture  = "ed1a6673-d0d1-4364-aaae-9bf3f139cbc5"
	errIDUpdateNoSuchChannelTag = "f593a8ab-b1ac-4a21-9623-4e4fd24803e3"
)

// notesDraftsCreate records a new draft.
//
// The rules are the ones of the upstream notes/drafts/create endpoint.
func notesDraftsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readDraftOptions(ctx, req, true)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Drafts

	created, err := service.Create(ctx, me, opts)
	if err != nil {
		return nil, newDraftErrorOfCreate(err)
	}

	packed, err := service.Pack(ctx, created, me)
	if err != nil {
		return nil, err
	}

	return map[string]any{"createdDraft": packed}, nil
}

// notesDraftsUpdate changes a draft.
//
// The rules are the ones of the upstream notes/drafts/update endpoint.
func notesDraftsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	draftID, err := requiredIDParam(req.Params, "draftId")
	if err != nil {
		return nil, err
	}

	opts, err := readDraftOptions(ctx, req, false)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Drafts

	updated, err := service.Update(ctx, me, draftID, opts)
	if err != nil {
		return nil, newDraftErrorOfUpdate(err)
	}

	packed, err := service.Pack(ctx, updated, me)
	if err != nil {
		return nil, err
	}

	return map[string]any{"updatedDraft": packed}, nil
}

// notesDraftsDelete takes a draft away.
//
// The rules are the ones of the upstream notes/drafts/delete endpoint.
func notesDraftsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	draftID, err := requiredIDParam(req.Params, "draftId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Drafts

	if err := service.Delete(ctx, me, draftID); err != nil {
		if errors.Is(err, draft.ErrNoSuchDraft) {
			return nil, newDraftError("No such note draft.", "NO_SUCH_NOTE_DRAFT", errIDNoSuchNoteDraft)
		}
		return nil, err
	}

	return nil, nil
}

// notesDraftsList returns the drafts of the caller.
//
// The rules are the ones of the upstream notes/drafts/list endpoint.
func notesDraftsList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readDraftPageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Drafts

	drafts, err := service.List(ctx, me.ID, page)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range drafts {
		packed, err := service.Pack(ctx, &drafts[i], me)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// notesDraftsCount returns the number of the drafts of the caller.
//
// The rules are the ones of the upstream notes/drafts/count endpoint.
func notesDraftsCount(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Drafts

	count, err := service.Count(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	return count, nil
}

// readDraftPageParams reads the pagination of a list of the drafts.
//
// The rules are the ones of the upstream param definitions.
func readDraftPageParams(req *api.Request) (draft.ListOptions, error) {
	out := draft.ListOptions{Limit: 30}

	scheduled, err := boolParam(req.Params, "scheduled")
	if err != nil {
		return out, err
	}
	out.Scheduled = scheduled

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

// readDraftOptions reads the values of a draft.
//
// The rules are the ones of the upstream param definitions. A new draft holds
// every value, even when the caller names none of them, while a change holds
// only the values the caller names.
func readDraftOptions(ctx context.Context, req *api.Request, create bool) (draft.Options, error) {
	var out draft.Options

	settings, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return out, err
	}

	// visibility
	if raw, present := req.Params["visibility"]; present {
		value, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		switch value {
		case "public", "home", "followers", "specified":
		default:
			return out, apierr.NewInvalidParam()
		}
		out.Visibility = draft.Some(value)
	} else if create {
		out.Visibility = draft.Some("public")
	}

	// visibleUserIds
	if values, present := stringArrayParam(req.Params, "visibleUserIds"); present {
		ids, err := draftIDs(values)
		if err != nil {
			return out, err
		}
		out.VisibleUserIDs = draft.Some(ids)
	} else if create {
		out.VisibleUserIDs = draft.Some([]string{})
	}

	// cw
	if raw, present := req.Params["cw"]; present {
		if raw == nil {
			out.CW = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok || len(value) < 1 || len(value) > 100 {
				return out, apierr.NewInvalidParam()
			}
			out.CW = draft.Some(&value)
		}
	} else if create {
		out.CW = draft.Some[*string](nil)
	}

	// hashtag
	if raw, present := req.Params["hashtag"]; present {
		if raw == nil {
			out.Hashtag = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok || len(value) > 200 {
				return out, apierr.NewInvalidParam()
			}
			out.Hashtag = draft.Some(&value)
		}
	} else if create {
		out.Hashtag = draft.Some[*string](nil)
	}

	// localOnly
	if raw, present := req.Params["localOnly"]; present {
		value, ok := raw.(bool)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.LocalOnly = draft.Some(value)
	} else if create {
		out.LocalOnly = draft.Some(false)
	}

	// reactionAcceptance
	if raw, present := req.Params["reactionAcceptance"]; present {
		if raw == nil {
			out.ReactionAcceptance = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok {
				return out, apierr.NewInvalidParam()
			}
			switch value {
			case "likeOnly", "likeOnlyForRemote", "nonSensitiveOnly",
				"nonSensitiveOnlyForLocalLikeOnlyForRemote":
			default:
				return out, apierr.NewInvalidParam()
			}
			out.ReactionAcceptance = draft.Some(&value)
		}
	} else if create {
		out.ReactionAcceptance = draft.Some[*string](nil)
	}

	// replyId
	if raw, present := req.Params["replyId"]; present {
		if raw == nil {
			out.ReplyID = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok || !idPattern.MatchString(value) {
				return out, apierr.NewInvalidParam()
			}
			out.ReplyID = draft.Some(&value)
		}
	} else if create {
		out.ReplyID = draft.Some[*string](nil)
	}

	// renoteId
	if raw, present := req.Params["renoteId"]; present {
		if raw == nil {
			out.RenoteID = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok || !idPattern.MatchString(value) {
				return out, apierr.NewInvalidParam()
			}
			out.RenoteID = draft.Some(&value)
		}
	} else if create {
		out.RenoteID = draft.Some[*string](nil)
	}

	// channelId
	if raw, present := req.Params["channelId"]; present {
		if raw == nil {
			out.ChannelID = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok || !idPattern.MatchString(value) {
				return out, apierr.NewInvalidParam()
			}
			out.ChannelID = draft.Some(&value)
		}
	} else if create {
		out.ChannelID = draft.Some[*string](nil)
	}

	// text
	if raw, present := req.Params["text"]; present {
		if raw == nil {
			out.Text = draft.Some[*string](nil)
		} else {
			value, ok := raw.(string)
			if !ok || utf16Length(value) > settings.MaxNoteTextLength {
				return out, apierr.NewInvalidParam()
			}
			out.Text = draft.Some(&value)
		}
	} else if create {
		out.Text = draft.Some[*string](nil)
	}

	// fileIds
	if values, present := stringArrayParam(req.Params, "fileIds"); present {
		ids, err := draftFileIDs(values)
		if err != nil {
			return out, err
		}
		if len(ids) > 16 {
			return out, apierr.NewInvalidParam()
		}
		out.FileIDs = draft.Some(ids)
	} else if create {
		out.FileIDs = draft.Some([]string{})
	}

	// poll
	poll, present, err := readDraftPoll(req)
	if err != nil {
		return out, err
	}
	if present {
		out.HasPoll = draft.Some(poll != nil)
		if poll == nil {
			out.PollChoices = draft.Some([]string{})
			out.PollMultiple = draft.Some(false)
			out.PollExpiresAt = draft.Some[*time.Time](nil)
			out.PollExpiredAfter = draft.Some[*int64](nil)
		} else {
			out.PollChoices = draft.Some(poll.choices)
			out.PollMultiple = draft.Some(poll.multiple)
			out.PollExpiresAt = draft.Some(poll.expiresAt)
			out.PollExpiredAfter = draft.Some(poll.expiredAfter)
		}
	} else if create {
		out.HasPoll = draft.Some(false)
		out.PollChoices = draft.Some([]string{})
		out.PollMultiple = draft.Some(false)
		out.PollExpiresAt = draft.Some[*time.Time](nil)
		out.PollExpiredAfter = draft.Some[*int64](nil)
	}

	// scheduledAt
	if raw, present := req.Params["scheduledAt"]; present {
		if raw == nil {
			out.ScheduledAt = draft.Some[*time.Time](nil)
		} else {
			value, ok := raw.(float64)
			if !ok {
				return out, apierr.NewInvalidParam()
			}
			moment := time.UnixMilli(int64(value))
			out.ScheduledAt = draft.Some(&moment)
		}
	} else if create {
		out.ScheduledAt = draft.Some[*time.Time](nil)
	}

	// isActuallyScheduled
	if raw, present := req.Params["isActuallyScheduled"]; present {
		value, ok := raw.(bool)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.IsActuallyScheduled = draft.Some(value)
	} else if create {
		out.IsActuallyScheduled = draft.Some(false)
	}

	return out, nil
}

// draftPoll holds the values of the poll of a draft.
type draftPoll struct {
	// choices are the answers of the poll.
	choices []string
	// multiple tells whether the poll takes more than one answer.
	multiple bool
	// expiresAt is the moment the poll ends at.
	expiresAt *time.Time
	// expiredAfter is the number of milliseconds the poll runs.
	expiredAfter *int64
}

// readDraftPoll reads the poll of a draft.
//
// The second value tells that the caller named a poll at all, and the third one
// that the poll holds a value.
func readDraftPoll(req *api.Request) (*draftPoll, bool, error) {
	raw, present := req.Params["poll"]
	if !present {
		return nil, false, nil
	}
	if raw == nil {
		return nil, true, nil
	}

	object, ok := raw.(map[string]any)
	if !ok {
		return nil, true, apierr.NewInvalidParam()
	}

	out := &draftPoll{}

	if raw, present := object["choices"]; present {
		values, ok := raw.([]any)
		if !ok {
			return nil, true, apierr.NewInvalidParam()
		}
		if len(values) > 10 {
			return nil, true, apierr.NewInvalidParam()
		}
		choices := make([]string, 0, len(values))
		seen := map[string]bool{}
		for _, value := range values {
			text, ok := value.(string)
			if !ok || len(text) < 1 || len(text) > 50 {
				return nil, true, apierr.NewInvalidParam()
			}
			if seen[text] {
				return nil, true, apierr.NewInvalidParam()
			}
			seen[text] = true
			choices = append(choices, text)
		}
		out.choices = choices
	}

	if raw, present := object["multiple"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, true, apierr.NewInvalidParam()
		}
		out.multiple = value
	}

	if raw, present := object["expiresAt"]; present && raw != nil {
		value, ok := raw.(float64)
		if !ok {
			return nil, true, apierr.NewInvalidParam()
		}
		moment := time.UnixMilli(int64(value))
		out.expiresAt = &moment
	}

	if raw, present := object["expiredAfter"]; present && raw != nil {
		value, ok := raw.(float64)
		if !ok || value < 1 {
			return nil, true, apierr.NewInvalidParam()
		}
		length := int64(value)
		out.expiredAfter = &length
	}

	return out, true, nil
}

// draftIDs reads a list of identifiers of a draft.
//
// The identifiers have to be different from each other.
func draftIDs(values []string) ([]string, error) {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		if seen[value] {
			return nil, apierr.NewInvalidParam()
		}
		seen[value] = true
		out = append(out, value)
	}
	return out, nil
}

// draftFileIDs reads a list of the identifiers of the files of a draft.
//
// A file named more than once is one file: the drive returns the existing
// file when the same contents are uploaded again, and clients that keep the
// old attachment and the uploaded one then send the identifier twice.
func draftFileIDs(values []string) ([]string, error) {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if !idPattern.MatchString(value) {
			return nil, apierr.NewInvalidParam()
		}
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out, nil
}

// newDraftErrorOfCreate renders the error of a draft that may not be made.
//
// The rules are the ones of the upstream notes/drafts/create endpoint.
func newDraftErrorOfCreate(err error) error {
	switch {
	case errors.Is(err, draft.ErrTooManyDrafts):
		return newDraftError("You cannot create drafts any more.", "TOO_MANY_DRAFTS", errIDTooManyDrafts)
	case errors.Is(err, draft.ErrTooManyScheduledNotes):
		return newDraftError("You cannot create scheduled notes any more.", "TOO_MANY_SCHEDULED_NOTES", errIDTooManyScheduledNew)
	case errors.Is(err, draft.ErrExpiredPoll):
		return newDraftError("Poll is already expired.", "CANNOT_CREATE_ALREADY_EXPIRED_POLL", errIDExpiredPoll)
	case errors.Is(err, draft.ErrNoSuchFile):
		return newDraftError("Some files are not found.", "NO_SUCH_FILE", errIDNoSuchFile)
	case errors.Is(err, draft.ErrNoSuchRenote):
		return newDraftError("No such renote target.", "NO_SUCH_RENOTE_TARGET", errIDNoSuchRenoteTarget)
	case errors.Is(err, draft.ErrCannotRenote):
		return newDraftError("You can not Renote a pure Renote.", "CANNOT_RENOTE_TO_A_PURE_RENOTE", errIDCannotReRenote)
	case errors.Is(err, draft.ErrYouHaveBeenBlocked):
		return newDraftError("You have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDDraftYouHaveBeenBlocked)
	case errors.Is(err, draft.ErrCannotRenoteDueToVisibility):
		return newDraftError("You can not Renote due to target visibility.", "CANNOT_RENOTE_DUE_TO_VISIBILITY", errIDCannotRenoteVisibil)
	case errors.Is(err, draft.ErrNoSuchChannel):
		return newDraftError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannel)
	case errors.Is(err, draft.ErrNoSuchChannelTag):
		return newDraftError("No such channel tag.", "NO_SUCH_CHANNEL_TAG", errIDDraftNoSuchChannelTag)
	case errors.Is(err, draft.ErrCannotRenoteToExternal):
		return newDraftError("Cannot Renote to External.", "CANNOT_RENOTE_TO_EXTERNAL", errIDCannotRenoteExternal)
	case errors.Is(err, draft.ErrNoSuchReply):
		return newDraftError("No such reply target.", "NO_SUCH_REPLY_TARGET", errIDNoSuchReplyTarget)
	case errors.Is(err, draft.ErrCannotReplyToPureRenote):
		return newDraftError("You can not reply to a pure Renote.", "CANNOT_REPLY_TO_A_PURE_RENOTE", errIDCannotReplyPureReno)
	case errors.Is(err, draft.ErrCannotReplyToInvisibleNote):
		return newDraftError("You cannot reply to an invisible Note.", "CANNOT_REPLY_TO_AN_INVISIBLE_NOTE", errIDCannotReplyInvisible)
	case errors.Is(err, draft.ErrCannotReplyToSpecifiedNote):
		return newDraftError("You cannot reply to a specified visibility note with extended visibility.", "CANNOT_REPLY_TO_SPECIFIED_VISIBILITY_NOTE_WITH_EXTENDED_VISIBILITY", errIDCannotReplySpecified)
	case errors.Is(err, draft.ErrScheduledAtRequired):
		return newDraftError("scheduledAt is required when isActuallyScheduled is true.", "SCHEDULED_AT_REQUIRED", errIDScheduledAtRequired)
	case errors.Is(err, draft.ErrScheduledAtMustBeInFuture):
		return newDraftError("scheduledAt must be in the future.", "SCHEDULED_AT_MUST_BE_IN_FUTURE", errIDScheduledAtFuture)
	default:
		return err
	}
}

// newDraftErrorOfUpdate renders the error of a draft that may not be changed.
//
// The rules are the ones of the upstream notes/drafts/update endpoint.
func newDraftErrorOfUpdate(err error) error {
	switch {
	case errors.Is(err, draft.ErrNoSuchDraft):
		return newDraftError("No such note draft.", "NO_SUCH_NOTE_DRAFT", errIDUpdateNoSuchDraft)
	case errors.Is(err, draft.ErrTooManyScheduledNotes):
		return newDraftError("You cannot create scheduled notes any more.", "TOO_MANY_SCHEDULED_NOTES", errIDUpdateTooManySchedule)
	case errors.Is(err, draft.ErrExpiredPoll):
		return newDraftError("Poll is already expired.", "CANNOT_CREATE_ALREADY_EXPIRED_POLL", errIDExpiredPoll)
	case errors.Is(err, draft.ErrNoSuchFile):
		return newDraftError("Some files are not found.", "NO_SUCH_FILE", errIDNoSuchFile)
	case errors.Is(err, draft.ErrNoSuchRenote):
		return newDraftError("No such renote.", "NO_SUCH_RENOTE", errIDUpdateNoSuchRenote)
	case errors.Is(err, draft.ErrCannotRenote):
		return newDraftError("Cannot renote.", "CANNOT_RENOTE", errIDUpdateCannotRenote)
	case errors.Is(err, draft.ErrYouHaveBeenBlocked):
		return newDraftError("You have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDDraftYouHaveBeenBlocked)
	case errors.Is(err, draft.ErrCannotRenoteDueToVisibility):
		return newDraftError("You can not Renote due to target visibility.", "CANNOT_RENOTE_DUE_TO_VISIBILITY", errIDCannotRenoteVisibil)
	case errors.Is(err, draft.ErrNoSuchChannel):
		return newDraftError("No such channel.", "NO_SUCH_CHANNEL", errIDNoSuchChannel)
	case errors.Is(err, draft.ErrNoSuchChannelTag):
		return newDraftError("No such channel tag.", "NO_SUCH_CHANNEL_TAG", errIDUpdateNoSuchChannelTag)
	case errors.Is(err, draft.ErrCannotRenoteToExternal):
		return newDraftError("Cannot Renote to External.", "CANNOT_RENOTE_TO_EXTERNAL", errIDCannotRenoteExternal)
	case errors.Is(err, draft.ErrNoSuchReply):
		return newDraftError("No such reply.", "NO_SUCH_REPLY", errIDUpdateNoSuchReply)
	case errors.Is(err, draft.ErrCannotReplyToPureRenote):
		return newDraftError("You can not reply to a pure Renote.", "CANNOT_REPLY_TO_A_PURE_RENOTE", errIDCannotReplyPureReno)
	case errors.Is(err, draft.ErrCannotReplyToInvisibleNote):
		return newDraftError("You cannot reply to an invisible Note.", "CANNOT_REPLY_TO_AN_INVISIBLE_NOTE", errIDCannotReplyInvisible)
	case errors.Is(err, draft.ErrCannotReplyToSpecifiedNote):
		return newDraftError("You cannot reply to a specified visibility note with extended visibility.", "CANNOT_REPLY_TO_SPECIFIED_VISIBILITY_NOTE_WITH_EXTENDED_VISIBILITY", errIDCannotReplySpecified)
	case errors.Is(err, draft.ErrScheduledAtRequired):
		return newDraftError("scheduledAt is required when isActuallyScheduled is true.", "SCHEDULED_AT_REQUIRED", errIDUpdateScheduledNeeded)
	case errors.Is(err, draft.ErrScheduledAtMustBeInFuture):
		return newDraftError("scheduledAt must be in the future.", "SCHEDULED_AT_MUST_BE_IN_FUTURE", errIDUpdateScheduledFuture)
	default:
		return err
	}
}

// newDraftError renders an error of the endpoints of the drafts.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newDraftError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
