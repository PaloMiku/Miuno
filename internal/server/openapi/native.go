/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package openapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// WriteNative describes the versioned Miuno API using the routes mounted by the server.
func WriteNative(r *api.Registry, serverURL string) ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("openapi: the registry is missing")
	}
	doc := newDocument(r, serverURL, "Miuno API", "1")
	for _, spec := range r.All() {
		route := spec.Native
		if route.Method == "" {
			continue
		}
		params, ok := api.ParamsOf(spec.Name)
		if !ok {
			return nil, fmt.Errorf("openapi: the endpoint %q has no parameter schema", spec.Name)
		}
		pathParams := route.PathParams()
		var parameters []parameter
		var bodyParams []api.Param
		for _, param := range params {
			switch {
			case slices.Contains(pathParams, param.Name):
				parameters = append(parameters, parameter{param.Name, "path", true, schemaOf(schemaOfParam(param))})
			case route.Method == http.MethodGet:
				parameters = append(parameters, parameter{param.Name, "query", param.Required, schemaOf(schemaOfParam(param))})
			default:
				bodyParams = append(bodyParams, param)
			}
		}

		path := api.NativeBasePath + route.Path
		method := strings.ToLower(route.Method)
		body := schemaOfParams(spec.Name, bodyParams, spec.RequireFile)
		contentType := "application/json"
		if spec.RequireFile {
			contentType = "multipart/form-data"
		}
		op := operationOf(spec, method, body, contentType)
		op.Parameters = parameters
		op.Summary = spec.Name
		op.Description = descriptionOf(spec)
		if spec.NeedsCredential() {
			op.Security = []security{{"bearerAuth": {}}}
		} else {
			op.Security = []security{{}, {"bearerAuth": {}}}
		}
		if op.RequestBody != nil {
			op.RequestBody.Required = len(body.Required) > 0 || len(body.AnyOf) > 0
		}
		op.Responses["404"] = errorResponse("Resource not found")
		op.Responses["default"] = errorResponse("Operation failed")

		if doc.Paths[path] == nil {
			doc.Paths[path] = make(map[string]operation)
		}
		if _, exists := doc.Paths[path][method]; exists {
			return nil, fmt.Errorf("openapi: duplicate Miuno route %s %s", route.Method, path)
		}
		doc.Paths[path][method] = op
	}
	return marshalDocument(doc)
}
