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

	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the follow endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchUserCreate       = "fcd2eef9-a9b2-4c4f-8624-038099e90aa5"
	errIDFolloweeIsYourself     = "26fbe7bb-a331-4857-af17-205b426669a9"
	errIDAlreadyFollowing       = "35387507-38c7-4cb9-9197-300b93783fa0"
	errIDBlocking               = "4e2206ec-aa4f-4960-b865-6c23ac38e2d9"
	errIDBlocked                = "c4ab57cc-4e41-45e9-bfd9-584f61e35ce0"
	errIDNoSuchUserDelete       = "5b12c78d-2b28-4dca-99d2-f56139b42ff8"
	errIDFolloweeIsYourselfDel  = "d9e400b9-36b0-4808-b1d8-79e707f1296c"
	errIDNotFollowingDelete     = "5dbf82f5-c92b-40b1-87d1-6c8c0741fd09"
	errIDNoSuchUserUpdate       = "14318698-f67e-492a-99da-5353a5ac52be"
	errIDFolloweeIsYourselfUpd  = "4c4cbaf9-962a-463b-8418-a5e365dbf2eb"
	errIDNotFollowingUpdate     = "b8dc75cf-1cb5-46c9-b14b-5f1ffbd782c9"
	errIDNoSuchUserInvalidate   = "b77e6ae6-a3e5-40da-9cc8-c240115479cc"
	errIDFollowerIsYourself     = "07dc03b9-03da-422d-885b-438313707662"
	errIDNotFollowingInvalidate = "918faac3-074f-41ae-9c43-ed5d2946770d"
	errIDNoSuchUserAccept       = "66ce1645-d66c-46bb-8b79-96739af885bd"
	errIDNoFollowRequest        = "bcde4f8b-0913-4614-8881-614e522fb041"
	errIDNoSuchUserCancel       = "4e68c551-fc4c-4e46-bb41-7d4a37bf9dab"
	errIDFollowRequestNotFound  = "089b125b-d338-482a-9a09-e2622ac9f8d4"
	errIDNoSuchUserReject       = "abc2ffa6-25b2-4380-ba99-321ff3a94555"
	errIDNoSuchUserFollowers    = "27fa5435-88ab-43de-9360-387de88727cd"
	errIDForbiddenFollowers     = "3c6a84db-d619-26af-ca14-06232a21df8a"
	errIDNoSuchUserFollowing    = "63e4aba4-4156-4e53-be25-c9559e42d71b"
	errIDForbiddenFollowing     = "f6cdb0df-c19f-ec5c-7dbb-0ba84a1f92ba"
)

// followingCreate makes the caller follow another user.
//
// The rules are the ones of the upstream following/create endpoint.
func followingCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followeeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == followeeID {
		return nil, newFollowError("Followee is yourself.", "FOLLOWEE_IS_YOURSELF", errIDFolloweeIsYourself)
	}

	followee, err := findUser(ctx, req, followeeID)
	if err != nil {
		return nil, err
	}
	if followee == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserCreate)
	}

	withReplies, err := boolParam(req.Params, "withReplies")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following
	_, err = service.Follow(ctx, me, followee, following.FollowOptions{WithReplies: withReplies})
	if err != nil {
		switch {
		case errors.Is(err, following.ErrAlreadyFollowing):
			return nil, newFollowError("You are already following that user.", "ALREADY_FOLLOWING", errIDAlreadyFollowing)
		case errors.Is(err, following.ErrBlocking):
			return nil, newFollowError("You are blocking that user.", "BLOCKING", errIDBlocking)
		case errors.Is(err, following.ErrBlocked):
			return nil, newFollowError("You are blocked by that user.", "BLOCKED", errIDBlocked)
		case errors.Is(err, following.ErrFolloweeIsYourself):
			return nil, newFollowError("Followee is yourself.", "FOLLOWEE_IS_YOURSELF", errIDFolloweeIsYourself)
		}
		return nil, err
	}

	return packUser(ctx, req, followee, me, user.SchemaLite)
}

// followingDelete makes the caller stop following another user.
//
// The rules are the ones of the upstream following/delete endpoint.
func followingDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followeeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == followeeID {
		return nil, newFollowError("Followee is yourself.", "FOLLOWEE_IS_YOURSELF", errIDFolloweeIsYourselfDel)
	}

	followee, err := findUser(ctx, req, followeeID)
	if err != nil {
		return nil, err
	}
	if followee == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserDelete)
	}

	service := req.Deps.Following

	exists, err := service.Exists(ctx, me.ID, followee.ID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, newFollowError("You are not following that user.", "NOT_FOLLOWING", errIDNotFollowingDelete)
	}

	if err := service.Unfollow(ctx, me, followee, false); err != nil {
		return nil, err
	}

	return packUser(ctx, req, followee, me, user.SchemaLite)
}

// followingUpdate changes the settings of one follow of the caller.
//
// The rules are the ones of the upstream following/update endpoint.
func followingUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followeeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == followeeID {
		return nil, newFollowError("Followee is yourself.", "FOLLOWEE_IS_YOURSELF", errIDFolloweeIsYourselfUpd)
	}

	followee, err := findUser(ctx, req, followeeID)
	if err != nil {
		return nil, err
	}
	if followee == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserUpdate)
	}

	settings, err := followSettings(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following

	relation, err := service.Find(ctx, me.ID, followee.ID)
	if err != nil {
		return nil, err
	}
	if relation == nil {
		return nil, newFollowError("You are not following that user.", "NOT_FOLLOWING", errIDNotFollowingUpdate)
	}

	if err := service.Update(ctx, me.ID, followee.ID, settings); err != nil {
		return nil, err
	}

	// The upstream endpoint answers with the caller, not with the followee.
	return packUser(ctx, req, me, me, user.SchemaLite)
}

// followingUpdateAll changes the settings of every follow of the caller.
//
// The rules are the ones of the upstream following/update-all endpoint.
func followingUpdateAll(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	settings, err := followSettings(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following
	if err := service.UpdateAll(ctx, me.ID, settings); err != nil {
		return nil, err
	}

	return nil, nil
}

// followingInvalidate removes a follower of the caller.
//
// The rules are the ones of the upstream following/invalidate endpoint.
func followingInvalidate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followerID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	if me.ID == followerID {
		return nil, newFollowError("Follower is yourself.", "FOLLOWER_IS_YOURSELF", errIDFollowerIsYourself)
	}

	follower, err := findUser(ctx, req, followerID)
	if err != nil {
		return nil, err
	}
	if follower == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserInvalidate)
	}

	service := req.Deps.Following

	relation, err := service.Find(ctx, follower.ID, me.ID)
	if err != nil {
		return nil, err
	}
	if relation == nil {
		return nil, newFollowError("The other use is not following you.", "NOT_FOLLOWING", errIDNotFollowingInvalidate)
	}

	if err := service.Unfollow(ctx, follower, me, false); err != nil {
		return nil, err
	}

	return packUser(ctx, req, follower, me, user.SchemaLite)
}

// followingList returns the users the caller follows.
//
// The rules are the ones of the upstream following/list endpoint.
func followingList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := followPage(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following

	relations, err := service.List(ctx, following.ListOptions{
		FollowerID:   &me.ID,
		Notification: page.notification,
		SinceID:      page.sinceID,
		UntilID:      page.untilID,
		SinceDate:    page.sinceDate,
		UntilDate:    page.untilDate,
		Limit:        page.limit,
	})
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, relations, me, following.PackOptions{PopulateFollowee: true})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// followingRequestsList returns the follow requests the caller received.
//
// The rules are the ones of the upstream following/requests/list endpoint.
func followingRequestsList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := followPage(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following

	requests, err := service.ListRequests(ctx, following.ListRequestOptions{
		FolloweeID: &me.ID,
		SinceID:    page.sinceID,
		UntilID:    page.untilID,
		SinceDate:  page.sinceDate,
		UntilDate:  page.untilDate,
		Limit:      page.limit,
	})
	if err != nil {
		return nil, err
	}

	out, err := service.PackRequests(ctx, requests, me)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// followingRequestsSent returns the follow requests the caller sent.
//
// The rules are the ones of the upstream following/requests/sent endpoint.
func followingRequestsSent(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := followPage(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following

	requests, err := service.ListRequests(ctx, following.ListRequestOptions{
		FollowerID: &me.ID,
		SinceID:    page.sinceID,
		UntilID:    page.untilID,
		SinceDate:  page.sinceDate,
		UntilDate:  page.untilDate,
		Limit:      page.limit,
	})
	if err != nil {
		return nil, err
	}

	out, err := service.PackRequests(ctx, requests, me)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// followingRequestsAccept accepts a follow request of the caller.
//
// The rules are the ones of the upstream following/requests/accept endpoint.
func followingRequestsAccept(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followerID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	follower, err := findUser(ctx, req, followerID)
	if err != nil {
		return nil, err
	}
	if follower == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserAccept)
	}

	service := req.Deps.Following

	err = service.AcceptFollowRequest(ctx, me, follower)
	if errors.Is(err, following.ErrNoFollowRequest) {
		return nil, newFollowError("No follow request.", "NO_FOLLOW_REQUEST", errIDNoFollowRequest)
	}
	if err != nil {
		return nil, err
	}

	return nil, nil
}

// followingRequestsReject turns down a follow request of the caller.
//
// The rules are the ones of the upstream following/requests/reject endpoint.
func followingRequestsReject(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followerID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	follower, err := findUser(ctx, req, followerID)
	if err != nil {
		return nil, err
	}
	if follower == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserReject)
	}

	service := req.Deps.Following
	if err := service.RejectFollowRequest(ctx, me, follower); err != nil {
		return nil, err
	}

	return nil, nil
}

// followingRequestsCancel takes back a follow request the caller sent.
//
// The rules are the ones of the upstream following/requests/cancel endpoint.
func followingRequestsCancel(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	followeeID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	followee, err := findUser(ctx, req, followeeID)
	if err != nil {
		return nil, err
	}
	if followee == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserCancel)
	}

	service := req.Deps.Following

	err = service.CancelFollowRequest(ctx, followee, me)
	if errors.Is(err, following.ErrFollowRequestNotFound) {
		return nil, newFollowError("Follow request not found.", "FOLLOW_REQUEST_NOT_FOUND", errIDFollowRequestNotFound)
	}
	if err != nil {
		return nil, err
	}

	return packUser(ctx, req, followee, me, user.SchemaLite)
}

// usersFollowers returns the users that follow a user.
//
// The rules are the ones of the upstream users/followers endpoint.
func usersFollowers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	owner, err := findListedUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserFollowers)
	}

	allowed, err := followListVisible(ctx, req, me, owner, "followersVisibility")
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newFollowError("Forbidden.", "FORBIDDEN", errIDForbiddenFollowers)
	}

	page, err := followPage(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following

	relations, err := service.List(ctx, following.ListOptions{
		FolloweeID: &owner.ID,
		SinceID:    page.sinceID,
		UntilID:    page.untilID,
		SinceDate:  page.sinceDate,
		UntilDate:  page.untilDate,
		Limit:      page.limit,
	})
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, relations, me, following.PackOptions{PopulateFollower: true})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// usersFollowing returns the users a user follows.
//
// The rules are the ones of the upstream users/following endpoint.
func usersFollowing(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	owner, err := findListedUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, newFollowError("No such user.", "NO_SUCH_USER", errIDNoSuchUserFollowing)
	}

	allowed, err := followListVisible(ctx, req, me, owner, "followingVisibility")
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, newFollowError("Forbidden.", "FORBIDDEN", errIDForbiddenFollowing)
	}

	page, err := followPage(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Following

	relations, err := service.List(ctx, following.ListOptions{
		FollowerID: &owner.ID,
		SinceID:    page.sinceID,
		UntilID:    page.untilID,
		SinceDate:  page.sinceDate,
		UntilDate:  page.untilDate,
		Limit:      page.limit,
	})
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, relations, me, following.PackOptions{PopulateFollowee: true})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, item := range packed {
		out = append(out, item)
	}
	return out, nil
}

// followListVisible reports whether the caller may see the list of the
// relations of the owner.
//
// The rules are the ones of the upstream users/followers and users/following
// endpoints.
func followListVisible(ctx context.Context, req *api.Request, me, owner *sqlc.User, visibility string) (bool, error) {
	service := req.Deps.Users

	profile, err := service.Profile(ctx, owner.ID)
	if err != nil {
		return false, err
	}
	if profile == nil {
		return false, nil
	}

	setting := string(profile.FollowersVisibility)
	if visibility == "followingVisibility" {
		setting = string(profile.FollowingVisibility)
	}

	if setting == "public" {
		return true, nil
	}

	if me != nil {
		isModerator, err := service.IsModerator(ctx, me.ID)
		if err != nil {
			return false, err
		}
		if isModerator {
			return true, nil
		}
	}

	switch setting {
	case "private":
		return me != nil && me.ID == owner.ID, nil
	case "followers":
		if me == nil {
			return false, nil
		}
		if me.ID == owner.ID {
			return true, nil
		}
		isFollowing, err := req.Deps.Following.Exists(ctx, me.ID, owner.ID)
		if err != nil {
			return false, err
		}
		return isFollowing, nil
	}

	return true, nil
}

// findListedUser returns the user a list of relations belongs to.
//
// The upstream endpoints accept the identifier of the user, or its name and
// the instance it belongs to. The port has no other instance, so the name is
// enough.
func findListedUser(ctx context.Context, req *api.Request) (*sqlc.User, error) {
	service := req.Deps.Users

	if userID, ok := req.Params.String("userId"); ok {
		if !idPattern.MatchString(userID) {
			return nil, apierr.NewInvalidParam()
		}
		return service.FindByID(ctx, userID)
	}

	username, ok := req.Params.String("username")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return service.FindByUsername(ctx, username)
}

// findUser returns the user with the given identifier.
//
// It returns nil when there is no such user.
func findUser(ctx context.Context, req *api.Request, id string) (*sqlc.User, error) {
	return req.Deps.Users.FindByID(ctx, id)
}

// packUser renders a user the way the endpoints of the follow domain answer.
func packUser(ctx context.Context, req *api.Request, target, me *sqlc.User, schema user.Schema) (any, error) {
	return req.Deps.Users.Pack(ctx, target, user.PackOptions{
		Schema: schema,
		Me:     me,
	})
}

// requireUser returns the authenticated caller of a request.
func requireUser(ctx context.Context, req *api.Request) (*sqlc.User, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}
	return me, nil
}

// followPage holds the pagination of the lists of the follow domain.
type followPageParams struct {
	// Notification keeps only the relations the follower wants to be
	// notified about.
	notification bool
	// sinceID is the identifier of the newest relation of the list.
	sinceID *string
	// untilID is the identifier of the oldest relation of the list.
	untilID *string
	// sinceDate is the moment of the newest relation of the list.
	sinceDate *time.Time
	// untilDate is the moment of the oldest relation of the list.
	untilDate *time.Time
	// limit is the number of relations the list holds.
	limit int
}

// followPage reads the pagination of a list of the follow domain.
//
// The rules are the ones of the upstream param definitions.
func followPage(req *api.Request) (followPageParams, error) {
	out := followPageParams{limit: 10}

	notification, err := boolParam(req.Params, "notification")
	if err != nil {
		return out, err
	}
	if notification != nil {
		out.notification = *notification
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.sinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.untilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.sinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.untilDate = untilDate

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.limit = int(limit)
	}

	return out, nil
}

// followSettings reads the settings of a follow relation.
//
// The rules are the ones of the upstream following/update endpoint.
func followSettings(req *api.Request) (following.UpdateOptions, error) {
	var out following.UpdateOptions

	if raw, present := req.Params["notify"]; present {
		value, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		switch value {
		case "normal":
			normal := "normal"
			out.Notify = &normal
		case "none":
			// The upstream endpoint stores no notification at all.
			out.Notify = nil
		default:
			return out, apierr.NewInvalidParam()
		}
		out.NotifyGiven = true
	}

	withReplies, err := boolParam(req.Params, "withReplies")
	if err != nil {
		return out, err
	}
	out.WithReplies = withReplies
	out.WithRepliesGiven = withReplies != nil

	return out, nil
}

// boolParam reads a boolean parameter.
//
// A parameter that is not there is read as no value at all, and a parameter of
// another type is an invalid one.
//
// A null is read the way a parameter that is not there is read: the schemas of
// the upstream backend declare 384 parameters as `nullable: true`, and the
// client of the port sends the null of a value it has none of — the page of the
// advertisements of the administration opens with `publishing: null`, and a
// reader that took the null for a boolean of the wrong type refused a page of
// the instance's own client.
//
// Source: packages/backend/src/server/api/endpoints (the `nullable: true` of
// the schemas).
func boolParam(params api.Params, name string) (*bool, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// idParam reads an identifier parameter.
func idParam(params api.Params, name string) (*string, error) {
	raw, present := params[name]
	// A caller sends a null to say that the filter of the parameter stands
	// for nothing, and the null is read the way a parameter that is not there
	// is read.
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok || !idPattern.MatchString(value) {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// requiredIDParam reads an identifier parameter that the endpoint needs.
func requiredIDParam(params api.Params, name string) (string, error) {
	value, err := idParam(params, name)
	if err != nil {
		return "", err
	}
	if value == nil {
		return "", apierr.NewInvalidParam()
	}
	return *value, nil
}

// optionalIDParam reads an identifier parameter that the client may leave out
// or set to null.
//
// The upstream endpoints that name an account that may be absent take a
// parameter that may be null.
func optionalIDParam(params api.Params, name string) (*string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok || !idPattern.MatchString(value) {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// dateParam reads a moment parameter.
//
// The upstream endpoints take the moment in milliseconds since the epoch.
func dateParam(params api.Params, name string) (*time.Time, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}
	value, ok := raw.(float64)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	moment := time.UnixMilli(int64(value))
	return &moment, nil
}

// newFollowError renders an error of the follow endpoints.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newFollowError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
