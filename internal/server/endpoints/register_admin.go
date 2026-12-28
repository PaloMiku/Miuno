/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerAdmin adds the endpoints of the moderation of the instance.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
//
// The moderation is the largest subject of the registry, and it is the one a
// change reaches for most often, so it is registered by the subject under it
// rather than in one function: the accounts and the roles, the content, the
// federation, the reports, and the system. A change to the queue of the
// instance is a diff of the queue, and a reviewer of it does not read the
// emojis of the instance to find it.
func registerAdmin(r *api.Registry) {
	registerAdminAccounts(r)
	registerAdminContent(r)
	registerAdminFederation(r)
	registerAdminReports(r)
	registerAdminSystem(r)
	registerAdminNovels(r)
}
