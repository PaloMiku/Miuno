/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerInvite adds the endpoints of the invitations of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerInvite(r *api.Registry) {
	r.Register(api.Spec{
		Name:               "invite/create",
		Tags:               []string{"meta"},
		AppPermission:      "write:invite-codes",
		RequireCredential:  true,
		RequiredRolePolicy: "canInvite",
		Description:        "Make an invitation code.",
		Handler:            inviteCreate,
	})

	r.Register(api.Spec{
		Name:               "invite/delete",
		Tags:               []string{"meta"},
		AppPermission:      "write:invite-codes",
		RequireCredential:  true,
		RequiredRolePolicy: "canInvite",
		Description:        "Take an invitation code away.",
		Handler:            inviteDelete,
	})

	r.Register(api.Spec{
		Name:               "invite/limit",
		Tags:               []string{"meta"},
		AppPermission:      "read:invite-codes",
		RequireCredential:  true,
		RequiredRolePolicy: "canInvite",
		Description:        "Tell how many invitation codes the account may still make.",
		Handler:            inviteLimit,
	})

	r.Register(api.Spec{
		Name:               "invite/list",
		Tags:               []string{"meta"},
		AppPermission:      "read:invite-codes",
		RequireCredential:  true,
		RequiredRolePolicy: "canInvite",
		Description:        "Show the invitation codes of the account.",
		Handler:            inviteList,
	})
}
