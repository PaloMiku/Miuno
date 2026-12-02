/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio

import (
	"context"
	"errors"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ChapterPlacement struct {
	CollectionID    string
	BeforeContentID string
}

const (
	DetachChapter            = "detach"
	WithdrawAndDetachChapter = "withdraw_and_detach"
)

type ChapterRemoval struct {
	Mode string
	// Nil asserts that there is no active publication.
	ExpectedActivePublicationID *string
}

func (s *Service) CreateChapter(ctx context.Context, actor, projectID string, write OrganizationWrite, placement ChapterPlacement, draft Draft) (OrganizationResult, error) {
	if !draft.valid() {
		return OrganizationResult{}, ErrInvalidInput
	}
	input := struct {
		Placement ChapterPlacement
		Draft     Draft
	}{placement, draft}
	return s.writeOrganization(ctx, actor, "create-chapter", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		position, err := chapterInsertion(ctx, q, p, placement)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		workspace, err := createDraft(ctx, q, actor, draft)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		err = insertChapterEntry(ctx, q, p, placement.CollectionID, workspace.ContentID, position)
		return OrganizationResult{
			CollectionID: placement.CollectionID, ContentID: workspace.ContentID, Changed: true, Workspace: &workspace,
		}, false, err
	})
}

func (s *Service) AttachChapter(ctx context.Context, actor, projectID, contentID string, write OrganizationWrite, placement ChapterPlacement) (OrganizationResult, error) {
	input := struct {
		ContentID string
		Placement ChapterPlacement
	}{contentID, placement}
	return s.writeOrganization(ctx, actor, "attach-chapter", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		content, err := lockContent(ctx, q, actor, contentID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		currentProject, err := chapterProjectID(ctx, q, actor, contentID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		if currentProject != "" {
			return OrganizationResult{}, false, ErrChapterAttached
		}
		if content.ActivePublicationID != nil {
			return OrganizationResult{}, false, ErrChapterPublished
		}
		position, err := chapterInsertion(ctx, q, p, placement)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		err = insertChapterEntry(ctx, q, p, placement.CollectionID, contentID, position)
		return OrganizationResult{CollectionID: placement.CollectionID, ContentID: contentID, Changed: true}, false, err
	})
}

func (s *Service) MoveChapter(ctx context.Context, actor, projectID, contentID string, write OrganizationWrite, target ChapterPlacement) (OrganizationResult, error) {
	input := struct {
		ContentID string
		Target    ChapterPlacement
	}{contentID, target}
	return s.writeOrganization(ctx, actor, "move-chapter", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		entry, err := getChapterEntry(ctx, q, p, contentID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		pivot, err := chapterPivot(ctx, q, p, entry.ContentID, target)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		var current int64
		sameVolume := entry.CollectionID == target.CollectionID
		if sameVolume {
			current = entry.Position
		}
		var publicChanged bool
		if projectIsPublic(p) {
			publicChanged, err = q.StudioChapterPublished(ctx, contentID)
			if err != nil {
				return OrganizationResult{}, false, err
			}
		}
		scope := orderScope{projectID: p.ID, collectionID: target.CollectionID}
		position, changed, err := scope.place(ctx, q, contentID, current, pivot)
		result := OrganizationResult{CollectionID: target.CollectionID, ContentID: contentID, Changed: changed}
		if err != nil || !changed {
			return result, false, err
		}
		return result, publicChanged, q.StudioMoveChapterEntry(ctx, sqlc.StudioMoveChapterEntryParams{
			ContentID: contentID, ProjectID: projectID, CollectionID: target.CollectionID, Position: position,
		})
	})
}

func (s *Service) ReorderChapters(ctx context.Context, actor, projectID, collectionID string, write OrganizationWrite, orderedContentIDs []string) (OrganizationResult, error) {
	if len(orderedContentIDs) < 2 || len(orderedContentIDs) > MaxReorderChapters {
		return OrganizationResult{}, ErrInvalidInput
	}
	unique := make(map[string]struct{}, len(orderedContentIDs))
	for _, id := range orderedContentIDs {
		if _, repeated := unique[id]; repeated || !mid.AIDRe.MatchString(id) {
			return OrganizationResult{}, ErrInvalidInput
		}
		unique[id] = struct{}{}
	}
	input := struct {
		CollectionID string
		ContentIDs   []string
	}{collectionID, orderedContentIDs}
	return s.writeOrganization(ctx, actor, "reorder-chapters", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		if _, err := getVolume(ctx, q, p, collectionID); err != nil {
			return OrganizationResult{}, false, err
		}
		rows, err := q.StudioChapterBatch(ctx, sqlc.StudioChapterBatchParams{CollectionID: collectionID, ContentIds: orderedContentIDs})
		if err != nil {
			return OrganizationResult{}, false, err
		}
		if len(rows) != len(orderedContentIDs) {
			return OrganizationResult{}, false, ErrNotFound
		}
		count, err := q.StudioChapterRangeCount(ctx, sqlc.StudioChapterRangeCountParams{
			CollectionID: collectionID, FirstPosition: rows[0].Position, LastPosition: rows[len(rows)-1].Position,
		})
		if err != nil {
			return OrganizationResult{}, false, err
		}
		if count != int64(len(rows)) {
			return OrganizationResult{}, false, ErrInvalidInput
		}

		result := OrganizationResult{CollectionID: collectionID}
		var publicMoved bool
		positions := make([]int64, len(rows))
		for i, row := range rows {
			moved := row.ContentID != orderedContentIDs[i]
			result.Changed = result.Changed || moved
			publicMoved = publicMoved || (moved && row.Published)
			positions[i] = row.Position
		}
		if !result.Changed {
			return result, false, nil
		}
		if err := q.StudioDeferOrderConstraints(ctx); err != nil {
			return OrganizationResult{}, false, err
		}
		scope := orderScope{projectID: projectID, collectionID: collectionID}
		return result, projectIsPublic(p) && publicMoved,
			scope.writeRanks(ctx, q, orderedContentIDs, positions)
	})
}

func (s *Service) RemoveChapter(ctx context.Context, actor, projectID, contentID string, write OrganizationWrite, removal ChapterRemoval) (OrganizationResult, error) {
	if (removal.Mode != DetachChapter && removal.Mode != WithdrawAndDetachChapter) ||
		(removal.ExpectedActivePublicationID != nil && !mid.AIDRe.MatchString(*removal.ExpectedActivePublicationID)) {
		return OrganizationResult{}, ErrInvalidInput
	}
	input := struct {
		ContentID string
		Removal   ChapterRemoval
	}{contentID, removal}
	return s.writeOrganization(ctx, actor, "remove-chapter", projectID, write, input, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		entry, err := getChapterEntry(ctx, q, p, contentID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		content, err := lockContent(ctx, q, actor, contentID)
		if err != nil {
			return OrganizationResult{}, false, err
		}
		if !samePublication(content.ActivePublicationID, removal.ExpectedActivePublicationID) {
			return OrganizationResult{}, false, ErrPublicationChanged
		}
		if content.ActivePublicationID != nil && removal.Mode == DetachChapter {
			return OrganizationResult{}, false, ErrChapterPublished
		}
		// Even with a nil pointer, advance the workspace version to fence off
		// an in-flight publish of what was still an attached chapter.
		if err := q.StudioMovePublication(ctx, sqlc.StudioMovePublicationParams{ID: contentID}); err != nil {
			return OrganizationResult{}, false, err
		}
		err = q.StudioDeleteChapterEntry(ctx, sqlc.StudioDeleteChapterEntryParams{ContentID: contentID, ProjectID: p.ID})
		workspace := WriteResult{ContentID: contentID, DraftRevisionID: content.DraftRevisionID, Version: content.Version + 1}
		return OrganizationResult{
			CollectionID: entry.CollectionID, ContentID: contentID, Changed: true, Workspace: &workspace,
		}, projectIsPublic(p) && content.ActivePublicationID != nil, err
	})
}

func samePublication(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func chapterInsertion(ctx context.Context, q *sqlc.Queries, p sqlc.StudioProject, placement ChapterPlacement) (int64, error) {
	pivot, err := chapterPivot(ctx, q, p, "", placement)
	if err != nil {
		return 0, err
	}
	scope := orderScope{projectID: p.ID, collectionID: placement.CollectionID}
	position, _, err := scope.place(ctx, q, "", 0, pivot)
	return position, err
}

func insertChapterEntry(ctx context.Context, q *sqlc.Queries, p sqlc.StudioProject, collectionID, contentID string, position int64) error {
	_, err := q.CreateCollectionEntryRow(ctx, sqlc.CreateCollectionEntryRowParams{
		ContentID: contentID, CollectionID: collectionID, ProjectID: p.ID, OwnerID: p.OwnerID, Position: position,
	})
	if err != nil {
		return studioReadError("attach chapter", err)
	}
	return nil
}

func getChapterEntry(ctx context.Context, q *sqlc.Queries, p sqlc.StudioProject, contentID string) (sqlc.StudioCollectionEntry, error) {
	if !mid.AIDRe.MatchString(contentID) {
		return sqlc.StudioCollectionEntry{}, ErrNotFound
	}
	entry, err := q.GetEntryByContentID(ctx, sqlc.GetEntryByContentIDParams{ContentID: contentID, OwnerID: p.OwnerID})
	if err != nil {
		return sqlc.StudioCollectionEntry{}, studioReadError("read chapter entry", err)
	}
	if entry.ProjectID != p.ID {
		return sqlc.StudioCollectionEntry{}, ErrNotFound
	}
	return entry, nil
}

func chapterPivot(ctx context.Context, q *sqlc.Queries, p sqlc.StudioProject, moving string, placement ChapterPlacement) (*int64, error) {
	if _, err := getVolume(ctx, q, p, placement.CollectionID); err != nil {
		return nil, err
	}
	if placement.BeforeContentID == "" {
		return nil, nil
	}
	if placement.BeforeContentID == moving {
		return nil, ErrInvalidInput
	}
	entry, err := getChapterEntry(ctx, q, p, placement.BeforeContentID)
	if err != nil {
		return nil, err
	}
	if entry.CollectionID != placement.CollectionID {
		return nil, ErrNotFound
	}
	return &entry.Position, nil
}

func chapterProjectID(ctx context.Context, q *sqlc.Queries, actor, contentID string) (string, error) {
	projectID, err := q.StudioLookupChapterProject(ctx, sqlc.StudioLookupChapterProjectParams{ContentID: contentID, OwnerID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return projectID, err
}

// Publish/Withdraw can begin while an independent document is being attached
// or an attached chapter is being removed. Recheck after locking the content.
// A changed project requires retrying the transaction with the right lock
// order; db.Transaction handles the retry with the same key and digest.
func lockPublishingWorkspace(ctx context.Context, q *sqlc.Queries, actor string, input writeInput) (WriteResult, sqlc.StudioProject, error) {
	projectID, err := chapterProjectID(ctx, q, actor, input.ContentID)
	if err != nil {
		return WriteResult{}, sqlc.StudioProject{}, err
	}
	var project sqlc.StudioProject
	if projectID != "" {
		project, err = q.StudioLockProject(ctx, sqlc.StudioLockProjectParams{ID: projectID, OwnerID: actor})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return WriteResult{}, sqlc.StudioProject{}, err
		}
	}
	content, err := lockContent(ctx, q, actor, input.ContentID)
	if err != nil {
		return WriteResult{}, sqlc.StudioProject{}, err
	}
	lockedProjectID, err := chapterProjectID(ctx, q, actor, input.ContentID)
	if err != nil {
		return WriteResult{}, sqlc.StudioProject{}, err
	}
	if projectID != lockedProjectID || (projectID != "" && project.ID != projectID) {
		return WriteResult{}, sqlc.StudioProject{}, &pgconn.PgError{Code: "40001", Message: "chapter project changed while locking workspace"}
	}
	result, err := compareWorkspaceVersion(content, input.ExpectedVersion)
	return result, project, err
}
