/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerAdminReports adds the endpoints of the reports of abuse, and the log of the moderation.
//
// The endpoints are registered by the subject they are about rather than by
// the tag the documentation groups them with, because the tag is a label of
// the client and the subject is what a reader of the file is looking for.
func registerAdminReports(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "admin/abuse-report/notification-recipient/create",
		Tags:              []string{"admin", "abuse-report", "notification-recipient"},
		AppPermission:     "write:admin:abuse-report:notification-recipient",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Make a recipient of the notifications of the reports of the abuse.",
		Handler:           adminAbuseReportNotificationRecipientCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/abuse-report/notification-recipient/list",
		Tags:              []string{"admin", "abuse-report", "notification-recipient"},
		AppPermission:     "read:admin:abuse-report:notification-recipient",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "List the recipients of the notifications of the reports of the abuse.",
		Handler:           adminAbuseReportNotificationRecipientList,
	})
	r.Register(api.Spec{
		Name:              "admin/abuse-report/notification-recipient/show",
		Tags:              []string{"admin", "abuse-report", "notification-recipient"},
		AppPermission:     "read:admin:abuse-report:notification-recipient",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Show one recipient of the notifications of the reports of the abuse.",
		Handler:           adminAbuseReportNotificationRecipientShow,
	})
	r.Register(api.Spec{
		Name:              "admin/abuse-report/notification-recipient/update",
		Tags:              []string{"admin", "abuse-report", "notification-recipient"},
		AppPermission:     "write:admin:abuse-report:notification-recipient",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Change a recipient of the notifications of the reports of the abuse.",
		Handler:           adminAbuseReportNotificationRecipientUpdate,
	})
	r.Register(api.Spec{
		Name:              "admin/abuse-report/notification-recipient/delete",
		Tags:              []string{"admin", "abuse-report", "notification-recipient"},
		AppPermission:     "write:admin:abuse-report:notification-recipient",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Take a recipient of the notifications of the reports of the abuse away.",
		Handler:           adminAbuseReportNotificationRecipientDelete,
	})
}
