/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import "github.com/PaloMiku/miuno/internal/server/api"

// registerAdminContent adds the endpoints of the content of the instance: the emojis, the announcements, the decorations, the ads, the promos, the invites, the captcha and the drive.
//
// The endpoints are registered by the subject they are about rather than by
// the tag the documentation groups them with, because the tag is a label of
// the client and the subject is what a reader of the file is looking for.
func registerAdminContent(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "admin/roles/list",
		Tags:              []string{"admin", "role"},
		AppPermission:     "read:admin:roles",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the roles of the instance.",
		Handler:           adminRolesList,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/show",
		Tags:              []string{"admin", "role"},
		AppPermission:     "read:admin:roles",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show a role of the instance.",
		Handler:           adminRolesShow,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/users",
		Tags:              []string{"admin", "role", "users"},
		AppPermission:     "read:admin:roles",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show the accounts that hold a role.",
		Handler:           adminRolesUsers,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/create",
		Tags:              []string{"admin", "role"},
		AppPermission:     "write:admin:roles",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Create a role.",
		Handler:           adminRolesCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/update",
		Tags:              []string{"admin", "role"},
		AppPermission:     "write:admin:roles",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Update a role.",
		Handler:           adminRolesUpdate,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/delete",
		Tags:              []string{"admin", "role"},
		AppPermission:     "write:admin:roles",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Delete a role.",
		Handler:           adminRolesDelete,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/assign",
		Tags:              []string{"admin", "role"},
		AppPermission:     "write:admin:roles",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Assign a role to a user.",
		Handler:           adminRolesAssign,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/unassign",
		Tags:              []string{"admin", "role"},
		AppPermission:     "write:admin:roles",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Unassign a role from a user.",
		Handler:           adminRolesUnassign,
	})
	r.Register(api.Spec{
		Name:              "admin/roles/update-default-policies",
		Tags:              []string{"admin", "role"},
		AppPermission:     "write:admin:roles",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Update the default policies of the instance.",
		Handler:           adminRolesUpdateDefaultPolicies,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/list",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "read:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "List the custom emojis of the instance.",
		Handler:            adminEmojiList,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/add",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Add a custom emoji.",
		Handler:            adminEmojiAdd,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/update",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Update a custom emoji.",
		Handler:            adminEmojiUpdate,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/delete",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Delete a custom emoji.",
		Handler:            adminEmojiDelete,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/delete-bulk",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Delete custom emojis in bulk.",
		Handler:            adminEmojiDeleteBulk,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/copy",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Copy a custom emoji.",
		Handler:            adminEmojiCopy,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/add-aliases-bulk",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Add aliases to custom emojis in bulk.",
		Handler:            adminEmojiAddAliasesBulk,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/set-aliases-bulk",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Set the aliases of custom emojis in bulk.",
		Handler:            adminEmojiSetAliasesBulk,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/remove-aliases-bulk",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Remove aliases from custom emojis in bulk.",
		Handler:            adminEmojiRemoveAliasesBulk,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/set-category-bulk",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Set the category of custom emojis in bulk.",
		Handler:            adminEmojiSetCategoryBulk,
	})
	r.Register(api.Spec{
		Name:               "admin/emoji/set-license-bulk",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "write:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Set the license of custom emojis in bulk.",
		Handler:            adminEmojiSetLicenseBulk,
	})
	r.Register(api.Spec{
		Name:              "admin/emoji/import-zip",
		Tags:              []string{"admin", "emoji"},
		RequireCredential: true,
		RequireAdmin:      true,
		Secure:            true,
		Description:       "Import custom emojis from a zip archive.",
		Handler:           adminEmojiImportZip,
	})
	r.Register(api.Spec{
		Name:              "admin/announcements/create",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:announcements",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Make an announcement.",
		Handler:           adminAnnouncementsCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/announcements/list",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:announcements",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the announcements of the instance.",
		Handler:           adminAnnouncementsList,
	})
	r.Register(api.Spec{
		Name:              "admin/announcements/update",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:announcements",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Update an announcement.",
		Handler:           adminAnnouncementsUpdate,
	})
	r.Register(api.Spec{
		Name:              "admin/announcements/delete",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:announcements",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Delete an announcement.",
		Handler:           adminAnnouncementsDelete,
	})
	r.Register(api.Spec{
		Name:               "admin/avatar-decorations/create",
		Tags:               []string{"admin"},
		AppPermission:      "write:admin:avatar-decorations",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageAvatarDecorations",
		Description:        "Make a decoration of the avatars.",
		Handler:            adminAvatarDecorationsCreate,
	})
	r.Register(api.Spec{
		Name:               "admin/avatar-decorations/list",
		Tags:               []string{"admin"},
		AppPermission:      "read:admin:avatar-decorations",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageAvatarDecorations",
		Description:        "List the decorations of the avatars.",
		Handler:            adminAvatarDecorationsList,
	})
	r.Register(api.Spec{
		Name:               "admin/avatar-decorations/update",
		Tags:               []string{"admin"},
		AppPermission:      "write:admin:avatar-decorations",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageAvatarDecorations",
		Description:        "Update a decoration of the avatars.",
		Handler:            adminAvatarDecorationsUpdate,
	})
	r.Register(api.Spec{
		Name:               "admin/avatar-decorations/delete",
		Tags:               []string{"admin"},
		AppPermission:      "write:admin:avatar-decorations",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageAvatarDecorations",
		Description:        "Delete a decoration of the avatars.",
		Handler:            adminAvatarDecorationsDelete,
	})
	r.Register(api.Spec{
		Name:              "admin/ad/create",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:ad",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Make an advertisement.",
		Handler:           adminAdCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/ad/list",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:ad",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the advertisements of the instance.",
		Handler:           adminAdList,
	})
	r.Register(api.Spec{
		Name:              "admin/ad/update",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:ad",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Update an advertisement.",
		Handler:           adminAdUpdate,
	})
	r.Register(api.Spec{
		Name:              "admin/ad/delete",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:ad",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Delete an advertisement.",
		Handler:           adminAdDelete,
	})
	r.Register(api.Spec{
		Name:              "admin/promo/create",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:promo",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Promote a note.",
		Handler:           adminPromoCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/invite/create",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:invite-codes",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Make invitation codes.",
		Handler:           adminInviteCreate,
	})
	r.Register(api.Spec{
		Name:              "admin/invite/list",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:invite-codes",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the invitation codes of the instance.",
		Handler:           adminInviteList,
	})
	r.Register(api.Spec{
		Name:              "admin/captcha/current",
		Tags:              []string{"admin", "captcha"},
		AppPermission:     "read:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Show the settings of the captcha of the instance.",
		Handler:           adminCaptchaCurrent,
	})
	r.Register(api.Spec{
		Name:              "admin/captcha/save",
		Tags:              []string{"admin", "captcha"},
		AppPermission:     "write:admin:meta",
		RequireCredential: true,
		RequireAdmin:      true,
		Description:       "Change the settings of the captcha of the instance.",
		Handler:           adminCaptchaSave,
	})
	r.Register(api.Spec{
		Name:              "admin/drive/cleanup",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:drive",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Throw the files that no account owns away.",
		Handler:           adminDriveCleanup,
	})
	r.Register(api.Spec{
		Name:              "admin/drive/files",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:drive",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "List the files of the drive of the whole instance.",
		Handler:           adminDriveFiles,
	})
	r.Register(api.Spec{
		Name:              "admin/drive/show-file",
		Tags:              []string{"admin"},
		AppPermission:     "read:admin:drive",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Show one file of the drive of the whole instance.",
		Handler:           adminDriveShowFile,
	})
	r.Register(api.Spec{
		Name:              "admin/drive/clean-remote-files",
		Tags:              []string{"admin"},
		AppPermission:     "write:admin:drive",
		RequireCredential: true,
		RequireModerator:  true,
		Description:       "Take the files of the accounts of the other instances away.",
		Handler:           adminDriveCleanRemoteFiles,
	})

	// The administration of the custom emojis of the other instances.
	// The queues of the federation.
	r.Register(api.Spec{
		Name:               "admin/emoji/list-remote",
		Tags:               []string{"admin", "emoji"},
		AppPermission:      "read:admin:emoji",
		RequireCredential:  true,
		RequiredRolePolicy: "canManageCustomEmojis",
		Description:        "Show the custom emojis of the other instances.",
		Handler:            adminEmojiListRemote,
	})
}
