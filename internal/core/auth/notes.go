/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package auth

import "context"

// PermissionReadAllNotes lets an application token read notes that are limited
// to followers or to named accounts, including the notes of its own account.
const PermissionReadAllNotes = "read:all-notes"

type privateNotesRestrictionKey struct{}

// WithPrivateNotesRestriction marks whether the context belongs to an
// application token that may not read private notes.
func WithPrivateNotesRestriction(ctx context.Context, restricted bool) context.Context {
	return context.WithValue(ctx, privateNotesRestrictionKey{}, restricted)
}

// PrivateNotesRestricted reports whether the caller may not read notes that
// are limited to followers or to named accounts.
func PrivateNotesRestricted(ctx context.Context) bool {
	restricted, _ := ctx.Value(privateNotesRestrictionKey{}).(bool)
	return restricted
}
