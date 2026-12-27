/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/core/systemaccount"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// adminRelaysAdd records a relay server of the instance.
//
// The rules are the ones of the upstream admin/relays/add endpoint: the
// address has to be an address of the secure web, and the relay asks for the
// activities of the instance.
//
// Source: packages/backend/src/server/api/endpoints/admin/relays/add.ts
func adminRelaysAdd(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	inbox, err := requiredStringParam(req.Params, "inbox")
	if err != nil {
		return nil, err
	}

	if !isHTTPSAddress(inbox) {
		return nil, &apierr.APIError{
			Message:        "Invalid URL",
			Code:           "INVALID_URL",
			ID:             errIDRelayInvalidURL,
			Kind:           apierr.KindClient,
			HTTPStatusCode: 400,
		}
	}

	relay, err := req.Deps.FederatedInstances.AddRelay(ctx, inbox)
	if err != nil {
		return nil, err
	}

	// The upstream backend follows the relay after it records it, so that the
	// answer of the relay finds the row of it, and it answers with the row of a
	// relay that has not answered yet.
	if err := deliverFollowOfRelay(ctx, req, relay); err != nil {
		return nil, err
	}

	return federatedinstance.PackRelay(relay), nil
}

// deliverFollowOfRelay puts the following of a relay of the instance into the
// queue of the delivery.
//
// The upstream backend follows the relay with the account of the relay of the
// instance, so that the relay knows the instance from the following of an
// account of it, and it delivers the activity to the inbox of the relay with
// that account as the sender. The relay answers with the activity of the
// accepting, which the inbox of the instance records as the state of the relay.
//
// Source: packages/backend/src/core/RelayService.ts (addRelay)
func deliverFollowOfRelay(ctx context.Context, req *api.Request, relay *federatedinstance.Relay) error {
	return deliverOfRelay(ctx, req, relay, func(r *activitypub.Renderer, actorID string) activitypub.IObject {
		return r.RenderFollowRelay(relay.ID, actorID)
	})
}

// deliverUndoFollowOfRelay puts the taking back of the following of a relay of
// the instance into the queue of the delivery.
//
// The upstream backend takes the following back before it forgets the relay, so
// that the relay stops sending the activities of the instance. A relay that is
// only forgotten goes on delivering them, and they arrive at an instance that
// has no row of the relay any more.
//
// Source: packages/backend/src/core/RelayService.ts (removeRelay)
func deliverUndoFollowOfRelay(ctx context.Context, req *api.Request, relay *federatedinstance.Relay) error {
	return deliverOfRelay(ctx, req, relay, func(r *activitypub.Renderer, actorID string) activitypub.IObject {
		return r.RenderUndo(r.RenderFollowRelay(relay.ID, actorID), actorID)
	})
}

// deliverOfRelay puts an activity of the account of the relay of the instance
// into the queue of the delivery, addressed to the inbox of the relay.
//
// The upstream backend wraps the activity into the context of the federation,
// which the relay reads the audience of the activity from.
//
// An instance that names no Redis runs no worker of the delivery, so there is
// nothing to put the activity into, and the relay stays in the state it was in.
func deliverOfRelay(ctx context.Context, req *api.Request, relay *federatedinstance.Relay, render func(*activitypub.Renderer, string) activitypub.IObject) error {
	backend := queueBackend(req)
	if backend == nil {
		return nil
	}

	account, err := req.Deps.SystemAccounts.Fetch(ctx, systemaccount.KindRelay)
	if err != nil {
		return err
	}

	renderer := &activitypub.Renderer{
		InstanceURL: instanceURLOfConfig(req),
		Host:        hostOfConfig(req),
	}

	body, err := json.Marshal(renderer.AddContext(render(renderer, account.ID)))
	if err != nil {
		return fmt.Errorf("endpoints: read the activity of the relay: %w", err)
	}

	return (&activitypub.QueueDeliveryQueue{Backend: backend}).AddDelivery(ctx, activitypub.DeliverJobData{
		UserID:        account.ID,
		Content:       string(body),
		Digest:        httpsig.Digest(body),
		To:            relay.Inbox,
		IsSharedInbox: false,
	})
}

// adminRelaysList shows the relay servers of the instance.
//
// The rules are the ones of the upstream admin/relays/list endpoint.
//
// Source: packages/backend/src/server/api/endpoints/admin/relays/list.ts
func adminRelaysList(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	relays, err := req.Deps.FederatedInstances.ListRelays(ctx)
	if err != nil {
		return nil, err
	}

	out := []any{}
	for _, relay := range relays {
		out = append(out, federatedinstance.PackRelay(relay))
	}
	return out, nil
}

// adminRelaysRemove takes a relay server of the instance away.
//
// The rules are the ones of the upstream admin/relays/remove endpoint: the
// relay has to be known already.
//
// Source: packages/backend/src/server/api/endpoints/admin/relays/remove.ts
func adminRelaysRemove(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	inbox, err := requiredStringParam(req.Params, "inbox")
	if err != nil {
		return nil, err
	}

	service := req.Deps.FederatedInstances

	// The row is read before the removal, because the upstream backend names
	// the activity of the taking back of the following with the id of it, and
	// after the removal there is no row to name it with.
	relays, err := service.ListRelays(ctx)
	if err != nil {
		return nil, err
	}
	var relay *federatedinstance.Relay
	for _, candidate := range relays {
		if federatedinstance.SameRelayInbox(candidate.Inbox, inbox) {
			relay = candidate
			break
		}
	}
	if relay == nil {
		return nil, apierr.NewInternalError()
	}

	if err := deliverUndoFollowOfRelay(ctx, req, relay); err != nil {
		return nil, err
	}

	if err := service.RemoveRelay(ctx, inbox); err != nil {
		if errors.Is(err, federatedinstance.ErrNoSuchInstance) {
			return nil, apierr.NewInternalError()
		}
		return nil, err
	}

	return nil, nil
}
