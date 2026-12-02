/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrOrganizationConflict = errors.New("studio: organization version changed")
	ErrProjectNotReady      = errors.New("studio: publishing a project requires a published chapter")
	ErrChapterAttached      = errors.New("studio: document already belongs to a volume")
	ErrChapterPublished     = errors.New("studio: withdraw the document before attaching or detaching it")
	ErrPublicationChanged   = errors.New("studio: active publication changed")
)

const (
	ProjectDraft     = "draft"
	ProjectPublic    = "public"
	ProjectWithdrawn = "withdrawn"
	SerialOngoing    = "ongoing"
	SerialCompleted  = "completed"
)

// OrganizationWrite carries the version of the target project. Creation
// expects zero because there is no existing project to compare.
type OrganizationWrite struct {
	RequestID                   string
	ExpectedOrganizationVersion int64
}

type OrganizationResult struct {
	ProjectID           string       `json:"projectId"`
	CollectionID        string       `json:"collectionId,omitempty"`
	ContentID           string       `json:"contentId,omitempty"`
	OrganizationVersion int64        `json:"organizationVersion,string"`
	PublicIndexVersion  int64        `json:"publicIndexVersion,string"`
	Changed             bool         `json:"changed"`
	Workspace           *WriteResult `json:"workspace,omitempty"`
}

type Project struct {
	ID                  string
	OwnerID             string
	Kind                string
	Title               string
	Description         string
	Status              string
	SerialState         string
	OrganizationVersion int64
	PublicIndexVersion  int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type ProjectPage struct {
	Items      []Project
	NextCursor *string
}

type OrganizationText struct {
	Title       string
	Description string
}

type ProjectUpdate struct {
	Title       *string
	Description *string
	SerialState *string
	Status      *string
}

func (s *Service) CreateProject(ctx context.Context, actor string, write OrganizationWrite, text OrganizationText) (OrganizationResult, error) {
	if !validOrganizationTitle(text.Title) || !validOrganizationDescription(text.Description) {
		return OrganizationResult{}, ErrInvalidInput
	}
	return s.writeOrganization(ctx, actor, "create-project", "", write, text, func(q *sqlc.Queries, _ sqlc.StudioProject) (OrganizationResult, bool, error) {
		p, err := q.CreateProjectRow(ctx, sqlc.CreateProjectRowParams{
			ID: mid.AID(time.Now()), OwnerID: actor, Title: text.Title, Description: text.Description,
		})
		return OrganizationResult{
			ProjectID: p.ID, OrganizationVersion: p.OrganizationVersion, PublicIndexVersion: p.PublicIndexVersion, Changed: true,
		}, false, err
	})
}

func (s *Service) ListProjects(ctx context.Context, actor, cursor string, limit int) (ProjectPage, error) {
	if limit == 0 {
		limit = defaultPageSize
	}
	if limit < 1 || limit > MaxPageSize {
		return ProjectPage{}, ErrInvalidInput
	}
	before, beforeID, err := parseCursor(cursor)
	if err != nil {
		return ProjectPage{}, err
	}
	rows, err := s.queries.ListProjectRows(ctx, sqlc.ListProjectRowsParams{
		OwnerID: actor, BeforeCreatedAt: before, BeforeID: beforeID, PageSize: int32(limit + 1),
	})
	if err != nil {
		return ProjectPage{}, fmt.Errorf("studio: list projects: %w", err)
	}
	page := ProjectPage{Items: make([]Project, 0, min(len(rows), limit))}
	if len(rows) > limit {
		last := rows[limit-1]
		token := last.CreatedAt.Time.UTC().Format(time.RFC3339Nano) + "/" + last.ID
		cursor := base64.RawURLEncoding.EncodeToString([]byte(token))
		page.NextCursor = &cursor
		rows = rows[:limit]
	}
	for _, row := range rows {
		page.Items = append(page.Items, projectFromRow(row))
	}
	return page, nil
}

func (s *Service) GetProject(ctx context.Context, actor, projectID string) (Project, error) {
	if !mid.AIDRe.MatchString(projectID) {
		return Project{}, ErrNotFound
	}
	row, err := s.queries.GetProjectRow(ctx, sqlc.GetProjectRowParams{ID: projectID, OwnerID: actor})
	if err != nil {
		return Project{}, studioReadError("read project", err)
	}
	return projectFromRow(row), nil
}

func (s *Service) UpdateProject(ctx context.Context, actor, projectID string, write OrganizationWrite, update ProjectUpdate) (OrganizationResult, error) {
	if (update.Title != nil && !validOrganizationTitle(*update.Title)) ||
		(update.Description != nil && !validOrganizationDescription(*update.Description)) ||
		(update.SerialState != nil && *update.SerialState != SerialOngoing && *update.SerialState != SerialCompleted) ||
		(update.Status != nil && *update.Status != ProjectPublic && *update.Status != ProjectWithdrawn) {
		return OrganizationResult{}, ErrInvalidInput
	}
	return s.writeOrganization(ctx, actor, "update-project", projectID, write, update, func(q *sqlc.Queries, p sqlc.StudioProject) (OrganizationResult, bool, error) {
		next := sqlc.StudioUpdateProjectParams{
			ID: p.ID, Title: updatedText(p.Title, update.Title), Description: updatedText(p.Description, update.Description),
			SerialState: updatedText(p.SerialState, update.SerialState), Status: p.Status,
		}
		if update.Status != nil && *update.Status != p.Status {
			switch *update.Status {
			case ProjectPublic:
				published, err := q.StudioProjectHasPublishedChapters(ctx, p.ID)
				if err != nil {
					return OrganizationResult{}, false, err
				}
				if !published {
					return OrganizationResult{}, false, ErrProjectNotReady
				}
				next.Status = ProjectPublic
			case ProjectWithdrawn:
				if p.Status == ProjectPublic {
					next.Status = ProjectWithdrawn
				}
			}
		}
		changed := next.Title != p.Title || next.Description != p.Description ||
			next.SerialState != p.SerialState || next.Status != p.Status
		if !changed {
			return OrganizationResult{}, false, nil
		}
		publicChanged := projectIsPublic(p) || next.Status == ProjectPublic
		return OrganizationResult{Changed: true}, publicChanged, q.StudioUpdateProject(ctx, next)
	})
}

func projectFromRow(p sqlc.StudioProject) Project {
	return Project{
		ID: p.ID, OwnerID: p.OwnerID, Kind: p.Kind, Title: p.Title, Description: p.Description,
		Status: p.Status, SerialState: p.SerialState, OrganizationVersion: p.OrganizationVersion,
		PublicIndexVersion: p.PublicIndexVersion, CreatedAt: p.CreatedAt.Time.UTC(), UpdatedAt: p.UpdatedAt.Time.UTC(),
	}
}

func projectIsPublic(p sqlc.StudioProject) bool {
	return p.Status == ProjectPublic && !p.DeletedAt.Valid
}

func validOrganizationTitle(title string) bool {
	return validText(title) && strings.TrimSpace(title) != "" && utf8.RuneCountInString(title) <= MaxTitleLength
}

func validOrganizationDescription(text string) bool {
	return validText(text) && utf8.RuneCountInString(text) <= MaxSummaryLength
}

func updatedText(current string, change *string) string {
	if change == nil {
		return current
	}
	return *change
}

// writeOrganization uses the same lock order as chapter publication: author,
// request ledger, project, then any content required by the mutation.
func (s *Service) writeOrganization(
	ctx context.Context, actor, operation, projectID string, write OrganizationWrite, input any,
	mutate func(*sqlc.Queries, sqlc.StudioProject) (OrganizationResult, bool, error),
) (OrganizationResult, error) {
	create := operation == "create-project"
	if (create && write.ExpectedOrganizationVersion != 0) ||
		(!create && (!mid.AIDRe.MatchString(projectID) || write.ExpectedOrganizationVersion < 1)) {
		return OrganizationResult{}, ErrInvalidInput
	}
	digest, err := requestDigest(write.RequestID, struct {
		ProjectID string
		Expected  int64
		Payload   any
	}{projectID, write.ExpectedOrganizationVersion, input})
	if err != nil {
		return OrganizationResult{}, err
	}

	var result OrganizationResult
	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := lockStudioAuthor(ctx, q, actor); err != nil {
			return err
		}
		claimed, err := q.StudioClaimOrganizationWrite(ctx, sqlc.StudioClaimOrganizationWriteParams{
			OwnerID: actor, Operation: operation, RequestID: write.RequestID, RequestHash: digest[:],
		})
		if err != nil {
			return err
		}
		if claimed == 0 {
			row, err := q.StudioOrganizationWriteOf(ctx, sqlc.StudioOrganizationWriteOfParams{
				OwnerID: actor, Operation: operation, RequestID: write.RequestID,
			})
			if err != nil {
				return err
			}
			if !bytes.Equal(row.RequestHash, digest[:]) {
				return ErrRequestConflict
			}
			result = OrganizationResult{}
			return json.Unmarshal(row.Response, &result)
		}

		var p sqlc.StudioProject
		if !create {
			p, err = q.StudioLockProject(ctx, sqlc.StudioLockProjectParams{ID: projectID, OwnerID: actor})
			if errors.Is(err, pgx.ErrNoRows) || p.DeletedAt.Valid {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if p.OrganizationVersion != write.ExpectedOrganizationVersion {
				return ErrOrganizationConflict
			}
		}

		var publicChanged bool
		result, publicChanged, err = mutate(q, p)
		if err != nil {
			return err
		}
		if !create {
			result.ProjectID = projectID
			result.OrganizationVersion, result.PublicIndexVersion = p.OrganizationVersion, p.PublicIndexVersion
			if result.Changed {
				var increment int64
				if publicChanged {
					increment = 1
				}
				next, err := q.StudioAdvanceOrganization(ctx, sqlc.StudioAdvanceOrganizationParams{ID: projectID, PublicIncrement: increment})
				if err != nil {
					return err
				}
				result.OrganizationVersion, result.PublicIndexVersion = next.OrganizationVersion, next.PublicIndexVersion
			}
		}
		receipt, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return q.StudioCompleteOrganizationWrite(ctx, sqlc.StudioCompleteOrganizationWriteParams{
			OwnerID: actor, Operation: operation, RequestID: write.RequestID, Response: receipt,
		})
	})
	if err != nil {
		return OrganizationResult{}, fmt.Errorf("studio: %s: %w", operation, err)
	}
	return result, nil
}
