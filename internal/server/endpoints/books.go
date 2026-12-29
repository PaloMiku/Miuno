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
		"volumeId": api.String().WithNullable(),
		"excerpt":  api.String(), "length": api.Integer(),
		"position":  api.Integer(),
		"updatedAt": api.String().WithFormat("date-time"),
	}, "id", "title", "series", "authorId", "username", "draft", "volumeId", "excerpt", "length", "position", "updatedAt")
	volume := api.Object(map[string]api.Schema{
		"id": api.String(), "bookId": api.String(), "title": api.String(), "position": api.Integer(), "chapterCount": api.Integer(),
	}, "id", "bookId", "title", "position", "chapterCount")
	batchResult := api.JSON(api.Object(map[string]api.Schema{
		"chapters": api.ArrayOf(chapterSummary),
	}, "chapters"))
	chapterLink := api.Object(map[string]api.Schema{
		"id": api.String(), "title": api.String(), "draft": api.Boolean(),
	}, "id", "title", "draft").WithNullable()
	afterwordReaction := api.Object(map[string]api.Schema{
		"reaction": api.String(), "count": api.Integer(),
	}, "reaction", "count")
	afterwordReactionState := api.JSON(api.Object(map[string]api.Schema{
		"reactions":  api.ArrayOf(afterwordReaction),
		"myReaction": api.String().WithNullable(),
	}, "reactions", "myReaction"))
	chapterContext := api.Object(map[string]api.Schema{
		"chapter": api.Object(map[string]api.Schema{
			"id": api.String(), "title": api.String(), "body": api.String(),
			"draft": api.Boolean(), "authorId": api.String(),
			"username": api.String(), "series": api.String(),
			"volumeId":           api.String().WithNullable(),
			"afterword":          api.String(),
			"afterwordReactions": api.ArrayOf(afterwordReaction),
			"afterwordReaction":  api.String().WithNullable(),
		}, "id", "title", "body", "draft", "authorId", "username", "series", "volumeId", "afterword", "afterwordReactions", "afterwordReaction"),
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
	comment := api.Object(map[string]api.Schema{
		"id": api.String(), "userId": api.String(), "username": api.String(),
		"bookId": api.String(), "chapterId": api.String().WithNullable(),
		"kind": api.String(), "paragraphIndex": api.Integer().WithNullable(),
		"replyId": api.String().WithNullable(), "replyUsername": api.String().WithNullable(),
		"likeCount": api.Integer(), "liked": api.Boolean(), "body": api.String(),
		"createdAt": api.String().WithFormat("date-time"), "canDelete": api.Boolean(),
	}, "id", "userId", "username", "bookId", "chapterId", "kind", "paragraphIndex", "replyId", "replyUsername", "likeCount", "liked", "body", "createdAt", "canDelete")
	paragraphCount := api.Object(map[string]api.Schema{
		"paragraphIndex": api.Integer(), "commentCount": api.Integer(),
	}, "paragraphIndex", "commentCount")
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
		{"delete", http.MethodDelete, "/books/{bookId}", "Delete my book with its chapters and reading data.", true, api.NoBody(), bookDelete},
		{"chapters", http.MethodGet, "/books/{bookId}/chapters", "List the chapters of a book.", false, api.JSON(api.ArrayOf(chapterSummary)), bookChapters},
		{"chapters/create", http.MethodPost, "/books/{bookId}/chapters", "Add a chapter to my book.", true, saved, bookChapterCreate},
		{"chapters/batch", http.MethodPatch, "/books/{bookId}/chapters/batch", "Apply a bulk operation to chapters of my book.", true, batchResult, bookChapterBatch},
		{"chapters/order", http.MethodPut, "/books/{bookId}/chapters/order", "Set explicit order positions for chapters of my book.", true, api.NoBody(), bookChapterReorder},
		{"chapter", http.MethodGet, "/chapters/{chapterId}", "Read a chapter with its book and neighbors.", false, api.JSON(chapterContext), bookChapter},
		{"afterword/reactions", http.MethodPost, "/chapters/{chapterId}/afterword/reactions", "Set my reaction to a chapter afterword.", true, afterwordReactionState, bookAfterwordReaction},
		{"volumes", http.MethodGet, "/books/{bookId}/volumes", "List the volumes of a book.", false, api.JSON(api.ArrayOf(volume)), bookVolumes},
		{"volumes/create", http.MethodPost, "/books/{bookId}/volumes", "Add a volume to my book.", true, saved, bookVolumeCreate},
		{"volumes/update", http.MethodPatch, "/books/volumes/{volumeId}", "Rename my volume.", true, saved, bookVolumeUpdate},
		{"volumes/delete", http.MethodDelete, "/books/volumes/{volumeId}", "Delete my volume; its chapters become ungrouped.", true, api.NoBody(), bookVolumeDelete},
		{"volumes/order", http.MethodPut, "/books/{bookId}/volumes/order", "Set explicit order positions for volumes of my book.", true, api.NoBody(), bookVolumeReorder},
		{"shelf", http.MethodGet, "/me/bookshelf", "List my bookshelf.", true, api.JSON(api.ArrayOf(shelfItem)), bookShelf},
		{"shelf/add", http.MethodPut, "/me/bookshelf/{bookId}", "Add a book to my bookshelf.", true, api.NoBody(), bookShelfAdd},
		{"shelf/remove", http.MethodDelete, "/me/bookshelf/{bookId}", "Remove a book from my bookshelf.", true, api.NoBody(), bookShelfRemove},
		{"progress/save", http.MethodPut, "/me/reading/{chapterId}", "Save my reading position in a chapter.", true, api.NoBody(), bookProgressSave},
		{"comments", http.MethodGet, "/books/{bookId}/comments", "List book comments.", false, api.JSON(api.ArrayOf(comment)), bookComments},
		{"comments/create", http.MethodPost, "/books/{bookId}/comments", "Comment on a book.", true, saved, bookCommentCreate},
		{"comments/delete", http.MethodDelete, "/books/comments/{commentId}", "Delete my comment or a comment on my book.", true, api.NoBody(), bookCommentDelete},
		{"paragraphs", http.MethodGet, "/chapters/{chapterId}/paragraphs", "List paragraph comment counts for a chapter.", false, api.JSON(api.ArrayOf(paragraphCount)), bookParagraphCounts},
		{"paragraphs/comments", http.MethodGet, "/chapters/{chapterId}/paragraphs/comments", "List comments on a paragraph.", false, api.JSON(api.ArrayOf(comment)), bookParagraphComments},
		{"paragraphs/comments/create", http.MethodPost, "/chapters/{chapterId}/paragraphs/comments", "Comment on a paragraph.", true, saved, bookParagraphCommentCreate},
		{"chapters/comments", http.MethodGet, "/chapters/{chapterId}/comments", "List chapter comments.", false, api.JSON(api.ArrayOf(comment)), bookChapterComments},
		{"chapters/comments/create", http.MethodPost, "/chapters/{chapterId}/comments", "Comment on a chapter.", true, saved, bookChapterCommentCreate},
		{"comments/reply", http.MethodPost, "/books/comments/{commentId}/replies", "Reply in the same discussion.", true, saved, bookCommentReply},
		{"comments/like", http.MethodPost, "/books/comments/{commentId}/like", "Set my like on a comment.", true, api.JSON(api.Object(map[string]api.Schema{"likeCount": api.Integer()}, "likeCount")), bookCommentLike},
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
		"draft":     api.Boolean(),
		"hasDrafts": api.Boolean(), "latestChapterId": api.String(),
		"latestChapterTitle": api.String(), "latestChapterExcerpt": api.String(),
	}
}

func bookSummarySchema() api.Schema {
	return api.Object(bookSummaryProperties(),
		"id", "authorId", "username", "title", "description", "chapterCount",
		"coverUrl", "draft", "hasDrafts", "latestChapterId", "latestChapterTitle", "latestChapterExcerpt")
}

func bookDetailSchema() api.Schema {
	props := bookSummaryProperties()
	props["inBookshelf"] = api.Boolean()
	return api.Object(props,
		"id", "authorId", "username", "title", "description", "chapterCount",
		"coverUrl", "draft", "hasDrafts", "latestChapterId", "latestChapterTitle", "latestChapterExcerpt",
		"inBookshelf")
}

func bookViewer(req *api.Request) string {
	if req.User != nil {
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
	var draft bool
	var draftSet bool
	if raw, present := req.Params["draft"]; present {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		draft, draftSet = value, true
	}
	manuscript := novel.BookManuscript{
		Title:        title,
		Description:  description,
		CoverFileID:  coverFileID,
		CoverFileSet: coverFileSet,
		Draft:        draft,
		DraftSet:     draftSet,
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

func bookDelete(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.DeleteBook(ctx, req.User.ID, bookID); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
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
	volumeID, err := optionalIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	afterword, afterwordOK := req.Params["afterword"].(string)
	if _, present := req.Params["afterword"]; present && !afterwordOK {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.CreateBookChapter(ctx, req.User.ID, bookID, stringOrEmpty(volumeID), title, body, afterword, draft)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookChapterBatch(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	operation, ok := req.Params["operation"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	chapterIDs, err := requiredStringArrayParam(req.Params, "chapterIds")
	if err != nil {
		return nil, err
	}
	volumeID, err := optionalIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	var findText, replaceText string
	if raw, present := req.Params["find"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		findText = value
	}
	if raw, present := req.Params["replace"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		replaceText = value
	}
	chapters, err := req.Deps.Novels.BatchChapters(ctx, req.User.ID, bookID, novel.ChapterBatchInput{
		Operation: operation, ChapterIDs: chapterIDs, VolumeID: volumeID, Find: findText, Replace: replaceText,
	})
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(chapters))
	for _, chapter := range chapters {
		out = append(out, chapterSummaryMap(chapter))
	}
	return map[string]any{"chapters": out}, nil
}

func bookChapterReorder(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	items, err := positionItemsParam(req.Params)
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.ReorderBookChapters(ctx, req.User.ID, bookID, items); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
}

func bookVolumeReorder(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	items, err := positionItemsParam(req.Params)
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.ReorderVolumes(ctx, req.User.ID, bookID, items); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
}

func positionItemsParam(params api.Params) ([]novel.PositionItem, error) {
	raw, present := params["items"]
	if !present {
		return nil, apierr.NewInvalidParam()
	}
	values, ok := raw.([]any)
	if !ok || len(values) == 0 {
		return nil, apierr.NewInvalidParam()
	}
	out := make([]novel.PositionItem, 0, len(values))
	for _, value := range values {
		object, ok := value.(map[string]any)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		id, ok := object["id"].(string)
		if !ok || id == "" {
			return nil, apierr.NewInvalidParam()
		}
		position, ok := object["position"].(float64)
		if !ok || position != float64(int32(position)) || position < 1 || position > 1000000 {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, novel.PositionItem{ID: id, Position: int32(position)})
	}
	return out, nil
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
	var afterwordReaction any
	if chapter.AfterwordReaction != "" {
		afterwordReaction = chapter.AfterwordReaction
	}
	reactions := make([]map[string]any, 0, len(chapter.AfterwordReactions))
	for _, item := range chapter.AfterwordReactions {
		reactions = append(reactions, map[string]any{"reaction": item.Reaction, "count": item.Count})
	}
	return map[string]any{
		"chapter": map[string]any{
			"id": chapter.ID, "title": chapter.Title, "body": chapter.Body,
			"draft": chapter.Draft, "authorId": chapter.AuthorID,
			"username": chapter.Username, "series": chapter.Series,
			"volumeId": chapter.VolumeID, "afterword": chapter.Afterword,
			"afterwordReactions": reactions, "afterwordReaction": afterwordReaction,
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

func bookAfterwordReaction(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	reaction, ok := req.Params["reaction"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	state, err := req.Deps.Novels.SetAfterwordReaction(ctx, req.User.ID, chapterID, reaction)
	if err != nil {
		return nil, novelError(err)
	}
	return afterwordReactionStateMap(state), nil
}

func afterwordReactionStateMap(state novel.AfterwordReactionState) map[string]any {
	reactions := make([]map[string]any, 0, len(state.Reactions))
	for _, item := range state.Reactions {
		reactions = append(reactions, map[string]any{"reaction": item.Reaction, "count": item.Count})
	}
	var mine any
	if state.MyReaction != "" {
		mine = state.MyReaction
	}
	return map[string]any{"reactions": reactions, "myReaction": mine}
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

func bookComments(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	commentID, err := idParam(req.Params, "commentId")
	if err != nil {
		return nil, err
	}
	items, err := req.Deps.Novels.ListBookComments(ctx, bookID, bookViewer(req), stringOrEmpty(beforeID), stringOrEmpty(commentID))
	if err != nil {
		return nil, novelError(err)
	}
	return commentMaps(items), nil
}

func bookCommentCreate(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	body, ok := req.Params["body"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.CreateBookComment(ctx, req.User.ID, bookID, body)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookCommentDelete(ctx context.Context, req *api.Request) (any, error) {
	commentID, err := requiredIDParam(req.Params, "commentId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.DeleteComment(ctx, req.User.ID, commentID); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
}

func bookParagraphCounts(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	items, err := req.Deps.Novels.ParagraphCommentCounts(ctx, chapterID, bookViewer(req))
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, map[string]any{
			"paragraphIndex": item.ParagraphIndex,
			"commentCount":   item.CommentCount,
		})
	}
	return out, nil
}

func integerParam(req *api.Request, name string) (int32, error) {
	raw, present := req.Params[name]
	value, ok := raw.(float64)
	if !present || !ok || value != math.Trunc(value) || value < 0 || value > 100000 {
		return 0, apierr.NewInvalidParam()
	}
	return int32(value), nil
}

func bookParagraphComments(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	paragraphIndex, err := integerParam(req, "paragraphIndex")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	commentID, err := idParam(req.Params, "commentId")
	if err != nil {
		return nil, err
	}
	items, err := req.Deps.Novels.ListParagraphComments(ctx, chapterID, bookViewer(req), paragraphIndex, stringOrEmpty(beforeID), stringOrEmpty(commentID))
	if err != nil {
		return nil, novelError(err)
	}
	return commentMaps(items), nil
}

func bookParagraphCommentCreate(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	paragraphIndex, err := integerParam(req, "paragraphIndex")
	if err != nil {
		return nil, err
	}
	body, ok := req.Params["body"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.CreateParagraphComment(ctx, req.User.ID, chapterID, paragraphIndex, body)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookChapterComments(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	beforeID, err := idParam(req.Params, "untilId")
	if err != nil {
		return nil, err
	}
	commentID, err := idParam(req.Params, "commentId")
	if err != nil {
		return nil, err
	}
	items, err := req.Deps.Novels.ListChapterComments(ctx, chapterID, bookViewer(req), stringOrEmpty(beforeID), stringOrEmpty(commentID))
	if err != nil {
		return nil, novelError(err)
	}
	return commentMaps(items), nil
}

func bookChapterCommentCreate(ctx context.Context, req *api.Request) (any, error) {
	chapterID, err := requiredIDParam(req.Params, "chapterId")
	if err != nil {
		return nil, err
	}
	body, ok := req.Params["body"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.CreateChapterComment(ctx, req.User.ID, chapterID, body)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookCommentReply(ctx context.Context, req *api.Request) (any, error) {
	commentID, err := requiredIDParam(req.Params, "commentId")
	if err != nil {
		return nil, err
	}
	body, ok := req.Params["body"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.ReplyToComment(ctx, req.User.ID, commentID, body)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookCommentLike(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredIDParam(req.Params, "commentId")
	if err != nil {
		return nil, err
	}
	liked, ok := req.Params["liked"].(bool)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	count, err := req.Deps.Novels.SetCommentLike(ctx, req.User.ID, id, liked)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]any{"likeCount": count}, nil
}

func commentMaps(items []novel.Comment) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, map[string]any{
			"id":             item.ID,
			"userId":         item.UserID,
			"username":       item.Username,
			"bookId":         item.BookID,
			"chapterId":      item.ChapterID,
			"kind":           item.Kind,
			"paragraphIndex": item.ParagraphIndex,
			"replyId":        item.ReplyID, "replyUsername": item.ReplyUsername,
			"likeCount": item.LikeCount, "liked": item.Liked,
			"body":      item.Body,
			"createdAt": item.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
			"canDelete": item.CanDelete,
		})
	}
	return out
}

func bookSummaryMap(book novel.BookSummary) map[string]any {
	return map[string]any{
		"id":                   book.ID,
		"authorId":             book.AuthorID,
		"username":             book.Username,
		"title":                book.Title,
		"description":          book.Description,
		"coverUrl":             book.CoverURL,
		"draft":                book.Draft,
		"chapterCount":         book.ChapterCount,
		"hasDrafts":            book.HasDrafts,
		"latestChapterId":      book.LatestChapterID,
		"latestChapterTitle":   book.LatestChapterTitle,
		"latestChapterExcerpt": book.LatestChapterExcerpt,
	}
}

func chapterSummaryMap(chapter novel.ChapterSummary) map[string]any {
	return map[string]any{
		"id":        chapter.ID,
		"title":     chapter.Title,
		"series":    chapter.Series,
		"authorId":  chapter.AuthorID,
		"username":  chapter.Username,
		"draft":     chapter.Draft,
		"volumeId":  chapter.VolumeID,
		"excerpt":   chapter.Excerpt,
		"length":    chapter.Length,
		"position":  chapter.Position,
		"updatedAt": chapter.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}

func bookVolumes(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	rows, err := req.Deps.Novels.ListVolumes(ctx, bookID, bookViewer(req))
	if err != nil {
		return nil, novelError(err)
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":           row.ID,
			"bookId":       row.BookID,
			"title":        row.Title,
			"position":     row.Position,
			"chapterCount": row.ChapterCount,
		})
	}
	return out, nil
}

func bookVolumeCreate(ctx context.Context, req *api.Request) (any, error) {
	bookID, err := requiredIDParam(req.Params, "bookId")
	if err != nil {
		return nil, err
	}
	title, ok := req.Params["title"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.CreateVolume(ctx, req.User.ID, bookID, title)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func bookVolumeUpdate(ctx context.Context, req *api.Request) (any, error) {
	volumeID, err := requiredIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	title, ok := req.Params["title"].(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	if err := req.Deps.Novels.UpdateVolume(ctx, req.User.ID, volumeID, title); err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": volumeID}, nil
}

func bookVolumeDelete(ctx context.Context, req *api.Request) (any, error) {
	volumeID, err := requiredIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	if err := req.Deps.Novels.DeleteVolume(ctx, req.User.ID, volumeID); err != nil {
		return nil, novelError(err)
	}
	return nil, nil
}

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
