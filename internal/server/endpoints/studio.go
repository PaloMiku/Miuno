/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func registerStudio(r *api.Registry) {
	r.RegisterComponent("StudioWriteResult", studioWorkspaceSchema(false, false))
	r.RegisterComponent("StudioWorkspaceSummary", studioWorkspaceSchema(true, false))
	r.RegisterComponent("StudioWorkspace", studioWorkspaceSchema(true, true))
	r.RegisterComponent("StudioWorkspacePage", api.Object(map[string]api.Schema{
		"items":      api.ArrayOf(api.Ref("StudioWorkspaceSummary")),
		"nextCursor": api.String().WithNullable(),
	}, "items", "nextCursor"))
	r.RegisterComponent("StudioPublication", api.Object(map[string]api.Schema{
		"contentId":     api.String(),
		"publicationId": api.String(),
		"kind":          api.String().WithEnum("document"),
		"bodyFormat":    api.String().WithEnum("plain_text"),
		"audience":      api.String().WithEnum("public"),
		"title":         api.String(),
		"summary":       api.String(),
		"body":          api.String(),
		"publishedAt":   api.String().WithFormat("date-time"),
		"author": api.Object(map[string]api.Schema{
			"id":       api.String(),
			"username": api.String(),
		}, "id", "username"),
	}, "contentId", "publicationId", "kind", "bodyFormat", "audience", "title", "summary", "body", "publishedAt", "author"))

	for _, op := range []struct {
		name, method, path, description, response string
		handler                                   api.Handler
	}{
		{"documents/create", http.MethodPost, "/studio/documents", "Create a private Studio draft.", "StudioWriteResult", studioCreate},
		{"documents/list", http.MethodGet, "/studio/documents", "List the caller's Studio workspaces.", "StudioWorkspacePage", studioList},
		{"documents/show", http.MethodGet, "/studio/documents/{id}", "Read the caller's private workspace.", "StudioWorkspace", studioWorkspace},
		{"documents/save", http.MethodPatch, "/studio/documents/{id}", "Save a new private revision.", "StudioWriteResult", studioSave},
		{"documents/publish", http.MethodPost, "/studio/documents/{id}/publish", "Publish the named current draft.", "StudioWriteResult", studioPublish},
		{"documents/withdraw", http.MethodPost, "/studio/documents/{id}/withdraw", "Withdraw the current public snapshot.", "StudioWriteResult", studioWithdraw},
		{"publications/show", http.MethodGet, "/studio/publications/{contentId}", "Read the current snapshot by its content ID.", "StudioPublication", studioPublication},
	} {
		name := "miuno/studio/" + op.name
		authorOnly := op.name != "publications/show"
		write := op.method != http.MethodGet
		r.Register(api.Spec{
			Name: name, Tags: []string{"studio"}, Description: op.description,
			RequireCredential: authorOnly, Secure: authorOnly, ProhibitMoved: write,
			AllowGet: !write, Limit: &api.Limit{Duration: time.Minute, Max: 120},
			Response: api.JSON(api.Ref(op.response)),
			Handler:  studioHandler(name, op.handler),
		})
		r.SetNativeRoute(name, api.NativeRoute{Method: op.method, Path: op.path})
	}
}

func studioWorkspaceSchema(summary, body bool) api.Schema {
	fields := map[string]api.Schema{
		"contentId":           api.String(),
		"draftRevisionId":     api.String(),
		"activePublicationId": api.String().WithNullable(),
		"version":             api.String(),
	}
	required := []string{"contentId", "draftRevisionId", "activePublicationId", "version"}
	if summary {
		fields["kind"] = api.String().WithEnum("document")
		fields["title"] = api.String()
		fields["summary"] = api.String()
		fields["updatedAt"] = api.String().WithFormat("date-time")
		required = append(required, "kind", "title", "summary", "updatedAt")
	}
	if body {
		fields["body"] = api.String()
		fields["bodyFormat"] = api.String().WithEnum("plain_text")
		fields["publishedRevisionId"] = api.String().WithNullable()
		required = append(required, "body", "bodyFormat", "publishedRevisionId")
	}
	return api.Object(fields, required...)
}

func studioHandler(name string, handler api.Handler) api.Handler {
	declared, _ := api.ParamsOf(name)
	allowed := map[string]bool{"i": true}
	for _, param := range declared {
		allowed[param.Name] = true
	}
	return func(ctx context.Context, req *api.Request) (any, error) {
		req.ResponseHeader.Set("Cache-Control", "no-store")
		for param := range req.Params {
			if !allowed[param] {
				return nil, apierr.NewInvalidParamWithReason("unexpected Studio parameter")
			}
		}
		if req.Deps == nil || req.Deps.Studio == nil {
			return nil, apierr.NewUnavailable("Studio")
		}
		response, err := handler(ctx, req)
		return response, studioAPIError(err)
	}
}

func studioCreate(ctx context.Context, req *api.Request) (any, error) {
	requestID, _ := req.Params.String("requestId")
	return req.Deps.Studio.CreateDraft(ctx, req.User.ID, requestID, studioDraft(req.Params))
}

func studioList(ctx context.Context, req *api.Request) (any, error) {
	cursor, _ := req.Params.String("cursor")
	limit, hasLimit := req.Params.Int("limit")
	if hasLimit && limit <= 0 {
		return nil, studio.ErrInvalidInput
	}
	return req.Deps.Studio.ListOwned(ctx, req.User.ID, cursor, limit)
}

func studioWorkspace(ctx context.Context, req *api.Request) (any, error) {
	id, _ := req.Params.String("id")
	return req.Deps.Studio.GetWorkspace(ctx, req.User.ID, id)
}

func studioSave(ctx context.Context, req *api.Request) (any, error) {
	id, _ := req.Params.String("id")
	requestID, _ := req.Params.String("requestId")
	return req.Deps.Studio.SaveDraft(ctx, req.User.ID, id, requestID, studioVersion(req.Params), studioDraft(req.Params))
}

func studioPublish(ctx context.Context, req *api.Request) (any, error) {
	id, _ := req.Params.String("id")
	requestID, _ := req.Params.String("requestId")
	revisionID, _ := req.Params.String("draftRevisionId")
	return req.Deps.Studio.Publish(ctx, req.User.ID, id, requestID, studioVersion(req.Params), revisionID)
}

func studioWithdraw(ctx context.Context, req *api.Request) (any, error) {
	id, _ := req.Params.String("id")
	requestID, _ := req.Params.String("requestId")
	return req.Deps.Studio.Withdraw(ctx, req.User.ID, id, requestID, studioVersion(req.Params))
}

func studioPublication(ctx context.Context, req *api.Request) (any, error) {
	id, _ := req.Params.String("contentId")
	reader, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}
	visitor := reader == nil || reader.IsDeleted || reader.IsSuspended
	return req.Deps.Studio.GetPublication(ctx, id, visitor)
}

func studioDraft(params api.Params) studio.Draft {
	title, _ := params.String("title")
	summary, _ := params.String("summary")
	body, _ := params.String("body")
	return studio.Draft{Title: title, Summary: summary, Body: body}
}

func studioVersion(params api.Params) int64 {
	text, _ := params.String("expectedVersion")
	version, err := strconv.ParseInt(text, 10, 64)
	if err != nil || version <= 0 || strconv.FormatInt(version, 10) != text {
		return 0
	}
	return version
}

func studioAPIError(err error) error {
	switch {
	case errors.Is(err, studio.ErrInvalidInput):
		return apierr.NewInvalidParam()
	case errors.Is(err, studio.ErrIneligibleAuthor):
		return apierr.NewAccessDenied()
	case errors.Is(err, studio.ErrNotFound):
		return newStudioError("No such Studio content.", "STUDIO_CONTENT_NOT_FOUND", "b96e483e-f2de-4c09-ae7e-43bb59961b39", http.StatusNotFound)
	case errors.Is(err, studio.ErrVersionConflict):
		return newStudioError("The Studio workspace has changed.", "VERSION_CONFLICT", "fae6ba74-3483-418a-9f6e-7b8919b57a11", http.StatusConflict)
	case errors.Is(err, studio.ErrDraftChanged):
		return newStudioError("The revision is no longer the current draft.", "STUDIO_DRAFT_CHANGED", "0f30ce43-9653-4452-9e23-c5b553aa6901", http.StatusConflict)
	case errors.Is(err, studio.ErrRequestConflict):
		return newStudioError("The request ID was already used with different input.", "STUDIO_REQUEST_CONFLICT", "e44455bc-9a6a-4cd2-895a-bfaa7dfd670d", http.StatusConflict)
	case errors.Is(err, studio.ErrIncompleteDraft):
		return newStudioError("A published draft requires a title and body.", "STUDIO_INCOMPLETE_DRAFT", "63e91172-6fee-432a-9d0d-5298f41d6f36", http.StatusBadRequest)
	default:
		return err
	}
}

func newStudioError(message, code, id string, status int) *apierr.APIError {
	return &apierr.APIError{Message: message, Code: code, ID: id, Kind: apierr.KindClient, HTTPStatusCode: status}
}
