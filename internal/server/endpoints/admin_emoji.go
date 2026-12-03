/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the custom emojis of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminNoSuchEmojiAdd      = "684dec9d-a8c2-4364-9aa8-456c49cb1dc8"
	errIDAdminNoSuchEmojiUpdate   = "684dec9d-a8c2-4364-9aa8-456c49cb1dc8"
	errIDAdminNoSuchEmojiCopy     = "e2785b66-dca3-4087-9cac-b93c541cc425"
	errIDAdminNoSuchFileAdd       = "fc46b5a4-6b92-4c33-ac66-b806659bb5cf"
	errIDAdminNoSuchFileUpdate    = "14fb9fd9-0731-4e2f-aeb9-f09e4740333d"
	errIDAdminUnsupportedFileType = "f7599d96-8750-af68-1633-9575d625c1a7"
	errIDAdminDuplicateName       = "f7a3462c-4e6e-4069-8421-b9bd4f4c3975"
	errIDAdminSameNameEmojiExists = "7180fe9d-1ee3-bff9-647d-fe9896d2ffb8"
	errIDAdminInvalidEmojiName    = "8b9c1c74-0d5f-4a1e-9f3b-2c7f5a9e1d42"
)

// newEmojiNameError renders the refusal of a name of a custom emoji that the
// instance does not accept.
//
// The upstream backend refuses such a name with the error of an invalid
// parameter. The port names the rule of the name in the answer, so that the
// caller knows what a name may hold and does not have to guess it.
func newEmojiNameError() error {
	return newAdminError(
		"The name of the emoji is not a name the instance accepts. "+emoji.NameRule,
		"INVALID_EMOJI_NAME",
		errIDAdminInvalidEmojiName,
	)
}

// adminEmojiList lists the custom emojis of the instance.
//
// The rules are the ones of the upstream admin/emoji/list endpoint.
func adminEmojiList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	page, err := readAdminEmojiPageParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	emojis, err := service.List(ctx, emoji.ListOptions{
		Limit:     page.limit,
		SinceID:   page.sinceID,
		UntilID:   page.untilID,
		SinceDate: page.sinceDate,
		UntilDate: page.untilDate,
		Query:     page.query,
	})
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, e := range emojis {
		out = append(out, service.PackDetailed(e))
	}
	return out, nil
}

// adminEmojiAdd makes a custom emoji.
//
// The rules are the ones of the upstream admin/emoji/add endpoint: the file
// has to be an image, and the name of the emoji may not be taken already.
func adminEmojiAdd(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return nil, err
	}
	// The upstream backend writes the name of the emoji in the form of the
	// normalization NFC, and it accepts the letters, the digits and the marks
	// of every script beside the three characters that the names of the
	// custom emojis use.
	name = emoji.NormalizeName(emoji.TrimName(name))
	if !emoji.ValidName(name) {
		return nil, newEmojiNameError()
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	files := req.Deps.Drives

	file, err := files.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, newAdminError("No such file.", "NO_SUCH_FILE", errIDAdminNoSuchFileAdd)
	}

	service := req.Deps.Emojis

	// The upstream backend checks the name of the emoji before it checks the
	// kind of the file.
	duplicate, err := service.CheckDuplicate(ctx, name)
	if err != nil {
		return nil, err
	}
	if duplicate {
		return nil, newAdminError("Duplicate name.", "DUPLICATE_NAME", errIDAdminDuplicateName)
	}

	if !isImageType(file.Type) {
		return nil, newAdminError("Unsupported file type.", "UNSUPPORTED_FILE_TYPE", errIDAdminUnsupportedFileType)
	}

	opts, err := readEmojiOptions(req, name)
	if err != nil {
		return nil, err
	}

	// A role restriction is read and written with the roles of the instance,
	// and an application that may not read them may not make one.
	if len(opts.RoleIDs) > 0 && !callerMayReadRoles(req) {
		return nil, apierr.NewPermissionDenied()
	}

	opts.OriginalURL = file.URL
	opts.PublicURL = file.URL
	if file.WebpublicURL != nil {
		opts.PublicURL = *file.WebpublicURL
	}
	if file.WebpublicType != nil {
		opts.Type = file.WebpublicType
	} else {
		opts.Type = &file.Type
	}

	created, err := service.Add(ctx, opts)
	if err != nil {
		// The index of the names catches a name that another request took
		// between the check above and the write.
		if errors.Is(err, emoji.ErrDuplicateName) {
			return nil, newAdminError("Duplicate name.", "DUPLICATE_NAME", errIDAdminDuplicateName)
		}
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "addCustomEmoji", map[string]any{
		"emojiId": created.ID,
		"emoji":   service.PackEntity(created),
	}); err != nil {
		return nil, err
	}

	return service.PackDetailed(created), nil
}

// adminEmojiUpdate changes a custom emoji.
//
// The rules are the ones of the upstream admin/emoji/update endpoint: the
// emoji is named by its identifier or by its name, and only the properties
// that the caller names change.
func adminEmojiUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The upstream backend looks the file of the drive up before it looks the
	// emoji up.
	var file *sqlc.DriveFile

	if raw, present := req.Params["fileId"]; present {
		fileID, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}

		files := req.Deps.Drives

		found, err := files.FindFile(ctx, fileID)
		if err != nil {
			return nil, err
		}
		if found == nil {
			return nil, newAdminError("No such file.", "NO_SUCH_FILE", errIDAdminNoSuchFileUpdate)
		}
		file = found
	}

	service := req.Deps.Emojis

	var target *emoji.Detailed

	if id, present := req.Params["id"]; present {
		text, ok := id.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		// The administration changes the emojis of this instance only. An
		// emoji of another instance is read and copied, never changed here.
		target, err = service.FindLocalByID(ctx, text)
		if err != nil {
			return nil, err
		}
	} else {
		name, err := requiredStringParam(req.Params, "name")
		if err != nil {
			return nil, err
		}
		target, err = service.FindDetailedByName(ctx, name)
		if err != nil {
			return nil, err
		}
	}

	if target == nil {
		return nil, newAdminError("No such emoji.", "NO_SUCH_EMOJI", errIDAdminNoSuchEmojiUpdate)
	}

	sets, err := readEmojiUpdateParams(req)
	if err != nil {
		return nil, err
	}

	// A caller may name the moment it read the emoji. The write then lands
	// only when nobody changed the emoji in the meantime, so that two
	// administrators do not overwrite each other without noticing. The
	// upstream backend has no such check, and a caller that names no moment
	// writes the way upstream does.
	expected, err := expectedUpdatedAtParam(req.Params)
	if err != nil {
		return nil, err
	}

	// A role restriction is read and written with the roles of the instance.
	// An application that may change the emojis but may not read the roles
	// cannot see the restriction it would clear, so it may not change the
	// property: the roles of the emoji stay as they are. A list that names the
	// roles the emoji holds already changes nothing and is let through.
	if roleIDs, named := sets["roleIdsThatCanBeUsedThisEmojiAsReaction"]; named && !callerMayReadRoles(req) {
		if list, ok := roleIDs.([]string); !ok || !slices.Equal(list, target.RoleIDs) {
			return nil, apierr.NewPermissionDenied()
		}
	}

	// The upstream backend checks the name of the emoji only when the name
	// changes.
	if name, ok := sets["name"]; ok {
		text, _ := name.(string)
		text = emoji.NormalizeName(emoji.TrimName(text))
		if !emoji.ValidName(text) {
			return nil, newEmojiNameError()
		}
		sets["name"] = text
		if text != target.Name {
			duplicate, err := service.CheckDuplicate(ctx, text)
			if err != nil {
				return nil, err
			}
			if duplicate {
				return nil, newAdminError("Emoji that have same name already exists.",
					"SAME_NAME_EMOJI_EXISTS", errIDAdminSameNameEmojiExists)
			}
		}
	}

	// The upstream backend writes the category and the aliases of an emoji in
	// the form of the normalization NFC.
	if category, ok := sets["category"]; ok {
		if text, isText := category.(string); isText {
			sets["category"] = emoji.NormalizeName(text)
		}
	}
	if aliases, ok := sets["aliases"]; ok {
		if list, isList := aliases.([]string); isList {
			sets["aliases"] = emoji.NormalizeAliases(list)
		}
	}

	if file != nil {
		sets["originalUrl"] = file.URL
		sets["publicUrl"] = file.URL
		if file.WebpublicURL != nil {
			sets["publicUrl"] = *file.WebpublicURL
		}
		if file.WebpublicType != nil {
			sets["type"] = *file.WebpublicType
		} else {
			sets["type"] = file.Type
		}
	}

	var updated *emoji.Detailed

	if expected != nil {
		updated, err = service.UpdateIfUnchanged(ctx, target.ID, sets, *expected)
	} else {
		updated, err = service.Update(ctx, target.ID, sets)
	}
	if err != nil {
		switch {
		case errors.Is(err, emoji.ErrNoSuchEmoji):
			return nil, newAdminError("No such emoji.", "NO_SUCH_EMOJI", errIDAdminNoSuchEmojiUpdate)
		case errors.Is(err, emoji.ErrDuplicateName):
			return nil, newAdminError("Emoji that have same name already exists.",
				"SAME_NAME_EMOJI_EXISTS", errIDAdminSameNameEmojiExists)
		case errors.Is(err, emoji.ErrVersionConflict):
			return nil, apierr.NewVersionConflict()
		}
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	// The write is already committed, so a log failure must not turn a
	// successful update into an error the client would retry.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateCustomEmoji", map[string]any{
		"emojiId": target.ID,
		"before":  service.PackEntity(target),
		"after":   service.PackEntity(updated),
	}); err != nil {
		loggerOf(req).Warn("the update of a custom emoji could not be recorded in the moderator log", "emojiId", target.ID, "error", err)
	}

	return nil, nil
}

// adminEmojiDelete takes a custom emoji away.
//
// The rules are the ones of the upstream admin/emoji/delete endpoint.
func adminEmojiDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	id, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	target, err := service.FindLocalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if target == nil {
		// The upstream backend looks the emoji up with a method that throws when
		// there is no such emoji, and its web framework answers such a failure
		// with an internal error. The port does the same.
		return nil, apierr.NewInternalError()
	}

	if err := service.Delete(ctx, id); err != nil {
		// The row left between the lookup and the delete.
		if errors.Is(err, emoji.ErrNoSuchEmoji) {
			return nil, apierr.NewInternalError()
		}
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	// The delete is already committed; a log failure is reported, not returned.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteCustomEmoji", map[string]any{
		"emojiId": target.ID,
		"emoji":   service.PackEntity(target),
	}); err != nil {
		loggerOf(req).Warn("the deletion of a custom emoji could not be recorded in the moderator log", "emojiId", target.ID, "error", err)
	}

	return nil, nil
}

// adminEmojiDeleteBulk takes the custom emojis with the given identifiers
// away.
//
// The rules are the ones of the upstream admin/emoji/delete-bulk endpoint: the
// emojis that do not exist are left out.
func adminEmojiDeleteBulk(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	ids, err := requiredStringArrayParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	emojis, err := service.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	if err := service.DeleteBulk(ctx, ids); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	// The bulk delete is one committed statement; a log failure is reported
	// for the record, and does not claim that the deletion did not happen.
	for _, e := range emojis {
		if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteCustomEmoji", map[string]any{
			"emojiId": e.ID,
			"emoji":   service.PackEntity(e),
		}); err != nil {
			loggerOf(req).Warn("a deletion of a custom emoji could not be recorded in the moderator log", "emojiId", e.ID, "error", err)
		}
	}

	return nil, nil
}

// adminEmojiCopy makes a copy of a custom emoji.
//
// The rules are the ones of the upstream admin/emoji/copy endpoint: the image
// of the emoji is brought into the drive of the instance and the copy points
// at the copy of the image, so that the copy keeps working when the emoji of
// the other instance goes away.
func adminEmojiCopy(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	emojiID, err := requiredIDParam(req.Params, "emojiId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	target, err := service.FindByID(ctx, emojiID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newAdminError("No such emoji.", "NO_SUCH_EMOJI", errIDAdminNoSuchEmojiCopy)
	}

	// The copy takes a name of this instance. The emoji of another instance
	// may hold the name of an emoji of this instance, and the names of this
	// instance are unique.
	duplicate, err := service.CheckDuplicate(ctx, target.Name)
	if err != nil {
		return nil, err
	}
	if duplicate {
		return nil, newAdminError("Duplicate name.", "DUPLICATE_NAME", errIDAdminDuplicateName)
	}

	address := target.OriginalURL
	if address == "" {
		address = target.PublicURL
	}

	name, path, digests, cleanup, err := driveDownload(ctx, req, address)
	if err != nil {
		loggerOf(req).Error("the copy of the custom emoji failed",
			"error", err, "emojiId", target.ID, "userId", me.ID)
		return nil, apierr.NewInternalError()
	}
	defer cleanup()

	if name == "" {
		name = target.Name
	}

	files := req.Deps.Drives

	file, err := files.CreateSystem(ctx, drive.SystemCreateOptions{
		Path:    path,
		Name:    name,
		Digests: &digests,
	})
	if err != nil {
		loggerOf(req).Error("the copy of the custom emoji failed",
			"error", err, "emojiId", target.ID, "userId", me.ID)
		return nil, apierr.NewInternalError()
	}

	// The copy is thrown away when the emoji is not made, so that a failed
	// copy leaves no file of the drive behind.
	copied := false
	defer func() {
		if copied {
			return
		}
		if err := files.DeleteFile(ctx, file); err != nil {
			loggerOf(req).Warn("the file of a failed copy of a custom emoji stayed in the drive",
				"error", err, "fileId", file.ID)
		}
	}()

	if !isImageType(file.Type) {
		return nil, newAdminError("Unsupported file type.", "UNSUPPORTED_FILE_TYPE", errIDAdminUnsupportedFileType)
	}

	publicURL := file.URL
	if file.WebpublicURL != nil {
		publicURL = *file.WebpublicURL
	}
	kind := file.Type
	if file.WebpublicType != nil {
		kind = *file.WebpublicType
	}

	created, err := service.Add(ctx, emoji.AddOptions{
		Name:        target.Name,
		Category:    target.Category,
		Aliases:     target.Aliases,
		OriginalURL: file.URL,
		PublicURL:   publicURL,
		Type:        &kind,
		License:     target.License,
		IsSensitive: target.IsSensitive,
		LocalOnly:   target.LocalOnly,
		RoleIDs:     target.RoleIDs,
	})
	if err != nil {
		if errors.Is(err, emoji.ErrDuplicateName) {
			return nil, newAdminError("Duplicate name.", "DUPLICATE_NAME", errIDAdminDuplicateName)
		}
		return nil, err
	}
	copied = true

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "addCustomEmoji", map[string]any{
		"emojiId": created.ID,
		"emoji":   service.PackEntity(created),
	}); err != nil {
		return nil, err
	}

	return service.PackDetailed(created), nil
}

// readEmojiAliases reads the aliases of the endpoints that take a list of
// them.
//
// The upstream backend writes the aliases of an emoji in the form of the
// normalization NFC, and every alias of it is a name of an emoji.
func readEmojiAliases(params api.Params) ([]string, error) {
	aliases, err := requiredStringArrayParam(params, "aliases")
	if err != nil {
		return nil, err
	}
	normalized, err := emoji.AliasesOf(aliases)
	if err != nil {
		return nil, newEmojiNameError()
	}
	return normalized, nil
}

// adminEmojiAddAliasesBulk adds the given aliases to the custom emojis with
// the given identifiers.
//
// The rules are the ones of the upstream admin/emoji/add-aliases-bulk
// endpoint.
func adminEmojiAddAliasesBulk(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	ids, err := requiredStringArrayParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}

	aliases, err := readEmojiAliases(req.Params)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	if err := service.AddAliasesBulk(ctx, ids, aliases); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminEmojiSetAliasesBulk sets the aliases of the custom emojis with the
// given identifiers.
//
// The rules are the ones of the upstream admin/emoji/set-aliases-bulk
// endpoint.
func adminEmojiSetAliasesBulk(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	ids, err := requiredStringArrayParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}

	aliases, err := readEmojiAliases(req.Params)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	if err := service.SetAliasesBulk(ctx, ids, aliases); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminEmojiRemoveAliasesBulk takes the given aliases away from the custom
// emojis with the given identifiers.
//
// The rules are the ones of the upstream admin/emoji/remove-aliases-bulk
// endpoint.
func adminEmojiRemoveAliasesBulk(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	ids, err := requiredStringArrayParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}

	aliases, err := readEmojiAliases(req.Params)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	if err := service.RemoveAliasesBulk(ctx, ids, aliases); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminEmojiSetCategoryBulk sets the category of the custom emojis with the
// given identifiers.
//
// The rules are the ones of the upstream admin/emoji/set-category-bulk
// endpoint.
func adminEmojiSetCategoryBulk(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	ids, err := requiredStringArrayParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}

	category, err := nullableStringParam(req.Params, "category")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	// The upstream backend writes the category of an emoji in the form of the
	// normalization NFC.
	if err := service.SetCategoryBulk(ctx, ids, emoji.NormalizeCategory(category)); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminEmojiSetLicenseBulk sets the license of the custom emojis with the
// given identifiers.
//
// The rules are the ones of the upstream admin/emoji/set-license-bulk endpoint.
func adminEmojiSetLicenseBulk(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	ids, err := requiredStringArrayParam(req.Params, "ids")
	if err != nil {
		return nil, err
	}

	license, err := nullableStringParam(req.Params, "license")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Emojis

	if err := service.SetLicenseBulk(ctx, ids, license); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminEmojiImportZip brings the custom emojis of an archive into the
// instance.
//
// The rules are the ones of the upstream admin/emoji/import-zip endpoint: only
// an administrator may call it, and the answer tells the caller nothing about
// the work.
//
// The upstream backend gives the archive to a background work, and a failure
// of that work is only written to the log of the backend. This port does the
// work right away, and it writes a failure to the log of the backend as well,
// so that the answer of the endpoint stays the same.
func adminEmojiImportZip(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireAdministrator(ctx, req)
	if err != nil {
		return nil, err
	}

	fileID, err := requiredIDParam(req.Params, "fileId")
	if err != nil {
		return nil, err
	}

	files := req.Deps.Drives

	file, err := files.FindFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil || file.AccessKey == nil {
		// The upstream backend gives the file to the background work, which
		// does nothing when the file is not there.
		return nil, nil
	}
	if int64(file.Size) > emoji.ImportArchiveSizeLimit {
		loggerOf(req).Error("the import of the custom emojis failed",
			"error", "the archive is bigger than the import accepts", "userId", me.ID)
		return nil, nil
	}

	content, err := files.ReadOriginal(ctx, file, emoji.ImportArchiveSizeLimit)
	if err != nil {
		loggerOf(req).Error("the import of the custom emojis failed",
			"error", err, "userId", me.ID)
		return nil, nil
	}

	service := req.Deps.Emojis

	result, err := service.Import(ctx, emoji.ImportOptions{
		Content: content,
		Files:   files,
	})
	if err != nil {
		loggerOf(req).Error("the import of the custom emojis failed",
			"error", err, "userId", me.ID)
		return nil, nil
	}

	loggerOf(req).Info("the custom emojis are imported",
		"imported", result.Imported,
		"replaced", result.Replaced,
		"skipped", result.Skipped,
		"failed", result.Failed,
		"userId", me.ID)

	if result.Failed > 0 {
		loggerOf(req).Warn("some of the custom emojis of the archive did not come in",
			"failed", result.Failed, "errors", result.Errors, "userId", me.ID)
	}

	return nil, nil
}

// adminEmojiPageParams holds the pagination of the list of the custom emojis
// of the administration.
type adminEmojiPageParams struct {
	// limit is the number of rows the list holds.
	limit int
	// sinceID is the identifier of the newest row of the list.
	sinceID *string
	// untilID is the identifier of the oldest row of the list.
	untilID *string
	// sinceDate is the moment the newest row of the list was made at.
	sinceDate *time.Time
	// untilDate is the moment the oldest row of the list was made at.
	untilDate *time.Time
	// query holds the text the list is filtered by.
	query *string
}

// readAdminEmojiPageParams reads the pagination of the list of the custom
// emojis of the administration.
//
// The rules are the ones of the upstream param definition of the
// admin/emoji/list endpoint.
func readAdminEmojiPageParams(req *api.Request) (adminEmojiPageParams, error) {
	out := adminEmojiPageParams{limit: 10}

	query, err := nullableStringParam(req.Params, "query")
	if err != nil {
		return out, err
	}
	if query != nil {
		out.query = query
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

// readEmojiOptions reads the properties of a custom emoji to make.
//
// The rules are the ones of the upstream param definition of the
// admin/emoji/add endpoint.
func readEmojiOptions(req *api.Request, name string) (emoji.AddOptions, error) {
	out := emoji.AddOptions{Name: name}

	category, err := nullableStringParam(req.Params, "category")
	if err != nil {
		return out, err
	}
	// The upstream backend writes the category of an emoji in the form of the
	// normalization NFC.
	out.Category = emoji.NormalizeCategory(category)

	aliases, err := optionalStringArrayParam(req.Params, "aliases")
	if err != nil {
		return out, err
	}
	// The upstream backend writes the aliases of an emoji in the form of the
	// normalization NFC, and every alias of it is a name of an emoji.
	normalized, err := emoji.AliasesOf(aliases)
	if err != nil {
		return out, newEmojiNameError()
	}
	out.Aliases = normalized

	license, err := nullableStringParam(req.Params, "license")
	if err != nil {
		return out, err
	}
	out.License = license

	sensitive, err := optionalFlagParam(req.Params, "isSensitive")
	if err != nil {
		return out, err
	}
	if sensitive.Set {
		out.IsSensitive, _ = sensitive.Value.(bool)
	}

	localOnly, err := optionalFlagParam(req.Params, "localOnly")
	if err != nil {
		return out, err
	}
	if localOnly.Set {
		out.LocalOnly, _ = localOnly.Value.(bool)
	}

	roleIDs, err := optionalStringArrayParam(req.Params, "roleIdsThatCanBeUsedThisEmojiAsReaction")
	if err != nil {
		return out, err
	}
	out.RoleIDs = roleIDs

	return out, nil
}

// readEmojiUpdateParams reads the properties of a change of a custom emoji.
//
// The rules are the ones of the upstream param definition of the
// admin/emoji/update endpoint: a parameter that was not sent leaves the value
// alone, a parameter that was sent as null clears the value, and a parameter
// that was sent with a value changes it.
func readEmojiUpdateParams(req *api.Request) (map[string]any, error) {
	out := map[string]any{}

	for _, name := range []string{"name", "category", "license"} {
		value, err := optionalTextParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		if value.Null {
			out[name] = nil
			continue
		}
		out[name] = value.Value
	}

	for _, name := range []string{"aliases", "roleIdsThatCanBeUsedThisEmojiAsReaction"} {
		value, err := optionalStringArray(req.Params, name)
		if err != nil {
			return nil, err
		}
		if !value.Set {
			continue
		}
		// The columns of the lists hold no null: a list the caller clears is
		// written as the empty list.
		if value.Null {
			out[name] = []string{}
			continue
		}
		out[name] = value.Value
	}

	for _, name := range []string{"isSensitive", "localOnly"} {
		value, err := optionalFlagParam(req.Params, name)
		if err != nil {
			return nil, err
		}
		if value.Set {
			out[name] = value.Value
		}
	}

	return out, nil
}

// expectedUpdatedAtParam reads the moment the caller read the emoji it writes.
//
// The moment is the one the list of the administration returned, in
// milliseconds since the epoch, which is what the client holds. A moment that
// is not there means that the caller checks no version, and the write lands
// the way the upstream backend writes it.
func expectedUpdatedAtParam(params api.Params) (*time.Time, error) {
	raw, present := params["expectedUpdatedAt"]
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

// requiredStringArrayParam reads a parameter that holds a list of strings.
func requiredStringArrayParam(params api.Params, name string) ([]string, error) {
	raw, present := params[name]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	values, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, text)
	}
	return out, nil
}

// optionalStringArrayParam reads a parameter that may hold a list of strings.
//
// A parameter that is not there is read as no value at all, so that the
// property of the emoji stays as it is.
func optionalStringArrayParam(params api.Params, name string) ([]string, error) {
	value, err := optionalStringArray(params, name)
	if err != nil {
		return nil, err
	}
	if !value.Set {
		return nil, nil
	}
	list, _ := value.Value.([]string)
	return list, nil
}

// optionalStringArray reads a parameter that may hold a list of strings.
func optionalStringArray(params api.Params, name string) (optional, error) {
	raw, present := params[name]
	if !present {
		return optional{}, nil
	}
	if raw == nil {
		return optional{Set: true, Null: true}, nil
	}

	values, ok := raw.([]any)
	if !ok {
		return optional{}, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			return optional{}, apierr.NewInvalidParam()
		}
		out = append(out, text)
	}

	return optional{Set: true, Value: out}, nil
}

// callerMayReadRoles reports whether the caller may read the roles of the
// instance.
//
// A native token holds every permission. An application holds the permissions
// it was granted, and the roles of the emoji are read with the permission of
// the administration of the roles.
func callerMayReadRoles(req *api.Request) bool {
	if !isApplicationCaller(req) {
		return true
	}
	return slices.Contains(req.User.Permissions, "read:admin:roles")
}

// isImageType reports whether the kind of the contents belongs to an image.
//
// The rules are the ones of the upstream const.js, which names the kinds of
// the images the drive holds.
func isImageType(kind string) bool {
	for _, candidate := range []string{
		"image/png",
		"image/gif",
		"image/jpeg",
		"image/webp",
		"image/avif",
		"image/apng",
		"image/bmp",
		"image/tiff",
		"image/x-icon",
	} {
		if kind == candidate {
			return true
		}
	}
	return false
}
