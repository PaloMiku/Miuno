/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerI adds the endpoints of the account of the caller.
//
// The endpoints of a domain are registered together rather than in the one
// function that registers them all: the registry of the port holds hundreds of
// them,
// and a function of four thousand lines is a function that a merge conflict is
// written in.
func registerI(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "i",
		Tags:              []string{"account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the account of the caller.",
		Handler:           iEndpoint,
	})

	r.Register(api.Spec{
		Name:              "i/registry/get",
		Tags:              []string{"account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show one item of the registry.",
		Handler:           registryGet,
	})

	r.Register(api.Spec{
		Name:              "i/registry/get-all",
		Tags:              []string{"account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show every item of a scope of the registry.",
		Handler:           registryGetAll,
	})

	r.Register(api.Spec{
		Name:              "i/registry/get-detail",
		Tags:              []string{"account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show one item of the registry and when it was written.",
		Handler:           registryGetDetail,
	})

	r.Register(api.Spec{
		Name:              "i/registry/keys",
		Tags:              []string{"account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the keys of every item of a scope of the registry.",
		Handler:           registryKeys,
	})

	r.Register(api.Spec{
		Name:              "i/registry/keys-with-type",
		Tags:              []string{"account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show the keys of a scope of the registry and the kind of their values.",
		Handler:           registryKeysWithType,
	})

	r.Register(api.Spec{
		Name:              "i/registry/remove",
		Tags:              []string{"account"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Delete one item of the registry.",
		Handler:           registryRemove,
	})

	r.Register(api.Spec{
		Name:              "i/registry/scopes-with-domain",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show the scopes of the registry of the caller.",
		Handler:           registryScopesWithDomain,
	})

	r.Register(api.Spec{
		Name:              "i/registry/set",
		Tags:              []string{"account"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Write one item of the registry.",
		Handler:           registrySet,
	})

	r.Register(api.Spec{
		Name:              "i/update",
		Tags:              []string{"account"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 20},
		Description:       "Change the profile of the caller.",
		Handler:           iUpdate,
	})

	r.Register(api.Spec{
		Name:              "i/pin",
		Tags:              []string{"account", "notes"},
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Pin a note of the caller.",
		Handler:           iPin,
	})

	r.Register(api.Spec{
		Name:              "i/unpin",
		Tags:              []string{"account", "notes"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Take the pin of a note of the caller back.",
		Handler:           iUnpin,
	})

	r.Register(api.Spec{
		Name:              "i/notifications",
		Tags:              []string{"account", "notifications"},
		AppPermission:     "read:notifications",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: 30 * time.Second, Max: 30},
		Description:       "List of the notifications of the account.",
		Handler:           iNotifications,
	})

	r.Register(api.Spec{
		Name:              "i/notifications-grouped",
		Tags:              []string{"account", "notifications"},
		AppPermission:     "read:notifications",
		RequireCredential: true,
		Limit:             &api.Limit{Duration: 30 * time.Second, Max: 30},
		Description:       "List of the notifications of the account, with the reactions and the renotes of a note gathered.",
		Handler:           iNotificationsGrouped,
	})

	r.Register(api.Spec{
		Name:              "i/favorites",
		Tags:              []string{"account", "notes", "favorites"},
		AppPermission:     "read:favorites",
		RequireCredential: true,
		Description:       "List of the notes the account marked as favorites.",
		Handler:           iFavorites,
	})

	r.Register(api.Spec{
		Name:              "i/export-blocking",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 1},
		Description:       "Export the blocked accounts of the caller.",
		Handler:           iExportBlocking,
	})

	r.Register(api.Spec{
		Name:              "i/export-clips",
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: 24 * time.Hour, Max: 1},
		Description:       "Export the clips of the caller.",
		Handler:           iExportClips,
	})

	r.Register(api.Spec{
		Name:              "i/export-favorites",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: 24 * time.Hour, Max: 1},
		Description:       "Export the favorites of the caller.",
		Handler:           iExportFavorites,
	})

	r.Register(api.Spec{
		Name:              "i/export-following",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 1},
		Description:       "Export the accounts the caller follows.",
		Handler:           iExportFollowing,
	})

	r.Register(api.Spec{
		Name:              "i/export-mute",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 1},
		Description:       "Export the muted accounts of the caller.",
		Handler:           iExportMute,
	})

	r.Register(api.Spec{
		Name:              "i/export-notes",
		Tags:              []string{"account", "notes"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: 24 * time.Hour, Max: 1},
		Description:       "Export the notes of the caller.",
		Handler:           iExportNotes,
	})

	r.Register(api.Spec{
		Name:              "i/export-user-lists",
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 1},
		Description:       "Export the lists of accounts of the caller.",
		Handler:           iExportUserLists,
	})

	r.Register(api.Spec{
		Name:               "i/import-blocking",
		Tags:               []string{"account"},
		RequireCredential:  true,
		ProhibitMoved:      true,
		RequiredRolePolicy: "canImportBlocking",
		Secure:             true,
		Limit:              &api.Limit{Duration: time.Hour, Max: 1},
		Description:        "Import the blocked accounts of a file of the drive.",
		Handler:            iImportBlocking,
	})

	r.Register(api.Spec{
		Name:               "i/import-following",
		Tags:               []string{"account"},
		RequireCredential:  true,
		ProhibitMoved:      true,
		RequiredRolePolicy: "canImportFollowing",
		Secure:             true,
		Limit:              &api.Limit{Duration: time.Hour, Max: 1},
		Description:        "Import the accounts the caller follows out of a file of the drive.",
		Handler:            iImportFollowing,
	})

	r.Register(api.Spec{
		Name:               "i/import-muting",
		Tags:               []string{"account"},
		RequireCredential:  true,
		ProhibitMoved:      true,
		RequiredRolePolicy: "canImportMuting",
		Secure:             true,
		Limit:              &api.Limit{Duration: time.Hour, Max: 1},
		Description:        "Import the muted accounts of a file of the drive.",
		Handler:            iImportMuting,
	})

	r.Register(api.Spec{
		Name:               "i/import-user-lists",
		RequireCredential:  true,
		ProhibitMoved:      true,
		RequiredRolePolicy: "canImportUserLists",
		Secure:             true,
		Limit:              &api.Limit{Duration: time.Hour, Max: 1},
		Description:        "Import the lists of accounts of a file of the drive.",
		Handler:            iImportUserLists,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/done",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Finish the setup of the second factor of the account.",
		Handler:           i2FADone,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/key-done",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Finish the setup of a security key of the account.",
		Handler:           i2FAKeyDone,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/password-less",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Turn the sign in without a password on and off.",
		Handler:           i2FAPasswordLess,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/register",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Start the setup of the second factor of the account.",
		Handler:           i2FARegister,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/register-key",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Start the setup of a security key of the account.",
		Handler:           i2FARegisterKey,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/remove-key",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Take a security key of the account away.",
		Handler:           i2FARemoveKey,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/unregister",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Take the second factor of the account away.",
		Handler:           i2FAUnregister,
	})

	r.Register(api.Spec{
		Name:              "i/2fa/update-key",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Rename a security key of the account.",
		Handler:           i2FAUpdateKey,
	})

	r.Register(api.Spec{
		Name:              "i/change-password",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Change the password of the account.",
		Handler:           iChangePassword,
	})

	r.Register(api.Spec{
		Name:              "i/update-email",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 3},
		Description:       "Change the address of the mail of the account.",
		Handler:           iUpdateEmail,
	})

	r.Register(api.Spec{
		Name:              "i/signin-history",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show the sign ins of the account.",
		Handler:           iSigninHistory,
	})

	r.Register(api.Spec{
		Name:              "i/regenerate-token",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Draw a new native application token for the account.",
		Handler:           iRegenerateToken,
	})

	r.Register(api.Spec{
		Name:        "i/revoke-token",
		Tags:        []string{"account"},
		Description: "Take an access token of the account away.",
		Handler:     iRevokeToken,
	})

	r.Register(api.Spec{
		Name:              "i/apps",
		Tags:              []string{"account"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show the access tokens of the account.",
		Handler:           iApps,
	})

	r.Register(api.Spec{
		Name:              "i/read-announcement",
		Tags:              []string{"account"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Mark an announcement of the instance as read.",
		Handler:           iReadAnnouncement,
	})

	r.Register(api.Spec{
		Name:              "i/authorized-apps",
		Tags:              []string{"account", "app"},
		RequireCredential: true,
		Secure:            true,
		Description:       "Show the applications the account authorized.",
		Handler:           iAuthorizedApps,
	})

	r.Register(api.Spec{
		Name:              "i/webhooks/create",
		Tags:              []string{"webhooks"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Record a webhook of the account.",
		Handler:           iWebhooksCreate,
	})

	r.Register(api.Spec{
		Name:              "i/webhooks/delete",
		Tags:              []string{"webhooks"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Take a webhook of the account away.",
		Handler:           iWebhooksDelete,
	})

	r.Register(api.Spec{
		Name:              "i/webhooks/list",
		Tags:              []string{"webhooks", "account"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "List the webhooks of the account.",
		Handler:           iWebhooksList,
	})

	r.Register(api.Spec{
		Name:              "i/webhooks/show",
		Tags:              []string{"webhooks"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Description:       "Show a webhook of the account.",
		Handler:           iWebhooksShow,
	})

	r.Register(api.Spec{
		Name:              "i/webhooks/test",
		Tags:              []string{"webhooks"},
		AppPermission:     "read:account",
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: 15 * time.Minute, Max: 60},
		Description:       "Send a test event to a webhook of the account.",
		Handler:           iWebhooksTest,
	})

	r.Register(api.Spec{
		Name:              "i/webhooks/update",
		Tags:              []string{"webhooks"},
		AppPermission:     "write:account",
		RequireCredential: true,
		Description:       "Change a webhook of the account.",
		Handler:           iWebhooksUpdate,
	})

	r.Register(api.Spec{
		Name:              "i/delete-account",
		RequireCredential: true,
		Secure:            true,
		Description:       "Delete the account of the caller.",
		Handler:           iDeleteAccount,
	})

	r.Register(api.Spec{
		Name:              "i/move",
		Tags:              []string{"users"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: 24 * time.Hour, Max: 5},
		Description:       "Move the account of the caller to another account of this instance.",
		Handler:           iMove,
	})

	r.Register(api.Spec{
		Name:              "i/claim-achievement",
		AppPermission:     "write:account",
		RequireCredential: true,
		ProhibitMoved:     true,
		Description:       "Claim an achievement.",
		Handler:           iClaimAchievement,
	})
}
