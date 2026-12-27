/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// DeliverFollow asks an account of another instance to follow an account of
// the instance, or to accept the request of the follow again.
//
// The upstream backend renders the follow with the addresses of the two
// accounts and the identifier of the request, and it delivers it to the inbox
// of the followee.
//
// Source: packages/backend/src/core/UserFollowingService.ts:547-550
func (s *Service) DeliverFollow(ctx context.Context, follower, followee *sqlc.User, requestID string) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	follow, err := s.followActivityOf(follower, followee, requestID)
	if err != nil {
		return err
	}

	return deliverer.DeliverToUser(ctx, follower.ID, s.renderer.AddContext(follow), remoteAccountOf(followee))
}

// DeliverUndoFollow tells the instance of the followee that the follow, or the
// request of it, was taken back.
//
// The upstream backend names the taking back with the follow it takes back,
// under the address the instance gives the follows of it.
//
// Source: packages/backend/src/core/UserFollowingService.ts:404-407,
// packages/backend/src/core/UserFollowingService.ts:562-568
func (s *Service) DeliverUndoFollow(ctx context.Context, follower, followee *sqlc.User, requestID string) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	follow, err := s.followActivityOf(follower, followee, requestID)
	if err != nil {
		return err
	}

	undo := s.renderer.RenderUndo(follow, follower.ID)

	return deliverer.DeliverToUser(ctx, follower.ID, s.renderer.AddContext(undo), remoteAccountOf(followee))
}

// DeliverAccept tells the instance of the follower that its follow was
// accepted.
//
// The acceptance names the follow it accepts, so that the other instance knows
// which request was accepted; the identifier of the request is left out when
// the instance made the request itself.
//
// Source: packages/backend/src/core/UserFollowingService.ts:98-101
func (s *Service) DeliverAccept(ctx context.Context, follower, followee *sqlc.User, requestID string) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	follow, err := s.followActivityOf(follower, followee, requestID)
	if err != nil {
		return err
	}

	accept := s.renderer.RenderAccept(follow, followee.ID)

	return deliverer.DeliverToUser(ctx, followee.ID, s.renderer.AddContext(accept), remoteAccountOf(follower))
}

// DeliverReject tells the instance of the follower that its follow, or the
// request of it, was turned down.
//
// Source: packages/backend/src/core/UserFollowingService.ts:756-764
func (s *Service) DeliverReject(ctx context.Context, follower, followee *sqlc.User, requestID string) error {
	deliverer := s.deliverer
	if deliverer == nil {
		return nil
	}

	follow, err := s.followActivityOf(follower, followee, requestID)
	if err != nil {
		return err
	}

	reject := s.renderer.RenderReject(follow, followee.ID)

	return deliverer.DeliverToUser(ctx, followee.ID, s.renderer.AddContext(reject), remoteAccountOf(follower))
}

// followActivityOf renders the activity of the follow of a follower of
// another instance.
//
// The upstream backend renders it again for every answer it gives: the
// acceptance and the refusal name the request by the identifier the request
// carried, and the taking back names the follow by the address the instance
// gives the follows of it.
//
// Source: packages/backend/src/core/UserFollowingService.ts (deliverAccept,
// deliverReject, cancelFollowRequest)
func (s *Service) followActivityOf(follower, followee *sqlc.User, requestID string) (activitypub.IObject, error) {
	// The upstream backend names each account by the address that the instance
	// that holds it gave: an account of another instance by the address of its
	// document, and an account of this instance by the address that this
	// instance builds for it. Only the account of another instance has to
	// carry one, because the address of a local account is built here.
	followerURI := s.renderer.RenderFollowUser(follower.ID, textOf(follower.Host), textOf(follower.URI))
	followeeURI := s.renderer.RenderFollowUser(followee.ID, textOf(followee.Host), textOf(followee.URI))

	if followerURI == "" || followeeURI == "" {
		return nil, errFederation("federation: the address of an account of the follow is missing")
	}

	return s.renderer.RenderFollow(follower.ID, followerURI, followee.ID, followeeURI, requestID), nil
}

// textOf reads the text of an optional field of a row, and the empty text
// when the field holds nothing.
func textOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
