/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/PaloMiku/miuno/internal/core/page"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The identifiers of the errors of the pages endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend. The
// identifiers of two endpoints differ even where the errors say the same
// thing, which is why they are named after the endpoint as well.
const (
	errIDNoSuchFilePageCreate   = "b7b97489-0f66-4b12-a5ff-b21bd63f6e1c"
	errIDNameExistsPageCreate   = "4650348e-301c-499a-83c9-6aa988c66bc1"
	errIDNoSuchPageDelete       = "eb0c6e1d-d519-4764-9486-52a7e1c6392a"
	errIDAccessDeniedPageDelete = "8b741b3e-2c22-44b3-a15f-29949aa1601e"
	errIDNoSuchPageLike         = "cc98a8a2-0dc3-4123-b198-62c71df18ed3"
	errIDYourPageLike           = "28800466-e6db-40f2-8fae-bf9e82aa92b8"
	errIDAlreadyLikedPage       = "d4c1edbe-7da2-4eae-8714-1acfd2d63941"
	errIDNoSuchPageShow         = "222120c0-3ead-4528-811b-b96f233388d7"
	errIDNoSuchPageUnlike       = "a0d41e20-1993-40bd-890e-f6e560ae648e"
	errIDNotLikedPage           = "f5e586b0-ce93-4050-b0e3-7f31af5259ee"
	errIDNoSuchPageUpdate       = "21149b9e-3616-4778-9592-c4ce89f5a864"
	errIDAccessDeniedPageUpdate = "3c15cd52-3b4b-4274-967d-6456fc4f792b"
	errIDNoSuchFilePageUpdate   = "cfc23c7c-3887-490e-af30-0ed576703c82"
	errIDNameExistsPageUpdate   = "2298a392-d4a1-44c5-9ebb-ac1aeaa5a9ab"
	errIDNoSuchPagePagePush     = "4a13ad31-6729-46b4-b9af-e86b265c2e74"
)

// pageNamePattern matches the name of a page in the address of its account.
//
// The pattern is the one of the upstream Page model.
var pageNamePattern = regexp.MustCompile(`^[^\s:\/?#\[\]@!$&'()*+,;=\\%\x00-\x20]{1,256}$`)

// pagesCreate writes a page of the caller.
//
// The rules are the ones of the upstream pages/create endpoint: the image of
// the page has to be a file of the caller, and the name of the page is unique
// in the account.
func pagesCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	body, err := pageBodyParam(req.Params)
	if err != nil {
		return nil, err
	}

	if body.EyeCatchingImageID != nil {
		if err := checkPageImage(ctx, req, me.ID, *body.EyeCatchingImageID, errIDNoSuchFilePageCreate); err != nil {
			return nil, err
		}
	}

	created, err := req.Deps.Pages.Create(ctx, me.ID, body)
	if errors.Is(err, page.ErrNameTaken) {
		return nil, newAccountError("Specified name already exists.", "NAME_ALREADY_EXISTS", errIDNameExistsPageCreate)
	}
	if err != nil {
		return nil, err
	}
	return packPage(ctx, req, created, nil)
}

// pagesDelete takes a page away.
//
// The rules are the ones of the upstream pages/delete endpoint: a moderator
// takes the page of another account away as well, and the moderation is
// written down in the log.
func pagesDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	pageID, err := requiredIDParam(req.Params, "pageId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Pages.Find(ctx, pageID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPageDelete)
	}

	isModerator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !isModerator && found.UserID != me.ID {
		return nil, newAccountError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedPageDelete)
	}

	if found.UserID == me.ID {
		if err := req.Deps.Pages.Delete(ctx, found.ID); err != nil {
			return nil, err
		}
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
	if err := req.Deps.Pages.DeleteByModerator(ctx, me.ID, found.ID, ownerUsername); err != nil {
		return nil, err
	}
	return nil, nil
}

// pagesFeatured returns the pages that were liked the most.
//
// The rules are the ones of the upstream pages/featured endpoint.
func pagesFeatured(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	pages, err := req.Deps.Pages.Featured(ctx)
	if err != nil {
		return nil, err
	}
	return packPages(ctx, req, pages, me)
}

// pagesLike marks a page as liked by the caller.
//
// The rules are the ones of the upstream pages/like endpoint.
func pagesLike(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	pageID, err := requiredIDParam(req.Params, "pageId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Pages.Like(ctx, me.ID, pageID)
	switch {
	case errors.Is(err, page.ErrNoSuchPage):
		return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPageLike)
	case errors.Is(err, page.ErrYourPage):
		return nil, newAccountError("You cannot like your page.", "YOUR_PAGE", errIDYourPageLike)
	case errors.Is(err, page.ErrAlreadyLiked):
		return nil, newAccountError("The page has already been liked.", "ALREADY_LIKED", errIDAlreadyLikedPage)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// pagesShow returns a page by its identifier or by its address.
//
// The rules are the ones of the upstream pages/show endpoint: the page is
// named by its identifier or by the name of the page and the name of its
// account.
func pagesShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	var found *sqlc.Page
	if _, present := req.Params["pageId"]; present {
		pageID, err := requiredIDParam(req.Params, "pageId")
		if err != nil {
			return nil, err
		}
		found, err = req.Deps.Pages.Find(ctx, pageID)
		if err != nil {
			return nil, err
		}
	} else {
		name, ok := req.Params["name"].(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		username, ok := req.Params["username"].(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		author, err := req.Deps.Users.FindByUsernameAndHost(ctx, username, nil)
		if err != nil {
			return nil, err
		}
		if author != nil {
			found, err = req.Deps.Pages.FindOfOwnerName(ctx, author.ID, name)
			if err != nil {
				return nil, err
			}
		}
	}

	if found == nil {
		return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPageShow)
	}
	return packPage(ctx, req, found, me)
}

// pagesUnlike takes the mark of the caller off a page.
//
// The rules are the ones of the upstream pages/unlike endpoint.
func pagesUnlike(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	pageID, err := requiredIDParam(req.Params, "pageId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Pages.Unlike(ctx, me.ID, pageID)
	switch {
	case errors.Is(err, page.ErrNoSuchPage):
		return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPageUnlike)
	case errors.Is(err, page.ErrNotLiked):
		return nil, newAccountError("You have not liked that page.", "NOT_LIKED", errIDNotLikedPage)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// pagesUpdate changes the properties of a page of the caller.
//
// The rules are the ones of the upstream pages/update endpoint.
func pagesUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	pageID, err := requiredIDParam(req.Params, "pageId")
	if err != nil {
		return nil, err
	}

	patch, err := pagePatchParam(req.Params)
	if err != nil {
		return nil, err
	}

	if patch.EyeCatchingImageSet && patch.EyeCatchingImageID != nil {
		if err := checkPageImage(ctx, req, me.ID, *patch.EyeCatchingImageID, errIDNoSuchFilePageUpdate); err != nil {
			return nil, err
		}
	}

	err = req.Deps.Pages.Update(ctx, me.ID, pageID, patch)
	switch {
	case errors.Is(err, page.ErrNoSuchPage):
		return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPageUpdate)
	case errors.Is(err, page.ErrAccessDenied):
		return nil, newAccountError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedPageUpdate)
	case errors.Is(err, page.ErrNameTaken):
		return nil, newAccountError("Specified name already exists.", "NAME_ALREADY_EXISTS", errIDNameExistsPageUpdate)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// iPages returns a page of the pages of the caller.
//
// The rules are the ones of the upstream i/pages endpoint.
func iPages(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := pageListOptions(req)
	if err != nil {
		return nil, err
	}

	pages, err := req.Deps.Pages.OfOwner(ctx, me.ID, false, opts)
	if err != nil {
		return nil, err
	}
	return packPages(ctx, req, pages, nil)
}

// iPageLikes returns a page of the marks of the caller, each with its page.
//
// The rules are the ones of the upstream i/page-likes endpoint.
func iPageLikes(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := pageListOptions(req)
	if err != nil {
		return nil, err
	}

	likes, err := req.Deps.Pages.LikesOfUser(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}
	return packPageLikes(ctx, req, likes, me)
}

// usersPages returns a page of the public pages of an account.
//
// The rules are the ones of the upstream users/pages endpoint.
func usersPages(ctx context.Context, req *api.Request) (any, error) {
	if _, err := currentUser(ctx, req); err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	opts, err := pageListOptions(req)
	if err != nil {
		return nil, err
	}

	pages, err := req.Deps.Pages.OfOwner(ctx, userID, true, opts)
	if err != nil {
		return nil, err
	}
	return packPages(ctx, req, pages, nil)
}

// pagePush tells the author of a page of an event of the page.
//
// The rules are the ones of the upstream page-push endpoint.
func pagePush(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	pageID, err := requiredIDParam(req.Params, "pageId")
	if err != nil {
		return nil, err
	}

	event, ok := req.Params["event"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	found, err := req.Deps.Pages.Find(ctx, pageID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newAccountError("No such page.", "NO_SUCH_PAGE", errIDNoSuchPagePagePush)
	}

	author, err := req.Deps.Users.FindByID(ctx, found.UserID)
	if err != nil {
		return nil, err
	}
	if author == nil {
		return nil, fmt.Errorf("page: the author %s of the page is not there", found.UserID)
	}

	packedSender, err := req.Deps.Users.Pack(ctx, me, user.PackOptions{Schema: user.SchemaDetailed, Me: author})
	if err != nil {
		return nil, err
	}

	body := map[string]any{
		"pageId": found.ID,
		"event":  event,
		"userId": me.ID,
		"user":   packedSender,
	}
	if value, present := req.Params["var"]; present {
		body["var"] = value
	}

	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: found.UserID,
			Type:   stream.EventPageEvent,
			Body:   body,
		},
	})
	return nil, nil
}

// pageBodyParam reads the properties a page is written with.
func pageBodyParam(params api.Params) (page.Body, error) {
	var body page.Body

	title, ok := params["title"].(string)
	if !ok {
		return body, apierr.NewInvalidParam()
	}
	body.Title = title

	name, ok := params["name"].(string)
	if !ok || !pageNamePattern.MatchString(name) {
		return body, apierr.NewInvalidParam()
	}
	body.Name = name

	summary, err := optionalTextParam(params, "summary")
	if err != nil {
		return body, err
	}
	if summary.Set && !summary.Null {
		value, ok := summary.Value.(string)
		if !ok {
			return body, apierr.NewInvalidParam()
		}
		body.Summary = &value
	}

	content, err := pageBlocksParam(params, "content")
	if err != nil {
		return body, err
	}
	body.Content = content

	variables, err := pageBlocksParam(params, "variables")
	if err != nil {
		return body, err
	}
	body.Variables = variables

	script, ok := params["script"].(string)
	if !ok {
		return body, apierr.NewInvalidParam()
	}
	body.Script = script

	imageID, err := optionalIDParam(params, "eyeCatchingImageId")
	if err != nil {
		return body, err
	}
	body.EyeCatchingImageID = imageID

	font, err := pageFontParam(params)
	if err != nil {
		return body, err
	}
	body.Font = font

	alignCenter, err := pageFlagParam(params, "alignCenter")
	if err != nil {
		return body, err
	}
	body.AlignCenter = alignCenter

	hideTitle, err := pageFlagParam(params, "hideTitleWhenPinned")
	if err != nil {
		return body, err
	}
	body.HideTitleWhenPinned = hideTitle

	return body, nil
}

// pagePatchParam reads the changes of a page.
func pagePatchParam(params api.Params) (page.Patch, error) {
	var patch page.Patch

	title, err := optionalTextParam(params, "title")
	if err != nil {
		return patch, err
	}
	if title.Set {
		if title.Null {
			return patch, apierr.NewInvalidParam()
		}
		value, ok := title.Value.(string)
		if !ok {
			return patch, apierr.NewInvalidParam()
		}
		patch.Title = &value
	}

	name, err := optionalTextParam(params, "name")
	if err != nil {
		return patch, err
	}
	if name.Set {
		if name.Null {
			return patch, apierr.NewInvalidParam()
		}
		value, ok := name.Value.(string)
		if !ok || !pageNamePattern.MatchString(value) {
			return patch, apierr.NewInvalidParam()
		}
		patch.Name = &value
	}

	summary, err := optionalTextParam(params, "summary")
	if err != nil {
		return patch, err
	}
	if summary.Set {
		patch.SummarySet = true
		if !summary.Null {
			value, ok := summary.Value.(string)
			if !ok {
				return patch, apierr.NewInvalidParam()
			}
			patch.Summary = &value
		}
	}

	if _, present := params["content"]; present {
		content, err := pageBlocksParam(params, "content")
		if err != nil {
			return patch, err
		}
		patch.ContentSet = true
		patch.Content = content
	}

	if _, present := params["variables"]; present {
		variables, err := pageBlocksParam(params, "variables")
		if err != nil {
			return patch, err
		}
		patch.VariablesSet = true
		patch.Variables = variables
	}

	script, err := optionalTextParam(params, "script")
	if err != nil {
		return patch, err
	}
	if script.Set {
		if script.Null {
			return patch, apierr.NewInvalidParam()
		}
		value, ok := script.Value.(string)
		if !ok {
			return patch, apierr.NewInvalidParam()
		}
		patch.Script = &value
	}

	imageID, err := optionalIDParam(params, "eyeCatchingImageId")
	if err != nil {
		return patch, err
	}
	if _, present := params["eyeCatchingImageId"]; present {
		patch.EyeCatchingImageSet = true
		patch.EyeCatchingImageID = imageID
	}

	font, err := optionalTextParam(params, "font")
	if err != nil {
		return patch, err
	}
	if font.Set {
		if font.Null {
			return patch, apierr.NewInvalidParam()
		}
		value, ok := font.Value.(string)
		if !ok || (value != "serif" && value != "sans-serif") {
			return patch, apierr.NewInvalidParam()
		}
		patch.Font = &value
	}

	alignCenter, err := optionalFlagParam(params, "alignCenter")
	if err != nil {
		return patch, err
	}
	if alignCenter.Set {
		if alignCenter.Null {
			return patch, apierr.NewInvalidParam()
		}
		value, ok := alignCenter.Value.(bool)
		if !ok {
			return patch, apierr.NewInvalidParam()
		}
		patch.AlignCenter = &value
	}

	hideTitle, err := optionalFlagParam(params, "hideTitleWhenPinned")
	if err != nil {
		return patch, err
	}
	if hideTitle.Set {
		if hideTitle.Null {
			return patch, apierr.NewInvalidParam()
		}
		value, ok := hideTitle.Value.(bool)
		if !ok {
			return patch, apierr.NewInvalidParam()
		}
		patch.HideTitleWhenPinned = &value
	}

	return patch, nil
}

// pageBlocksParam reads a list of blocks of a page.
func pageBlocksParam(params api.Params, name string) ([]any, error) {
	raw, ok := params[name].([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	for _, block := range raw {
		if _, ok := block.(map[string]any); !ok {
			return nil, apierr.NewInvalidParam()
		}
	}
	return raw, nil
}

// pageFontParam reads the font of a page.
//
// The upstream schema gives the parameter the value sans-serif when the
// caller names none.
func pageFontParam(params api.Params) (string, error) {
	raw, present := params["font"]
	if !present {
		return "sans-serif", nil
	}
	value, ok := raw.(string)
	if !ok || (value != "serif" && value != "sans-serif") {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// pageFlagParam reads a boolean of a page that the caller may leave out.
func pageFlagParam(params api.Params, name string) (bool, error) {
	raw, present := params[name]
	if !present {
		return false, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return false, apierr.NewInvalidParam()
	}
	return value, nil
}

// pageListOptions reads the pagination of a list of pages.
func pageListOptions(req *api.Request) (page.ListOptions, error) {
	limit, err := limitParam(req)
	if err != nil {
		return page.ListOptions{}, err
	}

	out := page.ListOptions{Limit: limit}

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

// checkPageImage holds the image of a page to being a file of the caller.
func checkPageImage(ctx context.Context, req *api.Request, userID, fileID, errID string) error {
	files, err := req.Deps.Drives.FindByIDs(ctx, []string{fileID})
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.UserID != nil && *file.UserID == userID {
			return nil
		}
	}
	return newAccountError("No such file.", "NO_SUCH_FILE", errID)
}

// packPage renders one page of the API.
func packPage(ctx context.Context, req *api.Request, found *sqlc.Page, me *sqlc.User) (map[string]any, error) {
	packed, err := packPages(ctx, req, []*sqlc.Page{found}, me)
	if err != nil {
		return nil, err
	}
	return packed[0].(map[string]any), nil
}

// packPages renders the pages of the API.
//
// The rules are the ones of the upstream PageEntityService: the account that
// wrote the page is in the light form, the files the content shows keep the
// order of the content, and the mark of the caller is answered only for a
// caller.
func packPages(ctx context.Context, req *api.Request, pages []*sqlc.Page, me *sqlc.User) ([]any, error) {
	userIDs := make([]string, 0, len(pages))
	seen := make(map[string]bool, len(pages))
	for _, found := range pages {
		if !seen[found.UserID] {
			seen[found.UserID] = true
			userIDs = append(userIDs, found.UserID)
		}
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

	packedUsers := make(map[string]any, len(accounts))
	for id, account := range accounts {
		packed, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
		if err != nil {
			return nil, err
		}
		packedUsers[id] = packed
	}

	return req.Deps.Pages.PackMany(ctx, pages, page.PackOptions{Me: me, PackedUsers: packedUsers})
}

// packPageLikes renders the marks of the API.
//
// The rules are the ones of the upstream PageLikeEntityService: a mark is its
// identifier and the page it marks.
func packPageLikes(ctx context.Context, req *api.Request, likes []sqlc.PageLikesOfUserRow, me *sqlc.User) ([]any, error) {
	pages := make([]*sqlc.Page, 0, len(likes))
	for i := range likes {
		pages = append(pages, &likes[i].Page)
	}

	packed, err := packPages(ctx, req, pages, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(likes))
	for i := range likes {
		out = append(out, map[string]any{
			"id":   likes[i].LikeID,
			"page": packed[i],
		})
	}
	return out, nil
}
