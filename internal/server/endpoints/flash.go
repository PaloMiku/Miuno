/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/core/flash"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the flash endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend. The
// identifiers of two endpoints differ even where the errors say the same
// thing, which is why they are named after the endpoint as well.
const (
	errIDNoSuchFlashUpdate       = "611e13d2-309e-419a-a5e4-e0422da39b02"
	errIDAccessDeniedFlashUpdate = "08e60c88-5948-478e-a132-02ec701d67b2"
	errIDNoSuchFlashDelete       = "de1623ef-bbb3-4289-a71e-14cfa83d9740"
	errIDAccessDeniedFlashDelete = "1036ad7b-9f92-4fff-89c3-0e50dc941704"
	errIDNoSuchFlashShow         = "f0d34a1a-d29a-401d-90ba-1982122b5630"
	errIDNoSuchFlashLike         = "c07c1491-9161-4c5c-9d75-01906f911f73"
	errIDYourFlashLike           = "3fd8a0e7-5955-4ba9-85bb-bf3e0c30e13b"
	errIDAlreadyLikedFlash       = "010065cf-ad43-40df-8067-abff9f4686e3"
	errIDNoSuchFlashUnlike       = "afe8424a-a69e-432d-a5f2-2f0740c62410"
	errIDNotLikedFlash           = "755f25a7-9871-4f65-9f34-51eaad9ae0ac"
)

// flashesCreate writes a Play of the caller.
//
// The rules are the ones of the upstream flash/create endpoint.
func flashesCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	play, err := flashPlayParam(req.Params)
	if err != nil {
		return nil, err
	}

	created, err := req.Deps.Flashes.Create(ctx, me.ID, play)
	if err != nil {
		return nil, err
	}
	return packFlash(ctx, req, created, me)
}

// flashesUpdate changes the properties of a Play of the caller.
//
// The rules are the ones of the upstream flash/update endpoint: the endpoint
// answers nothing, so the play is read back only to tell the caller that it
// was there.
func flashesUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	flashID, err := requiredIDParam(req.Params, "flashId")
	if err != nil {
		return nil, err
	}

	patch, err := flashPatchParam(req.Params)
	if err != nil {
		return nil, err
	}

	err = req.Deps.Flashes.Update(ctx, me.ID, flashID, patch)
	switch {
	case errors.Is(err, flash.ErrNoSuchFlash):
		return nil, newAccountError("No such flash.", "NO_SUCH_FLASH", errIDNoSuchFlashUpdate)
	case errors.Is(err, flash.ErrAccessDenied):
		return nil, newAccountError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedFlashUpdate)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// flashesDelete takes a Play away.
//
// The rules are the ones of the upstream flash/delete endpoint: a moderator
// takes the Play of another account away as well, and the moderation is
// written down in the log.
func flashesDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	flashID, err := requiredIDParam(req.Params, "flashId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Flashes.Find(ctx, flashID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newAccountError("No such flash.", "NO_SUCH_FLASH", errIDNoSuchFlashDelete)
	}

	isModerator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !isModerator && found.UserID != me.ID {
		return nil, newAccountError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedFlashDelete)
	}

	if err := req.Deps.Flashes.Delete(ctx, found.ID); err != nil {
		return nil, err
	}

	if found.UserID == me.ID {
		return nil, nil
	}

	owner, err := req.Deps.Users.FindByID(ctx, found.UserID)
	if err != nil {
		return nil, err
	}
	var ownerUsername string
	if owner != nil {
		ownerUsername = owner.Username
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteFlash", map[string]any{
		"flashId":           found.ID,
		"flashUserId":       found.UserID,
		"flashUserUsername": ownerUsername,
		"flash":             flashRow(found),
	}); err != nil {
		return nil, err
	}
	return nil, nil
}

// flashesShow returns a Play by its identifier, whatever its visibility.
//
// The rules are the ones of the upstream flash/show endpoint.
func flashesShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	flashID, err := requiredIDParam(req.Params, "flashId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Flashes.Find(ctx, flashID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newAccountError("No such flash.", "NO_SUCH_FLASH", errIDNoSuchFlashShow)
	}
	return packFlash(ctx, req, found, me)
}

// flashesLike marks a Play as liked by the caller.
//
// The rules are the ones of the upstream flash/like endpoint.
func flashesLike(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	flashID, err := requiredIDParam(req.Params, "flashId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Flashes.Like(ctx, me.ID, flashID)
	switch {
	case errors.Is(err, flash.ErrNoSuchFlash):
		return nil, newAccountError("No such flash.", "NO_SUCH_FLASH", errIDNoSuchFlashLike)
	case errors.Is(err, flash.ErrYourFlash):
		return nil, newAccountError("You cannot like your flash.", "YOUR_FLASH", errIDYourFlashLike)
	case errors.Is(err, flash.ErrAlreadyLiked):
		return nil, newAccountError("The flash has already been liked.", "ALREADY_LIKED", errIDAlreadyLikedFlash)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// flashesUnlike takes the mark of the caller off a Play.
//
// The rules are the ones of the upstream flash/unlike endpoint.
func flashesUnlike(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	flashID, err := requiredIDParam(req.Params, "flashId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Flashes.Unlike(ctx, me.ID, flashID)
	switch {
	case errors.Is(err, flash.ErrNoSuchFlash):
		return nil, newAccountError("No such flash.", "NO_SUCH_FLASH", errIDNoSuchFlashUnlike)
	case errors.Is(err, flash.ErrNotLiked):
		return nil, newAccountError("You have not liked that flash.", "NOT_LIKED", errIDNotLikedFlash)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// flashesMy returns a page of the Plays of the caller, the private ones
// included.
//
// The rules are the ones of the upstream flash/my endpoint.
func flashesMy(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := flashListOptions(req)
	if err != nil {
		return nil, err
	}

	plays, err := req.Deps.Flashes.OfOwner(ctx, me.ID, false, opts)
	if err != nil {
		return nil, err
	}
	return packFlashes(ctx, req, plays, me)
}

// flashesMyLikes returns a page of the marks of the caller, each with its
// Play.
//
// The rules are the ones of the upstream flash/my-likes endpoint.
func flashesMyLikes(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := flashListOptions(req)
	if err != nil {
		return nil, err
	}

	search, err := optionalTextParam(req.Params, "search")
	if err != nil {
		return nil, err
	}
	if search.Set && !search.Null {
		value, ok := search.Value.(string)
		if !ok || value == "" {
			return nil, apierr.NewInvalidParam()
		}
		opts.Search = value
	}

	likes, err := req.Deps.Flashes.LikesOfUser(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}
	return packFlashLikes(ctx, req, likes, me)
}

// flashesFeatured returns a page of the Plays the instance features.
//
// The rules are the ones of the upstream flash/featured endpoint.
func flashesFeatured(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}

	offset := 0
	if value, ok := req.Params["offset"]; ok && value != nil {
		number, ok := value.(float64)
		if !ok || number < 0 {
			return nil, apierr.NewInvalidParam()
		}
		offset = int(number)
	}

	plays, err := req.Deps.Flashes.Featured(ctx, flash.FeaturedOptions{Limit: limit, Offset: offset})
	if err != nil {
		return nil, err
	}
	return packFlashes(ctx, req, plays, me)
}

// flashesSearch returns a page of the public Plays that hold the words of the
// search.
//
// The rules are the ones of the upstream flash/search endpoint.
func flashesSearch(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	query, ok := req.Params["query"].(string)
	if !ok || query == "" {
		return nil, apierr.NewInvalidParam()
	}

	// The search asks for five plays when the caller names no number, which is
	// the default of the upstream endpoint rather than the one most lists use.
	limit := 5
	if value, present := req.Params["limit"]; present {
		number, ok := value.(float64)
		if !ok || number < 1 || number > 100 {
			return nil, apierr.NewInvalidParam()
		}
		limit = int(number)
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

	opts := flash.ListOptions{
		Limit:     limit,
		SinceID:   sinceID,
		UntilID:   untilID,
		SinceDate: sinceDate,
		UntilDate: untilDate,
	}

	plays, err := req.Deps.Flashes.Search(ctx, query, opts)
	if err != nil {
		return nil, err
	}
	return packFlashes(ctx, req, plays, me)
}

// usersFlashes returns a page of the public Plays of an account.
//
// The rules are the ones of the upstream users/flashs endpoint.
func usersFlashes(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, ok := req.Params.String("userId")
	if !ok || !idPattern.MatchString(userID) {
		return nil, apierr.NewInvalidParam()
	}

	opts, err := flashListOptions(req)
	if err != nil {
		return nil, err
	}

	plays, err := req.Deps.Flashes.OfOwner(ctx, userID, true, opts)
	if err != nil {
		return nil, err
	}
	return packFlashes(ctx, req, plays, me)
}

// flashPlayParam reads the properties a Play is written with.
//
// The parameters are the required ones of the upstream flash/create endpoint,
// and the visibility the endpoint does not name is a public one.
func flashPlayParam(params api.Params) (flash.Play, error) {
	out := flash.Play{Visibility: flash.VisibilityPublic}

	title, ok := params["title"].(string)
	if !ok {
		return out, apierr.NewInvalidParam()
	}
	out.Title = title

	summary, ok := params["summary"].(string)
	if !ok {
		return out, apierr.NewInvalidParam()
	}
	out.Summary = summary

	script, ok := params["script"].(string)
	if !ok {
		return out, apierr.NewInvalidParam()
	}
	out.Script = script

	permissions, ok := stringArrayParam(params, "permissions")
	if !ok {
		return out, apierr.NewInvalidParam()
	}
	out.Permissions = permissions

	visibility, ok := params["visibility"].(string)
	if ok && (visibility == flash.VisibilityPublic || visibility == flash.VisibilityPrivate) {
		out.Visibility = visibility
	}
	return out, nil
}

// flashPatchParam reads the changes of a Play.
//
// A parameter the caller left out keeps the property the Play has; the
// permissions are the exception of the shape, so the list the caller sent is
// kept and the list it did not send is a nil one.
func flashPatchParam(params api.Params) (flash.Patch, error) {
	out := flash.Patch{}

	if title, err := optionalTextParam(params, "title"); err != nil {
		return out, err
	} else if title.Set && !title.Null {
		value, ok := title.Value.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.Title = &value
	}

	if summary, err := optionalTextParam(params, "summary"); err != nil {
		return out, err
	} else if summary.Set && !summary.Null {
		value, ok := summary.Value.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.Summary = &value
	}

	if script, err := optionalTextParam(params, "script"); err != nil {
		return out, err
	} else if script.Set && !script.Null {
		value, ok := script.Value.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.Script = &value
	}

	if visibility, err := optionalTextParam(params, "visibility"); err != nil {
		return out, err
	} else if visibility.Set && !visibility.Null {
		value, ok := visibility.Value.(string)
		if !ok || (value != flash.VisibilityPublic && value != flash.VisibilityPrivate) {
			return out, apierr.NewInvalidParam()
		}
		out.Visibility = &value
	}

	if _, sent := params["permissions"]; sent {
		permissions, ok := stringArrayParam(params, "permissions")
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.Permissions = permissions
	}
	return out, nil
}

// flashListOptions reads the pagination of a list of Plays.
func flashListOptions(req *api.Request) (flash.ListOptions, error) {
	limit, err := limitParam(req)
	if err != nil {
		return flash.ListOptions{}, err
	}

	out := flash.ListOptions{Limit: limit}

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

	return out, nil
}

// packFlash renders one Play of the API.
func packFlash(ctx context.Context, req *api.Request, found *sqlc.Flash, me *sqlc.User) (map[string]any, error) {
	packed, err := packFlashes(ctx, req, []*sqlc.Flash{found}, me)
	if err != nil {
		return nil, err
	}
	return packed[0].(map[string]any), nil
}

// packFlashes renders the Plays of the API.
//
// The rules are the ones of the upstream FlashEntityService: the account that
// wrote the Play is in the light form, the marks of the caller are answered
// only for a caller, and the list of the permissions the Play asks for is not
// answered at all, which the upstream entity service leaves out as well.
//
// The accounts and the marks are read in one statement per kind rather than
// one statement per Play, because a page holds up to a hundred of them.
func packFlashes(ctx context.Context, req *api.Request, plays []*sqlc.Flash, me *sqlc.User) ([]any, error) {
	ids := make([]string, 0, len(plays))
	userIDs := make([]string, 0, len(plays))
	for _, found := range plays {
		ids = append(ids, found.ID)
		userIDs = append(userIDs, found.UserID)
	}

	accounts := map[string]*sqlc.User{}
	if len(userIDs) > 0 {
		users, err := req.Deps.Users.FindByIDs(ctx, userIDs)
		if err != nil {
			return nil, err
		}
		for _, account := range users {
			accounts[account.ID] = account
		}
	}

	var liked map[string]bool
	if me != nil {
		var err error
		liked, err = req.Deps.Flashes.LikedAmong(ctx, me.ID, ids)
		if err != nil {
			return nil, err
		}
	}

	out := make([]any, 0, len(plays))
	for _, found := range plays {
		var packedUser any
		if account, ok := accounts[found.UserID]; ok {
			value, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
			if err != nil {
				return nil, err
			}
			packedUser = value
		}

		entry := map[string]any{
			"id":         found.ID,
			"createdAt":  aidTime(found.ID),
			"updatedAt":  flashMoment(found),
			"userId":     found.UserID,
			"user":       packedUser,
			"title":      found.Title,
			"summary":    found.Summary,
			"script":     found.Script,
			"visibility": found.Visibility,
			"likedCount": found.LikedCount,
		}
		if me != nil {
			entry["isLiked"] = liked[found.ID]
		}
		out = append(out, entry)
	}
	return out, nil
}

// packFlashLikes renders the marks of the API.
//
// The rules are the ones of the upstream FlashLikeEntityService: a mark is its
// identifier and the Play it marks.
func packFlashLikes(ctx context.Context, req *api.Request, likes []sqlc.FlashLikesOfUserRow, me *sqlc.User) ([]any, error) {
	plays := make([]*sqlc.Flash, 0, len(likes))
	for i := range likes {
		plays = append(plays, &likes[i].Flash)
	}

	packed, err := packFlashes(ctx, req, plays, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(likes))
	for i := range likes {
		out = append(out, map[string]any{
			"id":    likes[i].LikeID,
			"flash": packed[i],
		})
	}
	return out, nil
}

// flashMoment renders the moment a Play was last written to.
//
// The type of the moment is not named here, so that the transport does not
// reach for the driver of the database.
func flashMoment(found *sqlc.Flash) any {
	if !sqlc.HasMoment(found.UpdatedAt) {
		return nil
	}
	return sqlc.Moment(found.UpdatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// flashRow renders the raw row of a Play, the shape the upstream backend
// writes down in the log of the moderation.
func flashRow(found *sqlc.Flash) map[string]any {
	entry := map[string]any{
		"id":          found.ID,
		"updatedAt":   flashMoment(found),
		"title":       found.Title,
		"summary":     found.Summary,
		"userId":      found.UserID,
		"script":      found.Script,
		"permissions": found.Permissions,
		"likedCount":  found.LikedCount,
		"visibility":  found.Visibility,
	}
	return entry
}
