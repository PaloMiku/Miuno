/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/userlist"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the list endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend. The
// identifiers of two endpoints differ even where the errors say the same
// thing, which is why they are named after the endpoint as well.
const (
	errIDTooManyListsCreate   = "0cf21a28-7715-4f39-a20d-777bfdb8d138"
	errIDTooManyListsCopy     = "e9c105b2-c595-47de-97fb-7f7c2c33e92f"
	errIDNoSuchListCopy       = "9292f798-6175-4f7d-93f4-b6742279667d"
	errIDNoSuchUserCopy       = "13c457db-a8cb-4d88-b70a-211ceeeabb5f"
	errIDAlreadyAddedCopy     = "c3ad6fdb-692b-47ee-a455-7bd12c7af615"
	errIDBlockedCopy          = "a2497f2a-2389-439c-8626-5298540530f4"
	errIDTooManyUsersCopy     = "1845ea77-38d1-426e-8e4e-8b83b24f5bd7"
	errIDNoSuchListDelete     = "78436795-db79-42f5-b1e2-55ea2cf19166"
	errIDNoSuchListFavorite   = "7dbaf3cf-7b42-4b8f-b431-b3919e580dbe"
	errIDAlreadyFavoritedList = "6425bba0-985b-461e-af1b-518070e72081"
	errIDNoSuchListUnfavorite = "baedb33e-76b8-4b0c-86a8-9375c0a7b94b"
	errIDNotFavoritedList     = "835c4b27-463d-4cfa-969b-a9058678d465"
	errIDNoSuchListMembers    = "7bc05c21-1d7a-41ae-88f1-66820f4dc686"
	errIDNoSuchUserList       = "a8af4a82-0980-4cc4-a6af-8b0ffd54465e"
	errIDRemoteUserList       = "53858f1b-3315-4a01-81b7-db9b48d4b79a"
	errIDInvalidParamList     = "ab36de0e-29e9-48cb-9732-d82f1281620d"
	errIDNoSuchListPull       = "7f44670e-ab16-43b8-b4c1-ccd2ee89cc02"
	errIDNoSuchUserPull       = "588e7f72-c744-4a61-b180-d354e912bda2"
	errIDNoSuchListPush       = "2214501d-ac96-4049-b717-91e42272a711"
	errIDNoSuchUserPush       = "a89abd3d-f0bc-4cce-beb1-2f446f4f1e6a"
	errIDAlreadyAddedPush     = "1de7c884-1595-49e9-857e-61f12f4d4fc5"
	errIDBlockedPush          = "990232c5-3f9d-4d83-9f3f-ef27b6332a4b"
	errIDTooManyUsersPush     = "2dd9752e-a338-413d-8eec-41814430989b"
	errIDNoSuchListUpdate     = "796666fe-3dff-4d39-becb-8a5932c1d5b7"
)

// userListsCreate makes a list of the caller.
//
// The rules are the ones of the upstream users/lists/create endpoint.
func userListsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := userNameParam(req)
	if err != nil {
		return nil, err
	}

	limit, err := rolePolicyLimit(ctx, req, me, "userListLimit")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.Create(ctx, me, name, limit)
	if errors.Is(err, userlist.ErrTooManyLists) {
		return nil, newAccountError("You cannot create user list any more.", "TOO_MANY_USERLISTS", errIDTooManyListsCreate)
	}
	if err != nil {
		return nil, err
	}

	return packUserList(ctx, req, list)
}

// userListsCreateFromPublic copies a public list into a list of the caller.
//
// The rules are the ones of the upstream users/lists/create-from-public
// endpoint.
func userListsCreateFromPublic(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := userNameParam(req)
	if err != nil {
		return nil, err
	}
	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	listLimit, err := rolePolicyLimit(ctx, req, me, "userListLimit")
	if err != nil {
		return nil, err
	}
	memberLimit, err := rolePolicyLimit(ctx, req, me, "userEachUserListsLimit")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.CreateFromPublic(ctx, me, name, listID, listLimit, memberLimit)
	switch {
	case errors.Is(err, userlist.ErrNoSuchList):
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListCopy)
	case errors.Is(err, userlist.ErrTooManyLists):
		return nil, newAccountError("You cannot create user list any more.", "TOO_MANY_USERLISTS", errIDTooManyListsCopy)
	case errors.Is(err, userlist.ErrTooManyMembers):
		return nil, newAccountError("You can not push users any more.", "TOO_MANY_USERS", errIDTooManyUsersCopy)
	case err != nil:
		return nil, err
	}

	return packUserList(ctx, req, list)
}

// userListsDelete removes a list of the caller.
//
// The rules are the ones of the upstream users/lists/delete endpoint.
func userListsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.UserLists.Delete(ctx, me.ID, listID)
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListDelete)
	}
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// userListsFavorite marks a public list as a favorite of the caller.
//
// The rules are the ones of the upstream users/lists/favorite endpoint.
func userListsFavorite(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.UserLists

	public, err := service.ExistsPublic(ctx, listID)
	if err != nil {
		return nil, err
	}
	if !public {
		return nil, newAccountError("No such user list.", "NO_SUCH_USER_LIST", errIDNoSuchListFavorite)
	}

	favorited, err := service.IsFavorite(ctx, me.ID, listID)
	if err != nil {
		return nil, err
	}
	if favorited {
		return nil, newAccountError("The list has already been favorited.", "ALREADY_FAVORITED", errIDAlreadyFavoritedList)
	}

	if err := service.Favorite(ctx, me.ID, listID); err != nil {
		return nil, err
	}
	return nil, nil
}

// userListsGetMemberships answers with the members of a list.
//
// The rules are the ones of the upstream users/lists/get-memberships
// endpoint.
func userListsGetMemberships(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	forPublic, err := boolParam(req.Params, "forPublic")
	if err != nil {
		return nil, err
	}

	list, err := readUserList(ctx, req, me, listID, forPublic != nil && *forPublic)
	if err != nil {
		return nil, err
	}

	page, err := readListPage(req, 30)
	if err != nil {
		return nil, err
	}

	memberships, err := req.Deps.UserLists.Memberships(ctx, list.ID, userlist.Page{
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Limit:     page.limit,
	})
	if err != nil {
		return nil, err
	}

	return packUserListMemberships(ctx, req, memberships)
}

// userListsList answers with the lists of an account.
//
// The rules are the ones of the upstream users/lists/list endpoint: a caller
// that names no account reads its own lists, and a caller that names one
// reads the lists the account published.
func userListsList(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := optionalIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.UserLists

	var lists []sqlc.UserList
	if userID != nil {
		target, err := findUser(ctx, req, *userID)
		if err != nil {
			return nil, err
		}
		if target == nil {
			return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserList)
		}
		if target.Host != nil {
			return nil, newAccountError("Not allowed to load the remote user's list", "REMOTE_USER_NOT_ALLOWED", errIDRemoteUserList)
		}
		lists, err = service.PublicOfOwner(ctx, target.ID)
		if err != nil {
			return nil, err
		}
	} else {
		if me == nil {
			return nil, newAccountError("Invalid param.", "INVALID_PARAM", errIDInvalidParamList)
		}
		lists, err = service.AllOfOwner(ctx, me.ID)
		if err != nil {
			return nil, err
		}
	}

	out := make([]any, 0, len(lists))
	for i := range lists {
		packed, err := packUserList(ctx, req, &lists[i])
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// userListsPull removes an account from a list of the caller.
//
// The rules are the ones of the upstream users/lists/pull endpoint.
func userListsPull(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.OfOwner(ctx, me.ID, listID)
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListPull)
	}
	if err != nil {
		return nil, err
	}

	target, err := findUser(ctx, req, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserPull)
	}

	if err := req.Deps.UserLists.Pull(ctx, list, target); err != nil {
		return nil, err
	}
	return nil, nil
}

// userListsPush adds an account to a list of the caller.
//
// The rules are the ones of the upstream users/lists/push endpoint.
func userListsPush(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.OfOwner(ctx, me.ID, listID)
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListPush)
	}
	if err != nil {
		return nil, err
	}

	target, err := findUser(ctx, req, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserPush)
	}

	limit, err := rolePolicyLimit(ctx, req, me, "userEachUserListsLimit")
	if err != nil {
		return nil, err
	}

	err = req.Deps.UserLists.Push(ctx, me, list, target, false, limit)
	switch {
	case errors.Is(err, userlist.ErrBlockedByTarget):
		return nil, newAccountError("You cannot push this user because you have been blocked by this user.", "YOU_HAVE_BEEN_BLOCKED", errIDBlockedPush)
	case errors.Is(err, userlist.ErrAlreadyMember):
		return nil, newAccountError("That user has already been added to that list.", "ALREADY_ADDED", errIDAlreadyAddedPush)
	case errors.Is(err, userlist.ErrTooManyMembers):
		return nil, newAccountError("You can not push users any more.", "TOO_MANY_USERS", errIDTooManyUsersPush)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// userListsShow answers with a list.
//
// The rules are the ones of the upstream users/lists/show endpoint: a caller
// that does not ask for the public view of the list reads its own list, and
// the public view of a list carries how many accounts marked it and whether
// the caller marked it.
func userListsShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	forPublic, err := boolParam(req.Params, "forPublic")
	if err != nil {
		return nil, err
	}
	public := forPublic != nil && *forPublic

	list, err := readUserList(ctx, req, me, listID, public)
	if err != nil {
		return nil, err
	}

	out, err := packUserList(ctx, req, list)
	if err != nil {
		return nil, err
	}

	if public && list.IsPublic {
		count, err := req.Deps.UserLists.FavoriteCount(ctx, list.ID)
		if err != nil {
			return nil, err
		}
		liked := false
		if me != nil {
			liked, err = req.Deps.UserLists.IsFavorite(ctx, me.ID, list.ID)
			if err != nil {
				return nil, err
			}
		}
		out["likedCount"] = count
		out["isLiked"] = liked
	}
	return out, nil
}

// userListsUnfavorite takes the mark of the caller off a public list.
//
// The rules are the ones of the upstream users/lists/unfavorite endpoint.
func userListsUnfavorite(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.UserLists

	public, err := service.ExistsPublic(ctx, listID)
	if err != nil {
		return nil, err
	}
	if !public {
		return nil, newAccountError("No such user list.", "NO_SUCH_USER_LIST", errIDNoSuchListUnfavorite)
	}

	favorited, err := service.IsFavorite(ctx, me.ID, listID)
	if err != nil {
		return nil, err
	}
	if !favorited {
		return nil, newAccountError("You have not favorited the list.", "ALREADY_FAVORITED", errIDNotFavoritedList)
	}

	if err := service.Unfavorite(ctx, me.ID, listID); err != nil {
		return nil, err
	}
	return nil, nil
}

// userListsUpdate changes a list of the caller.
//
// The rules are the ones of the upstream users/lists/update endpoint.
func userListsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}

	var name *string
	if raw, present := req.Params["name"]; present && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		name = &value
	}
	isPublic, err := boolParam(req.Params, "isPublic")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.Update(ctx, me.ID, listID, name, isPublic)
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListUpdate)
	}
	if err != nil {
		return nil, err
	}

	return packUserList(ctx, req, list)
}

// userListsUpdateMembership changes whether the replies of a member are in
// the timeline of a list of the caller.
//
// The rules are the ones of the upstream users/lists/update-membership
// endpoint.
func userListsUpdateMembership(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	listID, err := requiredIDParam(req.Params, "listId")
	if err != nil {
		return nil, err
	}
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	withReplies, err := boolParam(req.Params, "withReplies")
	if err != nil {
		return nil, err
	}

	list, err := req.Deps.UserLists.OfOwner(ctx, me.ID, listID)
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListPull)
	}
	if err != nil {
		return nil, err
	}

	target, err := findUser(ctx, req, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAccountError("No such user.", "NO_SUCH_USER", errIDNoSuchUserPull)
	}

	if err := req.Deps.UserLists.UpdateMembership(ctx, list, target, withReplies); err != nil {
		return nil, err
	}
	return nil, nil
}

// readUserList reads a list the way the show and the membership endpoints
// read it.
//
// A caller that asks for the public view of a list, or that did not sign in,
// reads the lists that are public; every other caller reads its own lists.
func readUserList(ctx context.Context, req *api.Request, me *sqlc.User, listID string, public bool) (*sqlc.UserList, error) {
	var (
		list *sqlc.UserList
		err  error
	)
	if !public && me != nil {
		list, err = req.Deps.UserLists.OfOwner(ctx, me.ID, listID)
	} else {
		list, err = req.Deps.UserLists.PublicByID(ctx, listID)
	}
	if errors.Is(err, userlist.ErrNoSuchList) {
		return nil, newAccountError("No such list.", "NO_SUCH_LIST", errIDNoSuchListMembers)
	}
	if err != nil {
		return nil, err
	}
	return list, nil
}

// packUserList renders a list the way the upstream UserList entity is packed.
func packUserList(ctx context.Context, req *api.Request, list *sqlc.UserList) (map[string]any, error) {
	userIDs, err := req.Deps.UserLists.MemberIDs(ctx, list.ID)
	if err != nil {
		return nil, err
	}
	if userIDs == nil {
		userIDs = []string{}
	}
	return map[string]any{
		"id":        list.ID,
		"createdAt": aidTime(list.ID),
		"name":      list.Name,
		"userIds":   userIDs,
		"isPublic":  list.IsPublic,
	}, nil
}

// packUserListMemberships renders the memberships of a list.
//
// The answer is the one of the upstream packMembershipsMany: every row carries
// the account it names, and the accounts are read in one query rather than
// one query for every row.
func packUserListMemberships(ctx context.Context, req *api.Request, memberships []sqlc.UserListMembership) (any, error) {
	ids := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		ids = append(ids, membership.UserID)
	}

	accounts := map[string]*sqlc.User{}
	if len(ids) > 0 {
		users, err := req.Deps.Queries.UsersOfIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for i := range users {
			accounts[users[i].ID] = &users[i]
		}
	}

	out := make([]any, 0, len(memberships))
	for _, membership := range memberships {
		var packed any
		if account, ok := accounts[membership.UserID]; ok {
			value, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
			if err != nil {
				return nil, err
			}
			packed = value
		}
		out = append(out, map[string]any{
			"id":          membership.ID,
			"createdAt":   aidTime(membership.ID),
			"userId":      membership.UserID,
			"user":        packed,
			"withReplies": membership.WithReplies,
		})
	}
	return out, nil
}

// aidTime returns the moment the identifier of a row was made at.
//
// The tables of the lists carry no moment of their own, and the upstream
// entity reads the moment out of the identifier, which is what the identifier
// of a row of the tables is made for.
func aidTime(id string) string {
	moment, err := mid.ParseAID(id)
	if err != nil {
		if legacy, legacyErr := mid.ParseAIDX(id); legacyErr == nil {
			moment = legacy
		} else {
			return time.Unix(0, 0).UTC().Format("2006-01-02T15:04:05.000Z")
		}
	}
	return moment.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}

// userNameParam reads the name of a list.
func userNameParam(req *api.Request) (string, error) {
	value, ok := req.Params["name"].(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// rolePolicyLimit reads a policy of the role of the account as a number.
//
// The policies of the instance are read out of JSON, so a number is a float64
// there; the defaults of the package are Go integers. Both are accepted, and a
// policy that is not there is zero.
func rolePolicyLimit(ctx context.Context, req *api.Request, me *sqlc.User, name string) (int, error) {
	policies, err := req.Deps.Users.PoliciesOf(ctx, &me.ID)
	if err != nil {
		return 0, err
	}
	switch value := policies[name].(type) {
	case float64:
		return int(value), nil
	case int:
		return value, nil
	case int64:
		return int(value), nil
	}
	return 0, nil
}
