/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerAdminFederation adds the endpoints of the hosts the instance federates with, and the relays it follows.
//
// The endpoints are registered by the subject they are about rather than by
// the tag the documentation groups them with, because the tag is a label of
// the client and the subject is what a reader of the file is looking for.
func registerAdminFederation(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "admin/federation/delete-all-files",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:federation",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the files of the accounts of an instance away.",
		Handler:           adminFederationDeleteAllFiles,
	})
	r.Register(api.Spec{
		Name:              "admin/federation/refresh-remote-instance-metadata",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:federation",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Read the metadata of an instance again.",
		Handler:           adminFederationRefreshRemoteInstanceMetadata,
	})
	r.Register(api.Spec{
		Name:              "admin/federation/remove-all-following",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:federation",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the follows of the accounts of an instance away.",
		Handler:           adminFederationRemoveAllFollowing,
	})
	r.Register(api.Spec{
		Name:              "admin/federation/update-instance",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:federation",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Change the state of an instance of the federation.",
		Handler:           adminFederationUpdateInstance,
	})

	// The hosts whose worker of the delivery saw the answer of the gone.
	r.Register(api.Spec{
		Name:              "admin/federation/list-gone-suspended",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:federation",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the instances the deliveries stopped reaching, because their inbox answered with the gone.",
		Handler:           adminFederationListGoneSuspended,
	})
	r.Register(api.Spec{
		Name:              "admin/federation/unsuspend-gone",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:federation",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the suspension of the gone away from an instance, so that the deliveries to it are tried again.",
		Handler:           adminFederationUnsuspendGone,
	})

	// The administration of the relays.
	r.Register(api.Spec{
		Name:              "admin/relays/add",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:relays",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Record a relay server of the instance.",
		Handler:           adminRelaysAdd,
	})
	r.Register(api.Spec{
		Name:              "admin/relays/list",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:relays",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show the relay servers of the instance.",
		Handler:           adminRelaysList,
	})
	// The administration of the files of the accounts of the other instances.
	r.Register(api.Spec{
		Name:              "admin/relays/remove",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:relays",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take a relay server of the instance away.",
		Handler:           adminRelaysRemove,
	})
}
