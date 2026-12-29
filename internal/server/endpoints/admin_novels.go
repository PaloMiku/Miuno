/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/novel"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerAdminNovels(r *api.Registry) {
	book := adminNovelBookSchema()
	chapterSummary := api.Object(map[string]api.Schema{
		"id": api.String(), "title": api.String(), "series": api.String(),
		"authorId": api.String(), "username": api.String(), "draft": api.Boolean(),
		"volumeId": api.String().WithNullable(),
		"excerpt":  api.String(), "length": api.Integer(),
		"position":  api.Integer(),
		"updatedAt": api.String().WithFormat("date-time"),
	}, "id", "title", "series", "authorId", "username", "draft", "volumeId", "excerpt", "length", "position", "updatedAt")
	volume := api.Object(map[string]api.Schema{
		"id": api.String(), "bookId": api.String(), "title": api.String(), "position": api.Integer(), "chapterCount": api.Integer(),
	}, "id", "bookId", "title", "position", "chapterCount")
	chapter := adminNovelChapterSchema()
	saved := api.JSON(api.Object(map[string]api.Schema{"id": api.String()}, "id"))

	for _, op := range []struct {
		name, method, path, description string
		response                        *api.Response
		handler                         api.Handler
	}{
		{"books/list", http.MethodGet, "/admin/novels/books", "List and search every novel book, including drafts and books of suspended authors.", api.JSON(api.ArrayOf(book)), adminNovelBookList},
		{"books/show", http.MethodGet, "/admin/novels/books/{bookId}", "Show a novel book with its administration details.", api.JSON(book), adminNovelBookShow},
		{"books/update", http.MethodPatch, "/admin/novels/books/{bookId}", "Edit any novel book.", saved, adminNovelBookUpdate},
		{"books/delete", http.MethodDelete, "/admin/novels/books/{bookId}", "Delete any novel book with its chapters and reading data.", api.NoBody(), adminNovelBookDelete},
		{"books/chapters", http.MethodGet, "/admin/novels/books/{bookId}/chapters", "List every chapter of a novel book, including drafts.", api.JSON(api.ArrayOf(chapterSummary)), adminNovelBookChapters},
		{"chapters/show", http.MethodGet, "/admin/novels/chapters/{chapterId}", "Show any novel chapter, including drafts.", api.JSON(chapter), adminNovelChapterShow},
		{"chapters/update", http.MethodPatch, "/admin/novels/chapters/{chapterId}", "Edit any novel chapter, including its publication state.", saved, adminNovelChapterUpdate},
		{"chapters/delete", http.MethodDelete, "/admin/novels/chapters/{chapterId}", "Delete any novel chapter.", api.NoBody(), adminNovelChapterDelete},
		{"books/volumes", http.MethodGet, "/admin/novels/books/{bookId}/volumes", "List every volume of a novel book.", api.JSON(api.ArrayOf(volume)), adminNovelBookVolumes},
		{"volumes/create", http.MethodPost, "/admin/novels/books/{bookId}/volumes", "Add a volume to any novel book.", saved, adminNovelVolumeCreate},
		{"volumes/update", http.MethodPatch, "/admin/novels/volumes/{volumeId}", "Rename any novel volume.", saved, adminNovelVolumeUpdate},
		{"volumes/delete", http.MethodDelete, "/admin/novels/volumes/{volumeId}", "Delete any novel volume; its chapters become ungrouped.", api.NoBody(), adminNovelVolumeDelete},
	} {
		spec := api.Spec{
			Name:              "miuno/admin/novels/" + op.name,
			Native:            api.NativeRoute{Method: op.method, Path: op.path},
			Tags:              []string{"admin", "novels"},
			AppPermission:     adminNovelPermission(op.method),
			Description:       op.description,
			RequireCredential: true,
			RequireModerator:  true,
			Secure:            true,
			Response:          op.response,
			Handler:           op.handler,
		}
		if op.method != http.MethodGet {
			spec.Limit = &api.Limit{Duration: time.Minute, Max: 30}
			spec.ProhibitMoved = true
		}
		r.Register(spec)
	}
}

func adminNovelPermission(method string) string {
	if method == http.MethodGet {
		return "read:admin:novels"
	}
	return "write:admin:novels"
}

func adminNovelBookProperties() map[string]api.Schema {
	return map[string]api.Schema{
		"id": api.String(), "authorId": api.String(), "username": api.String(),
		"authorSuspended": api.Boolean(), "authorDeleted": api.Boolean(),
		"title": api.String(), "description": api.String(),
		"coverUrl":     api.String().WithNullable(),
		"draft":        api.Boolean(),
		"chapterCount": api.Integer(), "publishedCount": api.Integer(),
		"draftCount": api.Integer(), "totalLength": api.Integer(),
		"latestChapterId": api.String(), "latestChapterTitle": api.String(),
		"latestChapterExcerpt": api.String(),
	}
}

func adminNovelBookSchema() api.Schema {
	return api.Object(adminNovelBookProperties(),
		"id", "authorId", "username", "authorSuspended", "authorDeleted",
		"title", "description", "coverUrl", "draft", "chapterCount", "publishedCount",
		"draftCount", "totalLength", "latestChapterId", "latestChapterTitle",
		"latestChapterExcerpt")
}

func adminNovelChapterSchema() api.Schema {
	return api.Object(map[string]api.Schema{
		"id": api.String(), "authorId": api.String(), "username": api.String(),
		"authorSuspended": api.Boolean(), "authorDeleted": api.Boolean(),
		"bookId": api.String(), "bookTitle": api.String(), "bookDescription": api.String(),
		"title": api.String(), "series": api.String(), "body": api.String(),
		"draft": api.Boolean(), "volumeId": api.String().WithNullable(),
	}, "id", "authorId", "username", "authorSuspended", "authorDeleted",
		"bookId", "bookTitle", "bookDescription", "title", "series", "body", "draft", "volumeId")
}

func adminNovelBookMap(book novel.AdminBook) map[string]any {
	return map[string]any{
		"id": book.ID, "authorId": book.AuthorID, "username": book.Username,
		"authorSuspended": book.AuthorSuspended, "authorDeleted": book.AuthorDeleted,
		"title": book.Title, "description": book.Description, "coverUrl": book.CoverURL,
		"draft":        book.Draft,
		"chapterCount": book.ChapterCount, "publishedCount": book.PublishedCount,
		"draftCount": book.DraftCount, "totalLength": book.TotalLength,
		"latestChapterId": book.LatestChapterID, "latestChapterTitle": book.LatestChapterTitle,
		"latestChapterExcerpt": book.LatestChapterExcerpt,
	}
}

func adminNovelChapterMap(chapter novel.AdminChapter) map[string]any {
	return map[string]any{
		"id": chapter.ID, "authorId": chapter.AuthorID, "username": chapter.Username,
		"authorSuspended": chapter.AuthorSuspended, "authorDeleted": chapter.AuthorDeleted,
		"bookId": chapter.BookID, "bookTitle": chapter.BookTitle,
		"bookDescription": chapter.BookDescription, "title": chapter.Title,
		"series": chapter.Series, "body": chapter.Body, "draft": chapter.Draft,
		"volumeId": chapter.VolumeID,
	}
}

func adminNovelOptionalString(params api.Params, name string) (string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	return value, nil
}

func adminNovelBookList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}
	search, err := adminNovelOptionalString(req.Params, "search")
	if err != nil {
		return nil, err
	}
	status, err := adminNovelOptionalString(req.Params, "status")
	if err != nil {
		return nil, err
	}
	authorID, err := idParam(req.Params, "authorId")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	books, err := req.Deps.Novels.AdminListBooks(ctx, search, status, stringOrEmpty(authorID), stringOrEmpty(beforeID))
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(books))
	for _, book := range books {
		out = append(out, adminNovelBookMap(book))
	}
	return out, nil
}

func adminNovelBookShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	book, err := req.Deps.Novels.AdminShowBook(ctx, bookID)
	if err != nil {
		return nil, novelError(err)
	}
	return adminNovelBookMap(book), nil
}

func adminNovelBookUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	title, titleOK := req.Params["title"].(string)
	description, descriptionOK := req.Params["description"].(string)
	if !titleOK || !descriptionOK {
		return nil, apierr.NewInvalidParam()
	}
	before, err := req.Deps.Novels.AdminShowBook(ctx, bookID)
	if err != nil {
		return nil, novelError(err)
	}
	draft := before.Draft
	if raw, present := req.Params["draft"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		draft = value
	}
	if err := req.Deps.Novels.AdminUpdateBook(ctx, bookID, title, description, draft); err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateNovelBook", map[string]any{
		"bookId": bookID, "authorId": before.AuthorID, "title": strings.TrimSpace(title),
		"draft": draft,
	}); err != nil {
		return nil, err
	}
	return map[string]string{"id": bookID}, nil
}

func adminNovelBookDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	before, err := req.Deps.Novels.AdminShowBook(ctx, bookID)
	if err != nil {
		return nil, novelError(err)
	}
	if err := req.Deps.Novels.AdminDeleteBook(ctx, bookID); err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteNovelBook", map[string]any{
		"bookId": bookID, "authorId": before.AuthorID, "title": before.Title,
	}); err != nil {
		return nil, err
	}
	return nil, nil
}

func adminNovelBookChapters(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	chapters, err := req.Deps.Novels.AdminBookChapters(ctx, bookID, stringOrEmpty(beforeID))
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(chapters))
	for _, chapter := range chapters {
		out = append(out, chapterSummaryMap(chapter))
	}
	return out, nil
}

func adminNovelChapterShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	chapter, err := req.Deps.Novels.AdminChapter(ctx, chapterID)
	if err != nil {
		return nil, novelError(err)
	}
	return adminNovelChapterMap(chapter), nil
}

func adminNovelChapterUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	title, titleOK := req.Params["title"].(string)
	body, bodyOK := req.Params["body"].(string)
	draft, draftOK := req.Params["draft"].(bool)
	if !titleOK || !bodyOK || !draftOK {
		return nil, apierr.NewInvalidParam()
	}
	before, err := req.Deps.Novels.AdminChapter(ctx, chapterID)
	if err != nil {
		return nil, novelError(err)
	}
	series := before.Series
	if raw, present := req.Params["series"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		series = value
	}
	volumeID, err := optionalIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	_, volumeSet := req.Params["volumeId"]
	if err := req.Deps.Novels.AdminUpdateChapter(ctx, chapterID, novel.Manuscript{
		Title: title, Series: series, Body: body, Draft: draft,
		VolumeID: stringOrEmpty(volumeID), VolumeSet: volumeSet,
	}); err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateNovelChapter", map[string]any{
		"chapterId": chapterID, "bookId": before.BookID, "authorId": before.AuthorID,
		"title": strings.TrimSpace(title), "draft": draft,
	}); err != nil {
		return nil, err
	}
	return map[string]string{"id": chapterID}, nil
}

func adminNovelBookVolumes(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	rows, err := req.Deps.Novels.AdminVolumes(ctx, bookID)
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id": row.ID, "bookId": row.BookID, "title": row.Title, "position": row.Position, "chapterCount": row.ChapterCount,
		})
	}
	return out, nil
}

func adminNovelVolumeCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	title, ok := req.Params["title"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.AdminCreateVolume(ctx, bookID, title)
	if err != nil {
		return nil, novelError(err)
	}
	volume, err := req.Deps.Novels.AdminVolume(ctx, saved)
	if err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createNovelVolume", map[string]any{
		"volumeId": saved, "bookId": bookID, "authorId": volume.AuthorID, "title": volume.Title,
	}); err != nil {
		return nil, err
	}
	return map[string]string{"id": saved}, nil
}

func adminNovelVolumeUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	volumeID, err := requiredIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	title, ok := req.Params["title"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	before, err := req.Deps.Novels.AdminVolume(ctx, volumeID)
	if err != nil {
		return nil, novelError(err)
	}
	if err := req.Deps.Novels.AdminUpdateVolume(ctx, volumeID, title); err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateNovelVolume", map[string]any{
		"volumeId": volumeID, "bookId": before.BookID, "authorId": before.AuthorID,
		"title": strings.TrimSpace(title), "previousTitle": before.Title,
	}); err != nil {
		return nil, err
	}
	return map[string]string{"id": volumeID}, nil
}

func adminNovelVolumeDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	volumeID, err := requiredIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	before, err := req.Deps.Novels.AdminVolume(ctx, volumeID)
	if err != nil {
		return nil, novelError(err)
	}
	if err := req.Deps.Novels.AdminDeleteVolume(ctx, volumeID); err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteNovelVolume", map[string]any{
		"volumeId": volumeID, "bookId": before.BookID, "authorId": before.AuthorID, "title": before.Title,
	}); err != nil {
		return nil, err
	}
	return nil, nil
}

func adminNovelChapterDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	before, err := req.Deps.Novels.AdminChapter(ctx, chapterID)
	if err != nil {
		return nil, novelError(err)
	}
	if err := req.Deps.Novels.AdminDeleteChapter(ctx, chapterID); err != nil {
		return nil, novelError(err)
	}
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteNovelChapter", map[string]any{
		"chapterId": chapterID, "bookId": before.BookID, "authorId": before.AuthorID,
		"title": before.Title,
	}); err != nil {
		return nil, err
	}
	return nil, nil
}
