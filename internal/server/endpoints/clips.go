/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"time"

	"github.com/PaloMiku/miuno/internal/core/clip"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the clip endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend. The
// identifiers of two endpoints differ even where the errors say the same
// thing, which is why they are named after the endpoint as well.
const (
	errIDNoSuchClipAddNote    = "d6e76cc0-a1b5-4c7c-a287-73fa9c716dcf"
	errIDNoSuchNoteAddNote    = "fc8c0b49-c7a3-4664-a0a6-b418d386bb8b"
	errIDAlreadyClipped       = "734806c4-542c-463a-9311-15c512803965"
	errIDTooManyClipNotes     = "f0dba960-ff73-4615-8df4-d6ac5d9dc118"
	errIDTooManyClips         = "920f7c2d-6208-4b76-8082-e632020f5883"
	errIDNoSuchClipDelete     = "70ca08ba-6865-4630-b6fb-8494759aa754"
	errIDNoSuchClipFavorite   = "4c2aaeae-80d8-4250-9606-26cb1fdb77a5"
	errIDAlreadyFavoritedClip = "92658936-c625-4273-8326-2d790129256e"
	errIDNoSuchClipNotes      = "1d7645e6-2b6d-4635-b0fe-fe22b0e72e00"
	errIDNoSuchClipRemoveNote = "b80525c6-97f7-49d7-a42d-ebccd49cfd52"
	errIDNoSuchNoteRemoveNote = "aff017de-190e-434b-893e-33a9ff5049d8"
	errIDNoSuchClipShow       = "c3c5fe33-d62c-44d2-9ea5-d997703f5c20"
	errIDNoSuchClipUnfavorite = "2603966e-b865-426c-94a7-af4a01241dc1"
	errIDNotFavoritedClip     = "90c3a9e8-b321-4dae-bf57-2bf79bbcc187"
	errIDNoSuchClipUpdate     = "b4d92d70-b216-46fa-9a3f-a8c811699257"
	errIDNoSuchNoteClips      = "47db1a1c-b0af-458d-8fb4-986e4efafe1e"
)

// clipsCreate makes a clip of the caller.
//
// The rules are the ones of the upstream clips/create endpoint.
func clipsCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := clipNameParam(req)
	if err != nil {
		return nil, err
	}

	isPublic := false
	if value, err := boolParam(req.Params, "isPublic"); err != nil {
		return nil, err
	} else if value != nil {
		isPublic = *value
	}

	description, err := clipDescriptionParam(req)
	if err != nil {
		return nil, err
	}

	limit, err := rolePolicyLimit(ctx, req, me, "clipLimit")
	if err != nil {
		return nil, err
	}

	created, err := req.Deps.Clips.Create(ctx, me, name, isPublic, description, limit)
	if errors.Is(err, clip.ErrTooManyClips) {
		return nil, newAccountError("You cannot create clip any more.", "TOO_MANY_CLIPS", errIDTooManyClips)
	}
	if err != nil {
		return nil, err
	}

	return packClip(ctx, req, created, me)
}

// clipsUpdate changes the properties of a clip of the caller.
//
// The rules are the ones of the upstream clips/update endpoint.
func clipsUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}

	name, err := optionalTextParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	if name.Set && (name.Null || name.Value == "") {
		return nil, apierr.NewInvalidParam()
	}

	isPublic, err := optionalFlagParam(req.Params, "isPublic")
	if err != nil {
		return nil, err
	}
	var newIsPublic *bool
	if isPublic.Set && !isPublic.Null {
		value, ok := isPublic.Value.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		newIsPublic = &value
	}

	description, err := clipDescriptionParam(req)
	if err != nil {
		return nil, err
	}

	var newName *string
	if name.Set && !name.Null {
		value, ok := name.Value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		newName = &value
	}

	if err := req.Deps.Clips.Update(ctx, me.ID, clipID, newName, newIsPublic, description); err != nil {
		if errors.Is(err, clip.ErrNoSuchClip) {
			return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipUpdate)
		}
		return nil, err
	}

	updated, err := req.Deps.Clips.Find(ctx, clipID)
	if err != nil {
		return nil, err
	}
	return packClip(ctx, req, updated, me)
}

// clipsDelete takes a clip of the caller away.
//
// The rules are the ones of the upstream clips/delete endpoint.
func clipsDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Clips.Delete(ctx, me.ID, clipID); err != nil {
		if errors.Is(err, clip.ErrNoSuchClip) {
			return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipDelete)
		}
		return nil, err
	}
	return nil, nil
}

// clipsShow returns a clip the caller may read.
//
// The rules are the ones of the upstream clips/show endpoint.
func clipsShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Clips.Read(ctx, clipID, me)
	if errors.Is(err, clip.ErrNoSuchClip) {
		return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipShow)
	}
	if err != nil {
		return nil, err
	}

	return packClip(ctx, req, found, me)
}

// clipsList returns a page of the clips of the caller.
//
// The rules are the ones of the upstream clips/list endpoint.
func clipsList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := clipListOptions(req)
	if err != nil {
		return nil, err
	}

	clips, err := req.Deps.Clips.OfOwner(ctx, me.ID, false, opts)
	if err != nil {
		return nil, err
	}
	return packClips(ctx, req, clips, me)
}

// clipsMyFavorites returns the clips the caller marked as favorites.
//
// The rules are the ones of the upstream clips/my-favorites endpoint.
func clipsMyFavorites(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clips, err := req.Deps.Clips.Favorites(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	return packClips(ctx, req, clips, me)
}

// clipsNotes returns a page of the notes of a clip.
//
// The rules are the ones of the upstream clips/notes endpoint.
func clipsNotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Clips.Read(ctx, clipID, me)
	if errors.Is(err, clip.ErrNoSuchClip) {
		return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipNotes)
	}
	if err != nil {
		return nil, err
	}

	opts, err := clipNoteOptions(req)
	if err != nil {
		return nil, err
	}

	notes, err := req.Deps.Clips.Notes(ctx, found.ID, me, opts)
	if err != nil {
		return nil, err
	}
	return packNotes(ctx, req, notes, me)
}

// clipsAddNote puts a note into a clip of the caller.
//
// The rules are the ones of the upstream clips/add-note endpoint.
func clipsAddNote(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}
	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	limit, err := rolePolicyLimit(ctx, req, me, "noteEachClipsLimit")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Clips.AddNote(ctx, me, clipID, noteID, limit)
	switch {
	case errors.Is(err, clip.ErrNoSuchClip):
		return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipAddNote)
	case errors.Is(err, clip.ErrNoSuchNote):
		return nil, newAccountError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteAddNote)
	case errors.Is(err, clip.ErrAlreadyClipped):
		return nil, newAccountError("The note has already been clipped.", "ALREADY_CLIPPED", errIDAlreadyClipped)
	case errors.Is(err, clip.ErrTooManyClipNotes):
		return nil, newAccountError("You cannot add notes to the clip any more.", "TOO_MANY_CLIP_NOTES", errIDTooManyClipNotes)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// clipsRemoveNote takes a note out of a clip of the caller.
//
// The rules are the ones of the upstream clips/remove-note endpoint.
func clipsRemoveNote(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}
	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Clips.RemoveNote(ctx, me.ID, clipID, noteID)
	switch {
	case errors.Is(err, clip.ErrNoSuchClip):
		return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipRemoveNote)
	case errors.Is(err, clip.ErrNoSuchNote):
		return nil, newAccountError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteRemoveNote)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// clipsFavorite marks a clip as a favorite of the caller.
//
// The rules are the ones of the upstream clips/favorite endpoint.
func clipsFavorite(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Clips.Favorite(ctx, me.ID, clipID)
	switch {
	case errors.Is(err, clip.ErrNoSuchClip):
		return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipFavorite)
	case errors.Is(err, clip.ErrAlreadyFavorited):
		return nil, newAccountError("The clip has already been favorited.", "ALREADY_FAVORITED", errIDAlreadyFavoritedClip)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// clipsUnfavorite takes the mark of the caller off a clip.
//
// The rules are the ones of the upstream clips/unfavorite endpoint.
func clipsUnfavorite(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	clipID, err := requiredIDParam(req.Params, "clipId")
	if err != nil {
		return nil, err
	}

	err = req.Deps.Clips.Unfavorite(ctx, me.ID, clipID)
	switch {
	case errors.Is(err, clip.ErrNoSuchClip):
		return nil, newAccountError("No such clip.", "NO_SUCH_CLIP", errIDNoSuchClipUnfavorite)
	case errors.Is(err, clip.ErrNotFavorited):
		return nil, newAccountError("You have not favorited the clip.", "NOT_FAVORITED", errIDNotFavoritedClip)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// notesClips returns the public clips that hold a note.
//
// The rules are the ones of the upstream notes/clips endpoint.
func notesClips(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	noteID, err := requiredIDParam(req.Params, "noteId")
	if err != nil {
		return nil, err
	}

	note, err := req.Deps.Notes.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if note == nil {
		return nil, newAccountError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteClips)
	}

	clips, err := req.Deps.Clips.OfNote(ctx, note.ID)
	if err != nil {
		return nil, err
	}
	return packClips(ctx, req, clips, me)
}

// usersClips returns a page of the public clips of an account.
//
// The rules are the ones of the upstream users/clips endpoint.
func usersClips(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, ok := req.Params.String("userId")
	if !ok || !idPattern.MatchString(userID) {
		return nil, apierr.NewInvalidParam()
	}

	opts, err := clipListOptions(req)
	if err != nil {
		return nil, err
	}

	clips, err := req.Deps.Clips.OfOwner(ctx, userID, true, opts)
	if err != nil {
		return nil, err
	}
	return packClips(ctx, req, clips, me)
}

// packClip renders one clip of the API.
func packClip(ctx context.Context, req *api.Request, found *sqlc.Clip, me *sqlc.User) (map[string]any, error) {
	packed, err := packClips(ctx, req, []*sqlc.Clip{found}, me)
	if err != nil {
		return nil, err
	}
	return packed[0].(map[string]any), nil
}

// packClips renders the clips of the API.
//
// The rules are the ones of the upstream ClipEntityService: every clip carries
// the number of the accounts that marked it and whether the caller did, the
// account that owns it is in the light form, and the number of the notes is
// answered for the owner of the clip alone.
//
// The counts and the accounts are read in one statement per kind rather than
// one statement per clip, because a page holds up to a hundred of them.
func packClips(ctx context.Context, req *api.Request, clips []*sqlc.Clip, me *sqlc.User) ([]any, error) {
	ids := make([]string, 0, len(clips))
	userIDs := make([]string, 0, len(clips))
	for _, found := range clips {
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

	favorites, err := req.Deps.Clips.FavoriteCounts(ctx, ids)
	if err != nil {
		return nil, err
	}

	var favorited map[string]bool
	if me != nil {
		favorited, err = req.Deps.Clips.FavoritedAmong(ctx, me.ID, ids)
		if err != nil {
			return nil, err
		}
	}

	notes, err := req.Deps.Clips.NoteCounts(ctx, ids)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(clips))
	for _, found := range clips {
		var packedUser any
		if account, ok := accounts[found.UserID]; ok {
			value, err := req.Deps.Users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaLite})
			if err != nil {
				return nil, err
			}
			packedUser = value
		}

		entry := map[string]any{
			"id":             found.ID,
			"createdAt":      aidTime(found.ID),
			"lastClippedAt":  clipMoment(found),
			"userId":         found.UserID,
			"user":           packedUser,
			"name":           found.Name,
			"description":    found.Description,
			"isPublic":       found.IsPublic,
			"favoritedCount": favorites[found.ID],
		}
		if me != nil {
			entry["isFavorited"] = favorited[found.ID]
			if me.ID == found.UserID {
				entry["notesCount"] = notes[found.ID]
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

// clipListOptions reads the pagination of a list of clips.
func clipListOptions(req *api.Request) (clip.ListOptions, error) {
	limit, err := limitParam(req)
	if err != nil {
		return clip.ListOptions{}, err
	}

	out := clip.ListOptions{Limit: limit}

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

// clipNoteOptions reads the pagination and the search of a list of notes of a
// clip.
func clipNoteOptions(req *api.Request) (clip.NoteOptions, error) {
	list, err := clipListOptions(req)
	if err != nil {
		return clip.NoteOptions{}, err
	}

	out := clip.NoteOptions{
		Limit:     list.Limit,
		SinceID:   list.SinceID,
		UntilID:   list.UntilID,
		SinceDate: list.SinceDate,
		UntilDate: list.UntilDate,
	}

	search, err := optionalTextParam(req.Params, "search")
	if err != nil {
		return out, err
	}
	if search.Set && !search.Null {
		value, ok := search.Value.(string)
		if !ok || value == "" {
			return out, apierr.NewInvalidParam()
		}
		out.Search = value
	}
	return out, nil
}

// clipNameParam reads the name of a clip.
func clipNameParam(req *api.Request) (string, error) {
	value, ok := req.Params["name"].(string)
	if !ok || value == "" {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

// clipDescriptionParam reads the description of a clip.
//
// The upstream endpoints turn an empty description into a null one, because a
// description that the caller cleared is a description that is not there.
func clipDescriptionParam(req *api.Request) (*string, error) {
	value, err := optionalTextParam(req.Params, "description")
	if err != nil {
		return nil, err
	}
	if !value.Set || value.Null {
		return nil, nil
	}
	text, ok := value.Value.(string)
	if !ok || text == "" {
		return nil, nil
	}
	return &text, nil
}

// clipMoment renders the moment a clip was last written to.
//
// The type of the moment is not named here, so that the transport does not
// reach for the driver of the database.
func clipMoment(found *sqlc.Clip) any {
	if !sqlc.HasMoment(found.LastClippedAt) {
		return nil
	}
	return sqlc.Moment(found.LastClippedAt).UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
}
