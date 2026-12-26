/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"
	"time"

	"github.com/PaloMiku/miuno/internal/core/apps"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the applications and of
// the authorization sessions.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDNoSuchAppShow         = "dce83913-2dc6-4093-8a7b-71dbb11718a3"
	errIDNoSuchAppGenerate     = "92f93e63-428e-4f2f-a5a4-39e1407fe998"
	errIDNoSuchAppUserKey      = "fcab192a-2c5a-43b7-8ad8-9b7054d8d40d"
	errIDNoSuchSessionShow     = "bd72c97d-eba7-4adb-a467-f171b8847250"
	errIDNoSuchSessionUserKey  = "5b5a1503-8bc8-4bd0-8054-dc189e8cdcb3"
	errIDPendingSessionUserKey = "8c8a4145-02cc-4cca-8e66-29ba60445a8e"
	errIDNoSuchSessionAccept   = "9c72d8de-391a-43c1-9d06-08d29efde8df"

	// errIDAccessDeniedAccept is the identifier of the refusal of the
	// authorization for a caller that uses a token of an application.
	errIDAccessDeniedAccept = "5a3f6f0f-6a37-4c51-9d63-4c0d3bb9e0f6"
)

// appCreate records a new application.
//
// The rules are the ones of the upstream app/create endpoint.
func appCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	name, ok := req.Params.String("name")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	description, ok := req.Params.String("description")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	permission, ok := stringArrayParam(req.Params, "permission")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	// The upstream backend refuses a list that holds the same permission
	// twice, because the definition of the parameter asks for it.
	for i, value := range permission {
		for _, other := range permission[i+1:] {
			if value == other {
				return nil, apierr.NewInvalidParam()
			}
		}
	}

	var callbackURL *string
	if raw, present := req.Params["callbackUrl"]; present && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		callbackURL = &value
	}

	service := req.Deps.Apps

	created, err := service.Create(ctx, me, apps.CreateOptions{
		Name:        name,
		Description: description,
		Permission:  permission,
		CallbackURL: callbackURL,
	})
	if err != nil {
		return nil, err
	}

	return service.Pack(ctx, created, apps.PackOptions{IncludeSecret: true})
}

// appShow shows an application.
//
// The rules are the ones of the upstream app/show endpoint.
func appShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	appID, err := requiredIDParam(req.Params, "appId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Apps

	application, err := service.FindByID(ctx, appID)
	if err != nil {
		return nil, err
	}
	if application == nil {
		return nil, newAppError("No such app.", "NO_SUCH_APP", errIDNoSuchAppShow)
	}

	// The secret of an application is only given to the owner of it, and
	// only to a client that holds the native application token of the owner.
	isSecure := me != nil && !req.User.IsApplication
	includeSecret := isSecure && application.UserID != nil && *application.UserID == me.ID

	return service.Pack(ctx, application, apps.PackOptions{
		IncludeSecret: includeSecret,
		Me:            me,
	})
}

// iApps lists the access tokens of the account of the caller.
//
// The rules are the ones of the upstream i/apps endpoint.
func iApps(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	sort := ""
	if raw, present := req.Params["sort"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch value {
		case "+createdAt", "-createdAt", "+lastUsedAt", "-lastUsedAt":
			sort = value
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	service := req.Deps.Apps

	entries, err := service.ListTokens(ctx, me.ID, sort)
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(entries))
	for _, entry := range entries {
		item := map[string]any{
			"id":          entry.ID,
			"createdAt":   entry.CreatedAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
			"permission":  entry.Permission,
			"iconUrl":     entry.IconURL,
			"description": entry.Description,
		}
		// The upstream implementation leaves the name and the moment of the
		// last use out of the answer when the access token holds none.
		if entry.Name != nil {
			item["name"] = *entry.Name
		}
		if entry.LastUsedAt != nil {
			item["lastUsedAt"] = entry.LastUsedAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z")
		}
		out = append(out, item)
	}

	return out, nil
}

// authSessionGenerate draws a session of the authorization of an application.
//
// The rules are the ones of the upstream auth/session/generate endpoint.
func authSessionGenerate(ctx context.Context, req *api.Request) (any, error) {
	appSecret, ok := req.Params.String("appSecret")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Apps

	application, err := service.FindBySecret(ctx, appSecret)
	if err != nil {
		return nil, err
	}
	if application == nil {
		return nil, newAppError("No such app.", "NO_SUCH_APP", errIDNoSuchAppGenerate)
	}

	session, err := service.CreateSession(ctx, application.ID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"token": session.Token,
		"url":   service.AuthURL(session.Token),
	}, nil
}

// authSessionShow shows a session of the authorization of an application.
//
// The rules are the ones of the upstream auth/session/show endpoint.
func authSessionShow(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	token, ok := req.Params.String("token")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Apps

	session, err := service.FindSessionByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, newAppError("No such session.", "NO_SUCH_SESSION", errIDNoSuchSessionShow)
	}

	application, err := service.FindByID(ctx, session.AppID)
	if err != nil {
		return nil, err
	}
	if application == nil {
		// The upstream implementation looks the application up with a
		// method that throws when there is none, which its framework
		// answers with an internal error.
		return nil, apierr.NewInternalError()
	}

	packed, err := service.Pack(ctx, application, apps.PackOptions{Me: me})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"id":    session.ID,
		"app":   packed,
		"token": session.Token,
	}, nil
}

// authSessionUserKey hands the access token of an application to the
// application itself.
//
// The rules are the ones of the upstream auth/session/userkey endpoint.
func authSessionUserKey(ctx context.Context, req *api.Request) (any, error) {
	appSecret, ok := req.Params.String("appSecret")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	token, ok := req.Params.String("token")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Apps

	application, err := service.FindBySecret(ctx, appSecret)
	if err != nil {
		return nil, err
	}
	if application == nil {
		return nil, newAppError("No such app.", "NO_SUCH_APP", errIDNoSuchAppUserKey)
	}

	session, err := service.FindSessionByTokenAndApp(ctx, token, application.ID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, newAppError("No such session.", "NO_SUCH_SESSION", errIDNoSuchSessionUserKey)
	}
	if session.UserID == nil {
		return nil, newAppError("This session is not completed yet.", "PENDING_SESSION", errIDPendingSessionUserKey)
	}

	accessToken, err := service.AccessTokenForApp(ctx, application.ID, *session.UserID)
	if err != nil {
		return nil, err
	}
	if accessToken == nil {
		// The upstream implementation looks the access token up with a
		// method that throws when there is none, which its framework
		// answers with an internal error.
		return nil, apierr.NewInternalError()
	}

	// The upstream implementation takes the session away, so that the
	// access token is handed out only once.
	if err := service.DeleteSession(ctx, session.ID); err != nil {
		return nil, err
	}

	owner, err := req.Deps.Users.FindByID(ctx, *session.UserID)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, apierr.NewNoSuchUser()
	}

	packed, err := req.Deps.Users.Pack(ctx, owner, user.PackOptions{
		Schema: user.SchemaDetailed,
	})
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"accessToken": accessToken.Token,
		"user":        packed,
	}, nil
}

// authAccept authorizes an account for an application.
//
// The rules are the ones of the upstream auth/accept endpoint.
func authAccept(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	// The upstream backend serves this endpoint to a session only, and the
	// dispatcher reads the flag of the spec before the handler runs. The
	// handler reads it again because the flag has to hold even for a caller
	// that the dispatcher lets through: a token of an application that
	// authorizes a second application authorizes it in the name of the
	// account, and every check of the session after that is made in the name
	// of the token.
	if isApplicationCaller(req) {
		return nil, newAppError("Access denied.", "ACCESS_DENIED", errIDAccessDeniedAccept)
	}

	token, ok := req.Params.String("token")
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	service := req.Deps.Apps

	session, err := service.FindSessionByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, newAppError("No such session.", "NO_SUCH_SESSION", errIDNoSuchSessionAccept)
	}

	created, err := service.AcceptWithCreated(ctx, session, me.ID)
	if err != nil {
		return nil, err
	}
	if created {
		if err := req.Deps.Notifications.Create(ctx, me.ID, sqlc.Notification{
			Type: "createToken",
		}); err != nil {
			return nil, err
		}
	}

	return nil, nil
}

// iAuthorizedApps returns the applications the caller authorized.
//
// The rules are the ones of the upstream i/authorized-apps endpoint: the list
// holds the applications of the access tokens of the account, and the order of
// the list follows the order of the tokens.
func iAuthorizedApps(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit := 10
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return nil, apierr.NewInvalidParam()
		}
		limit = int(value)
	}

	offset := 0
	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || !validOffset(value) {
			return nil, apierr.NewInvalidParam()
		}
		offset = int(value)
	}

	ascending := false
	if raw, present := req.Params["sort"]; present {
		value, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch value {
		case "asc":
			ascending = true
		case "desc":
		default:
			return nil, apierr.NewInvalidParam()
		}
	}

	service := req.Deps.Apps

	applications, err := service.AuthorizedApps(ctx, me.ID, apps.AuthorizedAppsOptions{
		Limit:     limit,
		Offset:    offset,
		Ascending: ascending,
	})
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, application := range applications {
		packed, err := service.Pack(ctx, application, apps.PackOptions{Me: me})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// stringArrayParam reads a parameter that holds a list of strings.
//
// A parameter that is not there is read as no value at all, and a parameter of
// another type is an invalid one.
func stringArrayParam(params api.Params, name string) ([]string, bool) {
	raw, present := params[name]
	if !present {
		return nil, false
	}
	values, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

// newAppError renders an error of the endpoints of the applications.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newAppError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}
