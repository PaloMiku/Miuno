/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerV2 adds the endpoints of the second version of the endpoints of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerV2(r *api.Registry) {
	r.Register(api.Spec{
		Name:               "v2/admin/emoji/list",
		Tags:               []string{"admin"},
		AppPermission:      "read:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "List the custom emojis of the instance.",
		Handler:            adminEmojiListV2,
	})
}
