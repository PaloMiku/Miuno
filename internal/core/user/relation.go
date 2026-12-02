/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"fmt"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Relations returns the relation between the caller and every one of the given
// users.
//
// The rules are the ones of the upstream UserEntityService.getRelations: every
// kind of relation is read with one query, and the answer holds one entry per
// user, in the order the users were named.
func (s *Service) Relations(ctx context.Context, meID string, targets []string) ([]Relation, error) {
	// The upstream backend holds the relations of the caller in a map, so a
	// user that is named twice is held once.
	unique := make([]string, 0, len(targets))
	seen := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if _, ok := seen[target]; ok {
			continue
		}
		seen[target] = struct{}{}
		unique = append(unique, target)
	}

	out := make([]Relation, 0, len(unique))
	if len(unique) == 0 {
		return out, nil
	}

	followings, err := s.followingsOf(ctx, meID)
	if err != nil {
		return nil, err
	}

	followees, err := s.relationIDs(s.queries.UserFolloweeIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	requestsFromYou, err := s.relationIDs(s.queries.UserFollowRequestFolloweeIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	requestsToYou, err := s.relationIDs(s.queries.FollowRequestFollowerIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	blockers, err := s.relationIDs(s.queries.UserBlockeeIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	blockees, err := s.relationIDs(s.queries.UserBlockerIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	mutees, err := s.relationIDs(s.queries.UserMuteeIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	renoteMutees, err := s.relationIDs(s.queries.UserRenoteMuteeIDs(ctx, meID))
	if err != nil {
		return nil, err
	}

	for _, target := range unique {
		relation := Relation{ID: target, Notify: "none"}

		if following, ok := followings[target]; ok {
			relation.Following = following
			relation.IsFollowing = true
			relation.WithReplies = following.WithReplies
			if following.Notify != nil {
				relation.Notify = *following.Notify
			}
		}

		relation.IsFollowed = has(followees, target)
		relation.HasPendingFollowRequestFromYou = has(requestsFromYou, target)
		relation.HasPendingFollowRequestToYou = has(requestsToYou, target)
		relation.IsBlocking = has(blockers, target)
		relation.IsBlocked = has(blockees, target)
		relation.IsMuted = has(mutees, target)
		relation.IsRenoteMuted = has(renoteMutees, target)

		out = append(out, relation)
	}

	return out, nil
}

// followingsOf returns the relations the caller follows, indexed by the user
// that is followed.
//
// The rules are the ones of the upstream UserEntityService.getRelations, which
// reads the whole list of the relations of the caller.
func (s *Service) followingsOf(ctx context.Context, meID string) (map[string]*sqlc.Following, error) {
	rows, err := s.queries.UserFollowingsOf(ctx, meID)
	if err != nil {
		return nil, fmt.Errorf("user: read the followings: %w", err)
	}

	out := make(map[string]*sqlc.Following, len(rows))
	for i := range rows {
		out[rows[i].FolloweeID] = &rows[i]
	}
	return out, nil
}

// relationIDs reads the identifiers of a relation into a set.
func (s *Service) relationIDs(ids []string, err error) (map[string]struct{}, error) {
	if err != nil {
		return nil, fmt.Errorf("user: read the relations: %w", err)
	}

	out := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out, nil
}

// has reports whether the set holds the identifier.
func has(set map[string]struct{}, id string) bool {
	_, ok := set[id]
	return ok
}
