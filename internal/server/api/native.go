/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

import (
	"net/http"
	"strings"
)

const NativeBasePath = BasePath + "/miuno/v1"

// NativeRoute is the versioned HTTP representation of a registered operation.
type NativeRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func (route NativeRoute) PathParams() []string {
	var names []string
	for _, segment := range strings.Split(route.Path, "/") {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			names = append(names, segment[1:len(segment)-1])
		}
	}
	return names
}

// SetNativeRoute exposes the same operation under a resource path. The
// compatibility name still owns its parameter schema and rate limit.
func (r *Registry) SetNativeRoute(name string, route NativeRoute) {
	spec, ok := r.Lookup(name)
	if !ok || spec.Native.Method != "" {
		panic("api: cannot bind Miuno route for " + name)
	}
	switch route.Method {
	case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
	default:
		panic("api: invalid Miuno method for " + name)
	}
	if route.Path == "" || route.Path[0] != '/' || spec.RequireFile && route.Method != http.MethodPost {
		panic("api: invalid Miuno route for " + name)
	}
	params, ok := ParamsOf(name)
	if !ok {
		panic("api: Miuno route has no parameter schema for " + name)
	}
	declared := make(map[string]bool, len(params))
	for _, param := range params {
		declared[param.Name] = true
	}
	for _, param := range route.PathParams() {
		if !declared[param] {
			panic("api: undeclared Miuno path parameter " + param + " for " + name)
		}
	}
	spec.Native = route
	r.specs[name] = spec
}
