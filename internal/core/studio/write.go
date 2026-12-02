/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5"
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)

// writeInput is the canonical input hashed for replay. The operation and
// author are already part of the idempotency key.
type writeInput struct {
	ContentID       string `json:"ContentID"`
	ExpectedVersion int64  `json:"ExpectedVersion"`
	DraftRevisionID string `json:"DraftRevisionID"`
	Draft           Draft  `json:"Draft"`
}

func (s *Service) CreateDraft(ctx context.Context, actor, requestID string, draft Draft) (WriteResult, error) {
	if !draft.valid() {
		return WriteResult{}, ErrInvalidInput
	}
	return s.write(ctx, actor, "create", requestID, writeInput{Draft: draft}, func(q *sqlc.Queries) (WriteResult, error) {
		return createDraft(ctx, q, actor, draft)
	})
}

func (s *Service) SaveDraft(ctx context.Context, actor, contentID, requestID string, expectedVersion int64, draft Draft) (WriteResult, error) {
	if !draft.valid() || expectedVersion < 1 {
		return WriteResult{}, ErrInvalidInput
	}
	input := writeInput{ContentID: contentID, ExpectedVersion: expectedVersion, Draft: draft}
	return s.write(ctx, actor, "save", requestID, input, func(q *sqlc.Queries) (WriteResult, error) {
		result, err := lockWorkspace(ctx, q, actor, input)
		if err != nil {
			return WriteResult{}, err
		}
		result.DraftRevisionID = mid.AID(time.Now())
		if err := createRevision(ctx, q, result, draft); err != nil {
			return WriteResult{}, err
		}
		return result, q.StudioMoveDraft(ctx, sqlc.StudioMoveDraftParams{
			ID: contentID, DraftRevisionID: result.DraftRevisionID,
		})
	})
}

func (s *Service) Publish(ctx context.Context, actor, contentID, requestID string, expectedVersion int64, draftRevisionID string) (WriteResult, error) {
	if expectedVersion < 1 || !mid.AIDRe.MatchString(draftRevisionID) {
		return WriteResult{}, ErrInvalidInput
	}
	input := writeInput{ContentID: contentID, ExpectedVersion: expectedVersion, DraftRevisionID: draftRevisionID}
	return s.write(ctx, actor, "publish", requestID, input, func(q *sqlc.Queries) (WriteResult, error) {
		result, project, err := lockPublishingWorkspace(ctx, q, actor, input)
		if err != nil {
			return WriteResult{}, err
		}
		if result.DraftRevisionID != draftRevisionID {
			return WriteResult{}, ErrDraftChanged
		}
		draft, err := q.StudioGetDraft(ctx, draftRevisionID)
		if err != nil {
			return WriteResult{}, err
		}
		if strings.TrimSpace(draft.Title) == "" || strings.TrimSpace(draft.Body) == "" {
			return WriteResult{}, ErrIncompleteDraft
		}

		publicationID := mid.AID(time.Now())
		if err := q.StudioCreatePublication(ctx, sqlc.StudioCreatePublicationParams{
			ID: publicationID, ContentID: contentID, RevisionID: draftRevisionID,
		}); err != nil {
			return WriteResult{}, err
		}
		result.ActivePublicationID = &publicationID
		if err := q.StudioMovePublication(ctx, sqlc.StudioMovePublicationParams{
			ID: contentID, ActivePublicationID: result.ActivePublicationID,
		}); err != nil {
			return WriteResult{}, err
		}
		if projectIsPublic(project) {
			// A new Publication ID and timestamp change the public projection,
			// including repeated publication of the same revision.
			err = q.StudioAdvancePublicIndex(ctx, project.ID)
		}
		return result, err
	})
}

func (s *Service) Withdraw(ctx context.Context, actor, contentID, requestID string, expectedVersion int64) (WriteResult, error) {
	if expectedVersion < 1 {
		return WriteResult{}, ErrInvalidInput
	}
	input := writeInput{ContentID: contentID, ExpectedVersion: expectedVersion}
	return s.write(ctx, actor, "withdraw", requestID, input, func(q *sqlc.Queries) (WriteResult, error) {
		result, project, err := lockPublishingWorkspace(ctx, q, actor, input)
		if err != nil {
			return WriteResult{}, err
		}
		hadPublication := result.ActivePublicationID != nil
		result.ActivePublicationID = nil
		if err := q.StudioMovePublication(ctx, sqlc.StudioMovePublicationParams{ID: contentID}); err != nil {
			return WriteResult{}, err
		}
		if hadPublication && projectIsPublic(project) {
			err = q.StudioAdvancePublicIndex(ctx, project.ID)
		}
		return result, err
	})
}

func createDraft(ctx context.Context, q *sqlc.Queries, actor string, draft Draft) (WriteResult, error) {
	now := time.Now()
	result := WriteResult{ContentID: mid.AID(now), DraftRevisionID: mid.AID(now), Version: 1}
	if err := q.StudioCreateContent(ctx, sqlc.StudioCreateContentParams{
		ID: result.ContentID, OwnerID: actor, DraftRevisionID: result.DraftRevisionID,
	}); err != nil {
		return WriteResult{}, err
	}
	return result, createRevision(ctx, q, result, draft)
}

func createRevision(ctx context.Context, q *sqlc.Queries, result WriteResult, draft Draft) error {
	if err := q.StudioCreateRevision(ctx, sqlc.StudioCreateRevisionParams{
		ID: result.DraftRevisionID, ContentID: result.ContentID, RevisionNo: result.Version,
		Title: draft.Title, Summary: draft.Summary,
	}); err != nil {
		return err
	}
	return q.StudioCreateDocument(ctx, sqlc.StudioCreateDocumentParams{RevisionID: result.DraftRevisionID, Body: draft.Body})
}

func lockWorkspace(ctx context.Context, q *sqlc.Queries, actor string, input writeInput) (WriteResult, error) {
	row, err := lockContent(ctx, q, actor, input.ContentID)
	if err != nil {
		return WriteResult{}, err
	}
	return compareWorkspaceVersion(row, input.ExpectedVersion)
}

func lockContent(ctx context.Context, q *sqlc.Queries, actor, contentID string) (sqlc.StudioLockContentRow, error) {
	if !mid.AIDRe.MatchString(contentID) {
		return sqlc.StudioLockContentRow{}, ErrNotFound
	}
	row, err := q.StudioLockContent(ctx, sqlc.StudioLockContentParams{ID: contentID, OwnerID: actor})
	if err != nil {
		return sqlc.StudioLockContentRow{}, studioReadError("lock workspace", err)
	}
	return row, nil
}

func compareWorkspaceVersion(row sqlc.StudioLockContentRow, expectedVersion int64) (WriteResult, error) {
	if row.Version != expectedVersion {
		return WriteResult{}, ErrVersionConflict
	}
	return WriteResult{
		ContentID: row.ID, DraftRevisionID: row.DraftRevisionID,
		ActivePublicationID: row.ActivePublicationID, Version: row.Version + 1,
	}, nil
}

func requestDigest(requestID string, input any) ([sha256.Size]byte, error) {
	if len(requestID) > MaxRequestID || !requestIDPattern.MatchString(requestID) {
		return [sha256.Size]byte{}, ErrInvalidInput
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return [sha256.Size]byte{}, fmt.Errorf("studio: encode request: %w", err)
	}
	return sha256.Sum256(encoded), nil
}

func lockStudioAuthor(ctx context.Context, q *sqlc.Queries, actor string) error {
	_, err := q.StudioLockAuthor(ctx, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrIneligibleAuthor
	}
	return err
}

// Lock the author before claiming the key. Account suspension or purge
// therefore serializes with writes, including a replay of a committed result.
func (s *Service) write(ctx context.Context, actor, operation, requestID string, input writeInput, mutate func(*sqlc.Queries) (WriteResult, error)) (WriteResult, error) {
	digest, err := requestDigest(requestID, input)
	if err != nil {
		return WriteResult{}, err
	}
	var result WriteResult
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := lockStudioAuthor(ctx, q, actor); err != nil {
			return err
		}

		claimed, err := q.StudioClaimWrite(ctx, sqlc.StudioClaimWriteParams{
			OwnerID: actor, Operation: operation, RequestID: requestID, Digest: digest[:],
		})
		if err != nil {
			return err
		}
		if claimed == 0 {
			row, err := q.StudioWriteOf(ctx, sqlc.StudioWriteOfParams{OwnerID: actor, Operation: operation, RequestID: requestID})
			if err != nil {
				return err
			}
			if !bytes.Equal(row.Digest, digest[:]) {
				return ErrRequestConflict
			}
			result = WriteResult{}
			return json.Unmarshal(row.Result, &result)
		}

		result, err = mutate(q)
		if err != nil {
			return err
		}
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return q.StudioCompleteWrite(ctx, sqlc.StudioCompleteWriteParams{
			OwnerID: actor, Operation: operation, RequestID: requestID, Result: data,
		})
	})
	if err != nil {
		return WriteResult{}, fmt.Errorf("studio: %s: %w", operation, err)
	}
	return result, nil
}
