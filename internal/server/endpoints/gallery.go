/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/gallery"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the gallery endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend. The
// identifiers of two endpoints differ even where the errors say the same
// thing, which is why they are named after the endpoint as well.
const (
	errIDNoSuchGalleryPostDelete   = "ae52f367-4bd7-4ecd-afc6-5672fff427f5"
	errIDAccessDeniedGalleryDelete = "c86e09de-1c48-43ac-a435-1c7e42ed4496"
	errIDNoSuchGalleryPostLike     = "56c06af3-1287-442f-9701-c93f7c4a62ff"
	errIDYourGalleryPostLike       = "f78f1511-5ebc-4478-a888-1198d752da68"
	errIDAlreadyLikedGallery       = "40e9ed56-a59c-473a-bf3f-f289c54fb5a7"
	errIDNoSuchGalleryPostShow     = "1137bf14-c5b0-4604-85bb-5b5371b1cd45"
	errIDNoSuchGalleryPostUnlike   = "c32e6dd0-b555-4413-925e-b3757d19ed84"
	errIDNotLikedGallery           = "e3e8e06e-be37-41f7-a5b4-87a8250288f0"
)

// galleryFeatured returns the posts the instance features.
//
// The rules are the ones of the upstream gallery/featured endpoint: the
// ranking holds a hundred posts at most, the page walks down from the newest,
// and a post that the ranking named but that is gone is left out.
func galleryFeatured(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit, err := limitParam(req)
	if err != nil {
		return nil, err
	}

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}

	postIDs := req.Deps.Featured.GalleryPosts(100)
	sort.Slice(postIDs, func(i, j int) bool { return postIDs[i] > postIDs[j] })
	if untilID != nil {
		filtered := postIDs[:0]
		for _, id := range postIDs {
			if id < *untilID {
				filtered = append(filtered, id)
			}
		}
		postIDs = filtered
	}
	if len(postIDs) > limit {
		postIDs = postIDs[:limit]
	}

	posts, err := req.Deps.Galleries.ByIDs(ctx, postIDs)
	if err != nil {
		return nil, err
	}
	return packGalleryPosts(ctx, req, posts, me)
}

// galleryPopular returns the posts that were liked the most.
//
// The rules are the ones of the upstream gallery/popular endpoint.
func galleryPopular(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	posts, err := req.Deps.Galleries.Popular(ctx)
	if err != nil {
		return nil, err
	}
	return packGalleryPosts(ctx, req, posts, me)
}

// galleryPosts returns a page of every post of the instance.
//
// The rules are the ones of the upstream gallery/posts endpoint.
func galleryPosts(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := galleryListOptions(req)
	if err != nil {
		return nil, err
	}

	posts, err := req.Deps.Galleries.All(ctx, opts)
	if err != nil {
		return nil, err
	}
	return packGalleryPosts(ctx, req, posts, me)
}

// galleryPostsCreate writes a post of the caller.
//
// The rules are the ones of the upstream gallery/posts/create endpoint: only
// the files of the caller are kept, and a request that names no file of the
// caller fails.
func galleryPostsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	title, ok := req.Params["title"].(string)
	if !ok || title == "" {
		return nil, apierr.NewInvalidParam()
	}

	description, err := galleryDescriptionParam(req.Params)
	if err != nil {
		return nil, err
	}

	fileIDs, err := galleryFileIDsParam(req.Params)
	if err != nil {
		return nil, err
	}
	files, err := galleryFilesOfCaller(ctx, req, me.ID, fileIDs)
	if err != nil {
		return nil, err
	}

	isSensitive, err := gallerySensitiveParam(req.Params)
	if err != nil {
		return nil, err
	}

	created, err := req.Deps.Galleries.Create(ctx, me.ID, gallery.Post{
		Title:       title,
		Description: description,
		FileIDs:     driveFileIDs(files),
		IsSensitive: isSensitive,
	})
	if err != nil {
		return nil, err
	}
	return packGalleryPost(ctx, req, created, me)
}

// galleryPostsUpdate changes the properties of a post.
//
// The rules are the ones of the upstream gallery/posts/update endpoint: a
// caller that names the post of another account gets the post unchanged, and
// a caller that names no file of its own fails when it names files at all.
func galleryPostsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	patch := gallery.Patch{}

	if title, err := optionalTextParam(req.Params, "title"); err != nil {
		return nil, err
	} else if title.Set {
		value, ok := title.Value.(string)
		if !ok || value == "" {
			return nil, apierr.NewInvalidParam()
		}
		patch.Title = &value
	}

	if description, err := optionalTextParam(req.Params, "description"); err != nil {
		return nil, err
	} else if description.Set {
		patch.DescriptionSet = true
		if !description.Null {
			value, ok := description.Value.(string)
			if !ok {
				return nil, apierr.NewInvalidParam()
			}
			patch.Description = &value
		}
	}

	if _, sent := req.Params["fileIds"]; sent {
		fileIDs, err := galleryFileIDsParam(req.Params)
		if err != nil {
			return nil, err
		}
		files, err := galleryFilesOfCaller(ctx, req, me.ID, fileIDs)
		if err != nil {
			return nil, err
		}
		patch.FileIDs = driveFileIDs(files)
	}

	isSensitive, err := gallerySensitiveParam(req.Params)
	if err != nil {
		return nil, err
	}
	patch.IsSensitive = isSensitive

	updated, err := req.Deps.Galleries.Update(ctx, me.ID, postID, patch)
	switch {
	case errors.Is(err, gallery.ErrNoSuchPost):
		return nil, fmt.Errorf("gallery: the post %s is not there", postID)
	case err != nil:
		return nil, err
	}
	return packGalleryPost(ctx, req, updated, me)
}

// galleryPostsDelete takes a post away.
//
// The rules are the ones of the upstream gallery/posts/delete endpoint: a
// moderator takes the post of another account away as well, and the
// moderation is written down in the log.
func galleryPostsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Galleries.Find(ctx, postID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newAccountError("No such post.", "NO_SUCH_POST", errIDNoSuchGalleryPostDelete)
	}

	isModerator, err := req.Deps.Users.IsModerator(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if !isModerator && found.UserID != me.ID {
		return nil, newAccountError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedGalleryDelete)
	}

	if found.UserID == me.ID {
		if err := req.Deps.Galleries.Delete(ctx, found.ID); err != nil {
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
	if err := req.Deps.Galleries.DeleteByModerator(ctx, me.ID, found, ownerUsername); err != nil {
		return nil, err
	}
	return nil, nil
}

// galleryPostsShow returns a post by its identifier.
//
// The rules are the ones of the upstream gallery/posts/show endpoint.
func galleryPostsShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Galleries.Find(ctx, postID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, newAccountError("No such post.", "NO_SUCH_POST", errIDNoSuchGalleryPostShow)
	}
	return packGalleryPost(ctx, req, found, me)
}

// galleryPostsLike marks a post as liked by the caller.
//
// The rules are the ones of the upstream gallery/posts/like endpoint.
func galleryPostsLike(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Galleries.Like(ctx, me.ID, postID)
	switch {
	case errors.Is(err, gallery.ErrNoSuchPost):
		return nil, newAccountError("No such post.", "NO_SUCH_POST", errIDNoSuchGalleryPostLike)
	case errors.Is(err, gallery.ErrYourPost):
		return nil, newAccountError("You cannot like your post.", "YOUR_POST", errIDYourGalleryPostLike)
	case errors.Is(err, gallery.ErrAlreadyLiked):
		return nil, newAccountError("The post has already been liked.", "ALREADY_LIKED", errIDAlreadyLikedGallery)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// galleryPostsUnlike takes the mark of the caller off a post.
//
// The rules are the ones of the upstream gallery/posts/unlike endpoint.
func galleryPostsUnlike(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	postID, err := requiredIDParam(req.Params, "postId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Galleries.Unlike(ctx, me.ID, postID)
	switch {
	case errors.Is(err, gallery.ErrNoSuchPost):
		return nil, newAccountError("No such post.", "NO_SUCH_POST", errIDNoSuchGalleryPostUnlike)
	case errors.Is(err, gallery.ErrNotLiked):
		return nil, newAccountError("You have not liked that post.", "NOT_LIKED", errIDNotLikedGallery)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// iGalleryPosts returns a page of the posts of the caller.
//
// The rules are the ones of the upstream i/gallery/posts endpoint.
func iGalleryPosts(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := galleryListOptions(req)
	if err != nil {
		return nil, err
	}

	posts, err := req.Deps.Galleries.OfOwner(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}
	return packGalleryPosts(ctx, req, posts, me)
}

// iGalleryLikes returns a page of the marks of the caller, each with its
// post.
//
// The rules are the ones of the upstream i/gallery/likes endpoint.
func iGalleryLikes(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := galleryListOptions(req)
	if err != nil {
		return nil, err
	}

	likes, err := req.Deps.Galleries.LikesOfUser(ctx, me.ID, opts)
	if err != nil {
		return nil, err
	}
	return packGalleryLikes(ctx, req, likes, me)
}

// usersGalleryPosts returns a page of the posts of an account.
//
// The rules are the ones of the upstream users/gallery/posts endpoint.
func usersGalleryPosts(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, ok := req.Params.String("userId")
	if !ok || !idPattern.MatchString(userID) {
		return nil, apierr.NewInvalidParam()
	}

	opts, err := galleryListOptions(req)
	if err != nil {
		return nil, err
	}

	posts, err := req.Deps.Galleries.OfOwner(ctx, userID, opts)
	if err != nil {
		return nil, err
	}
	return packGalleryPosts(ctx, req, posts, me)
}

// galleryListOptions reads the pagination of a list of posts.
func galleryListOptions(req *api.Request) (gallery.ListOptions, error) {
	limit, err := limitParam(req)
	if err != nil {
		return gallery.ListOptions{}, err
	}

	out := gallery.ListOptions{Limit: limit}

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

// galleryDescriptionParam reads the description of a post.
//
// A description that the caller leaves out and one it clears both mean that
// the post holds none.
func galleryDescriptionParam(params api.Params) (*string, error) {
	description, err := optionalTextParam(params, "description")
	if err != nil {
		return nil, err
	}
	if !description.Set || description.Null {
		return nil, nil
	}
	value, ok := description.Value.(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// galleryFileIDsParam reads the files of a post.
//
// The upstream schema asks for one to thirty-two entries. A file named more
// than once is one file: the drive returns the existing file when the same
// contents are uploaded again, and clients that keep the old attachment and
// the uploaded one then send the identifier twice.
func galleryFileIDsParam(params api.Params) ([]string, error) {
	ids, ok := stringArrayParam(params, "fileIds")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if len(ids) < 1 || len(ids) > 32 {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !idPattern.MatchString(id) {
			return nil, apierr.NewInvalidParam()
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// gallerySensitiveParam reads the sensitivity of a post.
//
// The upstream schema gives the parameter the value false when the caller
// names none, so a write that leaves it out writes false.
func gallerySensitiveParam(params api.Params) (bool, error) {
	isSensitive, err := optionalFlagParam(params, "isSensitive")
	if err != nil {
		return false, err
	}
	if !isSensitive.Set {
		return false, nil
	}
	if isSensitive.Null {
		return false, apierr.NewInvalidParam()
	}
	value, ok := isSensitive.Value.(bool)
	if !ok {
		return false, apierr.NewInvalidParam()
	}
	return value, nil
}

// galleryFilesOfCaller keeps the files of a list that belong to the caller.
//
// The upstream endpoint looks every file up by its identifier and its owner
// and drops the ones it does not find, so a list that names the file of
// another account loses it. A list that keeps no file fails.
func galleryFilesOfCaller(ctx context.Context, req *api.Request, userID string, fileIDs []string) ([]*sqlc.DriveFile, error) {
	files, err := req.Deps.Drives.FindByIDs(ctx, fileIDs)
	if err != nil {
		return nil, err
	}

	out := make([]*sqlc.DriveFile, 0, len(files))
	for _, file := range files {
		if file.UserID == nil || *file.UserID != userID {
			continue
		}
		out = append(out, file)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("gallery: the caller owns none of the files")
	}
	return out, nil
}

// driveFileIDs returns the identifiers of the files of a list.
func driveFileIDs(files []*sqlc.DriveFile) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		out = append(out, file.ID)
	}
	return out
}

// packGalleryPost renders one post of the API.
func packGalleryPost(ctx context.Context, req *api.Request, found *sqlc.GalleryPost, me *sqlc.User) (map[string]any, error) {
	packed, err := packGalleryPosts(ctx, req, []*sqlc.GalleryPost{found}, me)
	if err != nil {
		return nil, err
	}
	return packed[0].(map[string]any), nil
}

// packGalleryPosts renders the posts of the API.
//
// The rules are the ones of the upstream GalleryPostEntityService: the account
// that wrote the post is in the light form, the files keep the order of the
// post and a file that is gone is left out, a post without tags holds no list
// of them, and the mark of the caller is answered only for a caller.
//
// The accounts and the marks are read in one statement per kind rather than
// one statement per post, because a page holds up to a hundred of them.
func packGalleryPosts(ctx context.Context, req *api.Request, posts []*sqlc.GalleryPost, me *sqlc.User) ([]any, error) {
	ids := make([]string, 0, len(posts))
	userIDs := make([]string, 0, len(posts))
	for _, found := range posts {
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
		liked, err = req.Deps.Galleries.LikedAmong(ctx, me.ID, ids)
		if err != nil {
			return nil, err
		}
	}

	out := make([]any, 0, len(posts))
	for _, found := range posts {
		var packedUser any
		if account, ok := accounts[found.UserID]; ok {
			value, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
			if err != nil {
				return nil, err
			}
			packedUser = value
		}

		files, err := req.Deps.Drives.FindByIDs(ctx, found.FileIDs)
		if err != nil {
			return nil, err
		}
		packedFiles, err := packDriveFiles(ctx, req, files, drive.PackOptions{})
		if err != nil {
			return nil, err
		}

		entry := map[string]any{
			"id":          found.ID,
			"createdAt":   aidTime(found.ID),
			"updatedAt":   galleryMoment(found),
			"userId":      found.UserID,
			"user":        packedUser,
			"title":       found.Title,
			"description": found.Description,
			"fileIds":     found.FileIDs,
			"files":       packedFiles,
			"isSensitive": found.IsSensitive,
			"likedCount":  found.LikedCount,
		}
		if len(found.Tags) > 0 {
			entry["tags"] = found.Tags
		}
		if me != nil {
			entry["isLiked"] = liked[found.ID]
		}
		out = append(out, entry)
	}
	return out, nil
}

// packGalleryLikes renders the marks of the API.
//
// The rules are the ones of the upstream GalleryLikeEntityService: a mark is
// its identifier and the post it marks.
func packGalleryLikes(ctx context.Context, req *api.Request, likes []sqlc.GalleryLikesOfUserRow, me *sqlc.User) ([]any, error) {
	posts := make([]*sqlc.GalleryPost, 0, len(likes))
	for i := range likes {
		posts = append(posts, &likes[i].GalleryPost)
	}

	packed, err := packGalleryPosts(ctx, req, posts, me)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(likes))
	for i := range likes {
		out = append(out, map[string]any{
			"id":   likes[i].LikeID,
			"post": packed[i],
		})
	}
	return out, nil
}

// galleryMoment renders the moment a post was last written to.
//
// The type of the moment is not named here, so that the transport does not
// reach for the driver of the database.
func galleryMoment(found *sqlc.GalleryPost) any {
	if !sqlc.HasMoment(found.UpdatedAt) {
		return nil
	}
	return sqlc.Moment(found.UpdatedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}
