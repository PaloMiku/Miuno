/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio

import (
	"context"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
)

type CreateVolume struct {
	OrganizationText
	BeforeCollectionID string
}

type VolumeUpdate struct {
	Title       *string
	Description *string
}

func (s *Service) CreateCollection(ctx context.Context, actor, projectID string, write OrganizationWrite, input CreateVolume) (OrganizationResult, error) {
	if !validOrganizationTitle(input.Title) || !validOrganizationDescription(input.Description) {
		return OrganizationResult{}, ErrInvalidInput
	}
	return s.writeOrganization(ctx, actor, "create-collection", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		pivot, err := volumePivot(ctx, q, p, "", input.BeforeCollectionID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		scope := orderScope{projectID: p.ID}
		position, _, err := scope.place(ctx, q, "", 0, pivot)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		row, err := q.CreateCollectionRow(ctx, sqlc.CreateCollectionRowParams{
			ID: mid.AID(time.Now()), Title: input.Title, Description: input.Description,
			Position: position, ProjectID: p.ID, OwnerID: actor,
		})
		return OrganizationResult{CollectionID: row.ID, Changed: true}, false, err
	})
}

func (s *Service) UpdateCollection(ctx context.Context, actor, projectID, collectionID string, write OrganizationWrite, update VolumeUpdate) (OrganizationResult, error) {
	if (update.Title != nil && !validOrganizationTitle(*update.Title)) ||
		(update.Description != nil && !validOrganizationDescription(*update.Description)) {
		return OrganizationResult{}, ErrInvalidInput
	}
	input := struct {
		CollectionID string
		Update       VolumeUpdate
	}{collectionID, update}
	return s.writeOrganization(ctx, actor, "update-collection", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		row, err := getVolume(ctx, q, p, collectionID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		title, description := updatedText(row.Title, update.Title), updatedText(row.Description, update.Description)
		result := OrganizationResult{CollectionID: row.ID, Changed: title != row.Title || description != row.Description}
		if !result.Changed {
			return result, false, nil
		}
		var publicChanged bool
		if projectIsPublic(p) && title != row.Title {
			publicChanged, err = q.StudioVolumeHasPublishedChapters(ctx, row.ID)
			if err != nil {
				return OrganizationResult{}, false, err
			}
		}
		return result, publicChanged, q.StudioUpdateVolume(ctx, sqlc.StudioUpdateVolumeParams{
			ID: row.ID, Title: title, Description: description,
		})
	})
}

func (s *Service) MoveCollection(ctx context.Context, actor, projectID, collectionID string, write OrganizationWrite, beforeCollectionID string) (OrganizationResult, error) {
	input := struct{ CollectionID, BeforeCollectionID string }{collectionID, beforeCollectionID}
	return s.writeOrganization(ctx, actor, "move-collection", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		row, err := getVolume(ctx, q, p, collectionID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		pivot, err := volumePivot(ctx, q, p, row.ID, beforeCollectionID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		var publicChanged bool
		if projectIsPublic(p) {
			visible, err := q.StudioVolumeHasPublishedChapters(ctx, row.ID)
			if err != nil {
				return OrganizationResult{}, false, err
			}
			if visible {
				first, last := crossedPositions(row.Position, pivot)
				publicChanged, err = q.StudioPublishedVolumesCrossed(ctx, sqlc.StudioPublishedVolumesCrossedParams{
					ProjectID: p.ID, ExcludeID: row.ID, FirstPosition: first, LastPosition: last,
				})
				if err != nil {
					return OrganizationResult{}, false, err
				}
			}
		}
		scope := orderScope{projectID: p.ID}
		position, changed, err := scope.place(ctx, q, row.ID, row.Position, pivot)
		result := OrganizationResult{CollectionID: row.ID, Changed: changed}
		if err != nil || !changed {
			return result, false, err
		}
		return result, publicChanged, scope.writeRanks(ctx, q, []string{row.ID}, []int64{position})
	})
}

func getVolume(ctx context.Context, q *sqlc.Queries, p sqlc.StudioProject, id string) (sqlc.StudioCollection, error) {
	if !mid.AIDRe.MatchString(id) {
		return sqlc.StudioCollection{}, ErrNotFound
	}
	row, err := q.StudioGetVolume(ctx, sqlc.StudioGetVolumeParams{ID: id, ProjectID: p.ID, OwnerID: p.OwnerID})
	if err != nil {
		return sqlc.StudioCollection{}, studioReadError("read volume", err)
	}
	return row, nil
}

func volumePivot(ctx context.Context, q *sqlc.Queries, p sqlc.StudioProject, moving, anchor string) (*int64, error) {
	if anchor == "" {
		return nil, nil
	}
	if anchor == moving {
		return nil, ErrInvalidInput
	}
	row, err := getVolume(ctx, q, p, anchor)
	if err != nil {
		return nil, err
	}
	return &row.Position, nil
}
