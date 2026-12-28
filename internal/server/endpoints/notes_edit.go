/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/note"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the notes/edit endpoint.
const (
	errIDNoSuchNoteEdit   = "dd9d46fc-baa9-49ce-a6d4-278ccddbcfd0"
	errIDAccessDeniedEdit = "fc7f46ab-f8bc-4d84-85ee-b14c3b852cb2"
	maxNoteContentWarning = 512
)

// notesEdit rewrites a note without deleting it.
//
// The rules are the ones of the note editing that the upstream backend held
// before it dropped the feature: the author of a note of this instance may
// rewrite its body, its content warning, its files and its poll, and nothing
// else of the note changes.
func notesEdit(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Notes

	target, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil || target.UserHost != nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteEdit)
	}
	if target.UserID != me.ID {
		return nil, newNoteError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedEdit)
	}

	textPresent := req.Params.Has("text")
	cwPresent := req.Params.Has("cw")
	fileIDs, filesPresent, err := editFileList(req.Params, "fileIds", "mediaIds")
	if err != nil {
		return nil, err
	}

	// The poll that was sent as null takes the poll of the note away.
	var poll *note.PollOptions
	pollPresent := req.Params.Has("poll")
	if pollPresent {
		if raw := req.Params["poll"]; raw != nil {
			poll, err = pollOptions(raw)
			if err != nil {
				return nil, err
			}
		}
	}

	if !textPresent && !cwPresent && !filesPresent && !pollPresent {
		return nil, apierr.NewInvalidParam()
	}

	text, err := nullableStringParam(req.Params, "text")
	if err != nil {
		return nil, err
	}
	cw, err := nullableStringParam(req.Params, "cw")
	if err != nil {
		return nil, err
	}

	// The parameters that are not there keep the note as it is, and a
	// parameter that is null takes the value away.
	if !textPresent {
		text = target.Text
	}
	if !cwPresent {
		cw = target.CW
	}

	// The upstream backend accepts a note without a body only when the note
	// holds something else, such as a renote, a poll or a file.
	finalFiles := target.FileIDs
	if filesPresent {
		finalFiles = fileIDs
	}
	finalHasPoll := target.HasPoll
	if pollPresent {
		finalHasPoll = poll != nil
	}

	if text == nil || strings.TrimSpace(*text) == "" {
		if len(finalFiles) == 0 && !finalHasPoll && target.RenoteID == nil {
			return nil, apierr.NewInvalidParam()
		}
	} else {
		if settings, err := meta.Load(ctx, req.Deps.Pool); err != nil {
			return nil, err
		} else if utf16Length(*text) > settings.MaxNoteTextLength {
			return nil, apierr.NewInvalidParam()
		}
	}
	if cw != nil && len([]rune(*cw)) > maxNoteContentWarning {
		return nil, apierr.NewInvalidParam()
	}

	opts := note.EditOptions{
		Text:         text,
		CW:           cw,
		FileIDs:      fileIDs,
		ReplaceFiles: filesPresent,
		Poll:         poll,
		ReplacePoll:  pollPresent,
	}
	if err := service.Edit(ctx, me, target, opts); err != nil {
		return nil, noteCreateError(err)
	}

	// Edit updates target in place. Only editId callers expect a Note.
	if req.Misskey && req.Params.Has("editId") {
		return service.PackCreated(ctx, target, me), nil
	}
	return nil, nil
}

// notesRevisions reads the versions of a note that its edits replaced.
//
// The versions are answered newest first, and the note itself is not one of
// them: the note table holds the version that stands.
//
// The versions are served to the author of the note alone. The upstream
// backend dropped the table and the endpoint together with the note editing
// it removed, and the client of the port has no screen for the history, so
// the endpoint answers the tools of the author rather than the reader of a
// note. Serving them to every reader would publish a body that was written
// under a visibility the note may no longer hold.
func notesRevisions(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, apierr.NewCredentialRequired()
	}

	noteID, ok := req.Params.String("noteId")
	if !ok || !idPattern.MatchString(noteID) {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Notes

	target, err := service.FindByID(ctx, noteID)
	if err != nil {
		return nil, err
	}
	if target == nil || target.UserHost != nil {
		return nil, newNoteError("No such note.", "NO_SUCH_NOTE", errIDNoSuchNoteEdit)
	}
	if target.UserID != me.ID {
		return nil, newNoteError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedEdit)
	}

	versions, err := service.PackRevisions(ctx, target.ID)
	if err != nil {
		return nil, err
	}

	return versions, nil
}

// editFileList reads the files of the edit endpoint.
//
// The endpoint accepts an empty list, which clears the files of the note. A
// file named more than once is one file: the drive returns the existing file
// when the same contents are uploaded again, and clients that keep the old
// attachment and the uploaded one then send the identifier twice.
func editFileList(params api.Params, names ...string) ([]string, bool, error) {
	for _, name := range names {
		raw, present := params[name]
		if !present {
			continue
		}

		items, ok := raw.([]any)
		if !ok {
			return nil, false, apierr.NewInvalidParam()
		}
		if len(items) > 16 {
			return nil, false, apierr.NewInvalidParam()
		}

		ids := make([]string, 0, len(items))
		seen := map[string]bool{}
		for _, item := range items {
			id, ok := item.(string)
			if !ok || !idPattern.MatchString(id) {
				return nil, false, apierr.NewInvalidParam()
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
		return ids, true, nil
	}
	return nil, false, nil
}
