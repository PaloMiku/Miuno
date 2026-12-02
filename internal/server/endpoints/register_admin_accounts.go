/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerAdminAccounts adds the endpoints of the accounts, the roles and the signups a moderator lets in.
//
// The endpoints are registered by the subject they are about rather than by
// the tag the documentation groups them with, because the tag is a label of
// the client and the subject is what a reader of the file is looking for.
func registerAdminAccounts(r *api.Registry) {
	r.Register(api.Spec{
		Name:        "admin/accounts/create",
		Tags:        []string{"admin"},
		Description: "Create an account.",
		Handler:     adminAccountsCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/accounts/find-by-email",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:account",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Find an account by its mail address.",
		Handler:           adminAccountsFindByEmail,
	})
	r.Register(api.Spec{
		Name:              "admin/accounts/delete",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:account",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Delete an account.",
		Handler:           adminAccountsDelete,
	})
	r.Register(api.Spec{
		Name:              "admin/signup-approval/list",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:show-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the signups that wait for the approval of a moderator.",
		Handler:           adminSignupApprovalList,
	})
	r.Register(api.Spec{
		Name:              "admin/signup-approval/approve",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:show-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Make the accounts of the given signups that wait.",
		Handler:           adminSignupApprovalApprove,
	})
	r.Register(api.Spec{
		Name:              "admin/signup-approval/reject",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:show-user",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the given signups that wait away.",
		Handler:           adminSignupApprovalReject,
	})
}
