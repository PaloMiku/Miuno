/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PaloMiku/miuno/internal/core/auth"
	"github.com/PaloMiku/miuno/internal/core/ratelimit"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// mcpStateKey carries the caller of one MCP HTTP request into its tool calls.
type mcpStateKey struct{}

// mcpCallState is the authenticated caller of an MCP HTTP request.
type mcpCallState struct {
	Caller     *api.User
	OAuth      bool
	RemoteAddr string
	RequestID  string
}

// mcpAllowedRead is the set of read-only endpoints exposed through MCP.
//
// The list is explicit rather than derived from the registry: administrative,
// credential, token, webhook, import/export and upload endpoints are never
// reachable through the model interface, even if an endpoint is added to the
// registry later.
var mcpAllowedRead = []string{
	"meta",
	"i",
	"i/notifications",
	"i/notifications-grouped",
	"i/favorites",
	"i/pages",
	"i/gallery/likes",
	"i/gallery/posts",
	"announcements",
	"announcements/show",
	"notes/show",
	"notes/show-partial-bulk",
	"notes/children",
	"notes/clips",
	"notes/conversation",
	"notes/featured",
	"notes/global-timeline",
	"notes/hybrid-timeline",
	"notes/local-timeline",
	"notes/timeline",
	"notes/user-list-timeline",
	"notes/mentions",
	"notes/reactions",
	"notes/renotes",
	"notes/replies",
	"notes/revisions",
	"notes/search",
	"notes/search-by-tag",
	"notes/state",
	"notes/polls/recommendation",
	"notes/drafts/count",
	"notes/drafts/list",
	"users/show",
	"users/search",
	"users/search-by-username-and-host",
	"users/achievements",
	"users/clips",
	"users/featured-notes",
	"users/followers",
	"users/following",
	"users/gallery/posts",
	"users/notes",
	"users/pages",
	"users/reactions",
	"users/relation",
	"users/recommendation",
	"hashtags/list",
	"hashtags/search",
	"hashtags/show",
	"hashtags/trend",
	"hashtags/users",
	"emojis",
	"pinned-users",
	"federation/stats",
	"federation/instances",
	"federation/show-instance",
	"federation/users",
	"drive/files",
	"drive/files/show",
	"drive/files/find",
	"drive/files/find-by-hash",
	"drive/files/check-existence",
	"drive/files/attached-notes",
	"drive/folders",
	"drive/folders/show",
	"drive/folders/find",
	"following/list",
	"following/requests/list",
	"following/requests/sent",
	"blocking/list",
	"mute/list",
	"renote-mute/list",
	"users/lists/list",
	"users/lists/show",
	"users/lists/get-memberships",
	"channels/show",
	"channels/search",
	"channels/featured",
	"channels/followed",
	"channels/timeline",
	"channels/members",
	"channels/owned",
	"channels/my-favorites",
	"channels/mute/list",
	"clips/show",
	"clips/list",
	"clips/notes",
	"clips/my-favorites",
	"pages/show",
	"pages/featured",
}

// mcpAllowedWrite is the set of mutating endpoints exposed through MCP.
//
// Only ordinary social actions are allowed. Account security, moderation,
// federation control and administrative operations remain outside this list.
var mcpAllowedWrite = []string{
	"notes/create",
	"notes/delete",
	"notes/edit",
	"notes/favorites/create",
	"notes/favorites/delete",
	"notes/reactions/create",
	"notes/reactions/delete",
	"notes/polls/vote",
	"notes/unrenote",
	"notes/thread-muting/create",
	"notes/thread-muting/delete",
	"notes/drafts/create",
	"notes/drafts/update",
	"notes/drafts/delete",
	"following/create",
	"following/delete",
	"following/update",
	"following/invalidate",
	"following/requests/accept",
	"following/requests/reject",
	"following/requests/cancel",
	"blocking/create",
	"blocking/delete",
	"mute/create",
	"mute/delete",
	"renote-mute/create",
	"renote-mute/delete",
	"users/lists/create",
	"users/lists/update",
	"users/lists/delete",
	"users/lists/favorite",
	"users/lists/unfavorite",
	"users/lists/push",
	"users/lists/pull",
	"users/lists/create-from-public",
	"users/lists/update-membership",
	"users/update-memo",
	"i/update",
	"i/pin",
	"i/unpin",
	"i/read-announcement",
	"channels/create",
	"channels/update",
	"channels/follow",
	"channels/unfollow",
	"channels/favorite",
	"channels/unfavorite",
	"channels/mute/create",
	"channels/mute/delete",
	"channels/read",
	"clips/create",
	"clips/update",
	"clips/delete",
	"clips/favorite",
	"clips/unfavorite",
	"clips/add-note",
	"clips/remove-note",
	"gallery/posts/create",
	"gallery/posts/update",
	"gallery/posts/delete",
	"gallery/posts/like",
	"gallery/posts/unlike",
	"pages/create",
	"pages/update",
	"pages/delete",
	"pages/like",
	"pages/unlike",
	"drive/folders/create",
	"drive/folders/update",
	"drive/folders/delete",
	"drive/files/update",
	"drive/files/delete",
}

// mcpDirectTools are endpoints offered as first-class tools. The remaining
// allowlisted endpoints stay reachable through the discovery tools.
var mcpDirectTools = []string{
	"meta",
	"i",
	"i/notifications",
	"notes/show",
	"notes/timeline",
	"notes/global-timeline",
	"notes/local-timeline",
	"notes/hybrid-timeline",
	"notes/search",
	"notes/reactions",
	"notes/renotes",
	"notes/replies",
	"users/show",
	"users/search",
	"users/notes",
	"users/followers",
	"users/following",
	"users/relation",
	"hashtags/trend",
	"hashtags/show",
	"announcements",
	"emojis",
	"federation/stats",
	"federation/instances",
	"drive/files",
	"users/lists/list",
	"channels/show",
	"channels/timeline",
	"clips/show",
	"following/list",
	"blocking/list",
	"mute/list",
	"notes/drafts/list",
	"notes/create",
	"notes/delete",
	"notes/edit",
	"notes/favorites/create",
	"notes/favorites/delete",
	"notes/reactions/create",
	"notes/reactions/delete",
	"notes/polls/vote",
	"following/create",
	"following/delete",
	"blocking/create",
	"blocking/delete",
	"mute/create",
	"mute/delete",
	"users/lists/create",
	"users/lists/push",
	"users/lists/pull",
	"i/update",
	"notes/drafts/create",
	"notes/drafts/update",
	"notes/drafts/delete",
}

// mcpEndpoint describes one endpoint exposed as an MCP tool.
type mcpEndpoint struct {
	Name     string
	Tool     string
	Spec     api.Spec
	Params   []api.Param
	ReadOnly bool
}

// mcpHandler serves the Streamable HTTP MCP endpoint.
type mcpHandler struct {
	server    *Server
	mcp       *mcp.Server
	stream    http.Handler
	order     []*mcpEndpoint
	byName    map[string]*mcpEndpoint
	byTool    map[string]*mcpEndpoint
	cfgOrigin string
}

// MCPHandler returns the HTTP handler of the MCP endpoint at /mcp.
func (s *Server) MCPHandler() http.Handler {
	h := &mcpHandler{
		server: s,
		byName: make(map[string]*mcpEndpoint),
		byTool: make(map[string]*mcpEndpoint),
	}
	if s.cfg != nil && strings.TrimSpace(s.cfg.URL) != "" {
		if u, err := url.Parse(strings.TrimSpace(s.cfg.URL)); err == nil && u.Scheme != "" && u.Host != "" {
			h.cfgOrigin = u.Scheme + "://" + u.Host
		}
	}

	h.mcp = mcp.NewServer(&mcp.Implementation{
		Name:    "miuno",
		Title:   "Miuno",
		Version: "1.0.0",
	}, &mcp.ServerOptions{
		Instructions: "Miuno is a federated social server. Tools call authenticated Miuno API endpoints with the caller's own token and permissions. Use miuno_search_endpoints and miuno_describe_endpoint to find the remaining allowlisted endpoints.",
	})

	readSet := make(map[string]bool, len(mcpAllowedRead))
	for _, name := range mcpAllowedRead {
		readSet[name] = true
	}
	allowSet := make(map[string]bool, len(mcpAllowedRead)+len(mcpAllowedWrite))
	for _, name := range mcpAllowedRead {
		allowSet[name] = true
	}
	for _, name := range mcpAllowedWrite {
		allowSet[name] = true
	}

	registry := s.registry
	if registry == nil {
		registry = api.Default
	}
	toolNames := make(map[string]bool)
	for _, name := range append(append([]string{}, mcpAllowedRead...), mcpAllowedWrite...) {
		if !allowSet[name] {
			continue
		}
		spec, ok := registry.Lookup(name)
		if !ok || spec.Native.Method == "" || spec.RequireFile {
			continue
		}
		params, ok := api.ParamsOf(name)
		if !ok {
			continue
		}
		base := "miuno_" + mcpToolName(name)
		toolName := base
		for n := 2; toolNames[toolName] || toolName == "miuno_search_endpoints" || toolName == "miuno_describe_endpoint" || toolName == "miuno_call_endpoint"; n++ {
			toolName = fmt.Sprintf("%s_%d", base, n)
		}
		toolNames[toolName] = true
		ep := &mcpEndpoint{
			Name:     name,
			Tool:     toolName,
			Spec:     spec,
			Params:   params,
			ReadOnly: readSet[name],
		}
		h.order = append(h.order, ep)
		h.byName[name] = ep
		h.byTool[toolName] = ep
	}
	sort.SliceStable(h.order, func(i, j int) bool { return h.order[i].Name < h.order[j].Name })

	direct := make(map[string]bool, len(mcpDirectTools))
	for _, name := range mcpDirectTools {
		direct[name] = true
	}
	for _, ep := range h.order {
		if !direct[ep.Name] {
			continue
		}
		tool := h.toolFor(ep)
		h.mcp.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var raw json.RawMessage
			if req != nil && req.Params != nil {
				raw = req.Params.Arguments
			}
			return h.callRaw(ctx, ep, raw)
		})
	}

	h.addDiscoveryTools()

	h.stream = mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return h.mcp },
		&mcp.StreamableHTTPOptions{
			Stateless:           true,
			JSONResponse:        true,
			MaxRequestBodyBytes: 2 << 20,
		},
	)
	return h
}

// mcpToolName converts an endpoint name to the characters MCP allows.
func mcpToolName(name string) string {
	r := strings.NewReplacer("/", "_", "-", "_", ".", "_", ":", "_")
	return r.Replace(name)
}

// toolFor renders one endpoint as an MCP tool declaration.
func (h *mcpHandler) toolFor(ep *mcpEndpoint) *mcp.Tool {
	desc := strings.TrimSpace(ep.Spec.Description)
	if desc == "" {
		desc = "Call the Miuno endpoint " + ep.Name + "."
	} else if !strings.HasSuffix(desc, ".") && !strings.HasSuffix(desc, "!") && !strings.HasSuffix(desc, "?") {
		desc += "."
	}
	desc += " Miuno endpoint: " + ep.Name + " (" + ep.Spec.Native.Method + " " + ep.Spec.Native.Path + ")."
	destructive := !ep.ReadOnly
	idempotent := ep.ReadOnly || mcpIdempotent(ep.Name)
	openWorld := true
	return &mcp.Tool{
		Name:        ep.Tool,
		Title:       ep.Name,
		Description: desc,
		InputSchema: mcpInputSchema(ep.Params),
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    ep.ReadOnly,
			DestructiveHint: &destructive,
			IdempotentHint:  idempotent,
			OpenWorldHint:   &openWorld,
		},
	}
}

func mcpIdempotent(name string) bool {
	for _, action := range []string{"/delete", "/remove", "/unfavorite", "/unfollow", "/unlike", "/unpin", "/unrenote", "/update", "/invalidate", "/cancel", "/read"} {
		if strings.HasSuffix(name, action) {
			return true
		}
	}
	return false
}

// mcpInputSchema renders the parameters of an endpoint as a JSON Schema
// object for an MCP tool.
func mcpInputSchema(params []api.Param) map[string]any {
	properties := make(map[string]any, len(params))
	required := make([]string, 0, len(params))
	alternatives := make([]any, 0)
	for _, param := range params {
		if param.Name == "i" || param.Name == "file" {
			continue
		}
		properties[param.Name] = mcpParamSchema(param)
		if param.Required && len(param.Alternatives) == 0 {
			required = append(required, param.Name)
		}
		if len(param.Alternatives) > 0 {
			alternatives = append(alternatives, map[string]any{"required": []string{param.Name}})
		}
	}
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	if len(alternatives) > 0 {
		schema["anyOf"] = alternatives
	}
	return schema
}

func mcpParamSchema(param api.Param) map[string]any {
	schema := map[string]any{}
	typ := ""
	switch param.Type {
	case "String", "Date", "DateTime":
		typ = "string"
		if param.Type == "Date" || param.Type == "DateTime" {
			schema["format"] = "date-time"
		}
	case "Number":
		typ = "number"
	case "Integer":
		typ = "integer"
	case "Boolean":
		typ = "boolean"
	case "Array":
		typ = "array"
		schema["items"] = map[string]any{}
	case "Object":
		typ = "object"
		if len(param.Properties) > 0 {
			properties := make(map[string]any, len(param.Properties))
			required := make([]string, 0)
			for _, property := range param.Properties {
				properties[property.Name] = mcpParamSchema(property)
				if property.Required {
					required = append(required, property.Name)
				}
			}
			schema["properties"] = properties
			if len(required) > 0 {
				schema["required"] = required
			}
		} else {
			schema["additionalProperties"] = true
		}
	case "Null":
		typ = "null"
	}
	if typ != "" {
		if param.Nullable {
			schema["type"] = []string{typ, "null"}
		} else {
			schema["type"] = typ
		}
	}
	if len(param.Enum) > 0 {
		enum := make([]any, 0, len(param.Enum)+1)
		for _, value := range param.Enum {
			enum = append(enum, value)
		}
		if param.Nullable {
			enum = append(enum, nil)
		}
		schema["enum"] = enum
	}
	if param.MinLength > 0 {
		schema["minLength"] = param.MinLength
	}
	if param.MaxLength > 0 {
		schema["maxLength"] = param.MaxLength
	}
	if param.HasMinimum {
		schema["minimum"] = param.Minimum
	}
	if param.HasMaximum {
		schema["maximum"] = param.Maximum
	}
	if param.HasDefault {
		switch param.Type {
		case "Boolean":
			switch param.Default {
			case "true":
				schema["default"] = true
			case "false":
				schema["default"] = false
			default:
				schema["default"] = param.Default
			}
		case "Integer", "Number":
			if number, err := strconv.ParseFloat(param.Default, 64); err == nil {
				schema["default"] = number
			} else {
				schema["default"] = param.Default
			}
		default:
			schema["default"] = param.Default
		}
	}
	return schema
}

func (h *mcpHandler) allowDiscovery(ctx context.Context) bool {
	state, ok := ctx.Value(mcpStateKey{}).(mcpCallState)
	if !ok || state.Caller == nil {
		return true
	}
	return h.server.checkRateLimit("mcp-discovery:"+state.Caller.ID, time.Minute, mcpDiscoveryLimitMax).Allowed
}

func (h *mcpHandler) addDiscoveryTools() {
	h.mcp.AddTool(&mcp.Tool{
		Name:        "miuno_search_endpoints",
		Title:       "Search Miuno endpoints",
		Description: "Search the Miuno API endpoints that this MCP server allows. Returns endpoint names, their corresponding tool names and input schema, so results can usually be passed straight to miuno_call_endpoint. Use miuno_describe_endpoint only when the endpoint description or schema is still unclear.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":     map[string]any{"type": "string", "description": "Text to match in endpoint names or descriptions. Multiple space-separated keywords must all match. Empty lists all allowed endpoints."},
				"read_only": map[string]any{"type": "boolean", "description": "Only return read-only endpoints when true."},
				"limit":     map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "default": 20},
			},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: mcpBool(false), IdempotentHint: true, OpenWorldHint: mcpBool(false)},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !h.allowDiscovery(ctx) {
			return mcpError("Too many requests. Try again later."), nil
		}
		var in struct {
			Query    string `json:"query"`
			ReadOnly bool   `json:"read_only"`
			Limit    int    `json:"limit"`
		}
		if req != nil && req.Params != nil {
			if err := mcpDecodeArgs(req.Params.Arguments, &in); err != nil {
				return mcpError("invalid arguments: " + err.Error()), nil
			}
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		if limit > 100 {
			limit = 100
		}
		q := strings.ToLower(strings.TrimSpace(in.Query))
		tokens := strings.Fields(q)
		type match struct {
			score int
			entry map[string]any
		}
		matches := make([]match, 0, limit)
		total := 0
		for _, ep := range h.order {
			if in.ReadOnly && !ep.ReadOnly {
				continue
			}
			name := strings.ToLower(ep.Name)
			desc := strings.ToLower(ep.Spec.Description)
			haystack := name + " " + desc + " " + strings.ToLower(ep.Tool)
			score := 0
			if len(tokens) > 0 {
				matched := true
				for _, token := range tokens {
					if strings.Contains(name, token) {
						score += 2
					} else if strings.Contains(desc, token) {
						score++
					} else if !strings.Contains(haystack, token) {
						matched = false
						break
					}
				}
				if !matched {
					continue
				}
			}
			if name == q {
				score += 100
			} else if q != "" && strings.Contains(name, q) {
				score += 10
			}
			total++
			matches = append(matches, match{score: score, entry: map[string]any{
				"endpoint":     ep.Name,
				"tool":         ep.Tool,
				"method":       ep.Spec.Native.Method,
				"read_only":    ep.ReadOnly,
				"description":  ep.Spec.Description,
				"input_schema": mcpInputSchema(ep.Params),
			}})
		}
		sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
		if len(matches) > limit {
			matches = matches[:limit]
		}
		results := make([]map[string]any, 0, len(matches))
		for _, item := range matches {
			results = append(results, item.entry)
		}
		return mcpJSONResult(map[string]any{"endpoints": results, "total": total})
	})

	h.mcp.AddTool(&mcp.Tool{
		Name:        "miuno_describe_endpoint",
		Title:       "Describe a Miuno endpoint",
		Description: "Return the description, HTTP method, path and parameter schema of an allowed Miuno endpoint.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"endpoint": map[string]any{"type": "string", "description": "Endpoint name, for example notes/show."},
			},
			"required":             []string{"endpoint"},
			"additionalProperties": false,
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: mcpBool(false), IdempotentHint: true, OpenWorldHint: mcpBool(false)},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !h.allowDiscovery(ctx) {
			return mcpError("Too many requests. Try again later."), nil
		}
		var in struct {
			Endpoint string `json:"endpoint"`
		}
		if req != nil && req.Params != nil {
			if err := mcpDecodeArgs(req.Params.Arguments, &in); err != nil {
				return mcpError("invalid arguments: " + err.Error()), nil
			}
		}
		ep, ok := h.byName[strings.TrimSpace(in.Endpoint)]
		if !ok {
			return mcpError("endpoint is not available through MCP: " + in.Endpoint + ". Use miuno_search_endpoints to list allowed endpoints."), nil
		}
		return mcpJSONResult(map[string]any{
			"endpoint":     ep.Name,
			"tool":         ep.Tool,
			"method":       ep.Spec.Native.Method,
			"path":         ep.Spec.Native.Path,
			"read_only":    ep.ReadOnly,
			"description":  ep.Spec.Description,
			"input_schema": mcpInputSchema(ep.Params),
		})
	})

	h.mcp.AddTool(&mcp.Tool{
		Name:        "miuno_call_endpoint",
		Title:       "Call a Miuno endpoint",
		Description: "Call any allowlisted Miuno API endpoint with an arguments object. The endpoint runs with the caller's token, permissions and rate limits. Use miuno_describe_endpoint first to inspect its parameters.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"endpoint":  map[string]any{"type": "string", "description": "Endpoint name, for example notes/show."},
				"arguments": map[string]any{"type": "object", "description": "Endpoint parameters matching the described input schema.", "additionalProperties": true},
			},
			"required":             []string{"endpoint"},
			"additionalProperties": false,
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: mcpBool(true), IdempotentHint: false, OpenWorldHint: mcpBool(true)},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			Endpoint  string         `json:"endpoint"`
			Arguments map[string]any `json:"arguments"`
		}
		if req != nil && req.Params != nil {
			if err := mcpDecodeArgs(req.Params.Arguments, &in); err != nil {
				return mcpError("invalid arguments: " + err.Error()), nil
			}
		}
		ep, ok := h.byName[strings.TrimSpace(in.Endpoint)]
		if !ok {
			return mcpError("endpoint is not available through MCP: " + in.Endpoint + ". Use miuno_search_endpoints to list allowed endpoints."), nil
		}
		raw, err := json.Marshal(in.Arguments)
		if err != nil {
			return mcpError("invalid arguments: " + err.Error()), nil
		}
		return h.callRaw(ctx, ep, raw)
	})
}

func mcpBool(v bool) *bool { return &v }

// mcpDecodeArgs decodes a JSON arguments payload, accepting an empty payload.
func mcpDecodeArgs(raw json.RawMessage, out any) error {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("arguments must be a JSON object")
	}
	return nil
}

// callRaw runs one endpoint with the decoded tool arguments.
func (h *mcpHandler) callRaw(ctx context.Context, ep *mcpEndpoint, raw json.RawMessage) (result *mcp.CallToolResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if h.server.logger != nil {
				h.server.logger.Error("panic while serving an MCP tool call", "endpoint", ep.Name, "panic", recovered)
			}
			result = mcpError("internal error while calling " + ep.Name)
			err = nil
		}
	}()
	state, ok := ctx.Value(mcpStateKey{}).(mcpCallState)
	if !ok || state.Caller == nil {
		return mcpError("authentication required"), nil
	}
	// API permissions can span both directions (e.g. channels/read).
	// Enforce the granted OAuth scope before the regular API checks.
	if state.OAuth {
		required := "read"
		if !ep.ReadOnly {
			required = "write"
		}
		allowed, err := h.server.deps.Queries.McpOAuthTokenAllows(ctx, sqlc.McpOAuthTokenAllowsParams{
			AccessTokenID: state.Caller.AccessTokenID,
			RequiredScope: required,
		})
		if err != nil {
			return mcpError("could not verify OAuth scope"), nil
		}
		if !allowed {
			return mcpError("this tool requires the " + required + " scope"), nil
		}
	}
	args := map[string]any{}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		if err := json.Unmarshal(trimmed, &args); err != nil || args == nil {
			return mcpError("arguments must be a JSON object"), nil
		}
	}

	declared := make(map[string]bool, len(ep.Params))
	for _, param := range ep.Params {
		declared[param.Name] = true
	}
	for key := range args {
		if key == "i" {
			return mcpError("do not pass credentials as an argument; MCP authenticates with the Authorization header"), nil
		}
		if !declared[key] {
			return mcpError(fmt.Sprintf("unknown parameter %q for endpoint %s", key, ep.Name)), nil
		}
	}

	path := ep.Spec.Native.Path
	pathValues := make(map[string]string)
	for _, name := range ep.Spec.Native.PathParams() {
		value, present := args[name]
		if !present || value == nil {
			return mcpError(fmt.Sprintf("missing path parameter %q for endpoint %s", name, ep.Name)), nil
		}
		text, err := mcpPathValue(value)
		if err != nil {
			return mcpError(fmt.Sprintf("invalid path parameter %q: %v", name, err)), nil
		}
		if text == "" || text == "." || text == ".." || strings.Contains(text, "/") {
			return mcpError(fmt.Sprintf("invalid path parameter %q", name)), nil
		}
		pathValues[name] = text
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(text))
		delete(args, name)
	}

	var target string
	var body *bytes.Reader
	method := ep.Spec.Native.Method
	if method == http.MethodGet {
		query := url.Values{}
		for key, value := range args {
			if value == nil {
				continue
			}
			text, err := mcpQueryValue(value)
			if err != nil {
				return mcpError(fmt.Sprintf("invalid query parameter %q: %v", key, err)), nil
			}
			query.Set(key, text)
		}
		target = "http://miuno.invalid" + path
		if encoded := query.Encode(); encoded != "" {
			target += "?" + encoded
		}
	} else {
		payload, err := json.Marshal(args)
		if err != nil {
			return mcpError("could not encode arguments: " + err.Error()), nil
		}
		target = "http://miuno.invalid" + path
		body = bytes.NewReader(payload)
	}

	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, target, body)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	req.RemoteAddr = state.RemoteAddr
	for name, value := range pathValues {
		req.SetPathValue(name, value)
	}
	callCtx := WithUser(ctx, state.Caller)
	callCtx = context.WithValue(callCtx, requestIDContextKey{}, state.RequestID)
	req = req.WithContext(callCtx)

	recorder := httptest.NewRecorder()
	h.server.endpointHandler(ep.Spec, &ep.Spec.Native)(recorder, req)
	return mcpResultFromResponse(ep.Name, recorder)
}

func mcpPathValue(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case bool:
		return strconv.FormatBool(v), nil
	case float64:
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10), nil
		}
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", errors.New("expected a string or number")
	}
}

func mcpQueryValue(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case bool:
		return strconv.FormatBool(v), nil
	case float64:
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10), nil
		}
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", errors.New("GET parameters must be strings, numbers or booleans")
	}
}

func mcpResultFromResponse(endpoint string, recorder *httptest.ResponseRecorder) (*mcp.CallToolResult, error) {
	status := recorder.Code
	body := bytes.TrimSpace(recorder.Body.Bytes())
	if status >= 200 && status < 300 {
		if len(body) == 0 {
			return mcpJSONResult(map[string]any{"ok": true})
		}
		var parsed any
		if err := json.Unmarshal(body, &parsed); err == nil {
			result := &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
			}
			if object, ok := parsed.(map[string]any); ok {
				result.StructuredContent = object
			}
			return result, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}, nil
	}

	var envelope struct {
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
			ID      string `json:"id"`
		} `json:"error"`
	}
	if len(body) > 0 && json.Unmarshal(body, &envelope) == nil && envelope.Error.Message != "" {
		text := fmt.Sprintf("%s failed (HTTP %d): %s", endpoint, status, envelope.Error.Message)
		if envelope.Error.Code != "" {
			text += " [" + envelope.Error.Code + "]"
		}
		return mcpError(text), nil
	}
	text := fmt.Sprintf("%s failed (HTTP %d)", endpoint, status)
	if len(body) > 0 {
		text += ": " + string(body)
	} else if statusText := http.StatusText(status); statusText != "" {
		text += ": " + statusText
	}
	return mcpError(text), nil
}

func mcpJSONResult(value any) (*mcp.CallToolResult, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return mcpError("could not encode result: " + err.Error()), nil
	}
	result := &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
	}
	if object, ok := value.(map[string]any); ok {
		result.StructuredContent = object
	}
	return result, nil
}

func mcpError(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: message}},
	}
}

// ServeHTTP authenticates the request and serves the Streamable HTTP protocol.
func (h *mcpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.originAllowed(r) {
		http.Error(w, "Forbidden: invalid Origin", http.StatusForbidden)
		return
	}
	if h.server.authenticator == nil {
		http.Error(w, "MCP authentication is not configured", http.StatusServiceUnavailable)
		return
	}
	token := auth.BearerToken(r.Header.Get("Authorization"))
	if token == "" {
		w.Header().Set("WWW-Authenticate", h.wwwAuthenticate(r, ""))
		http.Error(w, "Unauthorized: send an Authorization: Bearer token", http.StatusUnauthorized)
		return
	}
	if h.server.cfg != nil && h.server.cfg.IPRateLimitEnabled() {
		actor := ratelimit.ActorKey(h.server.clientAddress(r))
		decision := h.server.checkRateLimit("mcp-auth:"+actor, time.Minute, authAttemptLimitMax)
		if !decision.Allowed {
			writeMCPRateLimit(w, decision.Reset)
			return
		}
	}
	user, accessToken, err := h.server.authenticator.AuthenticateMCP(r.Context(), token)
	if err != nil {
		if errors.Is(err, auth.ErrAccountSuspended) {
			w.Header().Set("WWW-Authenticate", h.wwwAuthenticate(r, `error="invalid_token", error_description="Account suspended"`))
			http.Error(w, "Forbidden: account suspended", http.StatusForbidden)
			return
		}
		if errors.Is(err, auth.ErrAuthenticationFailed) {
			w.Header().Set("WWW-Authenticate", h.wwwAuthenticate(r, `error="invalid_token"`))
			http.Error(w, "Unauthorized: invalid token", http.StatusUnauthorized)
			return
		}
		http.Error(w, "Authentication service unavailable", http.StatusInternalServerError)
		return
	}
	caller := CallerOf(user, accessToken)
	if decision := h.server.checkRateLimit("mcp-request:"+caller.ID, time.Minute, mcpRequestLimitMax); !decision.Allowed {
		writeMCPRateLimit(w, decision.Reset)
		return
	}
	state := mcpCallState{
		Caller:     caller,
		OAuth:      accessToken != nil && auth.IsMCPSession(accessToken.Session),
		RemoteAddr: h.server.clientAddress(r),
		RequestID:  RequestID(r.Context()),
	}
	ctx := WithUser(r.Context(), caller)
	ctx = context.WithValue(ctx, mcpStateKey{}, state)
	h.stream.ServeHTTP(w, r.WithContext(ctx))
}

// wwwAuthenticate builds the Bearer challenge of an unauthenticated request.
// It advertises the protected resource metadata so that OAuth capable MCP
// clients can discover the authorization server of the instance.
func (h *mcpHandler) wwwAuthenticate(r *http.Request, extra string) string {
	challenge := `Bearer realm="Miuno MCP"`
	if metadata := h.server.mcpProtectedResourceMetadataURL(r); metadata != "" {
		challenge += fmt.Sprintf(", resource_metadata=%q", metadata)
	}
	if extra != "" {
		challenge += ", " + extra
	}
	return challenge
}

// originAllowed applies the MCP transport's origin validation. Non-browser
// clients send no Origin and are accepted. Browser origins are limited to the
// configured instance origin, the current host and loopback inspectors.
func (h *mcpHandler) originAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	if h.cfgOrigin != "" && strings.EqualFold(origin, h.cfgOrigin) {
		return true
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}
