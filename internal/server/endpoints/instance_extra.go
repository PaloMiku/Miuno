/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/core/serverinfo"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/core/users"
	"github.com/PaloMiku/miuno/internal/netguard"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The errors of the endpoints that are left of the instance.
//
// The identifiers are the ones of the upstream backend, so that a client of the
// upstream backend reacts the same way to this backend.
const (
	errIDExtResourceInvalidSchema  = "bb774091-7a15-4a70-9dc5-6ac8cf125856"
	errIDExtResourceHashDidntMatch = "693ba8ba-b486-40df-a174-72f8279b56a4"
)

// instanceUsers returns the accounts of the instance.
//
// The rules are the ones of the upstream users endpoint.
func instanceUsers(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts := users.ListOptions{
		Limit: 10,
		State: "all",
		Me:    me,
	}

	if raw, present := req.Params["limit"]; present {
		limit, ok := raw.(float64)
		if !ok || limit < 1 || limit > 100 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Limit = int(limit)
	}
	if raw, present := req.Params["offset"]; present {
		offset, ok := raw.(float64)
		if !ok || offset < 0 {
			return nil, apierr.NewInvalidParam()
		}
		opts.Offset = int(offset)
	}
	if raw, present := req.Params["sort"]; present {
		sort, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch sort {
		case "+follower", "-follower", "+createdAt", "-createdAt", "+updatedAt", "-updatedAt":
			opts.Sort = sort
		default:
			return nil, apierr.NewInvalidParam()
		}
	}
	if raw, present := req.Params["state"]; present {
		state, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch state {
		case "all", "alive":
			opts.State = state
		default:
			return nil, apierr.NewInvalidParam()
		}
	}
	if raw, present := req.Params["origin"]; present {
		origin, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		switch origin {
		case "combined", "local", "remote":
			opts.Origin = origin
		default:
			return nil, apierr.NewInvalidParam()
		}
	}
	if raw, present := req.Params["hostname"]; present && raw != nil {
		hostname, ok := raw.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		opts.Hostname = &hostname
	}

	service := req.Deps.Accounts

	accounts, err := service.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	packer := req.Deps.Users

	out := make([]any, 0, len(accounts))
	for _, account := range accounts {
		packed, err := packer.Pack(ctx, account, user.PackOptions{
			Schema: user.SchemaDetailed,
			Me:     me,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// fetchExternalResources reads a resource of another address.
//
// The rules are the ones of the upstream fetch-external-resources endpoint.
func fetchExternalResources(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireUser(ctx, req); err != nil {
		return nil, err
	}

	address, ok := req.Params.String("url")
	if !ok || address == "" {
		return nil, apierr.NewInvalidParam()
	}

	hash, ok := req.Params.String("hash")
	if !ok || hash == "" {
		return nil, apierr.NewInvalidParam()
	}

	var allowed []string
	if req.Deps.Config != nil {
		allowed = req.Deps.Config.AllowedPrivateNetworks
	}

	body, err := fetchExternalResource(ctx, allowed, address)
	if err != nil {
		return nil, err
	}

	var resource struct {
		Type string `json:"type"`
		Data string `json:"data"`
	}
	if err := json.Unmarshal(body, &resource); err != nil {
		return nil, newInstanceError(
			"External resource returned invalid schema.",
			"EXT_RESOURCE_RETURNED_INVALID_SCHEMA", errIDExtResourceInvalidSchema)
	}
	if resource.Type == "" || resource.Data == "" {
		return nil, newInstanceError(
			"External resource returned invalid schema.",
			"EXT_RESOURCE_RETURNED_INVALID_SCHEMA", errIDExtResourceInvalidSchema)
	}

	sum := sha512.Sum512([]byte(strings.ReplaceAll(resource.Data, "\r\n", "\n")))
	if hex.EncodeToString(sum[:]) != hash {
		return nil, newInstanceError(
			"Hash did not match.",
			"EXT_RESOURCE_HASH_DIDNT_MATCH", errIDExtResourceHashDidntMatch)
	}

	return map[string]any{
		"type": resource.Type,
		"data": resource.Data,
	}, nil
}

// The limits of the request of an external resource.
const (
	// extResourceTimeout is the time the address of a resource may take to
	// answer.
	extResourceTimeout = 30 * time.Second
	// extResourceMaxSize is the number of the bytes a resource may hold.
	extResourceMaxSize = 1024 * 1024
)

// fetchExternalResource reads the resource of an address.
//
// The address is read with the guard of the addresses of the private networks,
// because every account of the instance may name the address: without the
// guard, an account that names a service of the machine, or of the network of
// it, reads the service, and the instance answers with what the service said.
// The networks that the configuration of the instance allows go through the
// guard, the way they go through the agents of the HttpRequestService of the
// upstream backend.
//
// The address has to name a page of the web: the guard reads the address that
// the client of the HTTP of Go opens, and that client happens to read a file of
// the machine for an address that names no network at all.
//
// Source: packages/backend/src/server/api/endpoints/fetch-external-resources.ts
func fetchExternalResource(ctx context.Context, allowed []string, address string) ([]byte, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, apierr.NewInvalidParam()
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, apierr.NewInvalidParam()
	}
	request.Header.Set("Accept", "application/json")

	client := &http.Client{
		Timeout: extResourceTimeout,
		// The transport makes the handshake of TLS itself, because a dialer
		// of TLS of its own that answers with a plain connection writes the
		// request of the web over TLS as plain text.
		Transport: &http.Transport{
			DialContext: netguard.New(allowed).DialContext,
		},
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, apierr.NewInvalidParam()
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, apierr.NewInvalidParam()
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, extResourceMaxSize+1))
	if err != nil {
		return nil, apierr.NewInvalidParam()
	}
	if len(body) > extResourceMaxSize {
		return nil, apierr.NewInvalidParam()
	}

	return body, nil
}

// serverInfo tells the state of the machine the instance runs on.
//
// The rules are the ones of the upstream server-info endpoint.
func serverInfo(ctx context.Context, req *api.Request) (any, error) {
	instance, err := meta.Load(ctx, req.Deps.Pool)
	if err != nil {
		return nil, err
	}

	// The upstream backend hides the state of the machine when the instance
	// does not let it be seen.
	if !instance.EnableServerMachineStats {
		return map[string]any{
			"machine": "?",
			"cpu": map[string]any{
				"model": "?",
				"cores": 0,
			},
			"mem": map[string]any{
				"total": 0,
			},
			"fs": map[string]any{
				"total": 0,
				"used":  0,
			},
		}, nil
	}

	state := serverinfo.Read()

	return map[string]any{
		"machine": state.Machine,
		"cpu": map[string]any{
			"model": state.CPUModel,
			"cores": state.CPUCores,
		},
		"mem": map[string]any{
			"total": state.MemoryTotal,
		},
		"fs": map[string]any{
			"total": state.FilesystemTotal,
			"used":  state.FilesystemUsed,
		},
	}, nil
}
