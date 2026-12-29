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

	"github.com/PaloMiku/miuno/internal/core/chart"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/core/timeline"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The errors of the timeline endpoints.
//
// The identifiers are the ones of the upstream backend, so that a client of
// the upstream backend reacts the same way to this backend.
const (
	errIDLTLDisabled                    = "45a6eb02-7695-4393-b023-dd3be9aaaefd"
	errIDGTLDisabled                    = "0332fc13-6ab2-4427-ae80-a9fadffd1a6b"
	errIDSTLDisabled                    = "620763f4-f621-4533-ab33-0577a1a3c342"
	errIDBothWithRepliesAndWithFilesLTL = "dd9c8400-1cb5-4eef-8a31-200c5f933793"
	errIDBothWithRepliesAndWithFilesSTL = "dfaa3eb7-8002-4cb7-bcc4-1095df46656f"
	errIDNoSuchListTimeline             = "8fb1fbd5-e476-4c37-9fb0-43d55b63a2ff"
	errIDBTLDisabled                    = "0332fc13-6ab2-4427-ae80-a9fadffd1a6c"
)

// notesTimeline returns the timeline of the caller.
//
// The timeline holds the notes of the users the caller follows, the notes of
// the channels it follows and its own notes.
func notesTimeline(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	opts, err := timelineOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Timelines

	notes, err := service.Home(ctx, me, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)
	return packNotes(ctx, req, notes, me)
}

// notesUserListTimeline returns the timeline of a list of accounts.
//
// The list must belong to the caller: the upstream endpoint reads the list
// with the caller as its owner, so a list that belongs to another account is
// not there as far as this endpoint is concerned.
func notesUserListTimeline(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.OfOwner(ctx, me.ID, listID)
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newTimelineError("No such list.", "NO_SUCH_LIST", errIDNoSuchListTimeline)
	}
	if err != nil {
		return nil, err
	}

	opts, err := timelineOptions(req)
	if err != nil {
		return nil, err
	}

	notes, err := req.Deps.Timelines.UserList(ctx, me, list.ID, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)
	return packNotes(ctx, req, notes, me)
}

// notesLocalTimeline returns the local timeline.
//
// The local timeline holds the public notes of this instance that belong to no
// channel.
func notesLocalTimeline(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := checkTimelinePolicy(ctx, req, me, "ltlAvailable", "Local timeline has been disabled.", "LTL_DISABLED", errIDLTLDisabled); err != nil {
		return nil, err
	}

	opts, err := timelineOptions(req)
	if err != nil {
		return nil, err
	}
	if opts.WithReplies && opts.WithFiles {
		return nil, newTimelineError(
			"Specifying both withReplies and withFiles is not supported",
			"BOTH_WITH_REPLIES_AND_WITH_FILES", errIDBothWithRepliesAndWithFilesLTL)
	}

	service := req.Deps.Timelines

	notes, err := service.Local(ctx, me, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)
	return packNotes(ctx, req, notes, me)
}

// notesGlobalTimeline returns the global timeline.
//
// The global timeline holds the public notes of every instance that belong to
// no channel.
func notesGlobalTimeline(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := checkTimelinePolicy(ctx, req, me, "gtlAvailable", "Global timeline has been disabled.", "GTL_DISABLED", errIDGTLDisabled); err != nil {
		return nil, err
	}

	opts, err := timelineOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Timelines

	notes, err := service.Global(ctx, me, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)
	return packNotes(ctx, req, notes, me)
}

// notesBubbleTimeline returns the bubble timeline.
//
// The bubble timeline holds the public notes of the instances that are on the
// bubble timeline and belong to no channel.
func notesBubbleTimeline(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := checkTimelinePolicy(ctx, req, me, "btlAvailable", "Bubble timeline has been disabled.", "BTL_DISABLED", errIDBTLDisabled); err != nil {
		return nil, err
	}

	opts, err := timelineOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Timelines

	notes, err := service.Bubble(ctx, me, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)
	return packNotes(ctx, req, notes, me)
}

// notesHybridTimeline returns the social timeline.
//
// The social timeline holds the notes of the users the caller follows, the
// public notes of this instance and the notes of the channels it follows.
func notesHybridTimeline(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	if err := checkTimelinePolicy(ctx, req, me, "ltlAvailable", "Hybrid timeline has been disabled.", "STL_DISABLED", errIDSTLDisabled); err != nil {
		return nil, err
	}

	opts, err := timelineOptions(req)
	if err != nil {
		return nil, err
	}
	if opts.WithReplies && opts.WithFiles {
		return nil, newTimelineError(
			"Specifying both withReplies and withFiles is not supported",
			"BOTH_WITH_REPLIES_AND_WITH_FILES", errIDBothWithRepliesAndWithFilesSTL)
	}

	service := req.Deps.Timelines

	notes, err := service.Hybrid(ctx, me, opts)
	if err != nil {
		return nil, err
	}
	countActiveUser(ctx, req, me)
	return packNotes(ctx, req, notes, me)
}

// countActiveUser counts the account that read a timeline.
//
// The upstream backend counts it after the answer is ready, so that a failure
// of the count does not stop the timeline.
func countActiveUser(ctx context.Context, req *api.Request, me *sqlc.User) {
	if me == nil {
		return
	}
	if err := chart.ActiveUserRead(ctx, req.Deps.Pool, me); err != nil {
		loggerOf(req).Warn("could not count the account that read the timeline", "error", err)
	}
}

// checkTimelinePolicy refuses a timeline that the instance has turned off.
func checkTimelinePolicy(ctx context.Context, req *api.Request, me *sqlc.User, policy, message, code, id string) error {
	service := req.Deps.Users

	var userID *string
	if me != nil {
		userID = &me.ID
	}

	policies, err := service.PoliciesOf(ctx, userID)
	if err != nil {
		return err
	}

	if available, ok := policies[policy].(bool); ok && !available {
		return newTimelineError(message, code, id)
	}
	return nil
}

// timelineOptions reads the parameters of the timeline endpoints.
//
// The checks are the ones of the upstream backend, which validates the
// parameters with a JSON schema.
func timelineOptions(req *api.Request) (timeline.Options, error) {
	opts := timeline.Options{
		Limit:                 10,
		WithRenotes:           true,
		WithBots:              true,
		IncludeMyRenotes:      true,
		IncludeRenotedMyNotes: true,
		IncludeLocalRenotes:   true,
	}

	params := req.Params

	if raw, present := params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Limit = int(limit)
	}
	if raw, present := params["sinceId"]; present {
		id, ok := raw.(string)
		if !ok || !idPattern.MatchString(id) {
			return opts, apierr.NewInvalidParam()
		}
		opts.SinceID = &id
	}
	if raw, present := params["untilId"]; present {
		id, ok := raw.(string)
		if !ok || !idPattern.MatchString(id) {
			return opts, apierr.NewInvalidParam()
		}
		opts.UntilID = &id
	}
	if raw, present := params["sinceDate"]; present {
		moment, ok := raw.(float64)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		at := time.UnixMilli(int64(moment))
		opts.SinceDate = &at
	}
	if raw, present := params["untilDate"]; present {
		moment, ok := raw.(float64)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		at := time.UnixMilli(int64(moment))
		opts.UntilDate = &at
	}
	if raw, present := params["withFiles"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.WithFiles = value
	}
	if raw, present := params["withRenotes"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.WithRenotes = value
	}
	if raw, present := params["withBots"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.WithBots = value
	}
	if raw, present := params["withReplies"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.WithReplies = value
	}
	if raw, present := params["includeMyRenotes"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.IncludeMyRenotes = value
	}
	if raw, present := params["includeRenotedMyNotes"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.IncludeRenotedMyNotes = value
	}
	if raw, present := params["includeLocalRenotes"]; present {
		value, ok := raw.(bool)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		opts.IncludeLocalRenotes = value
	}

	return opts, nil
}

// packNotes renders the notes of a timeline.
func packNotes(ctx context.Context, req *api.Request, notes []*sqlc.Note, me *sqlc.User) (any, error) {
	service := req.Deps.Notes

	return service.PackMany(ctx, notes, me, note.PackOptions{Detail: true})
}

// newTimelineError renders an error of the timeline endpoints.
func newTimelineError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
