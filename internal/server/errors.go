/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"net/http"

	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The error model of the API moved into internal/server/apierr, so that the
// endpoints hold no import of the root package of the server for the errors
// they answer with. The names below are the same names, and the packages
// that have not moved yet read them from here.
type (
	APIError = apierr.APIError
)

const (
	KindClient = apierr.KindClient
)

const ()

var (
	NewInternalError             = apierr.NewInternalError
	NewAccessDenied              = apierr.NewAccessDenied
	NewAuthenticationFailed      = apierr.NewAuthenticationFailed
	NewInvalidParam              = apierr.NewInvalidParam
	NewInvalidParamWithReason    = apierr.NewInvalidParamWithReason
	NewRequiredPrivilege         = apierr.NewRequiredPrivilege
	NewAdminRolePermissionDenied = apierr.NewAdminRolePermissionDenied
	NewCredentialRequired        = apierr.NewCredentialRequired
	NewAccountSuspended          = apierr.NewAccountSuspended
	NewAccountMoved              = apierr.NewAccountMoved
	NewRateLimitExceeded         = apierr.NewRateLimitExceeded
	NewPermissionDenied          = apierr.NewPermissionDenied
	NewRolePolicyDenied          = apierr.NewRolePolicyDenied
)

// writeError serialises an error into the upstream error envelope. The
// envelope and the kinds of the errors live in internal/server/apierr, and
// the dispatcher reads them through the names above.
func writeError(w http.ResponseWriter, err error) {
	apierr.Write(w, err)
}
