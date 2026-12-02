/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/abuse"
	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the reports of the abuse of
// the administration.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
const (
	errIDAbuseNoSuchReportResolve = "ac3794dd-2ce4-d878-e546-73c60c06b398"
	errIDAbuseNoSuchReportUpdate  = "15f51cf5-46d1-4b1d-a618-b35bcbed0662"
	errIDAbuseNoSuchRecipient     = "013de6a8-f757-04cb-4d73-cc2a7e3368e4"
	errIDAbuseCorrelationEmail    = "348bb8ae-575a-6fe9-4327-5811999def8f"
	errIDAbuseCorrelationWebhook  = "b0c15051-de2d-29ef-260c-9585cddd701a"
	errIDAbuseEmailAddressNotSet  = "7cc1d85e-2f58-fc31-b644-3de8d0d3421f"
)

// adminAbuseUserReports lists the reports of the abuse of an account.
//
// The rules are the ones of the upstream admin/abuse-user-reports endpoint: the
// list holds the reports that the caller asks for, in the order of the
// pagination.
func adminAbuseUserReports(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	opts, err := readAbuseReportListParams(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	reports, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	packed, err := service.PackMany(ctx, reports)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(packed))
	for _, report := range packed {
		out = append(out, report)
	}
	return out, nil
}

// adminResolveAbuseUserReport resolves a report of the abuse of an account.
//
// The rules are the ones of the upstream admin/resolve-abuse-user-report
// endpoint: the report is assigned to the moderator that resolved it, and the
// webhooks of the system that listen to it are told about it.
func adminResolveAbuseUserReport(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	reportID, err := requiredIDParam(req.Params, "reportId")
	if err != nil {
		return nil, err
	}

	resolvedAs, err := readAbuseResolvedAsParam(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	before, err := service.FindByID(ctx, reportID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, &apierr.APIError{
			Message:        "No such abuse report.",
			Code:           "NO_SUCH_ABUSE_REPORT",
			ID:             errIDAbuseNoSuchReportResolve,
			Kind:           apierr.KindServer,
			HTTPStatusCode: http.StatusNotFound,
		}
	}

	after, err := service.Resolve(ctx, reportID, me.ID, resolvedAs)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "resolveAbuseReport", map[string]any{
		"reportId":   reportID,
		"report":     abuseReportEntity(before),
		"resolvedAs": resolvedAs,
	}); err != nil {
		return nil, err
	}

	// The upstream backend tells the webhooks of the system about the report.
	if err := service.Notify(ctx, []sqlc.AbuseUserReport{*after}, "abuseReportResolved"); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminUpdateAbuseUserReport writes the note of the moderator about a report of
// the abuse of an account.
//
// The rules are the ones of the upstream admin/update-abuse-user-report endpoint:
// a note that was not sent leaves the note of the report alone.
func adminUpdateAbuseUserReport(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	reportID, err := requiredIDParam(req.Params, "reportId")
	if err != nil {
		return nil, err
	}

	note, err := readAbuseModerationNoteParam(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	before, err := service.FindByID(ctx, reportID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, &apierr.APIError{
			Message:        "No such abuse report.",
			Code:           "NO_SUCH_ABUSE_REPORT",
			ID:             errIDAbuseNoSuchReportUpdate,
			Kind:           apierr.KindServer,
			HTTPStatusCode: http.StatusNotFound,
		}
	}

	if err := service.UpdateModerationNote(ctx, reportID, note); err != nil {
		return nil, err
	}

	// The upstream backend records the action only when the note changed.
	if note != nil && before.ModerationNote != *note {
		if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateAbuseReportNote", map[string]any{
			"reportId": reportID,
			"report":   abuseReportEntity(before),
			"before":   before.ModerationNote,
			"after":    *note,
		}); err != nil {
			return nil, err
		}
	}

	return nil, nil
}

// adminAbuseReportNotificationRecipientCreate makes a recipient of the
// notifications of the reports of the abuse.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient/create endpoint: only a moderator
// may call it, and only the token of the instance itself.
func adminAbuseReportNotificationRecipientCreate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := readAbuseRecipientParams(req)
	if err != nil {
		return nil, err
	}

	if err := checkAbuseRecipient(ctx, req, opts); err != nil {
		return nil, err
	}

	// The upstream backend keeps only the one of the two that the method names.
	opts = abuseRecipientOfMethod(opts)

	service := req.Deps.Abuses

	created, err := service.CreateRecipient(ctx, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "createAbuseReportNotificationRecipient", map[string]any{
		"recipientId": created.ID,
		"recipient":   abuseRecipientEntity(created),
	}); err != nil {
		return nil, err
	}

	return service.PackRecipient(ctx, created)
}

// adminAbuseReportNotificationRecipientList lists the recipients of the
// notifications of the reports of the abuse.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient/list endpoint: the list holds the
// recipients that are told by the way the caller asks for.
func adminAbuseReportNotificationRecipientList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	method, err := readAbuseRecipientMethodsParam(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	recipients, err := service.ListRecipients(ctx, abuse.RecipientListOptions{Method: method})
	if err != nil {
		return nil, err
	}

	out := []any{}
	for i := range recipients {
		packed, err := service.PackRecipient(ctx, &recipients[i])
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// adminAbuseReportNotificationRecipientShow shows one recipient of the
// notifications of the reports of the abuse.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient/show endpoint: a recipient that is
// not there is refused with an error of the apierr.
func adminAbuseReportNotificationRecipientShow(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	recipientID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	recipients, err := service.ListRecipients(ctx, abuse.RecipientListOptions{
		IDs: []string{recipientID},
	})
	if err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return nil, &apierr.APIError{
			Message:        "No such recipient.",
			Code:           "NO_SUCH_RECIPIENT",
			ID:             errIDAbuseNoSuchRecipient,
			Kind:           apierr.KindServer,
			HTTPStatusCode: http.StatusNotFound,
		}
	}

	return service.PackRecipient(ctx, &recipients[0])
}

// adminAbuseReportNotificationRecipientUpdate changes a recipient of the
// notifications of the reports of the abuse.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient/update endpoint: every property of
// the recipient is written.
func adminAbuseReportNotificationRecipientUpdate(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	recipientID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	opts, err := readAbuseRecipientParams(req)
	if err != nil {
		return nil, err
	}

	if err := checkAbuseRecipient(ctx, req, opts); err != nil {
		return nil, err
	}

	// The upstream backend keeps only the one of the two that the method names.
	opts = abuseRecipientOfMethod(opts)

	service := req.Deps.Abuses

	before, err := service.FindRecipientByID(ctx, recipientID)
	if err != nil {
		return nil, err
	}
	if before == nil {
		// The upstream backend looks the recipient up with a method that fails
		// when there is none, so the failure is one of the apierr.
		return nil, apierr.NewInternalError()
	}

	after, err := service.UpdateRecipient(ctx, recipientID, opts)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "updateAbuseReportNotificationRecipient", map[string]any{
		"recipientId": recipientID,
		"before":      abuseRecipientEntity(before),
		"after":       abuseRecipientEntity(after),
	}); err != nil {
		return nil, err
	}

	return service.PackRecipient(ctx, after)
}

// adminAbuseReportNotificationRecipientDelete takes a recipient of the
// notifications of the reports of the abuse away.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient/delete endpoint.
func adminAbuseReportNotificationRecipientDelete(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	recipientID, err := requiredIDParam(req.Params, "id")
	if err != nil {
		return nil, err
	}

	service := req.Deps.Abuses

	recipient, err := service.DeleteRecipient(ctx, recipientID)
	if err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	//
	// The upstream backend writes the list of the recipients by mistake, so the
	// port writes the recipient itself.
	if err := moderationlog.New(req.Deps.Queries).Log(ctx, me.ID, "deleteAbuseReportNotificationRecipient", map[string]any{
		"recipientId": recipientID,
		"recipient":   abuseRecipientEntity(recipient),
	}); err != nil {
		return nil, err
	}

	return nil, nil
}

// abuseReportEntity renders a report of the abuse in the shape of the upstream
// entity, the way the log of the moderators holds it.
//
// The federated columns of the upstream entity are left out, because the port
// has no other instance.
func abuseReportEntity(report *sqlc.AbuseUserReport) map[string]any {
	if report == nil {
		return nil
	}

	return map[string]any{
		"id":             report.ID,
		"targetUserId":   report.TargetUserID,
		"reporterId":     report.ReporterID,
		"assigneeId":     report.AssigneeID,
		"resolved":       report.Resolved,
		"forwarded":      report.Forwarded,
		"comment":        report.Comment,
		"moderationNote": report.ModerationNote,
		"resolvedAs":     report.ResolvedAs,
	}
}

// abuseRecipientEntity renders a recipient of the notifications of the reports
// of the abuse in the shape of the upstream entity, the way the log of the
// moderators holds it.
func abuseRecipientEntity(recipient *sqlc.AbuseReportNotificationRecipient) map[string]any {
	if recipient == nil {
		return nil
	}

	return map[string]any{
		"id":              recipient.ID,
		"isActive":        recipient.IsActive,
		"updatedAt":       isoTime(sqlc.Moment(recipient.UpdatedAt)),
		"name":            recipient.Name,
		"method":          recipient.Method,
		"userId":          recipient.UserID,
		"systemWebhookId": recipient.SystemWebhookID,
	}
}

// abuseRecipientOfMethod keeps only the one of the two identifiers of a
// recipient of the notifications that its method names.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient endpoints: the recipient of the
// mail is an account and the recipient of the webhook is a webhook of the
// system.
func abuseRecipientOfMethod(opts abuse.RecipientOptions) abuse.RecipientOptions {
	if opts.Method == "email" {
		opts.SystemWebhookID = nil
	} else {
		opts.UserID = nil
	}
	return opts
}

// checkAbuseRecipient checks that a recipient of the notifications of the
// reports of the abuse may be made.
//
// The rules are the ones of the upstream
// admin/abuse-report/notification-recipient endpoints: the recipient of the
// mail has to be an account that holds a mail address that was verified, and
// the recipient of the webhook has to name a webhook of the system.
func checkAbuseRecipient(ctx context.Context, req *api.Request, opts abuse.RecipientOptions) error {
	service := req.Deps.Abuses

	if opts.Method == "email" {
		if opts.UserID == nil {
			return newAdminError("If \"method\" is email, \"userId\" must be set.",
				"CORRELATION_CHECK_EMAIL", errIDAbuseCorrelationEmail)
		}

		found, verified, err := service.RecipientEmail(ctx, *opts.UserID)
		if err != nil {
			return err
		}
		if !found {
			return newAdminError("If \"method\" is email, \"userId\" must be set.",
				"CORRELATION_CHECK_EMAIL", errIDAbuseCorrelationEmail)
		}
		if !verified {
			return newAdminError("Email address is not set.",
				"EMAIL_ADDRESS_NOT_SET", errIDAbuseEmailAddressNotSet)
		}
	}

	if opts.Method == "webhook" && opts.SystemWebhookID == nil {
		return newAdminError("If \"method\" is webhook, \"systemWebhookId\" must be set.",
			"CORRELATION_CHECK_WEBHOOK", errIDAbuseCorrelationWebhook)
	}

	return nil
}

// readAbuseReportListParams reads the parameters of a list of the reports of
// the abuse of an account.
//
// The rules are the ones of the upstream param definition of the
// admin/abuse-user-reports endpoint.
func readAbuseReportListParams(req *api.Request) (abuse.ListOptions, error) {
	out := abuse.ListOptions{Limit: 10}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return out, err
	}
	out.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return out, err
	}
	out.UntilID = untilID

	sinceDate, err := dateParam(req.Params, "sinceDate")
	if err != nil {
		return out, err
	}
	out.SinceDate = sinceDate

	untilDate, err := dateParam(req.Params, "untilDate")
	if err != nil {
		return out, err
	}
	out.UntilDate = untilDate

	// The upstream backend takes any text for the state, and only the states
	// "resolved" and "unresolved" narrow the list down.
	if raw, present := req.Params["state"]; present && raw != nil {
		state, ok := raw.(string)
		if !ok {
			return out, apierr.NewInvalidParam()
		}
		out.State = state
	}

	reporterOrigin, err := readAbuseOriginParam(req, "reporterOrigin")
	if err != nil {
		return out, err
	}
	out.ReporterOrigin = reporterOrigin

	targetUserOrigin, err := readAbuseOriginParam(req, "targetUserOrigin")
	if err != nil {
		return out, err
	}
	out.TargetUserOrigin = targetUserOrigin

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return out, apierr.NewInvalidParam()
		}
		out.Limit = int(limit)
	}

	return out, nil
}

// readAbuseOriginParam reads the origin of the accounts of a list of the
// reports of the abuse.
//
// The rules are the ones of the upstream param definition of the
// admin/abuse-user-reports endpoint.
func readAbuseOriginParam(req *api.Request, name string) (string, error) {
	out := "combined"

	raw, present := req.Params[name]
	if !present {
		return out, nil
	}

	value, ok := raw.(string)
	if !ok {
		return "", apierr.NewInvalidParam()
	}
	switch value {
	case "combined", "local", "remote":
		return value, nil
	}
	return "", apierr.NewInvalidParam()
}

// readAbuseResolvedAsParam reads how a report of the abuse was handled.
//
// The rules are the ones of the upstream param definition of the
// admin/resolve-abuse-user-report endpoint: a report that was not handled in a
// way holds nothing.
func readAbuseResolvedAsParam(req *api.Request) (*string, error) {
	raw, present := req.Params["resolvedAs"]
	if !present || raw == nil {
		return nil, nil
	}

	value, ok := raw.(string)
	if !ok || (value != "accept" && value != "reject") {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// readAbuseModerationNoteParam reads the note of the moderator about a report
// of the abuse.
//
// The rules are the ones of the upstream param definition of the
// admin/update-abuse-user-report endpoint: a note that was not sent leaves the
// note of the report alone.
func readAbuseModerationNoteParam(req *api.Request) (*string, error) {
	raw, present := req.Params["moderationNote"]
	if !present {
		return nil, nil
	}

	value, ok := raw.(string)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}
	return &value, nil
}

// readAbuseRecipientParams reads the parameters of a recipient of the
// notifications of the reports of the abuse.
//
// The rules are the ones of the upstream param definitions of the
// admin/abuse-report/notification-recipient endpoints.
func readAbuseRecipientParams(req *api.Request) (abuse.RecipientOptions, error) {
	var out abuse.RecipientOptions

	isActive, err := requiredBoolParam(req.Params, "isActive")
	if err != nil {
		return out, err
	}
	out.IsActive = isActive

	name, err := requiredStringParam(req.Params, "name")
	if err != nil {
		return out, err
	}
	if name == "" || len(name) > 255 {
		return out, apierr.NewInvalidParam()
	}
	out.Name = name

	method, err := requiredStringParam(req.Params, "method")
	if err != nil {
		return out, err
	}
	if method != "email" && method != "webhook" {
		return out, apierr.NewInvalidParam()
	}
	out.Method = method

	userID, err := idParam(req.Params, "userId")
	if err != nil {
		return out, err
	}
	out.UserID = userID

	systemWebhookID, err := idParam(req.Params, "systemWebhookId")
	if err != nil {
		return out, err
	}
	out.SystemWebhookID = systemWebhookID

	return out, nil
}

// readAbuseRecipientMethodsParam reads the ways the recipients of the
// notifications of the reports of the abuse are told by.
//
// The rules are the ones of the upstream param definition of the
// admin/abuse-report/notification-recipient/list endpoint.
func readAbuseRecipientMethodsParam(req *api.Request) ([]string, error) {
	raw, present := req.Params["method"]
	if !present || raw == nil {
		return nil, nil
	}

	values, ok := raw.([]any)
	if !ok {
		return nil, apierr.NewInvalidParam()
	}

	out := make([]string, 0, len(values))
	for _, value := range values {
		method, ok := value.(string)
		if !ok || (method != "email" && method != "webhook") {
			return nil, apierr.NewInvalidParam()
		}
		out = append(out, method)
	}
	return out, nil
}
