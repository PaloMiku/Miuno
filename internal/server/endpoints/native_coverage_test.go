/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/openapi"
)

// TestEveryOperationHasANativeRoute keeps the Miuno v1 surface complete.
//
// The compatibility endpoints are a frozen contract, not the product API: each
// operation the server serves has to be reachable through /api/miuno/v1 as
// well, so a new operation is never added to the compatibility layer alone.
func TestEveryOperationHasANativeRoute(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	for _, spec := range registry.All() {
		if spec.Native.Method == "" || spec.Native.Path == "" {
			t.Errorf("the operation %q has no Miuno v1 route", spec.Name)
			continue
		}
		switch spec.Native.Method {
		case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		default:
			t.Errorf("the operation %q uses the unsupported method %q", spec.Name, spec.Native.Method)
		}
	}
}

// TestNativeDescriptionMatchesTheAuthenticationOfTheRegistry keeps the
// description of the Miuno API honest about the credential.
//
// An operation that the runtime refuses to an anonymous caller is described as
// one that needs the bearer token, and one that the runtime accepts is
// described as one that may carry it. The compatibility description cannot be
// asked the same question (its operations are all POSTs of the same registry),
// so this reads the versioned description alone.
func TestNativeDescriptionMatchesTheAuthenticationOfTheRegistry(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	raw, err := openapi.WriteNative(registry, "https://example.test")
	if err != nil {
		t.Fatalf("write the description of the api: %v", err)
	}

	var doc struct {
		Paths map[string]map[string]struct {
			Security []map[string]any `json:"security"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("read the description of the api: %v", err)
	}

	for _, spec := range registry.All() {
		if spec.Native.Method == "" {
			continue
		}
		path := api.NativeBasePath + spec.Native.Path
		operation, ok := doc.Paths[path][strings.ToLower(spec.Native.Method)]
		if !ok {
			t.Errorf("the operation %q is not described at %s %s", spec.Name, spec.Native.Method, path)
			continue
		}
		requires := false
		anonymous := false
		for _, requirement := range operation.Security {
			if len(requirement) == 0 {
				anonymous = true
				continue
			}
			if _, ok := requirement["bearerAuth"]; ok {
				requires = true
			}
		}
		switch {
		case spec.NeedsCredential() && !requires:
			t.Errorf("the operation %q refuses an anonymous caller but is described without the bearer token", spec.Name)
		case spec.NeedsCredential() && anonymous:
			t.Errorf("the operation %q refuses an anonymous caller but is described as optional", spec.Name)
		case !spec.NeedsCredential() && !anonymous:
			t.Errorf("the operation %q accepts an anonymous caller but is described as one that needs the token", spec.Name)
		}
	}
}

// TestEveryNativePathParameterIsRequired keeps the declaration of a path
// parameter equal to what the router does with it.
//
// A parameter that the path carries cannot be left out: the router refuses an
// empty segment before the handler runs, and the description of the Miuno API
// marks it required in the path. The compatibility decoder reads the same
// declaration, so an optional parameter here would describe a request the
// handler already rejects.
func TestEveryNativePathParameterIsRequired(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	for _, spec := range registry.All() {
		if spec.Native.Method == "" {
			continue
		}
		params, ok := api.ParamsOf(spec.Name)
		if !ok {
			t.Errorf("the operation %q has no parameter declaration", spec.Name)
			continue
		}
		for _, name := range spec.Native.PathParams() {
			declared := false
			for _, param := range params {
				if param.Name != name {
					continue
				}
				declared = true
				if !param.Required {
					t.Errorf("the operation %q carries %q in the path but declares it optional", spec.Name, name)
				}
			}
			if !declared {
				t.Errorf("the operation %q carries %q in the path but declares no such parameter", spec.Name, name)
			}
		}
	}
}

// TestCredentialWithoutAppPermissionIsAccountOnly keeps the registry honest
// about the tokens an operation accepts.
//
// An application token is refused to an operation that declares no application
// permission, so such an operation is open to the account token alone; the
// declaration says so instead of leaving the caller to discover it at runtime.
func TestCredentialWithoutAppPermissionIsAccountOnly(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	for _, spec := range registry.All() {
		if spec.RequireCredential && spec.AppPermission == "" && !spec.Secure {
			t.Errorf("the operation %q refuses an application token but does not declare Secure", spec.Name)
		}
	}
}

// TestParamsDoNotDeclareNullAsAString keeps the declaration of a parameter to
// the value it can carry.
//
// A nullable parameter used to carry the string "null" as its default, which
// the description repeats as a string and which no caller can send: the zero
// value of the type is the absent parameter, and the default is never applied.
func TestParamsDoNotDeclareNullAsAString(t *testing.T) {
	registry := api.NewRegistry()
	Register(registry)

	for _, spec := range registry.All() {
		params, ok := api.ParamsOf(spec.Name)
		if !ok {
			t.Fatalf("the operation %q declares no parameters", spec.Name)
		}
		for _, param := range params {
			if param.HasDefault && param.Default == "null" {
				t.Errorf("the parameter %q of %q carries the string \"null\" as its default", param.Name, spec.Name)
			}
		}
	}
}
