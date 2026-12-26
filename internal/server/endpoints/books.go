/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/novel"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerBooks(r *api.Registry) {
	bookSummary := bookSummarySchema()
	bookDetail := bookDetailSchema()
	chapterSummary := api.Object(map[string]api.Schema{
		"id": api.String(), "title": api.String(), "series": api.String(),
		"authorId": api.String(), "username": api.String(), "draft": api.Boolean(),
		"excerpt": api.String(), "length": api.Integer(),
	}, "id", "title", "series", "authorId", "username", "draft", "excerpt", "length")
	chapterLink := api.Object(map[string]api.Schema{
		"id": api.String(), "title": api.String(), "draft": api.Boolean(),
	}, "id", "title", "draft").WithNullable()
	chapterContext := api.Object(map[string]api.Schema{
		"chapter": api.Object(map[string]api.Schema{
			"id": api.String(), "title": api.String(), "body": api.String(),
			"draft": api.Boolean(), "authorId": api.String(),
			"username": api.String(), "series": api.String(),
		}, "id", "title", "body", "draft", "authorId", "username", "series"),
		"book": api.Object(map[string]api.Schema{
			"id": api.String(), "authorId": api.String(),
			"username": api.String(), "title": api.String(), "description": api.String(),
		}, "id", "authorId", "username", "title", "description"),
		"previous": chapterLink,
		"next":     chapterLink,
		"progress": api.Object(map[string]api.Schema{
			"position": api.Integer(),
		}, "position").WithNullable(),
	}, "chapter", "book", "previous", "next", "progress")
	shelfItem := api.Object(map[string]api.Schema{
		"id":   api.String(),
		"book": bookSummary,
		"progress": api.Object(map[string]api.Schema{
			"chapterId": api.String(), "chapterTitle": api.String(), "position": api.Integer(),
		}, "chapterId", "chapterTitle", "position").WithNullable(),
	}, "id", "book", "progress")
	saved := api.JSON(api.Object(map[string]api.Schema{"id": api.String()}, "id"))

	for _, op := range []struct {
		name, method, path, description string
		private                         bool
		response                        *api.Response
		handler                         api.Handler
	}{
		{"list", http.MethodGet, "/books", "List published books.", false, api.JSON(api.ArrayOf(bookSummary)), bookList},
		{"mine", http.MethodGet, "/me/books", "List my books including drafts.", true, api.JSON(api.ArrayOf(bookSummary)), bookMine},
		{"show", http.MethodGet, "/books/{bookId}", "Read a book.", false, api.JSON(bookDetail), bookShow},
		{"create", http.MethodPost, "/books", "Create a book.", true, saved, bookCreate},
		{"update", http.MethodPatch, "/books/{bookId}", "Edit a book.", true, saved, bookUpdate},
		{"chapters", http.MethodGet, "/books/{bookId}/chapters", "List the chapters of a book.", false, api.JSON(api.ArrayOf(chapterSummary)), bookChapters},
		{"chapters/create", http.MethodPost, "/books/{bookId}/chapters", "Add a chapter to my book.", true, saved, bookChapterCreate},
		{"chapter", http.MethodGet, "/chapters/{chapterId}", "Read a chapter with its book and neighbors.", false, api.JSON(chapterContext), bookChapter},
		{"shelf", http.MethodGet, "/me/bookshelf", "List my bookshelf.", true, api.JSON(api.ArrayOf(shelfItem)), bookShelf},
		{"shelf/add", http.MethodPut, "/me/bookshelf/{bookId}", "Add a book to my bookshelf.", true, api.NoBody(), bookShelfAdd},
		{"shelf/remove", http.MethodDelete, "/me/bookshelf/{bookId}", "Remove a book from my bookshelf.", true, api.NoBody(), bookShelfRemove},
		{"progress/save", http.MethodPut, "/me/reading/{chapterId}", "Save my reading position in a chapter.", true, api.NoBody(), bookProgressSave},
	} {
		spec := api.Spec{
			Name:   "miuno/books/" + op.name,
			Native: api.NativeRoute{Method: op.method, Path: op.path},
			Tags:   []string{"books"}, Description: op.description,
			RequireCredential: op.private, Secure: op.private,
			Response: op.response, Handler: op.handler,
		}
		if op.method != http.MethodGet {
			spec.Limit = &api.Limit{Duration: time.Minute, Max: 60}
			spec.ProhibitMoved = true
		}
		r.Register(spec)
	}
}

func bookSummaryProperties() map[string]api.Schema {
	return map[string]api.Schema{
		"id": api.String(), "authorId": api.String(), "username": api.String(),
		"title": api.String(), "description": api.String(), "chapterCount": api.Integer(),
		"coverUrl":  api.String().WithNullable(),
		"hasDrafts": api.Boolean(), "latestChapterId": api.String(),
		"latestChapterTitle": api.String(), "latestChapterExcerpt": api.String(),
	}
}

func bookSummarySchema() api.Schema {
	return api.Object(bookSummaryProperties(),
		"id", "authorId", "username", "title", "description", "chapterCount",
		"coverUrl", "hasDrafts", "latestChapterId", "latestChapterTitle", "latestChapterExcerpt")
}

func bookDetailSchema() api.Schema {
	props := bookSummaryProperties()
	props["inBookshelf"] = api.Boolean()
	return api.Object(props,
		"id", "authorId", "username", "title", "description", "chapterCount",
		"coverUrl", "hasDrafts", "latestChapterId", "latestChapterTitle", "latestChapterExcerpt",
		"inBookshelf")
}

func bookViewer(req *api.Request) string {
	if req.User != nil && req.User.AccessTokenID == "" {
		return req.User.ID
	}
	return ""
}

func bookList(ctx context.Context, req *api.Request) (any, error) {
	authorID, err := idParam(req.Params, "authorId")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	rows, err := req.Deps.Novels.ListBooks(ctx, stringOrEmpty(authorID), stringOrEmpty(beforeID))
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, bookSummaryMap(row))
	}
	return out, nil
}

func bookMine(ctx context.Context, req *api.Request) (any, error) {
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	rows, err := req.Deps.Novels.ListMyBooks(ctx, req.User.ID, stringOrEmpty(beforeID))
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, bookSummaryMap(row))
	}
	return out, nil
}

func bookShow(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	book, err := req.Deps.Novels.ShowBook(ctx, bookID, bookViewer(req))
	if err != nil {
		return nil, novelError(err)
	}
	out := bookSummaryMap(book.BookSummary)
	out["inBookshelf"] = book.InBookshelf
	return out, nil
}

func bookCreate(ctx context.Context, req *api.Request) (any, error) {
	return saveBook(ctx, req, "")
}

func bookUpdate(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	return saveBook(ctx, req, bookID)
}

func saveBook(ctx context.Context, req *api.Request, bookID string) (any, error) {
	title, titleOK := req.Params["title"].(string)
	description, descriptionOK := req.Params["description"].(string)
	if !titleOK || !descriptionOK {
		return nil, apierr.NewInvalidParam()
	}
	coverFileID, err := optionalIDParam(req.Params, "coverFileId")
	if err != nil {
		return nil, err
	}
	_, coverFileSet := req.Params["coverFileId"]
	manuscript := novel.BookManuscript{
		Title:        title,
		Description:  description,
		CoverFileID:  coverFileID,
		CoverFileSet: coverFileSet,
	}
	var (
		saved   string
		saveErr error
	)
	if bookID == "" {
		saved, saveErr = req.Deps.Novels.CreateBook(ctx, req.User.ID, manuscript)
	} else {
		saved, saveErr = req.Deps.Novels.UpdateBook(ctx, req.User.ID, bookID, manuscript)
	}
	if saveErr != nil {
		return nil, novelError(saveErr)
	}
	return map[string]string{"id": saved}, nil
}

func bookChapters(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	rows, err := req.Deps.Novels.ListBookChapters(ctx, bookID, bookViewer(req), stringOrEmpty(beforeID))
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, chapterSummaryMap(row))
	}
	return out, nil
}

func bookChapterCreate(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	title, titleOK := req.Params["title"].(string)
	body, bodyOK := req.Params["body"].(string)
	draft, draftOK := req.Params["draft"].(bool)
	if !titleOK || !bodyOK || !draftOK {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.CreateBookChapter(ctx, req.User.ID, bookID, title, body, draft)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookChapter(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	chapter, err := req.Deps.Novels.ChapterContext(ctx, chapterID, bookViewer(req))
	if err != nil {
		return nil, novelError(err)
	}
	var previous, next, progress any
	if chapter.Previous != nil {
		previous = map[string]any{
			"id": chapter.Previous.ID, "title": chapter.Previous.Title, "draft": chapter.Previous.Draft,
		}
	}
	if chapter.Next != nil {
		next = map[string]any{
			"id": chapter.Next.ID, "title": chapter.Next.Title, "draft": chapter.Next.Draft,
		}
	}
	if chapter.Progress != nil {
		progress = map[string]any{"position": chapter.Progress.Position}
	}
	return map[string]any{
		"chapter": map[string]any{
			"id": chapter.ID, "title": chapter.Title, "body": chapter.Body,
			"draft": chapter.Draft, "authorId": chapter.AuthorID,
			"username": chapter.Username, "series": chapter.Series,
		},
		"book": map[string]any{
			"id": chapter.BookID, "authorId": chapter.AuthorID,
			"username": chapter.Username, "title": chapter.BookTitle,
			"description": chapter.BookDescription,
		},
		"previous": previous,
		"next":     next,
		"progress": progress,
	}, nil
}

func bookShelf(ctx context.Context, req *api.Request) (any, error) {
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	items, err := req.Deps.Novels.Shelf(ctx, req.User.ID, stringOrEmpty(beforeID))
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		var progress any
		if item.Progress != nil {
			progress = map[string]any{
				"chapterId":    item.Progress.ChapterID,
				"chapterTitle": item.Progress.ChapterTitle,
				"position":     item.Progress.Position,
			}
		}
		out = append(out, map[string]any{
			"id":       item.ID,
			"book":     bookSummaryMap(item.Book),
			"progress": progress,
		})
	}
	return out, nil
}

func bookShelfAdd(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.AddToShelf(ctx, req.User.ID, bookID); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
}

func bookShelfRemove(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.RemoveFromShelf(ctx, req.User.ID, bookID); err != nil {
		return nil, err
	}
	return nil, nil
}

func bookProgressSave(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	raw, present := req.Params["position"]
	value, ok := raw.(float64)
	if !present || !ok || value != math.Trunc(value) || value < 0 || value > 10000 {
		return nil, apierr.NewInvalidParam()
	}
	if err := req.Deps.Novels.SaveReadingProgress(ctx, req.User.ID, chapterID, int32(value)); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
}

func bookSummaryMap(book novel.BookSummary) map[string]any {
	return map[string]any{
		"id":                   book.ID,
		"authorId":             book.AuthorID,
		"username":             book.Username,
		"title":                book.Title,
		"description":          book.Description,
		"coverUrl":             book.CoverURL,
		"chapterCount":         book.ChapterCount,
		"hasDrafts":            book.HasDrafts,
		"latestChapterId":      book.LatestChapterID,
		"latestChapterTitle":   book.LatestChapterTitle,
		"latestChapterExcerpt": book.LatestChapterExcerpt,
	}
}

func chapterSummaryMap(chapter novel.ChapterSummary) map[string]any {
	return map[string]any{
		"id":       chapter.ID,
		"title":    chapter.Title,
		"series":   chapter.Series,
		"authorId": chapter.AuthorID,
		"username": chapter.Username,
		"draft":    chapter.Draft,
		"excerpt":  chapter.Excerpt,
		"length":   chapter.Length,
	}
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
