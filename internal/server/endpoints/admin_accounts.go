/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the accounts of the
// administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAdminAccessDenied         = "1fb7cb09-d46a-4fff-b8df-057708cce513"
	errIDAdminWrongInitialPassword = "97147c55-1ae1-4f6f-91d6-e1c3e0e76d62"
	errIDAdminUserNotFoundByEmail  = "cb865949-8af5-4062-a88c-ef55e8786d1d"
)

// adminAccountsCreate makes an account.
//
// The rules are the ones of the upstream admin/accounts/create endpoint: the
// first account of a fresh instance may be made without a credential, and
// every other account may only be made by an administrator that uses a
// native token.
func adminAccountsCreate(ctx context.Context, req *api.Request) (any, error) {
	username, err := requiredStringParam(req.Params, "username")
	if err != nil {
		return nil, err
	}

	password, err := requiredStringParam(req.Params, "password")
	if err != nil {
		return nil, err
	}

	setup, err := optionalTextParam(req.Params, "setupPassword")
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	instance, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	if instance.RootUserID == nil && me == nil && !isApplicationCaller(req) {
		// The instance waits for its first account. The upstream backend asks
		// for the initial password of the instance when it has one.
		if req.Deps.Config.SetupPassword != "" {
			// The initial password is a secret, so the comparison of it is
			// held to the same time whatever the two sides hold.
			if !setup.Set || setup.Null || subtle.ConstantTimeCompare([]byte(textOf(setup.Value)), []byte(req.Deps.Config.SetupPassword)) != 1 {
				return nil, newAdminError("Initial password is incorrect.",
					"INCORRECT_INITIAL_PASSWORD", errIDAdminWrongInitialPassword)
			}
		} else {
			// The instance names no initial password, so the account the
			// first caller asks for is the account of whoever calls first.
			// The window belongs to the machine the instance runs on: a
			// caller that reaches the instance over the network claims an
			// account that is not theirs to claim, and the operator whose
			// callers come over the network names the initial password
			// before the instance is reached.
			if setup.Set && !setup.Null && strings.TrimSpace(textOf(setup.Value)) != "" {
				return nil, newAdminError("Initial password is incorrect.",
					"INCORRECT_INITIAL_PASSWORD", errIDAdminWrongInitialPassword)
			}
			if !callerOfTheMachine(req.RemoteAddr) {
				return nil, newAdminError("Set the initial password of the instance, or make the first account from the machine the instance runs on.",
					"ACCESS_DENIED", errIDAdminAccessDenied)
			}
		}
	} else {
		// The upstream backend refuses the call of a client that uses a token
		// of an application, and the call of a caller that is no
		// administrator.
		if isApplicationCaller(req) || me == nil {
			return nil, newAdminError("Access denied.", "ACCESS_DENIED", errIDAdminAccessDenied)
		}

		administrator, err := users.IsAdministrator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if !administrator {
			return nil, newAdminError("Access denied.", "ACCESS_DENIED", errIDAdminAccessDenied)
		}
	}

	account, token, err := users.Signup(ctx, user.SignupOptions{
		Username:                 username,
		Password:                 &password,
		IgnorePreservedUsernames: true,
	})
	if err != nil {
		return nil, err
	}

	packed, err := users.Pack(ctx, account, user.PackOptions{
		Schema:         user.SchemaMeDetailed,
		IncludeSecrets: true,
		Me:             account,
	})
	if err != nil {
		return nil, err
	}
	packed["token"] = token

	return packed, nil
}

// adminAccountsFindByEmail looks an account up by its mail address.
//
// The rules are the ones of the upstream admin/accounts/find-by-email
// endpoint: only an administrator may call it, and the account has to hold
// the mail address.
func adminAccountsFindByEmail(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireAdministrator(ctx, req); err != nil {
		return nil, err
	}

	email, err := requiredStringParam(req.Params, "email")
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	account, err := users.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, newAdminError("No such user who has the email address.",
			"USER_NOT_FOUND", errIDAdminUserNotFoundByEmail)
	}

	return users.Pack(ctx, account, user.PackOptions{Schema: user.SchemaDetailed})
}

// adminShowUser shows an account to the administration.
//
// The rules are the ones of the upstream admin/show-user endpoint: every
// moderator may call it, and a moderator that is no administrator may not see
// an administrator.
func adminShowUser(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	account, err := users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	profile, err := users.Profile(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewInternalError()
	}

	administrator, err := users.IsAdministrator(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	targetAdministrator, err := users.IsAdministrator(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if !administrator && targetAdministrator {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	moderator, err := users.IsModerator(ctx, account.ID)
	if err != nil {
		return nil, err
	}

	policies, err := users.Policies(ctx, account.ID)
	if err != nil {
		return nil, err
	}

	roles, err := users.Roles(ctx, account.ID)
	if err != nil {
		return nil, err
	}

	assignments, err := users.AssignmentsOf(ctx, account.ID)
	if err != nil {
		return nil, err
	}

	// The upstream backend answers with every sign in of the account. The port
	// keeps the sign ins of the account in a table of its own, and it holds the
	// newest ones of it, so that the answer stays of a sane size.
	signings, err := users.SigninHistory(ctx, account.ID, user.SigninHistoryOptions{Limit: 1000})
	if err != nil {
		return nil, err
	}

	mutedWords := []any{}
	if len(profile.MutedWords) > 0 {
		if err := json.Unmarshal(profile.MutedWords, &mutedWords); err != nil {
			return nil, err
		}
	}

	mutedInstances := []any{}
	if len(profile.MutedInstances) > 0 {
		if err := json.Unmarshal(profile.MutedInstances, &mutedInstances); err != nil {
			return nil, err
		}
	}

	notificationRecieveConfig := map[string]any{}
	if len(profile.NotificationRecieveConfig) > 0 {
		if err := json.Unmarshal(profile.NotificationRecieveConfig, &notificationRecieveConfig); err != nil {
			return nil, err
		}
	}
	notificationRecieveConfig = user.NormalizeNotificationReceiveConfig(notificationRecieveConfig)

	packedRoles := []any{}
	roleService := req.Deps.Roles
	for _, r := range roles {
		packed, err := roleService.Pack(ctx, &r)
		if err != nil {
			return nil, err
		}
		packedRoles = append(packedRoles, packed)
	}

	packedSignins := []any{}
	for _, signin := range signings {
		packedSignins = append(packedSignins, map[string]any{
			"id":        signin.ID,
			"createdAt": signin.CreatedAt.UTC().Format(time.RFC3339),
			"ip":        signin.IP,
			"headers":   signin.Headers,
			"success":   signin.Success,
		})
	}

	packedAssignments := []any{}
	for _, a := range assignments {
		packed := map[string]any{
			"createdAt": a.CreatedAt.UTC().Format(time.RFC3339),
			"roleId":    a.RoleID,
		}
		if a.ExpiresAt != nil {
			packed["expiresAt"] = a.ExpiresAt.UTC().Format(time.RFC3339)
		} else {
			packed["expiresAt"] = nil
		}
		packedAssignments = append(packedAssignments, packed)
	}

	var lastActiveDate any
	if sqlc.HasMoment(account.LastActiveDate) {
		lastActiveDate = sqlc.Moment(account.LastActiveDate).UTC().Format(time.RFC3339)
	}

	moderationNote := profile.ModerationNote

	return map[string]any{
		"email":                     profile.Email,
		"emailVerified":             profile.EmailVerified,
		"followedMessage":           profile.FollowedMessage,
		"autoAcceptFollowed":        profile.AutoAcceptFollowed,
		"noCrawle":                  profile.NoCrawle,
		"preventAiLearning":         profile.PreventAiLearning,
		"alwaysMarkNsfw":            profile.AlwaysMarkNsfw,
		"autoSensitive":             profile.AutoSensitive,
		"carefulBot":                profile.CarefulBot,
		"injectFeaturedNote":        profile.InjectFeaturedNote,
		"receiveAnnouncementEmail":  profile.ReceiveAnnouncementEmail,
		"mutedWords":                mutedWords,
		"mutedInstances":            mutedInstances,
		"notificationRecieveConfig": notificationRecieveConfig,
		"isModerator":               moderator,
		"isSilenced":                !policyAllowsPublicNote(policies),
		"isSuspended":               account.IsSuspended,
		"isHibernated":              account.IsHibernated,
		"lastActiveDate":            lastActiveDate,
		"moderationNote":            moderationNote,
		"signings":                  packedSignins,
		"policies":                  policies,
		"roles":                     packedRoles,
		"roleAssigns":               packedAssignments,
	}, nil
}

// adminShowUsers lists the accounts of the instance.
//
// The rules are the ones of the upstream admin/show-users endpoint: the list
// holds the accounts of the state that the caller names, and the order of it
// is the one that the caller names.
func adminShowUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	page, err := readAdminUserListParams(req)
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	accounts, err := users.AdminList(ctx, user.AdminListOptions{
		Limit:    page.limit,
		Offset:   page.offset,
		Sort:     page.sort,
		State:    page.state,
		Username: page.username,
		Origin:   page.origin,
		Hostname: page.hostname,
	})
	if err != nil {
		return nil, err
	}

	out, err := users.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	packed := make([]any, 0, len(out))
	for _, account := range out {
		packed = append(packed, account)
	}
	return packed, nil
}

// adminSuspendUser suspends an account.
//
// The rules are the ones of the upstream admin/suspend-user endpoint: every
// moderator may call it, and an account of a moderator may not be suspended.
func adminSuspendUser(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	account, err := users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	moderator, err := users.IsModerator(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if moderator {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	if err := users.Suspend(ctx, account); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "suspend", map[string]any{
		"userId":       account.ID,
		"userUsername": account.Username,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminUnsuspendUser takes the suspension of an account away.
//
// The rules are the ones of the upstream admin/unsuspend-user endpoint.
func adminUnsuspendUser(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	account, err := users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	if err := users.Unsuspend(ctx, account); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "unsuspend", map[string]any{
		"userId":       account.ID,
		"userUsername": account.Username,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminUpdateUserNote writes the note of the moderators about an account.
//
// The rules are the ones of the upstream admin/update-user-note endpoint.
func adminUpdateUserNote(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	text, err := requiredStringParam(req.Params, "text")
	if err != nil {
		return nil, err
	}

	users := req.Deps.Users

	account, err := users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		// The upstream backend throws an error that its web framework answers
		// with an internal error.
		return nil, apierr.NewInternalError()
	}

	profile, err := users.Profile(ctx, account.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apierr.NewInternalError()
	}

	before := profile.ModerationNote

	if err := users.SetModerationNote(ctx, account.ID, text); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateUserNote", map[string]any{
		"userId":       account.ID,
		"userUsername": account.Username,
		"before":       before,
		"after":        text,
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminUserListParams holds the parameters of the list of the accounts of the
// instance.
type adminUserListParams struct {
	// limit is the number of accounts the list holds.
	limit int
	// offset is the number of accounts the list leaves out.
	offset int
	// sort orders the list.
	sort string
	// state keeps only the accounts of that state.
	state string
	// username keeps only the accounts whose name begins with it.
	username *string
	// origin keeps only the accounts of this instance, or only the accounts
	// of the other instances.
	origin string
	// hostname keeps only the accounts of that instance.
	hostname *string
}

// readAdminUserListParams reads the parameters of the list of the accounts of
// the instance.
//
// The rules are the ones of the upstream param definition of the
// admin/show-users endpoint.
func readAdminUserListParams(req *api.Request) (adminUserListParams, error) {
	out := adminUserListParams{limit: 10, state: "all"}

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.limit = int(limit)
	}

	if raw, present := req.Params["offset"]; present {
		offset, ok := raw.(float64)
		if !ok || offset < 0 {
			return out, apierr.NewInvalidParam()
		}
		out.offset = int(offset)
	}

	if raw, present := req.Params["sort"]; present {
		sort, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		switch sort {
		case "+follower", "-follower", "+createdAt", "-createdAt",
			"+updatedAt", "-updatedAt", "+lastActiveDate", "-lastActiveDate":
			out.sort = sort
		default:
			return out, apierr.NewInvalidParam()
		}
	}

	if raw, present := req.Params["state"]; present {
		state, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		switch state {
		case "all", "alive", "available", "admin", "moderator", "adminOrModerator", "suspended":
			out.state = state
		default:
			return out, apierr.NewInvalidParam()
		}
	}

	username, err := nullableStringParam(req.Params, "username")
	if err != nil {
		return out, err
	}
	out.username = username

	if raw, present := req.Params["origin"]; present {
		origin, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		switch origin {
		case "combined", "local", "remote":
			out.origin = origin
		default:
			return out, apierr.NewInvalidParam()
		}
	}

	hostname, err := nullableStringParam(req.Params, "hostname")
	if err != nil {
		return out, err
	}
	out.hostname = hostname

	return out, nil
}

// isApplicationCaller reports whether the caller used a token of an
// application instead of a native token.
func isApplicationCaller(req *api.Request) bool {
	return req.User != nil && req.User.IsApplication
}

// callerOfTheMachine reports whether the address of the caller names the
// machine the instance runs on.
//
// The address is the one the instance believes the caller holds, which the
// chain of the proxies the configuration believes holds: a caller of the
// machine that is behind a proxy of the machine holds the loopback address
// the proxy read, and a caller of the network holds the address it came from.
// The address names the host alone once the chain of the proxies resolved it,
// and it names the port of the connection when the connection is read raw, so
// both shapes are read.
func callerOfTheMachine(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		// The address holds no port, or it holds no address at all.
		host = address
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// textOf renders the value of a parameter as a text.
func textOf(value any) string {
	text, _ := value.(string)
	return text
}

// policyAllowsPublicNote reports whether the policies of an account let it
// write a note that everybody may see.
func policyAllowsPublicNote(policies map[string]any) bool {
	allowed, _ := policies["canPublicNote"].(bool)
	return allowed
}
