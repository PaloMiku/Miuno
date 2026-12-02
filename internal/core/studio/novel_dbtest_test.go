//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/dbtest"
	"github.com/jackc/pgx/v5"
)

const novelAuthor = "author"

type novelFixture struct {
	t       *testing.T
	pool    *db.Pool
	q       *sqlc.Queries
	service *studio.Service
	project studio.OrganizationResult
	volume  studio.OrganizationResult
}

func novel(t *testing.T) *novelFixture {
	t.Helper()
	ctx := t.Context()
	pool := dbtest.Pool(t)
	seedStudioUser(t, ctx, pool, novelAuthor, nil)
	seedStudioUser(t, ctx, pool, "other", nil)
	q := sqlc.New(pool)
	service := studio.NewService(pool, q)
	p, err := service.CreateProject(ctx, novelAuthor, orgWrite("new", 0), studio.OrganizationText{Title: "A novel"})
	requireStudioError(t, err, nil)
	v, err := service.CreateCollection(ctx, novelAuthor, p.ProjectID, orgWrite("vol", 1), studio.CreateVolume{OrganizationText: studio.OrganizationText{Title: "First"}})
	requireStudioError(t, err, nil)
	return &novelFixture{t: t, pool: pool, q: q, service: service, project: p, volume: v}
}

func orgWrite(id string, version int64) studio.OrganizationWrite {
	return studio.OrganizationWrite{RequestID: id, ExpectedOrganizationVersion: version}
}

func novelDraft(title string) studio.Draft {
	return studio.Draft{Title: title, Body: "Body of " + title}
}

func (n *novelFixture) chapter(key string, version int64, placement studio.ChapterPlacement) studio.OrganizationResult {
	n.t.Helper()
	row, err := n.service.CreateChapter(n.t.Context(), novelAuthor, n.project.ProjectID, orgWrite(key, version), placement, novelDraft(key))
	requireStudioError(n.t, err, nil)
	return row
}

func (n *novelFixture) state() studio.Project {
	n.t.Helper()
	row, err := n.service.GetProject(n.t.Context(), novelAuthor, n.project.ProjectID)
	requireStudioError(n.t, err, nil)
	return row
}

func (n *novelFixture) publish(key string, workspace studio.WriteResult) studio.WriteResult {
	n.t.Helper()
	row, err := n.service.Publish(n.t.Context(), novelAuthor, workspace.ContentID, key, workspace.Version, workspace.DraftRevisionID)
	requireStudioError(n.t, err, nil)
	return row
}

func (n *novelFixture) setProjectStatus(key string, version int64, status string) studio.OrganizationResult {
	n.t.Helper()
	row, err := n.service.UpdateProject(n.t.Context(), novelAuthor, n.project.ProjectID, orgWrite(key, version), studio.ProjectUpdate{Status: &status})
	requireStudioError(n.t, err, nil)
	return row
}

func (n *novelFixture) assertVersions(organization, public int64) {
	n.t.Helper()
	p := n.state()
	if p.OrganizationVersion != organization || p.PublicIndexVersion != public {
		n.t.Fatalf("project versions = %d, %d; want %d, %d", p.OrganizationVersion, p.PublicIndexVersion, organization, public)
	}
}

func (n *novelFixture) assertChapterOrder(volume string, want ...string) {
	n.t.Helper()
	rows, err := n.q.GetCollectionEntryRows(n.t.Context(), sqlc.GetCollectionEntryRowsParams{
		CollectionID: volume, ProjectID: n.project.ProjectID, OwnerID: novelAuthor, PageSize: 200,
	})
	requireStudioError(n.t, err, nil)
	var ids []string
	for _, row := range rows {
		ids = append(ids, row.ContentID)
	}
	if !slices.Equal(ids, want) {
		n.t.Fatalf("chapter order = %v, want %v", ids, want)
	}
}

func TestStudioNovelProjectMetadataAndScope(t *testing.T) {
	n := novel(t)
	ctx, s, id := t.Context(), n.service, n.project.ProjectID
	replay, err := s.CreateProject(ctx, novelAuthor, orgWrite("new", 0), studio.OrganizationText{Title: "A novel"})
	requireStudioError(t, err, nil)
	if replay != n.project {
		t.Fatalf("create replay = %+v, want %+v", replay, n.project)
	}
	_, err = s.CreateProject(ctx, novelAuthor, orgWrite("new", 0), studio.OrganizationText{Title: "Different"})
	requireStudioError(t, err, studio.ErrRequestConflict)
	_, err = s.GetProject(ctx, "other", id)
	requireStudioError(t, err, studio.ErrNotFound)
	page, err := s.ListProjects(ctx, "other", "", 0)
	requireStudioError(t, err, nil)
	if len(page.Items) != 0 {
		t.Fatalf("other author list revealed a project: %+v", page)
	}
	other, err := s.CreateProject(ctx, novelAuthor, orgWrite("second", 0), studio.OrganizationText{Title: "Another"})
	requireStudioError(t, err, nil)
	page, err = s.ListProjects(ctx, novelAuthor, "", 1)
	requireStudioError(t, err, nil)
	if len(page.Items) != 1 || page.Items[0].ID != other.ProjectID || page.NextCursor == nil {
		t.Fatalf("first author page = %+v", page)
	}
	page, err = s.ListProjects(ctx, novelAuthor, *page.NextCursor, 1)
	requireStudioError(t, err, nil)
	if len(page.Items) != 1 || page.Items[0].ID != id || page.NextCursor != nil {
		t.Fatalf("second author page = %+v", page)
	}

	title, description, completed, public := "Renamed", "Summary", studio.SerialCompleted, studio.ProjectPublic
	_, err = s.UpdateProject(ctx, "other", id, orgWrite("forbidden", 2), studio.ProjectUpdate{Title: &title})
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = s.UpdateProject(ctx, novelAuthor, id, orgWrite("empty-publish", 2), studio.ProjectUpdate{Status: &public})
	requireStudioError(t, err, studio.ErrProjectNotReady)
	_, err = s.UpdateProject(ctx, novelAuthor, id, orgWrite("stale", 1), studio.ProjectUpdate{Title: &title})
	requireStudioError(t, err, studio.ErrOrganizationConflict)
	update := studio.ProjectUpdate{Title: &title, Description: &description, SerialState: &completed}
	_, err = s.UpdateProject(ctx, novelAuthor, id, orgWrite("metadata", 2), update)
	requireStudioError(t, err, nil)
	n.assertVersions(3, 1)
	p := n.state()
	if p.Title != title || p.Description != description || p.SerialState != completed {
		t.Fatalf("updated project = %+v", p)
	}
	noop, err := s.UpdateProject(ctx, novelAuthor, id, orgWrite("same", 3), update)
	requireStudioError(t, err, nil)
	if noop.Changed {
		t.Fatal("identical metadata update changed project")
	}
	n.assertVersions(3, 1)
}

func TestStudioNovelOrderingAndPublicVersions(t *testing.T) {
	n := novel(t)
	ctx, s, p := t.Context(), n.service, n.project.ProjectID
	v := n.volume.CollectionID
	second, err := s.CreateCollection(ctx, novelAuthor, p, orgWrite("second-volume", 2), studio.CreateVolume{
		OrganizationText: studio.OrganizationText{Title: "Before first"}, BeforeCollectionID: v,
	})
	requireStudioError(t, err, nil)
	volumes, err := n.q.GetCollectionRows(ctx, sqlc.GetCollectionRowsParams{OwnerID: novelAuthor, ProjectID: p, PageSize: 5})
	requireStudioError(t, err, nil)
	if len(volumes) != 2 || volumes[0].ID != second.CollectionID || volumes[1].ID != v {
		t.Fatalf("volume head insert order = %+v", volumes)
	}
	noop, err := s.MoveCollection(ctx, novelAuthor, p, second.CollectionID, orgWrite("volume-noop", 3), v)
	requireStudioError(t, err, nil)
	if noop.Changed {
		t.Fatal("volume move to current gap changed ordering")
	}
	target := studio.ChapterPlacement{CollectionID: v}
	a := n.chapter("chapter-a", 3, target)
	b := n.chapter("chapter-b", 4, target)
	c := n.chapter("chapter-c", 5, studio.ChapterPlacement{CollectionID: v, BeforeContentID: b.ContentID})
	n.assertChapterOrder(v, a.ContentID, c.ContentID, b.ContentID)
	replay, err := s.CreateChapter(ctx, novelAuthor, p, orgWrite("chapter-a", 3), target, novelDraft("chapter-a"))
	requireStudioError(t, err, nil)
	if !reflect.DeepEqual(a, replay) {
		t.Fatalf("chapter replay = %+v, want %+v", replay, a)
	}
	_, err = s.CreateChapter(ctx, novelAuthor, p, orgWrite("chapter-a", 3), target, novelDraft("changed"))
	requireStudioError(t, err, studio.ErrRequestConflict)

	aPublic := n.publish("publish-a", *a.Workspace)
	n.assertVersions(6, 1)
	_, err = s.GetPublication(ctx, a.ContentID, false)
	requireStudioError(t, err, studio.ErrNotFound)
	n.setProjectStatus("public-project", 6, studio.ProjectPublic)
	n.assertVersions(7, 2)
	_, err = s.GetPublication(ctx, a.ContentID, false)
	requireStudioError(t, err, nil)

	saved, err := s.SaveDraft(ctx, novelAuthor, a.ContentID, "edit-after-publication", aPublic.Version, novelDraft("new prose"))
	requireStudioError(t, err, nil)
	n.assertVersions(7, 2)
	workspace, err := s.GetWorkspace(ctx, novelAuthor, a.ContentID)
	requireStudioError(t, err, nil)
	if workspace.PublishedRevisionID == nil || *workspace.PublishedRevisionID != aPublic.DraftRevisionID || workspace.DraftRevisionID != saved.DraftRevisionID {
		t.Fatalf("workspace revision linkage = %+v", workspace)
	}
	aPublic = n.publish("publish-new-revision", saved)
	n.assertVersions(7, 3)
	aPublic = n.publish("republish-same-revision", aPublic)
	n.assertVersions(7, 4)
	bPublic := n.publish("publish-b", *b.Workspace)
	n.assertVersions(7, 5)

	// Any actual move of a public chapter advances the public index.
	_, err = s.MoveChapter(ctx, novelAuthor, p, a.ContentID, orgWrite("across-draft", 7),
		studio.ChapterPlacement{CollectionID: v, BeforeContentID: b.ContentID})
	requireStudioError(t, err, nil)
	n.assertChapterOrder(v, c.ContentID, a.ContentID, b.ContentID)
	n.assertVersions(8, 6)
	_, err = s.MoveChapter(ctx, novelAuthor, p, c.ContentID, orgWrite("draft-to-end", 8), target)
	requireStudioError(t, err, nil)
	n.assertVersions(9, 6)
	noop, err = s.MoveChapter(ctx, novelAuthor, p, c.ContentID, orgWrite("chapter-noop", 9), target)
	requireStudioError(t, err, nil)
	if noop.Changed {
		t.Fatal("moving a chapter already at the tail changed the order")
	}
	_, err = s.ReorderChapters(ctx, novelAuthor, p, v, orgWrite("over-limit", 9), make([]string, studio.MaxReorderChapters+1))
	requireStudioError(t, err, studio.ErrInvalidInput)
	_, err = s.ReorderChapters(ctx, novelAuthor, p, v, orgWrite("noncontiguous", 9), []string{c.ContentID, a.ContentID})
	requireStudioError(t, err, studio.ErrInvalidInput)
	_, err = s.ReorderChapters(ctx, novelAuthor, p, v, orgWrite("batch", 9), []string{b.ContentID, a.ContentID})
	requireStudioError(t, err, nil)
	n.assertChapterOrder(v, b.ContentID, a.ContentID, c.ContentID)
	n.assertVersions(10, 7)

	_, err = s.MoveChapter(ctx, novelAuthor, p, a.ContentID, orgWrite("cross-volume", 10), studio.ChapterPlacement{CollectionID: second.CollectionID})
	requireStudioError(t, err, nil)
	n.assertChapterOrder(second.CollectionID, a.ContentID)
	n.assertChapterOrder(v, b.ContentID, c.ContentID)
	n.assertVersions(11, 8)
	workspace, err = s.GetWorkspace(ctx, novelAuthor, a.ContentID)
	requireStudioError(t, err, nil)
	if !reflect.DeepEqual(workspace.WriteResult, aPublic) {
		t.Fatalf("organization changed workspace %+v, want %+v", workspace.WriteResult, aPublic)
	}
	name := "Visible volume"
	_, err = s.UpdateCollection(ctx, novelAuthor, p, second.CollectionID, orgWrite("rename", 11), studio.VolumeUpdate{Title: &name})
	requireStudioError(t, err, nil)
	n.assertVersions(12, 9)
	_, err = s.MoveCollection(ctx, novelAuthor, p, second.CollectionID, orgWrite("move-public-volume", 12), "")
	requireStudioError(t, err, nil)
	n.assertVersions(13, 10)

	_, err = s.Withdraw(ctx, novelAuthor, b.ContentID, "withdraw-b", bPublic.Version)
	requireStudioError(t, err, nil)
	n.assertVersions(13, 11)
	n.setProjectStatus("withdraw-project", 13, studio.ProjectWithdrawn)
	n.assertVersions(14, 12)
	_, err = s.GetPublication(ctx, a.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
	n.setProjectStatus("reopen-project", 14, studio.ProjectPublic)
	n.assertVersions(15, 13)
}

func TestStudioNovelAttachAndDetachKeepPublicationPrivate(t *testing.T) {
	n := novel(t)
	ctx, s, p := t.Context(), n.service, n.project.ProjectID
	v := studio.ChapterPlacement{CollectionID: n.volume.CollectionID}
	foreign, err := s.CreateDraft(ctx, "other", "other-doc", novelDraft("foreign"))
	requireStudioError(t, err, nil)
	_, err = s.AttachChapter(ctx, novelAuthor, p, foreign.ContentID, orgWrite("foreign", 2), v)
	requireStudioError(t, err, studio.ErrNotFound)
	softDeleted, err := s.CreateDraft(ctx, novelAuthor, "to-delete", novelDraft("Deleted"))
	requireStudioError(t, err, nil)
	n.exec("organization-soft-delete-content", softDeleted.ContentID)
	_, err = s.AttachChapter(ctx, novelAuthor, p, softDeleted.ContentID, orgWrite("deleted", 2), v)
	requireStudioError(t, err, studio.ErrNotFound)
	standalone, err := s.CreateDraft(ctx, novelAuthor, "doc", novelDraft("Independent"))
	requireStudioError(t, err, nil)
	standalone = n.publish("standalone-pub", standalone)
	_, err = s.AttachChapter(ctx, novelAuthor, p, standalone.ContentID, orgWrite("attach-live", 2), v)
	requireStudioError(t, err, studio.ErrChapterPublished)
	_, err = s.GetPublication(ctx, standalone.ContentID, true)
	requireStudioError(t, err, nil)
	standalone, err = s.Withdraw(ctx, novelAuthor, standalone.ContentID, "first-withdraw", standalone.Version)
	requireStudioError(t, err, nil)
	_, err = s.AttachChapter(ctx, novelAuthor, p, standalone.ContentID, orgWrite("attach", 2), v)
	requireStudioError(t, err, nil)
	_, err = s.AttachChapter(ctx, novelAuthor, p, standalone.ContentID, orgWrite("duplicate", 3), v)
	requireStudioError(t, err, studio.ErrChapterAttached)
	another, err := s.CreateProject(ctx, novelAuthor, orgWrite("another", 0), studio.OrganizationText{Title: "Another project"})
	requireStudioError(t, err, nil)
	outside, err := s.CreateCollection(ctx, novelAuthor, another.ProjectID, orgWrite("outside", 1),
		studio.CreateVolume{OrganizationText: studio.OrganizationText{Title: "Other volume"}})
	requireStudioError(t, err, nil)
	_, err = s.MoveChapter(ctx, novelAuthor, p, standalone.ContentID, orgWrite("move-out", 3),
		studio.ChapterPlacement{CollectionID: outside.CollectionID})
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = s.MoveCollection(ctx, novelAuthor, p, v.CollectionID, orgWrite("volume-move-out", 3), outside.CollectionID)
	requireStudioError(t, err, studio.ErrNotFound)
	chapter := n.publish("chapter-hidden", standalone)
	_, err = s.GetPublication(ctx, chapter.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = s.RemoveChapter(ctx, novelAuthor, p, chapter.ContentID, orgWrite("wrong-pointer", 3),
		studio.ChapterRemoval{Mode: studio.WithdrawAndDetachChapter})
	requireStudioError(t, err, studio.ErrPublicationChanged)
	_, err = s.RemoveChapter(ctx, novelAuthor, p, chapter.ContentID, orgWrite("unsafe-detach", 3),
		studio.ChapterRemoval{Mode: studio.DetachChapter, ExpectedActivePublicationID: chapter.ActivePublicationID})
	requireStudioError(t, err, studio.ErrChapterPublished)
	n.setProjectStatus("publish-project", 3, studio.ProjectPublic)
	removed, err := s.RemoveChapter(ctx, novelAuthor, p, chapter.ContentID, orgWrite("safe-detach", 4),
		studio.ChapterRemoval{Mode: studio.WithdrawAndDetachChapter, ExpectedActivePublicationID: chapter.ActivePublicationID})
	requireStudioError(t, err, nil)
	n.assertVersions(5, 3)
	_, err = s.GetPublication(ctx, chapter.ContentID, true)
	requireStudioError(t, err, studio.ErrNotFound)
	_, err = n.q.GetEntryByContentID(ctx, sqlc.GetEntryByContentIDParams{ContentID: chapter.ContentID, OwnerID: novelAuthor})
	requireStudioError(t, err, pgx.ErrNoRows)
	workspace, err := s.GetWorkspace(ctx, novelAuthor, chapter.ContentID)
	requireStudioError(t, err, nil)
	if !reflect.DeepEqual(workspace.WriteResult, *removed.Workspace) || workspace.PublishedRevisionID != nil || workspace.DraftRevisionID != chapter.DraftRevisionID {
		t.Fatalf("withdraw and detach changed draft or kept publication: %+v", workspace)
	}
	_, err = s.AttachChapter(ctx, novelAuthor, p, chapter.ContentID, orgWrite("reattach-private", 5), v)
	requireStudioError(t, err, nil)
	_, err = s.RemoveChapter(ctx, novelAuthor, p, chapter.ContentID, orgWrite("detach-private", 6), studio.ChapterRemoval{Mode: studio.DetachChapter})
	requireStudioError(t, err, nil)
	_, err = s.Publish(ctx, novelAuthor, chapter.ContentID, "stale-publish", workspace.Version, workspace.DraftRevisionID)
	requireStudioError(t, err, studio.ErrVersionConflict)
	n.assertVersions(7, 3)
}
