/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package openapi writes the description of the API of the instance in the
// form of the OpenAPI 3.1.
//
// The description is what the client of the instance is generated from, and
// the generator of the upstream client reads it
// (packages/misskey-js/generator). The port writes the description of its own
// endpoints, so that the types of the client follow the endpoints of the
// instance rather than the endpoints of the upstream backend.
//
// The upstream backend writes the description from the types of its endpoints,
// which are the types of the runtime of Node. The port has no such types: the
// names and the types of the parameters of the endpoints are written down in
// Miuno's parameter table (`params_table.go`), the shape of the answer of an
// endpoint is written down beside it (`api.Spec.Response`), and the shapes of
// the entities that the answers hold are written down once in the components
// of the registry.
//
// What the description holds is therefore:
//
//   - the path of every endpoint of the instance and what it does,
//   - the names and the types of the parameters of every endpoint, which are
//     the ones of Miuno's parameter table,
//   - the shape of the answer of every endpoint that names it,
//   - the shapes of the entities that the answers hold,
//   - whether the endpoint needs a credential, which permission it needs and
//     how often it may be called.
//
// The names of the operations and the way the parameters and the answers are
// written are the ones of the upstream backend, because the generator of the
// client reads them: the name of an operation of a POST is `post___` followed
// by the name of the endpoint with the slashes of it replaced by underscores,
// and the parameters of an endpoint are a body of a JSON object of POST and
// GET alike, which is what the generator expects.
package openapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// document is the description of the API.
type document struct {
	OpenAPI    string                          `json:"openapi"`
	Info       info                            `json:"info"`
	Servers    []server                        `json:"servers,omitempty"`
	Paths      map[string]map[string]operation `json:"paths"`
	Components components                      `json:"components"`
}

// info is the name and the version of the API.
type info struct {
	Title   string `json:"title"`
	Version string `json:"version"`
}

// server is the address that the API answers at.
type server struct {
	URL string `json:"url"`
}

// operation is the one operation of a path.
type operation struct {
	OperationID string              `json:"operationId"`
	Summary     string              `json:"summary"`
	Description string              `json:"description"`
	Tags        []string            `json:"tags,omitempty"`
	Security    []security          `json:"security,omitempty"`
	Parameters  []parameter         `json:"parameters,omitempty"`
	RequestBody *requestBody        `json:"requestBody,omitempty"`
	Responses   map[string]response `json:"responses"`
}

// security is the way the caller proves who he is.
type security map[string][]string

type parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required,omitempty"`
	Schema   schema `json:"schema"`
}

// requestBody is the body of the request of an endpoint.
type requestBody struct {
	Required bool             `json:"required"`
	Content  map[string]media `json:"content"`
}

// media is the body of a request in one media type.
type media struct {
	Schema schema `json:"schema"`
}

// response is the answer of an endpoint under one status code.
type response struct {
	Description string           `json:"description"`
	Content     map[string]media `json:"content,omitempty"`
}

// schema is the shape of a body, of a parameter or of a component.
//
// It is the wire form of api.Schema: the nullable value is written as the
// union of the type and null, the way the upstream backend writes it, and a
// component that may be null is written as the union of its reference and
// null.
type schema struct {
	Type                 any               `json:"type,omitempty"`
	Format               string            `json:"format,omitempty"`
	Description          string            `json:"description,omitempty"`
	Properties           map[string]schema `json:"properties,omitempty"`
	Required             []string          `json:"required,omitempty"`
	Items                *schema           `json:"items,omitempty"`
	AdditionalProperties *schema           `json:"additionalProperties,omitempty"`
	Enum                 []any             `json:"enum,omitempty"`
	Default              any               `json:"default,omitempty"`
	Ref                  string            `json:"$ref,omitempty"`
	OneOf                []schema          `json:"oneOf,omitempty"`
	AnyOf                []schema          `json:"anyOf,omitempty"`
	AllOf                []schema          `json:"allOf,omitempty"`
	MinLength            int               `json:"minLength,omitempty"`
	MaxLength            int               `json:"maxLength,omitempty"`
	Minimum              *float64          `json:"minimum,omitempty"`
	Maximum              *float64          `json:"maximum,omitempty"`
}

// components holds the parts of the description that are shared.
type components struct {
	Schemas         map[string]schema `json:"schemas"`
	SecuritySchemes map[string]scheme `json:"securitySchemes"`
}

// scheme is the way of proving who the caller is.
type scheme struct {
	Type   string `json:"type"`
	Scheme string `json:"scheme"`
}

// Write writes the description of the API of the instance.
//
// The description is written as the text of JSON, and the text is the text
// that the generator of the client of the upstream backend reads.
func Write(r *api.Registry, serverURL string) ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("openapi: the registry is missing")
	}

	doc := newDocument(r, serverURL, "Miuno Misskey-compatible API", appinfo.Version)

	for _, spec := range r.All() {
		body, err := requestSchemaOf(spec)
		if err != nil {
			return nil, err
		}

		contentType := "application/json"
		if spec.RequireFile {
			contentType = "multipart/form-data"
		}

		post := operationOf(spec, "post", body, contentType)
		if spec.Name == "notes/edit" {
			post.Responses["200"] = response{
				Description: "Edited note when editId is supplied",
				Content:     map[string]media{"application/json": {Schema: schemaOf(api.Ref("Note"))}},
			}
			post.Responses["204"] = response{Description: "Edited using noteId alone"}
		}
		item := map[string]operation{"post": post}
		if spec.AllowGet {
			item["get"] = operationOf(spec, "get", body, contentType)
		}
		doc.Paths["/"+spec.Name] = item
	}

	return marshalDocument(doc)
}

func newDocument(r *api.Registry, serverURL, title, version string) document {
	doc := document{
		OpenAPI: "3.1.0",
		Info:    info{Title: title, Version: version},
		Paths:   make(map[string]map[string]operation),
		Components: components{
			Schemas:         schemasOf(r),
			SecuritySchemes: map[string]scheme{"bearerAuth": {Type: "http", Scheme: "bearer"}},
		},
	}
	if serverURL != "" {
		doc.Servers = []server{{URL: serverURL}}
	}
	return doc
}

func marshalDocument(doc document) ([]byte, error) {
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("openapi: write the description: %w", err)
	}
	return raw, nil
}

// operationOf writes the operation of the endpoint under one method.
func operationOf(spec api.Spec, method string, body schema, contentType string) operation {
	op := operation{
		OperationID: method + "___" + strings.ReplaceAll(spec.Name, "/", "___"),
		Summary:     spec.Name,
		Description: descriptionOf(spec),
		Responses:   responsesOf(spec),
	}
	if len(spec.Tags) > 0 {
		op.Tags = []string{spec.Tags[0]}
	}

	if spec.NeedsCredential() {
		op.Security = []security{{"bearerAuth": {}}}
	}

	// An endpoint whose parameters are empty carries no body, the way the
	// upstream backend writes it: the generator of the client reads an empty
	// body as a request that takes nothing, and a call that sends a
	// parameter anyway would be a call the client refuses to write.
	if len(body.Properties) > 0 || len(body.AnyOf) > 0 || len(body.OneOf) > 0 || len(body.AllOf) > 0 {
		op.RequestBody = &requestBody{
			Required: true,
			Content: map[string]media{
				contentType: {Schema: body},
			},
		}
	}

	return op
}

// descriptionOf writes the description of the endpoint.
//
// The description of the upstream backend names the credential and the
// permission of the endpoint, and the description of this port names them as
// well, so that the console of the API of the frontend reads the same here as
// it does there.
func descriptionOf(spec api.Spec) string {
	description := spec.Description
	if description == "" {
		description = "No description provided."
	}
	description += "\n\n"

	if spec.Secure {
		description += "**Internal Endpoint**: This endpoint is an API for the misskey mainframe and is not intended for use by third parties.\n"
	}

	description += fmt.Sprintf("**Credential required**: *%s*", yesNo(spec.RequireCredential))
	if spec.AppPermission != "" {
		description += fmt.Sprintf(" / **Permission**: *%s*", spec.AppPermission)
	}

	return description
}

// yesNo answers with the word of the upstream backend.
func yesNo(value bool) string {
	if value {
		return "Yes"
	}
	return "No"
}

// responsesOf writes the answers of the endpoint.
//
// The upstream backend answers every endpoint with the errors of the common
// set, and with 429 when the endpoint is limited. The 200 is written when the
// endpoint names the shape of its answer, and 204 when it answers without a
// body; an endpoint whose answer is not described yet answers with a shape
// that accepts anything, and the test of the description reports it.
func responsesOf(spec api.Spec) map[string]response {
	out := map[string]response{
		"400": errorResponse("Client error"),
		"401": errorResponse("Authentication error"),
		"403": errorResponse("Forbidden error"),
		"418": errorResponse("I'm Ai"),
		"500": errorResponse("Internal server error"),
	}

	if spec.Limit != nil {
		out["429"] = errorResponse("Too many requests")
	}

	switch {
	case spec.Response == nil:
		out["200"] = response{
			Description: "OK (with results)",
			Content: map[string]media{
				"application/json": {Schema: schema{}},
			},
		}
	case spec.Response.NoContent:
		out["204"] = response{Description: "OK (without any results)"}
	default:
		out["200"] = response{
			Description: "OK (with results)",
			Content: map[string]media{
				"application/json": {Schema: schemaOf(spec.Response.Schema)},
			},
		}
		if spec.Response.Optional {
			out["204"] = response{Description: "OK (without any results)"}
		}
	}

	return out
}

// errorResponse writes an answer with the error of the instance.
func errorResponse(description string) response {
	return response{
		Description: description,
		Content: map[string]media{
			"application/json": {Schema: schema{Ref: "#/components/schemas/Error"}},
		},
	}
}

// schemasOf writes the named shapes of the description.
//
// The upstream backend writes the Error of every endpoint and the entities of
// the answers, and the port writes the same ones: Error is written here
// because every endpoint answers with it, and the entities are the components
// of the registry.
func schemasOf(r *api.Registry) map[string]schema {
	out := map[string]schema{
		"Error": schemaOf(api.Object(map[string]api.Schema{
			"error": api.Object(map[string]api.Schema{
				"code":    api.String(),
				"id":      api.String(),
				"message": api.String(),
				"kind":    api.String(),
			}, "code", "id", "message", "kind"),
		}, "error")),
	}
	for name, component := range r.Components() {
		out[name] = schemaOf(component)
	}
	return out
}

// requestSchemaOf writes the shape of the parameters of the endpoint.
//
// The names and the types of the parameters are read out of Miuno's parameter
// table (`params_table.go`), which is the same table that the reader of a
// request uses.
//
// An endpoint that the table does not describe is a mistake rather than an
// endpoint without a parameter: the table holds every endpoint of the
// instance, and an endpoint that is missing from it is an endpoint whose
// parameters the instance does not know, so that it accepts any request and
// refuses the request of the client that sends the right one.
func requestSchemaOf(spec api.Spec) (schema, error) {
	params, ok := api.ParamsOf(spec.Name)
	if !ok {
		return schema{}, fmt.Errorf("openapi: the endpoint %q has no entry in the table of the parameters", spec.Name)
	}
	if spec.Name == "notes/edit" {
		params = append([]api.Param(nil), params...)
		for i := range params {
			if params[i].Name == "noteId" {
				params[i].Alternatives = []string{"editId"}
			}
		}
		params = append(params, api.Param{Name: "editId", Type: "String", Alternatives: []string{"noteId"}})
	}
	return schemaOfParams(spec.Name, params, spec.RequireFile), nil
}

func schemaOfParams(endpoint string, params []api.Param, file bool) schema {
	properties := make(map[string]api.Schema, len(params)+1)
	required := make([]string, 0, len(params)+1)
	alternatives := make([]string, 0, len(params))
	for _, param := range params {
		property := schemaOfParam(param)
		if endpoint == "i/update" && (param.Name == "mutedWords" || param.Name == "hardMutedWords") {
			items := api.Any().WithOneOf(api.String(), api.ArrayOf(api.String()))
			property.Items = &items
		}
		properties[param.Name] = property
		if param.Required && len(param.Alternatives) == 0 {
			required = append(required, param.Name)
		}
		if len(param.Alternatives) > 0 {
			alternatives = append(alternatives, param.Name)
		}
	}

	if file {
		properties["file"] = api.String().WithFormat("binary").WithDescription("The file contents.")
		required = append(required, "file")
	}

	body := api.Object(properties, required...)
	// An endpoint that accepts one of several parameters requires one of
	// them, and the alternatives of a parameter are the branches of the
	// shape.
	if len(alternatives) > 0 {
		branches := make([]api.Schema, 0, len(alternatives))
		for _, name := range alternatives {
			branches = append(branches, api.Object(nil, name))
		}
		body.AnyOf = branches
	}

	return schemaOf(body)
}

// schemaOfParam writes the shape of one parameter.
func schemaOfParam(param api.Param) api.Schema {
	out := schemaOfType(param.Type)
	if param.Type == "Object" && len(param.Properties) > 0 {
		properties := make(map[string]api.Schema, len(param.Properties))
		required := make([]string, 0, len(param.Properties))
		for _, property := range param.Properties {
			properties[property.Name] = schemaOfParam(property)
			if property.Required {
				required = append(required, property.Name)
			}
		}
		out = api.Object(properties, required...)
	}
	if len(param.Enum) > 0 {
		out.Enum = enumOf(param.Enum)
	}
	if param.HasDefault {
		out.Default = defaultValueOf(param)
		out.HasDefault = true
	}
	if param.Nullable {
		out.Nullable = true
	}
	if param.MinLength > 0 {
		out.MinLength = param.MinLength
	}
	if param.MaxLength > 0 {
		out.MaxLength = param.MaxLength
	}
	if param.HasMinimum {
		minimum := param.Minimum
		out.Minimum = &minimum
	}
	if param.HasMaximum {
		maximum := param.Maximum
		out.Maximum = &maximum
	}
	return out
}

// schemaOfType writes the shape of a value of the given type.
//
// The types are the ones that the upstream backend names, and the mapping of
// them to the shapes of the OpenAPI is the mapping of the upstream backend
// (`packages/backend/src/server/api/openapi/schemas.ts`).
func schemaOfType(kind string) api.Schema {
	switch kind {
	case "String":
		return api.String()
	case "Number":
		return api.Number()
	case "Integer":
		return api.Integer()
	case "Boolean":
		return api.Boolean()
	case "Array":
		return api.ArrayOf(api.Any())
	case "Object":
		return api.ObjectMap(api.Any())
	case "Date", "DateTime":
		return api.String().WithFormat("date-time")
	case "Null":
		return api.Null()
	default:
		// A type that the upstream backend does not name is a text, but the
		// shape that holds anything says the truth rather than choosing a
		// type the parameter does not have.
		return api.Any()
	}
}

// enumOf converts the values of an enumeration to JSON values.
func enumOf(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

// defaultValueOf converts the default of a parameter to a JSON value.
//
// The table of the parameters writes every default as the text of the
// upstream backend, so the text is read back as the value of the type of the
// parameter. A text that does not read as the type stays a text, which is
// what the upstream backend answers as well.
func defaultValueOf(param api.Param) any {
	switch param.Type {
	case "Boolean":
		if param.Default == "true" {
			return true
		}
		if param.Default == "false" {
			return false
		}
	case "Number", "Integer":
		if value, err := strconv.ParseFloat(param.Default, 64); err == nil {
			return value
		}
	}
	return param.Default
}

// schemaOf converts a shape of the registry to the wire form.
func schemaOf(in api.Schema) schema {
	out := schema{
		Format:      in.Format,
		Description: in.Description,
		Enum:        in.Enum,
		OneOf:       schemasOfList(in.OneOf),
		AnyOf:       schemasOfList(in.AnyOf),
		AllOf:       schemasOfList(in.AllOf),
		MinLength:   in.MinLength,
		MaxLength:   in.MaxLength,
		Minimum:     in.Minimum,
		Maximum:     in.Maximum,
	}
	if in.HasDefault {
		out.Default = in.Default
	}

	// A reference that may be null is the union of the reference and null,
	// the way the upstream backend writes it.
	if in.Ref != "" {
		if in.Nullable {
			out.AnyOf = append([]schema{{Ref: "#/components/schemas/" + in.Ref}}, schema{Type: "null"})
			return out
		}
		out.Ref = "#/components/schemas/" + in.Ref
		return out
	}

	if in.Type != "" {
		if in.Nullable {
			out.Type = []string{in.Type, "null"}
		} else {
			out.Type = in.Type
		}
	} else if in.Nullable {
		out.Type = []string{"null"}
	}

	if len(in.Properties) > 0 {
		out.Properties = make(map[string]schema, len(in.Properties))
		for name, property := range in.Properties {
			out.Properties[name] = schemaOf(property)
		}
	}
	if len(in.Required) > 0 {
		out.Required = append([]string(nil), in.Required...)
		sort.Strings(out.Required)
	}
	if in.Items != nil {
		items := schemaOf(*in.Items)
		out.Items = &items
	}
	if in.AdditionalProperties != nil {
		additional := schemaOf(*in.AdditionalProperties)
		out.AdditionalProperties = &additional
	}
	return out
}

// schemasOfList converts the alternatives of a shape to the wire form.
func schemasOfList(in []api.Schema) []schema {
	if len(in) == 0 {
		return nil
	}
	out := make([]schema, 0, len(in))
	for _, item := range in {
		out = append(out, schemaOf(item))
	}
	return out
}
