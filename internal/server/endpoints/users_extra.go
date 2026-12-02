/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/users"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the accounts.
//
// Every endpoint of the domain names the errors of its own, so the identifiers
// are told apart by the endpoint they belong to.
const (
	errIDUsersNoSuchUserReplied    = "e6965129-7b2a-40a4-bae2-cd84cd434822"
	errIDUsersNoSuchUserReport     = "1acefcb5-0959-43fd-9685-b48305736cb5"
	errIDUsersCannotReportYourself = "1e13149e-b1e8-43cf-902e-c01dbfcb202f"
	errIDUsersCannotReportTheAdmin = "35e166f5-05fb-4f87-a2d5-adb42676d48f"
)

// usersAchievements shows the achievements of an account.
//
// The rules are the ones of the upstream users/achievements endpoint.
func usersAchievements(ctx context.Context, req *api.Request) (any, error) {
	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Accounts

	achievements, err := service.Achievements(ctx, userID)
	if err != nil {
		return nil, err
	}
	return achievements, nil
}

// usersRecommendation shows the accounts the caller may be interested in.
//
// The rules are the ones of the upstream users/recommendation endpoint.
func usersRecommendation(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit, offset, err := readUsersLimitOffset(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Accounts

	accounts, err := service.Recommendation(ctx, me, limit, offset)
	if err != nil {
		return nil, err
	}

	return req.Deps.Users.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
}

// usersFollowingByBirthday shows the accounts the caller follows whose
// birthday falls in the given range.
//
// The rules are the ones of the upstream users/get-following-users-by-birthday
// endpoint.
func usersFollowingByBirthday(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	limit, offset, err := readUsersLimitOffset(req)
	if err != nil {
		return nil, err
	}

	rng, err := readBirthdayRange(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Accounts

	entries, err := service.FollowingByBirthday(ctx, me, rng, limit, offset)
	if err != nil {
		return nil, err
	}

	accountsService := req.Deps.Users
	accounts := make([]*sqlc.User, 0, len(entries))
	for i := range entries {
		accounts = append(accounts, entries[i].User)
	}

	packed, err := accountsService.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaLite,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(entries))
	for i := range entries {
		out = append(out, map[string]any{
			"id":       entries[i].ID,
			"birthday": entries[i].Birthday,
			"user":     packed[i],
		})
	}
	return out, nil
}

// usersFrequentlyRepliedUsers shows the accounts an account replies to the
// most.
//
// The rules are the ones of the upstream users/get-frequently-replied-users
// endpoint.
func usersFrequentlyRepliedUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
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

	accountsService := req.Deps.Users
	target, err := accountsService.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newUsersError("No such user.", "NO_SUCH_USER", errIDUsersNoSuchUserReplied)
	}

	service := req.Deps.Accounts

	targets, err := service.FrequentlyRepliedUsers(ctx, target, me, limit)
	if err != nil {
		return nil, err
	}

	accounts := make([]*sqlc.User, 0, len(targets))
	for i := range targets {
		accounts = append(accounts, targets[i].User)
	}

	packed, err := accountsService.PackMany(ctx, accounts, user.PackOptions{
		Schema: user.SchemaDetailed,
		Me:     me,
	})
	if err != nil {
		return nil, err
	}

	out := make([]any, 0, len(targets))
	for i := range targets {
		out = append(out, map[string]any{
			"user":   packed[i],
			"weight": targets[i].Weight,
		})
	}
	return out, nil
}

// usersReportAbuse files a report of an account.
//
// The rules are the ones of the upstream users/report-abuse endpoint.
func usersReportAbuse(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireUser(ctx, req)
	if err != nil {
		return nil, err
	}

	userID, err := requiredIDParam(req.Params, "userId")
	if err != nil {
		return nil, err
	}

	comment, ok := req.Params.String("comment")
	if !ok || len(comment) < 1 || len(comment) > 2048 {
		return nil, apierr.NewInvalidParam()
	}

	accountsService := req.Deps.Users

	target, err := accountsService.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, newUsersError("No such user.", "NO_SUCH_USER", errIDUsersNoSuchUserReport)
	}

	service := req.Deps.Accounts

	report, err := service.ReportAbuse(ctx, me, target, comment)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrCannotReportYourself):
			return nil, newUsersError("Cannot report yourself.", "CANNOT_REPORT_YOURSELF", errIDUsersCannotReportYourself)
		case errors.Is(err, users.ErrCannotReportAdmin):
			return nil, newUsersError("Cannot report the admin.", "CANNOT_REPORT_THE_ADMIN", errIDUsersCannotReportTheAdmin)
		}
		return nil, err
	}

	// The upstream backend tells the webhooks of the system about the report.
	abuseService := req.Deps.Abuses
	if err := abuseService.Notify(ctx, []sqlc.AbuseUserReport{*report}, "abuseReport"); err != nil {
		return nil, err
	}

	// The upstream backend tells the moderators about the report on the
	// channel of the administrators.
	if err := abuseService.NotifyAdminStream(ctx, []sqlc.AbuseUserReport{*report}); err != nil {
		return nil, err
	}

	return nil, nil
}

// readUsersLimitOffset reads the number of items and the number of the items
// the list leaves out.
//
// The rules are the ones of the upstream users/recommendation endpoint and of
// the upstream users/get-following-users-by-birthday endpoint.
func readUsersLimitOffset(req *api.Request) (int, int, error) {
	limit := 10
	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return 0, 0, apierr.NewInvalidParam()
		}
		limit = int(value)
	}

	offset := 0
	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || value < 0 {
			return 0, 0, apierr.NewInvalidParam()
		}
		offset = int(value)
	}

	return limit, offset, nil
}

// readBirthdayRange reads the range of the days of the year.
//
// The rules are the ones of the upstream users/get-following-users-by-birthday
// endpoint: the range holds a day, or a beginning and an end.
func readBirthdayRange(req *api.Request) (users.BirthdayRange, error) {
	var out users.BirthdayRange

	raw, present := req.Params["birthday"]
	if !present {
		return out, apierr.NewInvalidParam()
	}

	value, ok := raw.(map[string]any)
	if !ok {
		return out, apierr.NewInvalidParam()
	}

	read := func(source map[string]any) (users.Birthday, error) {
		var day users.Birthday

		month, ok := source["month"].(float64)
		if !ok || month < 1 || month > 12 {
			return day, apierr.NewInvalidParam()
		}
		date, ok := source["day"].(float64)
		if !ok || date < 1 || date > 31 {
			return day, apierr.NewInvalidParam()
		}

		day.Month = int(month)
		day.Day = int(date)
		return day, nil
	}

	if raw, present := value["begin"]; present {
		begin, ok := raw.(map[string]any)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		day, err := read(begin)
		if err != nil {
			return out, err
		}
		out.Begin = &day
	}

	if raw, present := value["end"]; present {
		end, ok := raw.(map[string]any)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		day, err := read(end)
		if err != nil {
			return out, err
		}
		out.End = &day
	}

	if out.Begin == nil && out.End == nil {
		day, err := read(value)
		if err != nil {
			return out, err
		}
		out.Begin = &day
		out.End = &day
		return out, nil
	}

	if out.Begin == nil || out.End == nil {
		return out, apierr.NewInvalidParam()
	}

	return out, nil
}

// newUsersError renders an error of the endpoints of the accounts.
//
// The upstream backend gives every one of them the status of a client error,
// because it names no status of its own.
func newUsersError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// stringListParam reads a list of texts.
//
// A null is read the way a parameter that is not there is read: the schemas of
// the upstream backend declare the list of the words of an antenna as nullable,
// and the client sends the null of a list that it has none of.
func stringListParam(params api.Params, name string) ([]string, error) {
	raw, present := params[name]
	if !present || raw == nil {
		return nil, nil
	}

	items, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := []string{}
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, text)
	}
	return out, nil
}

// requiredBoolParam reads a boolean parameter that the endpoint needs.
func requiredBoolParam(params api.Params, name string) (bool, error) {
	raw, present := params[name]
	if !present {
		return false, apierr.NewInvalidParam()
	}
	value, ok := raw.(bool)
	if !ok {
		return false, apierr.NewInvalidParam()
	}
	return value, nil
}
