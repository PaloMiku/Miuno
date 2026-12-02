/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The hosts whose suspension state is `goneSuspended` are the hosts the
// worker of the delivery stopped delivering to, because their shared inbox
// answered with the status of the gone once. A skipped delivery is counted as
// carried out, so such a host is a host that nothing ever reaches again and
// nothing ever reports: the endpoints here are the way an operator sees the
// hosts of that state and takes the suspension away, so that the deliveries
// to them are tried again.
//
// The upstream backend has no endpoint of the two, because its worker of the
// delivery suspends a host on the answer of the gone and reads the state of
// the suspension nowhere else. The port keeps the state - an older build of
// it wrote the hosts into the table of the instances, and the state is the
// record of what the worker saw - but it does not let the answer of one
// request decide the deliveries of every request after it.

// adminFederationListGoneSuspended lists the hosts whose suspension state is
// `goneSuspended`.
func adminFederationListGoneSuspended(ctx context.Context, req *api.Request) (any, error) {
	if _, err := requireModerator(ctx, req); err != nil {
		return nil, err
	}

	rows, err := req.Deps.Queries.InstanceGoneSuspended(ctx)
	if err != nil {
		return nil, err
	}

	type host struct {
		Host            string `json:"host"`
		SuspensionState string `json:"suspensionState"`
	}

	out := []host{}
	for _, row := range rows {
		out = append(out, host{
			Host:            row.Host,
			SuspensionState: string(row.SuspensionState),
		})
	}

	return out, nil
}

// adminFederationUnsuspendGone takes the suspension of the gone away from the
// given host.
//
// The state goes back to `none`, which is the state of an instance that the
// worker of the delivery delivers to again. The host has to be known and to
// be in the state of the gone, so that the endpoint cannot be used to take a
// suspension that a moderator set by hand away under a name that does not say
// so.
func adminFederationUnsuspendGone(ctx context.Context, req *api.Request) (any, error) {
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
	if instance == nil || instance.SuspensionState != "goneSuspended" {
		return nil, apierr.NewInvalidParam()
	}

	return nil, service.Update(ctx, instance.ID, map[string]any{
		"suspensionState": "none",
	})
}
