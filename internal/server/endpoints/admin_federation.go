/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/moderationlog"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the endpoints of the administration of the
// federation.
//
// The upstream backend declares them in the meta of every endpoint, so that a
// client of the upstream backend reacts the same way to this backend.
//
// Source: packages/backend/src/server/api/endpoints/admin/relays/add.ts
const errIDRelayInvalidURL = "fb8c92d3-d4e5-44e7-b3d4-800d5cef8b2c"

// adminFederationDeleteAllFiles returns the cleanup guard for the upstream endpoint.
func adminFederationDeleteAllFiles(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	_, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	return nil, apierr.NewUnavailable("Automatic Drive cleanup")
}

// adminFederationRefreshRemoteInstanceMetadata reads the metadata of the
// given instance again.
//
// The rules are the ones of the upstream
// admin/federation/refresh-remote-instance-metadata endpoint: the instance
// has to be known already, and the instance reads the metadata of it from the
// instance of it.
//
// Source: packages/backend/src/server/api/endpoints/admin/federation/refresh-remote-instance-metadata.ts
func adminFederationRefreshRemoteInstanceMetadata(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	service := req.Deps.FederatedInstances

	instance, err := service.Fetch(ctx, host)
	if err != nil {
		return nil, err
	}
	if instance == nil {
		return nil, apierr.NewInternalError()
	}

	// The upstream backend reads the metadata of the instance from the
	// instance of it, and it writes the moment of the reading into the
	// column `infoUpdatedAt` of the row of the instance.
	//
	// Source: packages/backend/src/core/FetchInstanceMetadataService.ts
	if err := service.RefreshMetadata(ctx, instance); err != nil {
		return nil, err
	}

	return nil, nil
}

// adminFederationRemoveAllFollowing takes the follows of the accounts of the
// given instance away.
//
// The rules are the ones of the upstream admin/federation/remove-all-following
// endpoint: the follows whose follower lives on the instance are taken away.
//
// Source: packages/backend/src/server/api/endpoints/admin/federation/remove-all-following.ts
func adminFederationRemoveAllFollowing(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	// The upstream backend takes the follows of the accounts of the instance
	// away, and it asks the other instance to take them away as well.
	//
	// The port takes them away in the database of the instance, because the
	// queue of the delivery of the upstream backend is not ported yet.
	//
	// Source: packages/backend/src/server/api/endpoints/admin/federation/remove-all-following.ts
	if err := req.Deps.Queries.FollowingDeleteOfFollowerHost(ctx, &host); err != nil {
		return nil, fmt.Errorf("endpoints: take the follows of the instance away: %w", err)
	}

	return nil, nil
}

// adminFederationUpdateInstance changes the state of the given instance.
//
// The rules are the ones of the upstream admin/federation/update-instance
// endpoint: the instance has to be known already, and only the settings that
// the caller named change.
//
// Source: packages/backend/src/server/api/endpoints/admin/federation/update-instance.ts
func adminFederationUpdateInstance(ctx context.Context, req *api.Request) (any, error) {
	me, err := requireModerator(ctx, req)
	if err != nil {
		return nil, err
	}

	host, err := requiredStringParam(req.Params, "host")
	if err != nil {
		return nil, err
	}

	service := req.Deps.FederatedInstances

	instance, err := service.Fetch(ctx, host)
	if err != nil {
		return nil, err
	}
	if instance == nil {
		return nil, apierr.NewInternalError()
	}

	isSuspendedBefore := instance.SuspensionState != "none"

	sets := map[string]any{}

	// The upstream backend changes the state of the suspension only when the
	// caller names it, and it names it with a boolean.
	//
	// Source: packages/backend/src/server/api/endpoints/admin/federation/update-instance.ts
	isSuspended := false
	hasIsSuspended := false

	raw, present := req.Params["isSuspended"]
	if present && raw != nil {
		value, ok := raw.(bool)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		isSuspended = value
		hasIsSuspended = true
	}

	if hasIsSuspended && isSuspendedBefore != isSuspended {
		if isSuspended {
			sets["suspensionState"] = "manuallySuspended"
		} else {
			sets["suspensionState"] = "none"
		}
	}

	moderationNote, err := optionalTextParam(req.Params, "moderationNote")
	if err != nil {
		return nil, err
	}
	hasModerationNote := false
	note := ""
	if moderationNote.Set && moderationNote.Value != nil {
		text, ok := moderationNote.Value.(string)
		if !ok {
			return nil, apierr.NewInvalidParam()
		}
		note = text
		hasModerationNote = true
		sets["moderationNote"] = note
	}

	if err := service.Update(ctx, instance.ID, sets); err != nil {
		return nil, err
	}

	// The upstream backend records the action in the log of the moderators.
	log := moderationlog.New(req.Deps.Queries)

	if hasIsSuspended && isSuspendedBefore != isSuspended {
		if isSuspended {
			if err := log.Log(ctx, me.ID, "suspendRemoteInstance", map[string]any{
				"id":   instance.ID,
				"host": instance.Host,
			}); err != nil {
				return nil, err
			}
		} else {
			if err := log.Log(ctx, me.ID, "unsuspendRemoteInstance", map[string]any{
				"id":   instance.ID,
				"host": instance.Host,
			}); err != nil {
				return nil, err
			}
		}
	}

	if hasModerationNote && instance.ModerationNote != note {
		if err := log.Log(ctx, me.ID, "updateRemoteInstanceNote", map[string]any{
			"id":     instance.ID,
			"host":   instance.Host,
			"before": instance.ModerationNote,
			"after":  note,
		}); err != nil {
			return nil, err
		}
	}

	return nil, nil
}

// isHTTPSAddress reports whether the address is an address of the web that
// holds the scheme of the secure web.
//
// The rules are the ones of the upstream admin/relays/add endpoint: a relay
// is reachable only over the secure web.
//
// Source: packages/backend/src/server/api/endpoints/admin/relays/add.ts
func isHTTPSAddress(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	return parsed.Scheme == "https" && parsed.Host != ""
}

// hostOfRelayAddress returns the name of the host of the address of a relay.
//
// The rules are the ones of the upstream admin/queue/deliver-delayed endpoint,
// which counts the jobs of the queue by the host of the address they go to.
//
// Source: packages/backend/src/server/api/endpoints/admin/queue/deliver-delayed.ts
func hostOfRelayAddress(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}
