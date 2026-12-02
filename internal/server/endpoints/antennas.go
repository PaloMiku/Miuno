/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/PaloMiku/miuno/internal/core/antenna"
	"github.com/PaloMiku/miuno/internal/core/backup"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the antenna endpoints.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend. The
// identifiers of two endpoints differ even where the errors say the same
// thing, which is why they are named after the endpoint as well.
const (
	errIDNoSuchAntennaCreate      = "faf47050-e8b5-438c-913c-db2b1576fde4"
	errIDNoSuchUserListCreate     = "95063e93-a283-4b8b-9aa5-bcdb8df69a7f"
	errIDEmptyKeywordCreate       = "53ee222e-1ddd-4f9a-92e5-9fb82ddb463a"
	errIDNoSuchAntennaUpdate      = "10c673ac-8852-48eb-aa1f-f5b67f069290"
	errIDNoSuchUserListUpdate     = "1c6b35c9-943e-48c2-81e4-2844989407f7"
	errIDEmptyKeywordUpdate       = "721aaff6-4e1b-4d88-8de6-877fae9f68c4"
	errIDNoSuchAntennaDelete      = "b34dcf9d-348f-44bb-99d0-6c9314cfe2df"
	errIDNoSuchAntennaShow        = "c06569fb-b025-4f23-b22d-1fcd20d2816b"
	errIDNoSuchAntennaNotes       = "850926e0-fd3b-49b6-b69a-b28a5dbd82fe"
	errIDNoSuchAntennaRemoveNote  = "850926e0-fd3b-49b6-b69a-b28a5dbd82fe"
	errIDNoSuchFileImportAntennas = "3b71d086-c3fa-431c-b01d-ded65a777172"
	errIDEmptyFileImportAntennas  = "7f60115d-8d93-4b0f-bd0e-3815dcbb389f"
	errIDTooManyImportAntennas    = "600917d4-a4cb-4cc5-8ba8-7ac8ea3c7779"
)

// antennasCreate makes an antenna of the caller.
//
// The rules are the ones of the upstream antennas/create endpoint.
func antennasCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	params, err := antennaParams(req.Params)
	if err != nil {
		return nil, err
	}

	limit, err := rolePolicyLimit(ctx, req, me, "antennaLimit")
	if err != nil {
		return nil, err
	}

	created, err := req.Deps.Antennas.Create(ctx, me, params, limit)
	switch {
	case errors.Is(err, antenna.ErrEmptyKeyword):
		return nil, newAccountError("Either keywords or excludeKeywords is required.", "EMPTY_KEYWORD", errIDEmptyKeywordCreate)
	case errors.Is(err, antenna.ErrTooManyAntennas):
		return nil, newAccountError("You cannot create antenna any more.", "TOO_MANY_ANTENNAS", errIDNoSuchAntennaCreate)
	case errors.Is(err, antenna.ErrNoSuchUserList):
		return nil, newAccountError("No such user list.", "NO_SUCH_USER_LIST", errIDNoSuchUserListCreate)
	case err != nil:
		return nil, err
	}

	return packAntenna(created), nil
}

// antennasUpdate changes the properties of an antenna of the caller.
//
// The rules are the ones of the upstream antennas/update endpoint.
func antennasUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	antennaID, err := requiredIDParam(req.Params, "antennaId")
	if err != nil {
		return nil, err
	}

	patch, err := antennaPatch(req.Params)
	if err != nil {
		return nil, err
	}

	updated, err := req.Deps.Antennas.Update(ctx, me, antennaID, patch)
	switch {
	case errors.Is(err, antenna.ErrNoSuchAntenna):
		return nil, newAccountError("No such antenna.", "NO_SUCH_ANTENNA", errIDNoSuchAntennaUpdate)
	case errors.Is(err, antenna.ErrNoSuchUserList):
		return nil, newAccountError("No such user list.", "NO_SUCH_USER_LIST", errIDNoSuchUserListUpdate)
	case errors.Is(err, antenna.ErrEmptyKeyword):
		return nil, newAccountError("Either keywords or excludeKeywords is required.", "EMPTY_KEYWORD", errIDEmptyKeywordUpdate)
	case err != nil:
		return nil, err
	}

	return packAntenna(updated), nil
}

// antennasDelete takes an antenna of the caller away.
//
// The rules are the ones of the upstream antennas/delete endpoint.
func antennasDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	antennaID, err := requiredIDParam(req.Params, "antennaId")
	if err != nil {
		return nil, err
	}

	if err := req.Deps.Antennas.Delete(ctx, me.ID, antennaID); err != nil {
		if errors.Is(err, antenna.ErrNoSuchAntenna) {
			return nil, newAccountError("No such antenna.", "NO_SUCH_ANTENNA", errIDNoSuchAntennaDelete)
		}
		return nil, err
	}
	return nil, nil
}

// antennasList returns the antennas of the caller.
//
// The rules are the ones of the upstream antennas/list endpoint.
func antennasList(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	rows, err := req.Deps.Antennas.List(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(rows))
	for i := range rows {
		out = append(out, packAntenna(&rows[i]))
	}
	return out, nil
}

// antennasShow returns an antenna of the caller.
//
// The rules are the ones of the upstream antennas/show endpoint.
func antennasShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	antennaID, err := requiredIDParam(req.Params, "antennaId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Antennas.Show(ctx, me.ID, antennaID)
	if errors.Is(err, antenna.ErrNoSuchAntenna) {
		return nil, newAccountError("No such antenna.", "NO_SUCH_ANTENNA", errIDNoSuchAntennaShow)
	}
	if err != nil {
		return nil, err
	}
	return packAntenna(found), nil
}

// antennasNotes returns a page of the notes of an antenna of the caller.
//
// The rules are the ones of the upstream antennas/notes endpoint.
func antennasNotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	antennaID, err := requiredIDParam(req.Params, "antennaId")
	if err != nil {
		return nil, err
	}

	found, err := req.Deps.Antennas.Show(ctx, me.ID, antennaID)
	if errors.Is(err, antenna.ErrNoSuchAntenna) {
		return nil, newAccountError("No such antenna.", "NO_SUCH_ANTENNA", errIDNoSuchAntennaNotes)
	}
	if err != nil {
		return nil, err
	}

	opts, err := antennaNoteOptions(req)
	if err != nil {
		return nil, err
	}

	notes, err := req.Deps.Antennas.Notes(ctx, me, found, opts)
	if err != nil {
		return nil, err
	}
	return packNotes(ctx, req, notes, me)
}

// antennasRemoveNote takes a note out of the notes of an antenna.
//
// The rules are the ones of the upstream antennas/remove-note endpoint, which
// takes the note out of the timeline of the antenna. This port keeps no
// timeline of an antenna: the notes of it are read out of the notes of the
// instance, so there is nothing to take the note out of. The endpoint stays,
// and it answers the way the upstream one does, so that a client that calls it
// does not break.
func antennasRemoveNote(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	antennaID, err := requiredIDParam(req.Params, "antennaId")
	if err != nil {
		return nil, err
	}
	if _, err := requiredIDParam(req.Params, "noteId"); err != nil {
		return nil, err
	}

	if _, err := req.Deps.Antennas.Show(ctx, me.ID, antennaID); err != nil {
		if errors.Is(err, antenna.ErrNoSuchAntenna) {
			return nil, newAccountError("No such antenna.", "NO_SUCH_ANTENNA", errIDNoSuchAntennaRemoveNote)
		}
		return nil, err
	}
	return nil, nil
}

// iExportAntennas writes the antennas of the caller to a file of the drive.
//
// The rules are the ones of the upstream i/export-antennas endpoint.
func iExportAntennas(ctx context.Context, req *api.Request) (any, error) {
	return exportBackup(ctx, req, backup.EntityAntenna)
}

// iImportAntennas makes the antennas of a file of the drive.
//
// The rules are the ones of the upstream i/import-antennas endpoint: the file
// has to belong to the caller, it may not be empty, and the antennas of it
// have to fit in the antennas the role of the caller allows.
func iImportAntennas(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	content, err := importFile(ctx, req, me, fileID, importErrors{
		noSuchFile: errIDNoSuchFileImportAntennas,
		emptyFile:  errIDEmptyFileImportAntennas,
	})
	if err != nil {
		return nil, err
	}

	policies, err := req.Deps.Users.PoliciesOf(ctx, &me.ID)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Backups
	prepareImport(ctx, req, service)

	err = service.Import(ctx, backup.ImportOptions{
		User:         me,
		Entity:       backup.ImportAntenna,
		Content:      content,
		AntennaLimit: int(policyNumber(policies, "antennaLimit")),
	})
	switch {
	case errors.Is(err, backup.ErrTooManyAntennas):
		return nil, newAccountError("You cannot create antenna any more.", "TOO_MANY_ANTENNAS", errIDTooManyImportAntennas)
	case err != nil:
		return nil, err
	}
	return nil, nil
}

// packAntenna renders an antenna of the API.
//
// The rules are the ones of the upstream AntennaEntityService: the antenna
// carries the groups of words and the flags of it, the moment it was made at
// (which its identifier holds), and the two fields the upstream backend keeps
// for the clients of older versions.
func packAntenna(found *sqlc.Antenna) map[string]any {
	var userListID any
	if found.UserListID != nil {
		userListID = *found.UserListID
	}

	return map[string]any{
		"id":                             found.ID,
		"createdAt":                      aidTime(found.ID),
		"name":                           found.Name,
		"keywords":                       antennaGroups(found.Keywords),
		"excludeKeywords":                antennaGroups(found.ExcludeKeywords),
		"src":                            string(found.Src),
		"userListId":                     userListID,
		"users":                          stringListAny(found.Users),
		"caseSensitive":                  found.CaseSensitive,
		"localOnly":                      found.LocalOnly,
		"excludeBots":                    found.ExcludeBots,
		"withReplies":                    found.WithReplies,
		"withFile":                       found.WithFile,
		"excludeNotesInSensitiveChannel": found.ExcludeNotesInSensitiveChannel,
		"isActive":                       found.IsActive,
		"hasUnreadNote":                  false,
		"notify":                         false,
	}
}

// antennaParams reads the description of a new antenna.
//
// The rules are the ones of the upstream parameter definition: the name, the
// source, the two groups of words, the accounts and three of the flags are
// required, and the rest of the flags default to false.
func antennaParams(params api.Params) (antenna.Params, error) {
	out := antenna.Params{}

	name, ok := params.String("name")
	if !ok || name == "" || len([]rune(name)) > 100 {
		return out, apierr.NewInvalidParam()
	}
	out.Name = name

	src, ok := params.String("src")
	if !ok || !antennaSource(src) {
		return out, apierr.NewInvalidParam()
	}
	out.Src = src

	userListID, err := idParam(params, "userListId")
	if err != nil {
		return out, err
	}
	out.UserListID = userListID

	keywords, present, err := antennaGroupsParam(params, "keywords")
	if err != nil || !present {
		return out, apierr.NewInvalidParam()
	}
	out.Keywords = keywords

	excluded, present, err := antennaGroupsParam(params, "excludeKeywords")
	if err != nil || !present {
		return out, apierr.NewInvalidParam()
	}
	out.ExcludeKeywords = excluded

	users, present, err := antennaUsersParam(params, "users")
	if err != nil || !present {
		return out, apierr.NewInvalidParam()
	}
	out.Users = users

	if out.CaseSensitive, err = antennaRequiredFlag(params, "caseSensitive"); err != nil {
		return out, err
	}
	if out.WithReplies, err = antennaRequiredFlag(params, "withReplies"); err != nil {
		return out, err
	}
	if out.WithFile, err = antennaRequiredFlag(params, "withFile"); err != nil {
		return out, err
	}

	for _, flag := range []struct {
		name   string
		target *bool
	}{
		{"localOnly", &out.LocalOnly},
		{"excludeBots", &out.ExcludeBots},
		{"excludeNotesInSensitiveChannel", &out.ExcludeNotesInSensitiveChannel},
	} {
		value, err := boolParam(params, flag.name)
		if err != nil {
			return out, err
		}
		if value != nil {
			*flag.target = *value
		}
	}

	return out, nil
}

// antennaPatch reads the changes of an antenna.
//
// The rules are the ones of the upstream parameter definition of
// antennas/update, where every field but the identifier is optional and a
// field the caller does not name keeps the value it had.
func antennaPatch(params api.Params) (antenna.Patch, error) {
	out := antenna.Patch{}

	if name, ok := params.String("name"); ok {
		if name == "" || len([]rune(name)) > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Name = &name
	}

	if src, ok := params.String("src"); ok {
		if !antennaSource(src) {
			return out, apierr.NewInvalidParam()
		}
		out.Src = &src
	}

	if _, present := params["userListId"]; present {
		value, err := idParam(params, "userListId")
		if err != nil {
			return out, err
		}
		empty := ""
		if value == nil {
			out.UserListID = &empty
		} else {
			out.UserListID = value
		}
	}

	if keywords, present, err := antennaGroupsParam(params, "keywords"); err != nil {
		return out, err
	} else if present {
		out.Keywords = keywords
	}

	if excluded, present, err := antennaGroupsParam(params, "excludeKeywords"); err != nil {
		return out, err
	} else if present {
		out.ExcludeKeywords = excluded
	}

	if users, present, err := antennaUsersParam(params, "users"); err != nil {
		return out, err
	} else if present {
		out.Users = users
	}

	for _, flag := range []struct {
		name   string
		target **bool
	}{
		{"caseSensitive", &out.CaseSensitive},
		{"localOnly", &out.LocalOnly},
		{"excludeBots", &out.ExcludeBots},
		{"withReplies", &out.WithReplies},
		{"withFile", &out.WithFile},
		{"excludeNotesInSensitiveChannel", &out.ExcludeNotesInSensitiveChannel},
	} {
		value, err := boolParam(params, flag.name)
		if err != nil {
			return out, err
		}
		*flag.target = value
	}

	return out, nil
}

// antennaNoteOptions reads the pagination of a page of the notes of an
// antenna.
func antennaNoteOptions(req *api.Request) (antenna.NoteOptions, error) {
	limit, err := limitParam(req)
	if err != nil {
		return antenna.NoteOptions{}, err
	}

	out := antenna.NoteOptions{Limit: limit}

	if out.SinceID, err = idParam(req.Params, "sinceId"); err != nil {
		return out, err
	}
	if out.UntilID, err = idParam(req.Params, "untilId"); err != nil {
		return out, err
	}
	if out.SinceDate, err = dateParam(req.Params, "sinceDate"); err != nil {
		return out, err
	}
	if out.UntilDate, err = dateParam(req.Params, "untilDate"); err != nil {
		return out, err
	}
	return out, nil
}

// antennaSource tells whether the name is a source of an antenna.
func antennaSource(src string) bool {
	switch src {
	case antenna.SrcHome, antenna.SrcAll, antenna.SrcUsers, antenna.SrcList, antenna.SrcUsersBlacklist:
		return true
	default:
		return false
	}
}

// antennaGroupsParam reads groups of words of a parameter.
//
// The second value tells whether the request carried the parameter at all,
// because an empty list of groups is a value of its own.
func antennaGroupsParam(params api.Params, name string) ([][]string, bool, error) {
	raw, present := params[name]
	if !present {
		return nil, false, nil
	}

	list, ok := raw.([]any)
	if !ok {
		return nil, true, apierr.NewInvalidParam()
	}

	groups := make([][]string, 0, len(list))
	for _, item := range list {
		inner, ok := item.([]any)
		if !ok {
			return nil, true, apierr.NewInvalidParam()
		}
		words := make([]string, 0, len(inner))
		for _, word := range inner {
			text, ok := word.(string)
			if !ok {
				return nil, true, apierr.NewInvalidParam()
			}
			words = append(words, text)
		}
		groups = append(groups, words)
	}
	return groups, true, nil
}

// antennaUsersParam reads the accounts of a parameter.
func antennaUsersParam(params api.Params, name string) ([]string, bool, error) {
	raw, present := params[name]
	if !present {
		return nil, false, nil
	}

	list, ok := raw.([]any)
	if !ok {
		return nil, true, apierr.NewInvalidParam()
	}

	users := make([]string, 0, len(list))
	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			return nil, true, apierr.NewInvalidParam()
		}
		users = append(users, text)
	}
	return users, true, nil
}

// antennaRequiredFlag reads a flag the request has to carry.
func antennaRequiredFlag(params api.Params, name string) (bool, error) {
	value, err := boolParam(params, name)
	if err != nil {
		return false, err
	}
	if value == nil {
		return false, apierr.NewInvalidParam()
	}
	return *value, nil
}

// antennaGroups renders groups of words the way the API answers them.
func antennaGroups(encoded []byte) []any {
	groups := make([][]string, 0)
	if len(encoded) > 0 {
		_ = json.Unmarshal(encoded, &groups)
	}

	out := make([]any, 0, len(groups))
	for _, group := range groups {
		words := make([]any, 0, len(group))
		for _, word := range group {
			words = append(words, word)
		}
		out = append(out, words)
	}
	return out
}

// stringListAny renders a list of strings as a list of JSON values.
func stringListAny(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}
