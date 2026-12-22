/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerAdminSystem adds the endpoints of the queues, the webhooks, the statistics and the settings of the instance.
//
// The endpoints are registered by the subject they are about rather than by
// the tag the documentation groups them with, because the tag is a label of
// the client and the subject is what a reader of the file is looking for.
func registerAdminSystem(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "admin/show-user",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:show-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show an account to the administration.",
		Handler:           adminShowUser,
	})
	r.Register(api.Spec{
		Name:              "admin/show-users",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:show-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the accounts of the instance.",
		Handler:           adminShowUsers,
	})
	r.Register(api.Spec{
		Name:              "admin/suspend-user",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:suspend-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Suspend an account.",
		Handler:           adminSuspendUser,
	})
	r.Register(api.Spec{
		Name:              "admin/unsuspend-user",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:unsuspend-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the suspension of an account away.",
		Handler:           adminUnsuspendUser,
	})
	r.Register(api.Spec{
		Name:              "admin/update-user-note",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:user-note",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Write the note of the moderators about an account.",
		Handler:           adminUpdateUserNote,
	})
	r.Register(api.Spec{
		Name:              "admin/meta",
		Tags:              []string{"admin", "meta"},
		AppPermission:     "read:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Show the settings of the instance.",
		Handler:           adminMeta,
	})
	r.Register(api.Spec{
		Name:              "admin/update-meta",
		Tags:              []string{"admin", "meta"},
		AppPermission:     "write:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Update the settings of the instance.",
		Handler:           adminUpdateMeta,
	})
	r.Register(api.Spec{
		Name:              "admin/performance",
		Tags:              []string{"admin", "performance"},
		AppPermission:     "read:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Show the runtime performance state of the node.",
		Handler:           adminPerformance,
	})
	r.Register(api.Spec{
		Name:              "admin/updater/status",
		Tags:              []string{"admin", "updater"},
		AppPermission:     "read:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Show whether the optional local updater service is available.",
		Handler:           adminUpdaterStatus,
	})
	r.Register(api.Spec{
		Name:              "admin/updater/check",
		Tags:              []string{"admin", "updater"},
		AppPermission:     "write:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Check the selected channel for signed releases. Defaults to the configured channel.",
		Handler:           adminUpdaterCheck,
	})
	r.Register(api.Spec{
		Name:              "admin/updater/releases",
		Tags:              []string{"admin", "updater"},
		AppPermission:     "read:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "List the signed releases verified by the optional local updater service.",
		Handler:           adminUpdaterReleases,
	})
	r.Register(api.Spec{
		Name:              "admin/updater/create-task",
		Tags:              []string{"admin", "updater"},
		AppPermission:     "write:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		Description:       "Request an explicit signed upgrade or rollback of the instance.",
		Handler:           adminUpdaterCreateTask,
	})
	r.Register(api.Spec{
		Name:              "admin/updater/task",
		Tags:              []string{"admin", "updater"},
		AppPermission:     "read:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Show one durable upgrade or rollback task and its audit records.",
		Handler:           adminUpdaterTask,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/jobs",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the jobs of a queue.",
		Handler:           adminQueueJobs,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/queues",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the queues of the instance.",
		Handler:           adminQueueQueues,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/queue-stats",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show one queue of the instance.",
		Handler:           adminQueueQueueStats,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/stats",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show the number of the jobs of the queues.",
		Handler:           adminQueueStats,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/show-job",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show one job of a queue.",
		Handler:           adminQueueShowJob,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/show-job-logs",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show the log of one job of a queue.",
		Handler:           adminQueueShowJobLogs,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/clear",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the jobs of a queue away.",
		Handler:           adminQueueClear,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/pause",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Stop a queue.",
		Handler:           adminQueuePause,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/resume",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Start a queue again.",
		Handler:           adminQueueResume,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/promote-jobs",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Make the jobs of a queue wait no longer.",
		Handler:           adminQueuePromoteJobs,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/retry-job",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Try a job of a queue again.",
		Handler:           adminQueueRetryJob,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/remove-job",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take a job of a queue away.",
		Handler:           adminQueueRemoveJob,
	})

	r.Register(api.Spec{
		Name:              "admin/system-webhook/create",
		Tags:              []string{"admin", "system-webhook"},
		AppPermission:     "write:admin:system-webhook",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Make a webhook of the system.",
		Handler:           adminSystemWebhookCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/system-webhook/list",
		Tags:              []string{"admin", "system-webhook"},
		AppPermission:     "write:admin:system-webhook",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "List the webhooks of the system.",
		Handler:           adminSystemWebhookList,
	})
	r.Register(api.Spec{
		Name:              "admin/system-webhook/show",
		Tags:              []string{"admin", "system-webhook"},
		AppPermission:     "write:admin:system-webhook",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Show one webhook of the system.",
		Handler:           adminSystemWebhookShow,
	})
	r.Register(api.Spec{
		Name:              "admin/system-webhook/update",
		Tags:              []string{"admin", "system-webhook"},
		AppPermission:     "write:admin:system-webhook",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Update a webhook of the system.",
		Handler:           adminSystemWebhookUpdate,
	})
	r.Register(api.Spec{
		Name:              "admin/system-webhook/delete",
		Tags:              []string{"admin", "system-webhook"},
		AppPermission:     "write:admin:system-webhook",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Description:       "Delete a webhook of the system.",
		Handler:           adminSystemWebhookDelete,
	})
	r.Register(api.Spec{
		Name:              "admin/system-webhook/test",
		Tags:              []string{"webhooks"},
		AppPermission:     "read:admin:system-webhook",
		RequireCredential: true,
		RequireModerator:  true,
		Secure:            true,
		Limit: &api.Limit{
			Duration: 15 * time.Minute,
			Max:      60,
		},
		Description: "Send a test event to a webhook of the system.",
		Handler:     adminSystemWebhookTest,
	})
	r.Register(api.Spec{
		Name:              "admin/abuse-user-reports",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:abuse-user-reports",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the reports of the abuse of an account.",
		Handler:           adminAbuseUserReports,
	})
	r.Register(api.Spec{
		Name:              "admin/resolve-abuse-user-report",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:resolve-abuse-user-report",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Resolve a report of the abuse of an account.",
		Handler:           adminResolveAbuseUserReport,
	})
	r.Register(api.Spec{
		Name:              "admin/update-abuse-user-report",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:resolve-abuse-user-report",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Write the note of a moderator about a report of the abuse.",
		Handler:           adminUpdateAbuseUserReport,
	})
	r.Register(api.Spec{
		Name:              "admin/delete-all-files-of-a-user",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:delete-all-files-of-a-user",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Throw the files of an account away.",
		Handler:           adminDeleteAllFilesOfAUser,
	})
	r.Register(api.Spec{
		Name:              "admin/get-index-stats",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:index-stats",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "List the indexes of the database of the instance.",
		Handler:           adminGetIndexStats,
	})
	r.Register(api.Spec{
		Name:              "admin/get-table-stats",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:table-stats",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Tell how many rows the tables of the database hold.",
		Handler:           adminGetTableStats,
	})
	r.Register(api.Spec{
		Name:              "admin/get-user-ips",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:user-ips",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "List the addresses an account called the instance from.",
		Handler:           adminGetUserIPs,
	})
	r.Register(api.Spec{
		Name:              "admin/server-info",
		Tags:              []string{"admin", "meta"},
		AppPermission:     "read:admin:server-info",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Tell the state of the machine the instance runs on.",
		Handler:           adminServerInfo,
	})
	r.Register(api.Spec{
		Name:              "admin/unset-mfa",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:unset-mfa",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Turn the second factor of an account off.",
		Handler:           adminUnsetMFA,
	})
	r.Register(api.Spec{
		Name:              "admin/unset-user-avatar",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:unset-user-avatar",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the avatar of an account away.",
		Handler:           adminUnsetUserAvatar,
	})
	r.Register(api.Spec{
		Name:              "admin/unset-user-banner",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:unset-user-banner",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the banner of an account away.",
		Handler:           adminUnsetUserBanner,
	})
	r.Register(api.Spec{
		Name:              "admin/reset-password",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:reset-password",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Give an account a new password.",
		Handler:           adminResetPassword,
	})
	r.Register(api.Spec{
		Name:              "admin/send-email",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:send-email",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Send a mail.",
		Handler:           adminSendEmail,
	})
	r.Register(api.Spec{
		Name:              "admin/show-moderation-logs",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:show-moderation-log",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "List the actions of the moderators.",
		Handler:           adminShowModerationLogs,
	})
	r.Register(api.Spec{
		Name:              "admin/delete-account",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:delete-account",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Delete an account.",
		Handler:           adminDeleteAccount,
	})
	r.Register(api.Spec{
		Name:              "admin/update-proxy-account",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:account",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Change the description of the account of the proxy.",
		Handler:           adminUpdateProxyAccount,
	})
	r.Register(api.Spec{
		Name:              "export-custom-emojis",
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 1},
		Description:       "Export the custom emojis of the instance.",
		Handler:           exportCustomEmojis,
	})

	// The administration of the federation.
	r.Register(api.Spec{
		Name:              "admin/queue/deliver-delayed",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show the deliveries that wait for their next attempt.",
		Handler:           adminQueueDeliverDelayed,
	})
	r.Register(api.Spec{
		Name:              "admin/queue/inbox-delayed",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:queue",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show the activities that wait for their next attempt.",
		Handler:           adminQueueInboxDelayed,
	})

	// The forwarding of a report of the abuse to the instance of the reported
	// account.
	// The signups that wait for the approval of a moderator.
	r.Register(api.Spec{
		Name:              "admin/forward-abuse-user-report",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:resolve-abuse-user-report",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Send a report of the abuse to the instance of the reported account.",
		Handler:           adminForwardAbuseUserReport,
	})
}
