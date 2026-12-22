/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

import (
	"context"
	"net/http"
)

// Params holds the decoded parameters of an API call. The upstream backend
// merges the JSON body and the query string into a single object, so the port
// does the same.
type Params map[string]any

// String returns the parameter as a string if it is present and is a string.
func (p Params) String(name string) (string, bool) {
	v, ok := p[name]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// Bool returns the parameter as a boolean if it is present.
func (p Params) Bool(name string) (bool, bool) {
	v, ok := p[name]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// Int returns the parameter as an integer if it is present.
func (p Params) Int(name string) (int, bool) {
	v, ok := p[name]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// Has reports whether the parameter is present.
func (p Params) Has(name string) bool {
	_, ok := p[name]
	return ok
}

// Request is the decoded request of an API endpoint.
type Request struct {
	// Misskey reports whether the request came through the compatibility API.
	Misskey bool
	// Params holds the merged body and query string parameters.
	Params Params
	// Header is the request header.
	Header http.Header
	// ResponseHeader collects the headers the handler wants to send. The
	// server copies them into the response before it writes the body.
	ResponseHeader http.Header
	// RemoteAddr is the address of the caller.
	RemoteAddr string
	// RequestID is the name the instance gave the request, which the log of
	// the request and the notices the handlers of it write carry. It is empty
	// when the request went through no middleware that names one.
	RequestID string
	// User is the authenticated caller, or nil for an anonymous request.
	User *User
	// RawBody holds the undecoded request body for endpoints that need it.
	RawBody []byte
	// File holds the file of the request, for the endpoints that need one.
	//
	// It is nil for every other endpoint.
	File *File
	// Deps holds the services of the backend.
	Deps *Deps
}

// File is a file that a caller sent to the backend.
//
// The upstream backend writes the file of a request to a temporary file and
// hands the path of it to the handler. The port does the same, so that the
// handler may read the contents of the file as often as it needs to.
type File struct {
	// Path is the path of the temporary file that holds the contents.
	Path string
	// Name is the name the file had in the request.
	Name string
	// Size is the number of the bytes the contents hold.
	Size int64
	// MD5 and SHA256 are computed as the parser streams the file to disk.
	MD5    string
	SHA256 string
}

// User is the authenticated caller of an API endpoint.
type User struct {
	// ID is the identifier of the user.
	ID string
	// Username is the local username of the user.
	Username string
	// IsApplication reports whether the caller used an access token of an
	// application instead of a native token.
	//
	// The upstream backend only checks the permissions of an application.
	IsApplication bool
	// Permissions lists the permissions the application of the access token
	// holds.
	Permissions []string
	// AccessTokenID is the identifier of the access token the caller used.
	//
	// It is empty for a native application token, because the upstream
	// backend resolves the native token without an access token.
	//
	// The upstream registry endpoints use it as the domain of the items of
	// the registry, so that an application only sees its own items.
	AccessTokenID string
	// AccessTokenName is the name of the access token the caller used.
	//
	// The upstream notification endpoint uses it as the header of the
	// notifications of an application.
	AccessTokenName *string
	// AccessTokenIconURL is the icon of the access token the caller used.
	//
	// The upstream notification endpoint uses it as the icon of the
	// notifications of an application.
	AccessTokenIconURL *string
}

// Handler serves one API endpoint.
//
// Returning a nil result makes the server answer with HTTP 204, which is
// what the upstream backend does for endpoints without a response body.
type Handler func(ctx context.Context, req *Request) (any, error)
