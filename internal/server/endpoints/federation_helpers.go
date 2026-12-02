/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/server/api"
)

// The helpers that the endpoints of the federation share.

// followingService returns the service of the follow relations of the
// instance.
//
// The upstream backend reads and writes the follow relations with the service
// `FollowingEntityService` and with the service of the relations
// (packages/backend/src/core/entities/FollowingEntityService.ts).
func followingService(req *api.Request) *following.Service {
	return req.Deps.Following
}

// followingPackOptions returns the choices of the packing of a follow
// relation.
//
// The rules are the ones of the upstream federation/followers endpoint and of
// the upstream federation/following endpoint: both of them pack the account
// that is followed.
//
// Source: packages/backend/src/server/api/endpoints/federation/followers.ts
func followingPackOptions() following.PackOptions {
	return following.PackOptions{
		PopulateFollowee: true,
	}
}

// relationVisibleTo reports whether the caller may see the relation.
//
// The rules are the ones of the upstream
// QueryService.generateFollowingRelationVisibilityQuery: a caller who is no
// moderator sees only the relations that are visible, and the owner of the
// list is always visible to the caller.
//
// The owner of the list of the followers is the account that is followed, and
// the owner of the list of the accounts that are followed is the account that
// follows.
//
// Source: packages/backend/src/core/QueryService.ts
func relationVisibleTo(ctx context.Context, req *api.Request, relation *sqlc.Following, kind string, me *sqlc.User) (bool, error) {
	if me == nil {
		return false, nil
	}

	owner := relation.FolloweeID
	if kind == "following" {
		owner = relation.FollowerID
	}

	// The upstream backend shows the list of the owner of it to the owner.
	if owner == me.ID {
		return true, nil
	}

	visibility, err := visibilityOf(ctx, req, owner, kind != "following")
	if err != nil {
		return false, err
	}

	if visibility == "public" {
		return true, nil
	}

	// The upstream backend shows the list of the followers to the callers who
	// follow the owner of it, and it shows the list of the accounts that are
	// followed to the callers whom the owner of it follows.
	if visibility != "followers" {
		return false, nil
	}

	return follows(ctx, req, me.ID, owner)
}

// visibilityOf reads the visibility of the list of the account.
//
// The rules are the ones of the upstream user_profile table, whose columns
// `followersVisibility` and `followingVisibility` hold the names of the ways
// the lists of the account may be seen.
//
// Source: packages/backend/src/models/UserProfile.ts
func visibilityOf(ctx context.Context, req *api.Request, userID string, followers bool) (string, error) {
	profile, err := req.Deps.Queries.UserProfileOfUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		// The upstream backend joins the profiles of the accounts, and an
		// account without a profile has no list at all, so the list of it is
		// not visible.
		return "", nil
	}
	if err != nil {
		return "", err
	}

	if followers {
		return string(profile.FollowersVisibility), nil
	}
	return string(profile.FollowingVisibility), nil
}

// follows reports whether the follower follows the followee.
//
// The rules are the ones of the upstream FollowingEntityService, which reads
// the relation out of the table of the relations of the instance.
func follows(ctx context.Context, req *api.Request, followerID, followeeID string) (bool, error) {
	found, err := req.Deps.Queries.FollowingExists(ctx, sqlc.FollowingExistsParams{
		FollowerID: followerID,
		FolloweeID: followeeID,
	})
	if err != nil {
		return false, fmt.Errorf("endpoints: read the relation of the accounts: %w", err)
	}
	return found, nil
}
