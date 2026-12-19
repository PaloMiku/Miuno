/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Command v1sdk writes the TypeScript client of the Miuno v1 API.
//
// The description of the versioned API is generated from the registry of the
// endpoints, and the client is generated from that description, so the two
// cannot disagree about a method, a path, a parameter or an answer and neither
// is written by hand. `-check` compares the file with what the registry
// describes and fails when they differ; the verify workflow runs that, and
// `go run ./tools/v1sdk` writes the file again after a registry change.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/endpoints"
	"github.com/PaloMiku/miuno/internal/server/openapi"
)

const defaultOut = "sdk/typescript/src/miuno.ts"

func main() {
	out := flag.String("out", defaultOut, "the file to write")
	check := flag.Bool("check", false, "fail when the file differs from the registry")
	flag.Parse()

	body, operations, components, err := generate()
	if err != nil {
		fmt.Fprintf(os.Stderr, "v1sdk: %v\n", err)
		os.Exit(1)
	}

	if *check {
		current, err := os.ReadFile(*out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "v1sdk: %v\n", err)
			os.Exit(1)
		}
		if !bytes.Equal(current, body) {
			fmt.Fprintf(os.Stderr, "v1sdk: %s is out of date; run go run ./tools/v1sdk\n", *out)
			os.Exit(1)
		}
		fmt.Printf("check-v1-sdk: %d operations, %d components\n", operations, components)
		return
	}

	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "v1sdk: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, body, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "v1sdk: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("v1sdk: wrote %s with %d operations\n", *out, operations)
}

// operation is one endpoint as the client sees it.
type operation struct {
	Name        string
	Summary     string
	HTTPMethod  string
	Path        string
	PathParams  []string
	QueryParams []string
	BodyParams  []string
	Multipart   bool
	Fields      []field
	Output      string
	Group       string
	Member      string
}

// field is one property of the input of an operation.
type field struct {
	Name     string
	Type     string
	Kind     string
	Required bool
	Nullable bool
}

func (o operation) hasRequiredField() bool {
	for _, f := range o.Fields {
		if f.Required {
			return true
		}
	}
	return false
}

// generate describes the versioned API and renders the client from it.
func generate() ([]byte, int, int, error) {
	registry := api.NewRegistry()
	endpoints.Register(registry)

	raw, err := openapi.WriteNative(registry, "https://miuno.invalid")
	if err != nil {
		return nil, 0, 0, err
	}

	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, 0, 0, fmt.Errorf("read the description of the api: %w", err)
	}

	// The description names an operation by its identifier, which the registry
	// derives from the name of the endpoint: the two are matched here so the
	// client speaks the names the compatibility layer uses.
	byIdentifier := make(map[string]api.Spec, len(doc.Paths))
	for _, spec := range registry.All() {
		if spec.Native.Method == "" {
			continue
		}
		byIdentifier[operationIdentifier(spec)] = spec
	}

	ops := make([]operation, 0, len(byIdentifier))
	for path, methods := range doc.Paths {
		for method, described := range methods {
			spec, ok := byIdentifier[described.OperationID]
			if !ok {
				return nil, 0, 0, fmt.Errorf("the description names the unknown operation %q", described.OperationID)
			}
			op, err := operationOf(spec, strings.ToLower(method), path, described)
			if err != nil {
				return nil, 0, 0, err
			}
			ops = append(ops, op)
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].Name < ops[j].Name })
	if len(ops) != len(byIdentifier) {
		return nil, 0, 0, fmt.Errorf("the description describes %d operations, the registry binds %d", len(ops), len(byIdentifier))
	}

	gen := &generator{components: doc.Components.Schemas}
	return gen.render(ops)
}

// operationIdentifier is the operationId that the description gives an
// endpoint: the method and the name, with the slashes of the name written as
// three underscores.
func operationIdentifier(spec api.Spec) string {
	return strings.ToLower(spec.Native.Method) + "___" + strings.ReplaceAll(spec.Name, "/", "___")
}

func operationOf(spec api.Spec, method, path string, described operationDoc) (operation, error) {
	op := operation{
		Name:       spec.Name,
		Summary:    spec.Description,
		HTTPMethod: strings.ToUpper(method),
		Path:       strings.TrimPrefix(path, api.NativeBasePath),
	}
	op.Group, op.Member = splitName(spec.Name)

	for _, param := range described.Parameters {
		paramType, nullable := describedType(param.Schema)
		f := field{Name: param.Name, Type: paramType, Kind: jsonKind(param.Schema), Nullable: nullable}
		switch param.In {
		case "path":
			// The router refuses an empty segment, so a path parameter is
			// always present in the input.
			f.Required = true
			op.PathParams = append(op.PathParams, param.Name)
			op.Fields = append(op.Fields, f)
		case "query":
			f.Required = param.Required
			op.QueryParams = append(op.QueryParams, param.Name)
			op.Fields = append(op.Fields, f)
		}
	}

	if described.RequestBody != nil {
		media, ok := described.RequestBody.Content["application/json"]
		if !ok {
			media, ok = described.RequestBody.Content["multipart/form-data"]
			op.Multipart = ok
		}
		if ok {
			required := make(map[string]bool, len(media.Schema.Required))
			for _, name := range media.Schema.Required {
				required[name] = true
			}
			names := make([]string, 0, len(media.Schema.Properties))
			for name := range media.Schema.Properties {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				property := media.Schema.Properties[name]
				propertyType, nullable := describedType(property)
				op.BodyParams = append(op.BodyParams, name)
				op.Fields = append(op.Fields, field{
					Name:     name,
					Type:     propertyType,
					Kind:     jsonKind(property),
					Nullable: nullable,
					Required: required[name],
				})
			}
		}
	}

	// A GET carries its parameters in the query string, and the router refuses
	// a repeated key, so a list cannot be sent that way.
	if strings.EqualFold(method, http.MethodGet) {
		for _, f := range op.Fields {
			switch f.Kind {
			case "string", "integer", "number", "boolean", "":
			default:
				return operation{}, fmt.Errorf("the operation %q sends the %s %q in the query string, which a GET cannot carry", spec.Name, f.Kind, f.Name)
			}
		}
	}

	okResponse, hasOK := described.Responses["200"]
	_, hasEmpty := described.Responses["204"]
	switch {
	case hasOK:
		if media, ok := okResponse.Content["application/json"]; ok {
			op.Output, _ = describedType(media.Schema)
		} else {
			op.Output = "unknown"
		}
		if hasEmpty {
			op.Output += " | null"
		}
	case hasEmpty:
		op.Output = "void"
	default:
		op.Output = "unknown"
	}

	return op, nil
}

// splitName gives the group and the member of the client that serve an
// endpoint: the first segment of the name groups the operations of a resource,
// and the rest names the operation inside it. An endpoint whose name is a
// single segment is the member of the same name, which reads as the resource
// itself.
func splitName(name string) (string, string) {
	segments := strings.Split(name, "/")
	group := camel(segments[0])
	if len(segments) == 1 {
		return group, group
	}
	return group, camel(strings.Join(segments[1:], "/"))
}

// camel turns a name of the compatibility layer into the member name of the
// client: "list-gone-suspended" becomes "listGoneSuspended" and
// "create-to-room" becomes "createToRoom".
func camel(name string) string {
	var b strings.Builder
	upper := false
	for _, r := range name {
		switch {
		case r == '/' || r == '-' || r == '_' || r == '.':
			upper = true
		case upper:
			b.WriteRune(unicode.ToUpper(r))
			upper = false
		default:
			b.WriteRune(r)
		}
	}
	// A member is an identifier: a name that begins with a digit, as the
	// second factor of the account does, takes a leading underscore.
	if b.Len() > 0 {
		if first, _ := utf8.DecodeRuneInString(b.String()); unicode.IsDigit(first) {
			return "_" + b.String()
		}
	}
	return b.String()
}

// describedType gives the TypeScript type of a shape of the description.
func describedType(s schemaDoc) (string, bool) {
	nullable := s.Nullable
	types, hasType := s.typeNames()
	if hasType {
		filtered := types[:0]
		for _, t := range types {
			if t == "null" {
				nullable = true
				continue
			}
			filtered = append(filtered, t)
		}
		types = filtered
	}

	var base string
	switch {
	case len(s.OneOf) > 0:
		base = union(s.OneOf, " | ")
	case len(s.AnyOf) > 0:
		base = union(s.AnyOf, " | ")
	case len(s.AllOf) > 0:
		base = union(s.AllOf, " & ")
	case len(s.Enum) > 0:
		base = literalUnion(s.Enum)
	case len(types) > 1:
		parts := make([]string, 0, len(types))
		for _, t := range types {
			parts = append(parts, baseType(t, s))
		}
		base = strings.Join(parts, " | ")
	case len(types) == 1:
		base = baseType(types[0], s)
	case s.Ref != "":
		base = componentName(s.Ref)
	default:
		base = "unknown"
	}

	if nullable {
		base += " | null"
	}
	return base, nullable
}

func union(schemas []schemaDoc, separator string) string {
	parts := make([]string, 0, len(schemas))
	for _, s := range schemas {
		part, _ := describedType(s)
		parts = append(parts, part)
	}
	return strings.Join(parts, separator)
}

func literalUnion(values []any) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			parts = append(parts, "unknown")
			continue
		}
		parts = append(parts, string(encoded))
	}
	sort.Strings(parts)
	return strings.Join(parts, " | ")
}

func baseType(kind string, s schemaDoc) string {
	switch kind {
	case "string":
		if s.Format == "binary" {
			return "Blob"
		}
		return "string"
	case "integer", "number":
		return "number"
	case "boolean":
		return "boolean"
	case "null":
		return "null"
	case "array":
		if s.Items == nil {
			return "unknown[]"
		}
		item, _ := describedType(*s.Items)
		return "Array<" + item + ">"
	case "object":
		return objectType(s)
	}
	return "unknown"
}

func objectType(s schemaDoc) string {
	if len(s.Properties) > 0 {
		required := make(map[string]bool, len(s.Required))
		for _, name := range s.Required {
			required[name] = true
		}
		names := make([]string, 0, len(s.Properties))
		for name := range s.Properties {
			names = append(names, name)
		}
		sort.Strings(names)

		var b strings.Builder
		b.WriteString("{ ")
		for _, name := range names {
			property, _ := describedType(s.Properties[name])
			b.WriteString(strconv.Quote(name))
			if !required[name] {
				b.WriteString("?")
			}
			b.WriteString(": ")
			b.WriteString(property)
			b.WriteString("; ")
		}
		b.WriteString("}")
		return b.String()
	}
	if s.AdditionalProperties != nil {
		value, _ := describedType(*s.AdditionalProperties)
		return "Record<string, " + value + ">"
	}
	return "Record<string, unknown>"
}

// componentName gives the TypeScript name of a component of the description.
// The names of the components are the names of the entities, so they are kept;
// the one that would shadow a global of TypeScript is renamed.
func componentName(ref string) string {
	name := strings.TrimPrefix(ref, "#/components/schemas/")
	if renamed, ok := renamedComponents[name]; ok {
		return renamed
	}
	return sanitizeIdentifier(name)
}

// renamedComponents are the components whose name would hide a global.
var renamedComponents = map[string]string{
	"Error": "ErrorResponse",
}

func sanitizeIdentifier(name string) string {
	var b strings.Builder
	for i, r := range name {
		switch {
		case unicode.IsLetter(r) || r == '_' || r == '$':
			b.WriteRune(r)
		case unicode.IsDigit(r) && i > 0:
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

type document struct {
	Paths      map[string]map[string]operationDoc `json:"paths"`
	Components struct {
		Schemas map[string]schemaDoc `json:"schemas"`
	} `json:"components"`
}

type operationDoc struct {
	OperationID string         `json:"operationId"`
	Parameters  []parameterDoc `json:"parameters"`
	RequestBody *struct {
		Required bool `json:"required"`
		Content  map[string]struct {
			Schema schemaDoc `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
	Responses map[string]struct {
		Content map[string]struct {
			Schema schemaDoc `json:"schema"`
		} `json:"content"`
	} `json:"responses"`
}

type parameterDoc struct {
	Name     string    `json:"name"`
	In       string    `json:"in"`
	Required bool      `json:"required"`
	Schema   schemaDoc `json:"schema"`
}

type schemaDoc struct {
	Ref                  string               `json:"$ref"`
	Type                 json.RawMessage      `json:"type"`
	Format               string               `json:"format"`
	Nullable             bool                 `json:"nullable"`
	Enum                 []any                `json:"enum"`
	Properties           map[string]schemaDoc `json:"properties"`
	Required             []string             `json:"required"`
	Items                *schemaDoc           `json:"items"`
	AdditionalProperties *schemaDoc           `json:"additionalProperties"`
	OneOf                []schemaDoc          `json:"oneOf"`
	AnyOf                []schemaDoc          `json:"anyOf"`
	AllOf                []schemaDoc          `json:"allOf"`
}

// jsonKind gives the JSON type of a shape, which decides whether the router can
// read it from a query string.
func jsonKind(s schemaDoc) string {
	types, ok := s.typeNames()
	if !ok {
		return ""
	}
	for _, t := range types {
		if t != "null" {
			return t
		}
	}
	return ""
}

// typeNames reads the type of a shape, which the description writes as a name
// or as the list of names that includes null.
func (s schemaDoc) typeNames() ([]string, bool) {
	if len(s.Type) == 0 {
		return nil, false
	}
	var one string
	if err := json.Unmarshal(s.Type, &one); err == nil {
		return []string{one}, true
	}
	var many []string
	if err := json.Unmarshal(s.Type, &many); err == nil {
		return many, true
	}
	return nil, false
}

type generator struct {
	components map[string]schemaDoc
}

func (g *generator) render(ops []operation) ([]byte, int, int, error) {
	groups, err := groupOperations(ops)
	if err != nil {
		return nil, 0, 0, err
	}

	var b strings.Builder
	b.WriteString("/*\n")
	b.WriteString(" * SPDX-FileCopyrightText: Miuno\n")
	b.WriteString(" * SPDX-License-Identifier: AGPL-3.0-only\n")
	b.WriteString(" *\n")
	b.WriteString(" * Code generated by tools/v1sdk from the registry of the endpoints. DO NOT EDIT.\n")
	b.WriteString(" * The description it reads is the one the server publishes at /api/miuno/v1/openapi.json.\n")
	b.WriteString(" */\n\n")

	fmt.Fprintf(&b, "// %d operations, %d components.\n\n", len(ops), len(g.components))

	b.WriteString("/** The base path of the Miuno v1 API. */\n")
	b.WriteString("export const MIUNO_API_BASE = " + strconv.Quote(api.NativeBasePath) + ";\n\n")

	b.WriteString("export type HttpMethod = \"GET\" | \"POST\" | \"PATCH\" | \"PUT\" | \"DELETE\";\n\n")

	b.WriteString("export interface OperationSpec {\n")
	b.WriteString("  readonly method: HttpMethod;\n")
	b.WriteString("  readonly path: string;\n")
	b.WriteString("  readonly pathParams: readonly string[];\n")
	b.WriteString("  readonly queryParams: readonly string[];\n")
	b.WriteString("  readonly bodyParams: readonly string[];\n")
	b.WriteString("  readonly multipart: boolean;\n")
	b.WriteString("}\n\n")

	b.WriteString("export type OperationName =\n")
	for i, op := range ops {
		b.WriteString("  | " + strconv.Quote(op.Name))
		if i == len(ops)-1 {
			b.WriteString(";")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	b.WriteString("export const operations: Record<OperationName, OperationSpec> = {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "  %s: { method: %s, path: %s, pathParams: %s, queryParams: %s, bodyParams: %s, multipart: %t },\n",
			strconv.Quote(op.Name),
			strconv.Quote(op.HTTPMethod),
			strconv.Quote(op.Path),
			stringList(op.PathParams),
			stringList(op.QueryParams),
			stringList(op.BodyParams),
			op.Multipart,
		)
	}
	b.WriteString("};\n\n")

	b.WriteString("export interface OperationInputs {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "  %s: %s;\n", strconv.Quote(op.Name), inputType(op.Fields))
	}
	b.WriteString("}\n\n")

	b.WriteString("export interface OperationOutputs {\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "  %s: %s;\n", strconv.Quote(op.Name), op.Output)
	}
	b.WriteString("}\n\n")

	if err := g.writeComponents(&b); err != nil {
		return nil, 0, 0, err
	}

	for _, group := range groups {
		g.writeGroup(&b, group)
	}

	b.WriteString("\n/** The body of an error answer: the shape the api uses for every failure. */\n")
	b.WriteString("export interface MiunoErrorAnswer {\n")
	b.WriteString("  error?: { code?: string; message?: string; id?: string };\n")
	b.WriteString("}\n\n")

	b.WriteString("export class MiunoApiError extends Error {\n")
	b.WriteString("  readonly status: number;\n")
	b.WriteString("  readonly code: string | undefined;\n")
	b.WriteString("  readonly answer: unknown;\n\n")
	b.WriteString("  constructor(status: number, code: string | undefined, answer: unknown) {\n")
	b.WriteString("    super(code === undefined ? `the api answered ${status}` : `${code} (http ${status})`);\n")
	b.WriteString("    this.name = \"MiunoApiError\";\n")
	b.WriteString("    this.status = status;\n")
	b.WriteString("    this.code = code;\n")
	b.WriteString("    this.answer = answer;\n")
	b.WriteString("  }\n")
	b.WriteString("}\n\n")

	b.WriteString("export type MiunoToken = string | (() => string | undefined | Promise<string | undefined>);\n\n")
	b.WriteString("export interface MiunoClientOptions {\n")
	b.WriteString("  /** The origin of the instance, for example https://miuno.example. A path prefix is kept. */\n")
	b.WriteString("  readonly origin: string;\n")
	b.WriteString("  /** The account token, or a function that reads the current one. */\n")
	b.WriteString("  readonly token?: MiunoToken;\n")
	b.WriteString("  /** The fetch to use, which lets a test or a server runtime supply its own. */\n")
	b.WriteString("  readonly fetch?: typeof globalThis.fetch;\n")
	b.WriteString("}\n\n")

	b.WriteString("/**\n * The input of an operation that has a required field is required, and the\n * input of an operation whose fields are all optional may be left out.\n */\n")
	b.WriteString("type Args<K extends OperationName> = {} extends OperationInputs[K]\n")
	b.WriteString("  ? [input?: OperationInputs[K]]\n")
	b.WriteString("  : [input: OperationInputs[K]];\n\n")

	b.WriteString("export class MiunoClient {\n")
	b.WriteString("  origin: string;\n")
	b.WriteString("  token: MiunoToken | undefined;\n")
	b.WriteString("  private readonly transport: typeof globalThis.fetch;\n\n")
	b.WriteString("  constructor(options: MiunoClientOptions) {\n")
	b.WriteString("    let end = options.origin.length;\n")
	b.WriteString("    while (end > 0 && options.origin[end - 1] === \"/\") end -= 1;\n")
	b.WriteString("    this.origin = options.origin.slice(0, end);\n")
	b.WriteString("    this.token = options.token;\n")
	b.WriteString("    const transport = options.fetch ?? globalThis.fetch;\n")
	b.WriteString("    if (transport === undefined) {\n")
	b.WriteString("      throw new TypeError(\"MiunoClient needs a fetch implementation\");\n")
	b.WriteString("    }\n")
	b.WriteString("    this.transport = transport;\n")
	b.WriteString("  }\n\n")

	for _, group := range groups {
		fmt.Fprintf(&b, "  readonly %s: %s = {\n", group.Name, group.TypeName)
		for _, op := range group.Ops {
			if len(op.Fields) == 0 {
				fmt.Fprintf(&b, "    %s: () => this.request(%s),\n", op.Member, strconv.Quote(op.Name))
				continue
			}
			fmt.Fprintf(&b, "    %s: (input) => this.request(%s, input),\n", op.Member, strconv.Quote(op.Name))
		}
		b.WriteString("  };\n\n")
	}

	b.WriteString(g.requestMethod())

	return []byte(b.String()), len(ops), len(g.components), nil
}

func (g *generator) writeComponents(b *strings.Builder) error {
	names := make([]string, 0, len(g.components))
	for name := range g.components {
		names = append(names, name)
	}
	sort.Strings(names)

	// The shapes of the entities are written in the order of their names, and
	// two shapes may not end up with the same TypeScript name.
	seen := make(map[string]string, len(names))
	for _, name := range names {
		tsName := componentName("#/components/schemas/" + name)
		if other, ok := seen[tsName]; ok {
			return fmt.Errorf("the components %q and %q share the name %q", other, name, tsName)
		}
		seen[tsName] = name
	}

	for _, name := range names {
		s := g.components[name]
		tsName := componentName("#/components/schemas/" + name)
		switch {
		case s.Ref != "":
			fmt.Fprintf(b, "export type %s = %s;\n\n", tsName, componentName(s.Ref))
		default:
			body, _ := describedType(s)
			fmt.Fprintf(b, "export type %s = %s;\n\n", tsName, body)
		}
	}
	return nil
}

type group struct {
	Name     string
	TypeName string
	Ops      []operation
}

// groupOperations groups the operations by the resource of their name and
// refuses two operations of a resource that would become the same member.
func groupOperations(ops []operation) ([]group, error) {
	order := make([]string, 0, len(ops))
	byName := make(map[string][]operation, len(ops))
	for _, op := range ops {
		if _, ok := byName[op.Group]; !ok {
			order = append(order, op.Group)
		}
		byName[op.Group] = append(byName[op.Group], op)
		if reservedMembers[op.Group] {
			return nil, fmt.Errorf("the group %q hides a member of the client", op.Group)
		}
	}
	sort.Strings(order)

	groups := make([]group, 0, len(order))
	for _, name := range order {
		members := byName[name]
		seen := make(map[string]string, len(members))
		for _, op := range members {
			if other, ok := seen[op.Member]; ok {
				return nil, fmt.Errorf("the operations %q and %q become the member %q of %q", other, op.Name, op.Member, name)
			}
			seen[op.Member] = op.Name
		}
		groups = append(groups, group{
			Name:     name,
			TypeName: strings.ToUpper(name[:1]) + name[1:] + "Operations",
			Ops:      members,
		})
	}
	return groups, nil
}

// reservedMembers are the names the client already uses.
var reservedMembers = map[string]bool{
	"origin":    true,
	"token":     true,
	"request":   true,
	"transport": true,
}

func (g *generator) writeGroup(b *strings.Builder, group group) {
	fmt.Fprintf(b, "export interface %s {\n", group.TypeName)
	for _, op := range group.Ops {
		if op.Summary != "" {
			fmt.Fprintf(b, "  /** %s */\n", op.Summary)
		}
		switch {
		case len(op.Fields) == 0:
			fmt.Fprintf(b, "  %s(): Promise<%s>;\n", op.Member, op.Output)
		case op.hasRequiredField():
			fmt.Fprintf(b, "  %s(input: OperationInputs[%s]): Promise<%s>;\n", op.Member, strconv.Quote(op.Name), op.Output)
		default:
			fmt.Fprintf(b, "  %s(input?: OperationInputs[%s]): Promise<%s>;\n", op.Member, strconv.Quote(op.Name), op.Output)
		}
	}
	b.WriteString("}\n\n")
}

// requestMethod writes the one call every member of the client goes through.
func (g *generator) requestMethod() string {
	return `  /**
   * Calls one operation by name.
   *
   * The path parameters are substituted, the query parameters are encoded for a
   * GET, the body parameters are sent as JSON or as a multipart form, and the
   * account token travels in the Authorization header. An answer without a body
   * resolves to undefined, and an error answer rejects with MiunoApiError.
   */
  async request<K extends OperationName>(name: K, ...args: Args<K>): Promise<OperationOutputs[K]> {
    const spec = operations[name];
    const input = (args[0] ?? {}) as Record<string, unknown>;

    let path = spec.path;
    for (const param of spec.pathParams) {
      const value = input[param];
      if (value === undefined || value === null || value === "") {
        throw new TypeError("the operation " + name + " needs the path parameter " + param);
      }
      path = path.replace(` + "`{${param}}`" + `, encodeURIComponent(String(value)));
    }

    const query = new URLSearchParams();
    for (const param of spec.queryParams) {
      const value = input[param];
      if (value !== undefined && value !== null) {
        query.set(param, String(value));
      }
    }

    const token = typeof this.token === "function" ? await this.token() : this.token;
    const headers: Record<string, string> = { accept: "application/json" };
    if (token !== undefined) {
      headers.authorization = ` + "`Bearer ${token}`" + `;
    }

    let body: BodyInit | undefined;
    if (spec.multipart) {
      const form = new FormData();
      for (const param of spec.bodyParams) {
        const value = input[param];
        if (value === undefined || value === null) {
          continue;
        }
        form.append(param, value instanceof Blob ? value : String(value));
      }
      body = form;
    } else if (spec.bodyParams.length > 0) {
      const payload: Record<string, unknown> = {};
      let filled = false;
      for (const param of spec.bodyParams) {
        const value = input[param];
        if (value === undefined) {
          continue;
        }
        payload[param] = value;
        filled = true;
      }
      if (filled) {
        body = JSON.stringify(payload);
        headers["content-type"] = "application/json";
      }
    }

    const queryString = query.toString();
    const url = this.origin + MIUNO_API_BASE + path + (queryString ? "?" + queryString : "");

    const init: RequestInit = { method: spec.method, headers };
    if (body !== undefined) {
      init.body = body;
    }
    const answer = await this.transport(url, init);
    if (answer.status === 204) {
      return undefined as unknown as OperationOutputs[K];
    }

    const text = await answer.text();
    let parsed: unknown;
    try {
      parsed = text === "" ? undefined : JSON.parse(text);
    } catch {
      parsed = text;
    }

    if (!answer.ok) {
      const code = (parsed as MiunoErrorAnswer | undefined)?.error?.code;
      throw new MiunoApiError(answer.status, code, parsed);
    }

    return parsed as OperationOutputs[K];
  }
}
`
}

// inputType writes the shape of the input of an operation.
func inputType(fields []field) string {
	if len(fields) == 0 {
		return "Record<string, never>"
	}
	var b strings.Builder
	b.WriteString("{ ")
	for _, f := range fields {
		b.WriteString(strconv.Quote(f.Name))
		if !f.Required {
			b.WriteString("?")
		}
		b.WriteString(": ")
		b.WriteString(f.Type)
		b.WriteString("; ")
	}
	b.WriteString("}")
	return b.String()
}

func stringList(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, strconv.Quote(value))
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
