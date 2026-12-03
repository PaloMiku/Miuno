/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package api holds the registry of the public API endpoints.
//
// Every endpoint the backend serves is registered here with the metadata that the
// upstream TypeScript implementation declares in its `meta` export. The registry
// is the single source of truth: an endpoint that is not registered is not
// implemented, and the table of the parameters describes every endpoint of the
// registry, so a registered endpoint the table does not describe is a mistake
// that a test names.
package api

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Limit describes how often an endpoint may be called. It mirrors the `limit`
// field of the upstream `meta` export.
type Limit struct {
	// Duration is the length of the window.
	Duration time.Duration
	// Max is the number of calls the window allows.
	Max int
}

// Spec describes one endpoint of the public API. The upstream name of a field is
// noted where it differs.
type Spec struct {
	// Name is the path of the endpoint relative to the API root,
	// for example "notes/create".
	Name string
	// Native declares the method and resource path of the Miuno API entry.
	Native NativeRoute
	// Tags group the endpoint for documentation purposes.
	Tags []string
	// RequireCredential marks endpoints that need an authenticated user.
	RequireCredential bool
	// RequireModerator marks endpoints that need a moderator role
	// (`requireModerator` upstream). An administrator passes as well.
	RequireModerator bool
	// RequireAdmin marks endpoints that need an administrator role
	// (`requireAdmin` upstream). A moderator alone does not pass.
	RequireAdmin bool
	// RequiredRolePolicy is the policy of the roles the caller must hold
	// (`requiredRolePolicy` upstream). An empty value needs no policy.
	RequiredRolePolicy string
	// AppPermission is the permission an application needs to call the endpoint
	// (`kind` upstream, the field that decides whether an application may call
	// it). An empty value lets any application call it.
	AppPermission string
	// Limit caps how often the endpoint may be called by one actor.
	Limit *Limit
	// Description is the human readable summary of the endpoint.
	Description string
	// AllowGet permits the endpoint to be called with GET. Every other method is
	// answered with HTTP 405, as the upstream does.
	AllowGet bool
	// CacheSec is the number of seconds a client may keep the answer
	// (`cacheSec` upstream). Only a client that did not sign in may keep it.
	CacheSec int
	// Secure marks endpoints that only the native application token of an account
	// may call (`secure` upstream). The token of an application is refused with
	// the access denied error.
	Secure bool
	// RequireFile marks endpoints that need a file in the request
	// (`requireFile` upstream): the body is a multipart body and the first file
	// of it is handed to the handler.
	RequireFile bool
	// MaxFileSize overrides the configured per-request upload limit for this
	// endpoint. A zero value uses the server configuration.
	MaxFileSize int64
	// ProhibitMoved refuses an account that moved (`prohibitMoved` upstream),
	// before the handler of the endpoint runs.
	ProhibitMoved bool
	// Response describes the answer of the endpoint.
	//
	// A nil value means the answer is not described yet: the endpoint answers and
	// the description says nothing about the shape of the answer. The description
	// reports such an endpoint, and the test of the package refuses it once the
	// description of the answers is complete.
	Response *Response
	// Handler serves the endpoint.
	Handler Handler
}

// Registry holds the endpoints of this backend.
type Registry struct {
	specs      map[string]Spec
	order      []string
	components map[string]Schema
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		specs:      map[string]Spec{},
		components: map[string]Schema{},
	}
}

// RegisterComponent adds a named shape to the description of the API.
//
// The endpoints name it with Ref rather than writing the shape again, so a shape
// is written once and the description of an answer cannot disagree with the
// description of the entity. It panics on a duplicate name, as Register does.
func (r *Registry) RegisterComponent(name string, schema Schema) {
	if name == "" {
		panic("api: component name must not be empty")
	}
	if _, exists := r.components[name]; exists {
		panic(fmt.Sprintf("api: component %q is registered twice", name))
	}
	r.components[name] = schema
}

// Components returns the named shapes of the description of the API.
func (r *Registry) Components() map[string]Schema {
	out := make(map[string]Schema, len(r.components))
	for name, schema := range r.components {
		out[name] = schema
	}
	return out
}

// SetResponse describes the answer of an endpoint that is already registered.
//
// It panics on an endpoint that is not registered: a description of an endpoint
// the registry does not serve is a description of nothing.
func (r *Registry) SetResponse(name string, response *Response) {
	spec, ok := r.specs[name]
	if !ok {
		panic(fmt.Sprintf("api: endpoint %q is not registered", name))
	}
	spec.Response = response
	r.specs[name] = spec
}

// Register adds an endpoint to the registry.
//
// It panics on a duplicate name: that always indicates a programming error, and
// the second endpoint would shadow the first one at runtime.
func (r *Registry) Register(spec Spec) {
	if spec.Name == "" {
		panic("api: endpoint name must not be empty")
	}
	if _, exists := r.specs[spec.Name]; exists {
		panic(fmt.Sprintf("api: endpoint %q is registered twice", spec.Name))
	}
	r.specs[spec.Name] = spec
	r.order = append(r.order, spec.Name)
}

// MustRegister adds an endpoint and panics on error.
func (r *Registry) MustRegister(spec Spec) {
	r.Register(spec)
}

// Lookup returns the endpoint with the given name.
func (r *Registry) Lookup(name string) (Spec, bool) {
	spec, ok := r.specs[name]
	return spec, ok
}

// All returns every registered endpoint sorted by name.
func (r *Registry) All() []Spec {
	names := append([]string(nil), r.order...)
	sort.Strings(names)
	out := make([]Spec, 0, len(names))
	for _, n := range names {
		out = append(out, r.specs[n])
	}
	return out
}

// Names returns the names of every registered endpoint sorted alphabetically.
func (r *Registry) Names() []string {
	names := append([]string(nil), r.order...)
	sort.Strings(names)
	return names
}

// Len returns the number of registered endpoints.
func (r *Registry) Len() int { return len(r.specs) }

// Default is the process wide registry that the server serves.
var Default = NewRegistry()

// Register adds an endpoint to the default registry.
func Register(spec Spec) { Default.Register(spec) }

// BasePath is the prefix every public API endpoint lives under.
const BasePath = "/api"

// Path returns the absolute path of the endpoint.
func (s Spec) Path() string {
	return BasePath + "/" + strings.TrimPrefix(s.Name, "/")
}
