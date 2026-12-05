/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package openapi_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
	"github.com/PaloMiku/miuno/internal/server/openapi"
)

// writeDocument writes the description of the endpoints of the port.
func writeDocument(t *testing.T) ([]byte, *api.Registry) {
	t.Helper()

	registry := api.NewRegistry()
	endpoints.Register(registry)

	raw, err := openapi.Write(registry, "https://example.invalid")
	if err != nil {
		t.Fatalf("write the description: %v", err)
	}
	return raw, registry
}

// document is the description of the API as the reader of it reads it.
type document struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components struct {
		Schemas map[string]any `json:"schemas"`
	} `json:"components"`
}

type operation struct {
	OperationID string                     `json:"operationId"`
	Summary     string                     `json:"summary"`
	Description string                     `json:"description"`
	Responses   map[string]json.RawMessage `json:"responses"`
}

func parseDocument(t *testing.T, raw []byte) document {
	t.Helper()

	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("read the description: %v", err)
	}
	return doc
}

// TestDescription checks the description against the rules the generator of
// the client and the readers of the document rely on.
func TestDescription(t *testing.T) {
	raw, registry := writeDocument(t)
	doc := parseDocument(t, raw)

	seen := map[string]string{}
	for path, item := range doc.Paths {
		post, ok := item["post"]
		if !ok {
			t.Errorf("%s: the path has no post", path)
			continue
		}
		if !strings.HasPrefix(post.OperationID, "post___") {
			t.Errorf("%s: the operation of the post is %q", path, post.OperationID)
		}
		if other, exists := seen[post.OperationID]; exists {
			t.Errorf("%s: the operation %q is also the operation of %s", path, post.OperationID, other)
		}
		seen[post.OperationID] = path

		if _, ok := post.Responses["200"]; !ok {
			if _, ok := post.Responses["204"]; !ok {
				t.Errorf("%s: the post has neither a 200 nor a 204", path)
			}
		}

		get, hasGet := item["get"]
		name := strings.TrimPrefix(path, "/")
		spec, ok := registry.Lookup(name)
		if !ok {
			t.Errorf("%s: the path names no endpoint", path)
			continue
		}
		if hasGet != spec.AllowGet {
			t.Errorf("%s: get is there %v and the endpoint allows it %v", path, hasGet, spec.AllowGet)
		}
		if hasGet {
			if !strings.HasPrefix(get.OperationID, "get___") {
				t.Errorf("%s: the operation of the get is %q", path, get.OperationID)
			}
			if other, exists := seen[get.OperationID]; exists {
				t.Errorf("%s: the operation %q is also the operation of %s", path, get.OperationID, other)
			}
			seen[get.OperationID] = path
		}
	}

	assertRefsResolve(t, raw, doc.Components.Schemas)
}

func TestNativeDescriptionUsesEndpointNameAndHumanDescription(t *testing.T) {
	registry := api.NewRegistry()
	endpoints.Register(registry)

	raw, err := openapi.WriteNative(registry, "https://example.invalid")
	if err != nil {
		t.Fatalf("write the native description: %v", err)
	}
	doc := parseDocument(t, raw)
	operation, ok := doc.Paths[api.NativeBasePath+"/notes"]["post"]
	if !ok {
		t.Fatal("the native description has no notes/create operation")
	}

	if got, want := operation.Summary, "notes/create"; got != want {
		t.Errorf("the sidebar summary is %q, want the endpoint name %q", got, want)
	}
	if got, want := operation.Description, "Create a note.\n\n**Credential required**: *Yes* / **Permission**: *write:notes*"; got != want {
		t.Errorf("the expanded description is %q, want %q", got, want)
	}
}

func TestLotteryNoteSettingsArePresentInDescription(t *testing.T) {
	raw, _ := writeDocument(t)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("read the API description: %v", err)
	}
	paths := doc["paths"].(map[string]any)
	create := paths["/notes/create"].(map[string]any)["post"].(map[string]any)
	body := create["requestBody"].(map[string]any)
	content := body["content"].(map[string]any)
	schema := content["application/json"].(map[string]any)["schema"].(map[string]any)
	properties := schema["properties"].(map[string]any)
	lottery := properties["lottery"].(map[string]any)
	lotteryProperties := lottery["properties"].(map[string]any)
	for _, name := range []string{"endsAt", "winnerCount"} {
		property := lotteryProperties[name].(map[string]any)
		if property["type"] != "integer" {
			t.Errorf("lottery.%s type is %v, want integer", name, property["type"])
		}
	}
	if got := lottery["required"].([]any); len(got) != 2 {
		t.Fatalf("lottery required fields are %v, want endsAt and winnerCount", got)
	}
}

// assertRefsResolve checks that every reference of the description names a
// component of it.
func assertRefsResolve(t *testing.T, raw []byte, components map[string]any) {
	t.Helper()

	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("read the description: %v", err)
	}

	var walk func(any)
	walk = func(node any) {
		switch node := node.(type) {
		case map[string]any:
			if ref, ok := node["$ref"].(string); ok {
				const prefix = "#/components/schemas/"
				name := strings.TrimPrefix(ref, prefix)
				if name == ref {
					t.Errorf("the reference %q is not a component of the description", ref)
				} else if _, ok := components[name]; !ok {
					t.Errorf("the reference %q names no component", ref)
				}
			}
			for _, child := range node {
				walk(child)
			}
		case []any:
			for _, child := range node {
				walk(child)
			}
		}
	}
	walk(value)
}

// TestResponsesDescribed checks that every endpoint describes its answer.
//
// The description of the answers is written domain by domain, and the
// allowlist names the domains that are not written yet. A domain leaves the
// allowlist in the commit that describes it, and an endpoint that is missing
// from the list when the list is empty is an endpoint that forgot its answer.
func TestResponsesDescribed(t *testing.T) {
	_, registry := writeDocument(t)

	allowed := allowlist(t)

	var missing []string
	for _, spec := range registry.All() {
		if spec.Response != nil {
			continue
		}
		if allowed(spec.Name) {
			continue
		}
		missing = append(missing, spec.Name)
	}
	if len(missing) > 0 {
		t.Errorf("%d endpoints do not describe their answer:\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
}

// allowlist reads the prefixes of the endpoints that are allowed to leave
// their answer undescribed.
func allowlist(t *testing.T) func(string) bool {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("coverage_allowlist.txt"))
	if os.IsNotExist(err) {
		return func(string) bool { return false }
	}
	if err != nil {
		t.Fatalf("read the allowlist: %v", err)
	}

	var prefixes []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		prefixes = append(prefixes, line)
	}

	return func(name string) bool {
		for _, prefix := range prefixes {
			if name == prefix || strings.HasPrefix(name, prefix+"/") {
				return true
			}
		}
		return false
	}
}
