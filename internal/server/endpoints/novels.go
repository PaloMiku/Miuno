// SPDX-FileCopyrightText: Miuno
// SPDX-License-Identifier: AGPL-3.0-only

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/novel"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerNovels(r *api.Registry) {
	summary := api.Object(map[string]api.Schema{
		"id": api.String(), "title": api.String(), "series": api.String(),
		"authorId": api.String(), "username": api.String(), "draft": api.Boolean(),
		"excerpt": api.String(), "length": api.Integer(),
	}, "id", "title", "series", "authorId", "username", "draft", "excerpt", "length")
	detail := api.Object(map[string]api.Schema{
		"id": api.String(), "title": api.String(), "series": api.String(),
		"authorId": api.String(), "username": api.String(), "draft": api.Boolean(),
		"body": api.String(), "afterword": api.String(),
		"bookId": api.String(), "volumeId": api.String().WithNullable(),
	}, "id", "title", "series", "authorId", "username", "draft", "body", "afterword", "bookId", "volumeId")
	saved := api.JSON(api.Object(map[string]api.Schema{"id": api.String()}, "id"))
	for _, op := range []struct {
		name, method, path, description string
		private                         bool
		response                        *api.Response
		handler                         api.Handler
	}{
		{"list", http.MethodGet, "/novels", "List published novels.", false, api.JSON(api.ArrayOf(summary)), novelList},
		{"mine", http.MethodGet, "/me/novels", "List my novels including drafts.", true, api.JSON(api.ArrayOf(summary)), novelMine},
		{"show", http.MethodGet, "/novels/{id}", "Read a novel.", false, api.JSON(detail), novelShow},
		{"create", http.MethodPost, "/novels", "Create a novel.", true, saved, novelCreate},
		{"update", http.MethodPut, "/novels/{id}", "Replace my novel.", true, saved, novelUpdate},
		{"delete", http.MethodDelete, "/novels/{id}", "Delete my novel.", true, api.NoBody(), novelDelete},
	} {
		spec := api.Spec{
			Name:   "miuno/novels/" + op.name,
			Native: api.NativeRoute{Method: op.method, Path: op.path},
			Tags:   []string{"novels"}, Description: op.description,
			RequireCredential: op.private, Secure: op.private,
			Response: op.response, Handler: op.handler,
		}
		if op.method != http.MethodGet {
			spec.Limit = &api.Limit{Duration: time.Minute, Max: 30}
			spec.ProhibitMoved = true
		}
		r.Register(spec)
	}
}

func novelList(ctx context.Context, req *api.Request) (any, error) {
	author, _ := req.Params["authorId"].(string)
	series, _ := req.Params["series"].(string)
	return listNovels(ctx, req, "", author, series)
}

func novelMine(ctx context.Context, req *api.Request) (any, error) {
	return listNovels(ctx, req, req.User.ID, "", "")
}

func listNovels(ctx context.Context, req *api.Request, owner, author, series string) (any, error) {
	before, _ := req.Params["untilId"].(string)
	rows, err := req.Deps.Novels.List(ctx, owner, author, series, before)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, n := range rows {
		out = append(out, map[string]any{"id": n.ID,
			"authorId": n.AuthorID, "username": n.Username, "title": n.Title, "series": n.Series, "draft": n.Draft,
			"excerpt": n.Excerpt, "length": n.Length})
	}
	return out, nil
}

func novelShow(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	viewer := ""
	if req.User != nil {
		viewer = req.User.ID
	}
	n, err := req.Deps.Novels.Show(ctx, id, viewer)
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]any{"id": n.ID,
		"authorId": n.AuthorID, "username": n.Username, "title": n.Title, "series": n.Series, "draft": n.Draft,
		"body": n.Body, "afterword": n.Afterword, "bookId": n.BookID, "volumeId": n.VolumeID}, nil
}

func novelCreate(ctx context.Context, req *api.Request) (any, error) {
	return saveNovel(ctx, req, "")
}

func novelUpdate(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	return saveNovel(ctx, req, id)
}

func saveNovel(ctx context.Context, req *api.Request, id string) (any, error) {
	title, titleOK := req.Params["title"].(string)
	series, seriesOK := req.Params["series"].(string)
	body, bodyOK := req.Params["body"].(string)
	draft, draftOK := req.Params["draft"].(bool)
	if !titleOK || !seriesOK || !bodyOK || !draftOK {
		return nil, apierr.NewInvalidParam()
	}
	volumeID, err := optionalIDParam(req.Params, "volumeId")
	if err != nil {
		return nil, err
	}
	_, volumeSet := req.Params["volumeId"]
	afterword, afterwordOK := req.Params["afterword"].(string)
	_, afterwordSet := req.Params["afterword"]
	if afterwordSet && !afterwordOK {
		return nil, apierr.NewInvalidParam()
	}
	saved, err := req.Deps.Novels.Save(ctx, req.User.ID, id, novel.Manuscript{
		Title: title, Series: series, Body: body, Draft: draft,
		Afterword: afterword, AfterwordSet: afterwordSet,
		VolumeID: stringOrEmpty(volumeID), VolumeSet: volumeSet,
	})
	if err != nil {
		return nil, novelError(err)
	}
	return map[string]string{"id": saved}, nil
}

func novelDelete(ctx context.Context, req *api.Request) (any, error) {
	id, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}
	return nil, novelError(req.Deps.Novels.Delete(ctx, id, req.User.ID))
}

func novelError(err error) error {
	if errors.Is(err, novel.ErrInvalid) {
		return apierr.NewInvalidParam()
	}
	if errors.Is(err, novel.ErrBookMissing) {
		return &apierr.APIError{Message: "No such book.", Code: "NO_SUCH_BOOK", ID: "45f0e8d1-6b8f-4f7e-9d3a-8a4f1e3b2c90", Kind: apierr.KindClient, HTTPStatusCode: http.StatusNotFound}
	}
	if errors.Is(err, novel.ErrVolumeMissing) {
		return &apierr.APIError{Message: "No such volume.", Code: "NO_SUCH_VOLUME", ID: "8b6e5a2f-2f6b-45f4-a6dd-6b6c9c8f4a55", Kind: apierr.KindClient, HTTPStatusCode: http.StatusNotFound}
	}
	if errors.Is(err, novel.ErrMissing) {
		return &apierr.APIError{Message: "No such novel.", Code: "NO_SUCH_NOVEL", ID: "64d75a5a-ae7d-46d9-85e2-f48f44ef3f37", Kind: apierr.KindClient, HTTPStatusCode: http.StatusNotFound}
	}
	if errors.Is(err, novel.ErrCommentMissing) {
		return &apierr.APIError{Message: "No such comment.", Code: "NO_SUCH_COMMENT", ID: "12b8c7f0-6c6d-4d53-9ef4-0d4e1c7d8a21", Kind: apierr.KindClient, HTTPStatusCode: http.StatusNotFound}
	}
	return err
}
