/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package apierr

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// ErrorKind classifies an API error the way the upstream backend does.
type ErrorKind string

const (
	// KindClient marks an error caused by the caller.
	KindClient ErrorKind = "client"
	// KindServer marks an internal error.
	KindServer ErrorKind = "server"
	// KindPermission marks a missing permission.
	KindPermission ErrorKind = "permission"
)

// APIError is the error type every endpoint returns.
//
// It mirrors the upstream ApiError class
// (packages/backend/src/server/api/error.ts) field by field, including the
// stable identifier that clients rely on.
type APIError struct {
	// Message is the human readable description of the error.
	Message string
	// Code is the stable machine readable code of the error.
	Code string
	// ID is the stable identifier of the error kind.
	ID string
	// Kind classifies the error.
	Kind ErrorKind
	// HTTPStatusCode is the status code to answer with. Zero means 500.
	HTTPStatusCode int
	// Info carries additional details about the error.
	Info any
}

// Error implements the error interface.
func (e *APIError) Error() string { return e.Message }

// StatusCode returns the HTTP status code the error is answered with.
func (e *APIError) StatusCode() int {
	if e.HTTPStatusCode != 0 {
		return e.HTTPStatusCode
	}
	return http.StatusInternalServerError
}

// errorBody is the JSON body of an error response.
type errorBody struct {
	Message string    `json:"message"`
	Code    string    `json:"code"`
	ID      string    `json:"id"`
	Kind    ErrorKind `json:"kind"`
	Info    any       `json:"info,omitempty"`
}

// errorResponse is the JSON envelope of an error response.
type errorResponse struct {
	Error errorBody `json:"error"`
}

// The upstream error identifiers are part of the public contract: clients
// match on them instead of on the message.
//
// Every identifier below was taken from the upstream source, so that a client
// of the upstream backend reacts the same way to this backend.
const (
	// ErrIDInternal is the identifier of the internal error.
	ErrIDInternal = "5d37dbcb-891e-41ca-a3d6-e690c97775ac"
	// ErrIDNoSuchUser is the identifier of the error of an unknown user.
	ErrIDNoSuchUser = "4362f8dc-731f-4ad8-a694-be5a88922a24"
	// ErrIDNoSuchNote is the identifier of the error of an unknown note.
	ErrIDNoSuchNote = "24fcbfc6-2e37-42b6-8388-c29b3861a08d"
	// ErrIDAccessDenied is the identifier of the access denied error.
	ErrIDAccessDenied = "56f35758-7dd5-468b-8439-5d6fb8ec9b8e"
	// ErrIDAuthentication is the identifier of the authentication error.
	ErrIDAuthentication = "b0a7f5f8-dc2f-4171-b91f-de88ad238e14"
	// ErrIDInvalidParam is the identifier of the invalid parameter error.
	ErrIDInvalidParam = "3d81ceae-475f-4600-b2a8-2bc116157532"
	// ErrIDTooManyUserIds is the identifier of the error for too many userIds.
	ErrIDTooManyUserIds = "3c2b5348-2d79-4fc9-b7fa-0ea4d3325ab3"
	// ErrIDRateLimit is the identifier of the rate limit error.
	ErrIDRateLimit = "d5826d14-3982-4d2e-8011-b9e9f02499ef"
	// ErrIDCredentialRequired is the identifier of the error that reports a
	// missing credential.
	ErrIDCredentialRequired = "1384574d-a912-4b81-8601-c7b1c4085df1"
	// ErrIDSuspended is the identifier of the error that reports a
	// suspended account.
	ErrIDSuspended = "a8c724b3-6e9c-4b46-b1a8-bc3ed6258370"
	// ErrIDMoved is the identifier of the error that reports an account
	// that moved to another instance.
	ErrIDMoved = "56f20ec9-fd06-4fa5-841b-edd6d7d4fa31"
	// ErrIDPermissionDenied is the identifier of the error that reports an
	// application without the needed permission.
	ErrIDPermissionDenied = "1370e5b7-d4eb-4566-bb1d-7748ee6a1838"
	// ErrIDRolePermissionDenied is the identifier of the error that reports
	// a missing role.
	ErrIDRolePermissionDenied = "d33d5333-db36-423d-a8f9-1a2b9549da41"
	// ErrIDAdminRolePermissionDenied is the identifier of the error that
	// reports a missing administrator role.
	ErrIDAdminRolePermissionDenied = "c3d38592-54c0-429d-be96-5636b0431a61"
	// ErrIDUserIsDeleted is the identifier of the error that reports an
	// account that is deleted.
	ErrIDUserIsDeleted = "e5b3b9f0-2b8f-4b9f-9c1f-8c5c1b2e1b1a"
	// ErrIDFileRequired is the identifier of the error that reports a request
	// that carries no file.
	ErrIDFileRequired = "4267801e-70d1-416a-b011-4ee502885d8b"
	// ErrIDRolePolicyDenied is the identifier of the error that reports a
	// policy of the role of the account that does not allow the call.
	ErrIDRolePolicyDenied = "7f86f06f-7e15-4057-8561-f4b6d4ac755a"
	// ErrIDFailedToResolveRemoteUser is the identifier of the error that
	// reports that the account of another instance could not be resolved.
	ErrIDFailedToResolveRemoteUser = "ef7b9be4-9cba-4e6f-ab41-90ed171c7d3c"
	// ErrIDUnavailable is the identifier of the error that reports a feature
	// the instance turned off for the caller.
	//
	// The upstream backend declares no error of its own for it in its `meta`
	// export, so the port answers it with a code of its own.
	ErrIDUnavailable = "0e1e0e3f-6d43-4f0b-9a1e-6f3d1f1a0c55"
	// ErrIDVersionConflict is the identifier of the error that reports a write
	// of an object that changed since the caller read it.
	//
	// The upstream backend has no such error, so the port declares one of its
	// own for the endpoints that check the moment of the read.
	ErrIDVersionConflict = "6a1f7c62-3b0e-4d55-9d31-8c2f9b6d7e10"
)

// NewInternalError returns the upstream internal error.
func NewInternalError() *APIError {
	return &APIError{
		Message:        "Internal error occurred. Please contact us if the error persists.",
		Code:           "INTERNAL_ERROR",
		ID:             ErrIDInternal,
		Kind:           KindServer,
		HTTPStatusCode: http.StatusInternalServerError,
	}
}

// NewNoSuchUser returns the upstream "no such user" error.
func NewNoSuchUser() *APIError {
	return &APIError{
		Message:        "No such user.",
		Code:           "NO_SUCH_USER",
		ID:             ErrIDNoSuchUser,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusNotFound,
	}
}

// NewFailedToResolveRemoteUser returns the upstream error that reports that
// the account of another instance could not be resolved.
func NewFailedToResolveRemoteUser() *APIError {
	return &APIError{
		Message:        "Failed to resolve remote user.",
		Code:           "FAILED_TO_RESOLVE_REMOTE_USER",
		ID:             ErrIDFailedToResolveRemoteUser,
		Kind:           KindServer,
		HTTPStatusCode: http.StatusInternalServerError,
	}
}

// NewNoSuchNote returns the upstream unknown note error.
//
// The upstream backend names no status code for this error, so it is
// answered with the status of a client error.
func NewNoSuchNote() *APIError {
	return &APIError{
		Message:        "No such note.",
		Code:           "NO_SUCH_NOTE",
		ID:             ErrIDNoSuchNote,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// NewAccessDenied returns the upstream access denied error.
func NewAccessDenied() *APIError {
	return &APIError{
		Message:        "Access denied.",
		Code:           "ACCESS_DENIED",
		ID:             ErrIDAccessDenied,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewAuthenticationFailed returns the upstream authentication error.
func NewAuthenticationFailed() *APIError {
	return &APIError{
		Message:        "Authentication failed. Please ensure your token is correct.",
		Code:           "AUTHENTICATION_FAILED",
		ID:             ErrIDAuthentication,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusUnauthorized,
	}
}

// NewInvalidParam returns the upstream invalid parameter error.
func NewInvalidParam() *APIError {
	return &APIError{
		Message:        "Invalid param.",
		Code:           "INVALID_PARAM",
		ID:             ErrIDInvalidParam,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// NewInvalidParamWithReason returns the upstream invalid parameter error with
// a reason that tells what was refused.
//
// The identifier and the code stay the ones of the upstream error, because a
// client matches on them and not on the message; only the message is changed,
// so that the one who wrote the request knows what to fix.
func NewInvalidParamWithReason(reason string) *APIError {
	return &APIError{
		Message:        "Invalid param: " + reason,
		Code:           "INVALID_PARAM",
		ID:             ErrIDInvalidParam,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// NewTooManyUserIds returns the error for too many userIds in users/show.
func NewTooManyUserIds() *APIError {
	return &APIError{
		Message:        "Too many userIds.",
		Code:           "TOO_MANY_USER_IDS",
		ID:             ErrIDTooManyUserIds,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// NewRequiredPrivilege returns the upstream missing privilege error.
//
// The upstream backend does not have a privilege error of its own: a caller
// without the needed role receives the role permission error instead.
func NewRequiredPrivilege() *APIError {
	return &APIError{
		Message:        "You are not assigned to a moderator role.",
		Code:           "ROLE_PERMISSION_DENIED",
		ID:             ErrIDRolePermissionDenied,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewAdminRolePermissionDenied returns the upstream error of an account that
// holds no administrator role.
//
// The message is the one of the upstream endpoint that asks for the role by
// hand, because a client may match on it.
func NewAdminRolePermissionDenied() *APIError {
	return &APIError{
		Message:        "You are not assigned to an administrator role.",
		Code:           "ROLE_PERMISSION_DENIED",
		ID:             ErrIDAdminRolePermissionDenied,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewVersionConflict returns the error of a write of an object that changed
// since the caller read it.
func NewVersionConflict() *APIError {
	return &APIError{
		Message:        "The emoji changed since it was read.",
		Code:           "VERSION_CONFLICT",
		ID:             ErrIDVersionConflict,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusConflict,
	}
}

// NewCredentialRequired returns the upstream missing credential error.
func NewCredentialRequired() *APIError {
	return &APIError{
		Message:        "Credential required.",
		Code:           "CREDENTIAL_REQUIRED",
		ID:             ErrIDCredentialRequired,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusUnauthorized,
	}
}

// NewAccountSuspended returns the upstream suspended account error.
func NewAccountSuspended() *APIError {
	return &APIError{
		Message:        "Your account has been suspended.",
		Code:           "YOUR_ACCOUNT_SUSPENDED",
		ID:             ErrIDSuspended,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewAccountMoved returns the upstream error of an account that moved to
// another account.
//
// The upstream backend names no status of its own, so the status of a
// missing permission is used.
func NewAccountMoved() *APIError {
	return &APIError{
		Message:        "You have moved your account.",
		Code:           "YOUR_ACCOUNT_MOVED",
		ID:             ErrIDMoved,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewRateLimitExceeded returns the upstream rate limit error.
func NewRateLimitExceeded() *APIError {
	return &APIError{
		Message:        "Rate limit exceeded. Please try again later.",
		Code:           "RATE_LIMIT_EXCEEDED",
		ID:             ErrIDRateLimit,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusTooManyRequests,
	}
}

// NewPermissionDenied returns the upstream missing permission error.
//
// The upstream backend answers an application that may not call an endpoint
// with this error.
func NewPermissionDenied() *APIError {
	return &APIError{
		Message:        "Your app does not have the necessary permissions to use this endpoint.",
		Code:           "PERMISSION_DENIED",
		ID:             ErrIDPermissionDenied,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewUserIsDeleted returns the upstream deleted account error.
func NewUserIsDeleted() *APIError {
	return &APIError{
		Message:        "User is deleted.",
		Code:           "USER_IS_DELETED",
		ID:             ErrIDUserIsDeleted,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// NewFileRequired returns the upstream missing file error.
//
// The upstream backend gives it to an endpoint that needs a file when the
// request carries none.
func NewFileRequired() *APIError {
	return &APIError{
		Message:        "File required.",
		Code:           "FILE_REQUIRED",
		ID:             ErrIDFileRequired,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// NewUnavailable returns the error of a feature that the instance turned off
// for the caller.
//
// The code is the one the upstream endpoints that are turned off answer with
// (`UNAVAILABLE`), and the message names the feature, so that a client that
// shows it shows something true.
func NewUnavailable(feature string) *APIError {
	return &APIError{
		Message:        feature + " is not available.",
		Code:           "UNAVAILABLE",
		ID:             ErrIDUnavailable,
		Kind:           KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// NewRolePolicyDenied returns the upstream role policy error.
//
// The upstream backend gives it to an endpoint that needs a policy of the role
// of the account when the account does not hold it.
func NewRolePolicyDenied() *APIError {
	return &APIError{
		Message:        "You are not assigned to a required role.",
		Code:           "ROLE_PERMISSION_DENIED",
		ID:             ErrIDRolePolicyDenied,
		Kind:           KindPermission,
		HTTPStatusCode: http.StatusForbidden,
	}
}

// Write serialises an error into the upstream error envelope, with the
// status code the error carries.
//
// An error that wraps a raw error of the API keeps the body it carries, and
// an error that is no API error at all is an internal error.
func Write(w http.ResponseWriter, err error) {
	var raw *api.RawError
	if errors.As(err, &raw) {
		WriteRaw(w, raw)
		return
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		apiErr = NewInternalError()
	}

	status := apiErr.StatusCode()
	body := errorResponse{Error: errorBody{
		Message: apiErr.Message,
		Code:    apiErr.Code,
		ID:      apiErr.ID,
		Kind:    apiErr.Kind,
		Info:    apiErr.Info,
	}}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// WriteRaw writes a response that carries its own body.
func WriteRaw(w http.ResponseWriter, raw *api.RawError) {
	if raw.Body == nil {
		w.WriteHeader(raw.StatusCode)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(raw.StatusCode)
	_ = json.NewEncoder(w).Encode(raw.Body)
}
