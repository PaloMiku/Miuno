//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package studio_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PaloMiku/miuno/internal/core/studio"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

func TestStudioNovelScale(t *testing.T) {
	for _, size := range []int{100, 1000, 10000, 20000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			n := novel(t)
			ctx, s, project, volume := t.Context(), n.service, n.project.ProjectID, n.volume.CollectionID
			n.exec("organization-seed-scale", volume, project, novelAuthor, size)
			n.exec("organization-analyze-scale")
			n.setProjectStatus("open", 2, studio.ProjectPublic)

			center := size / 2
			id := func(i int) string { return fmt.Sprintf("s%09d", i) }
			for _, tc := range []struct {
				plan string
				args []any
			}{
				{"organization-plan-neighbor", []any{volume, id(size), int64(center)*1048576 + 1}},
				{"organization-plan-sparse-public", []any{volume}},
			} {
				rows, err := n.pool.Query(ctx, organizationFixture(t, tc.plan), tc.args...)
				requireStudioError(t, err, nil)
				var lines []string
				for rows.Next() {
					var line string
					requireStudioError(t, rows.Scan(&line), nil)
					lines = append(lines, line)
				}
				requireStudioError(t, rows.Err(), nil)
				t.Logf("%s\n%s", tc.plan, strings.Join(lines, "\n"))
			}

			start := time.Now()
			normal, err := s.MoveChapter(ctx, novelAuthor, project, id(size), orgWrite("normal", 3), studio.ChapterPlacement{
				CollectionID: volume, BeforeContentID: id(1),
			})
			normalTime := time.Since(start)
			requireStudioError(t, err, nil)
			start = time.Now()
			dense, err := s.MoveChapter(ctx, novelAuthor, project, id(size-1), orgWrite("dense", 4), studio.ChapterPlacement{
				CollectionID: volume, BeforeContentID: id(center + 1),
			})
			rebalanceTime := time.Since(start)
			requireStudioError(t, err, nil)
			if !normal.Changed || !dense.Changed || normal.PublicIndexVersion != 2 || dense.PublicIndexVersion != 2 {
				t.Fatalf("unexpected move receipts: %+v %+v", normal, dense)
			}
			var writes int
			requireStudioError(t, n.pool.QueryRow(ctx, organizationFixture(t, "organization-scale-rank-writes"), volume, id(size), size).Scan(&writes), nil)
			if writes < 2 || writes > 33 {
				t.Fatalf("local rebalance changed %d ranks, want an incoming row plus up to 32 neighbors", writes)
			}
			var positions []int64
			for _, chapter := range []int{center, size - 1, center + 1} {
				entry, err := n.q.GetEntryByContentID(ctx, sqlc.GetEntryByContentIDParams{ContentID: id(chapter), OwnerID: novelAuthor})
				requireStudioError(t, err, nil)
				positions = append(positions, entry.Position)
			}
			if !(positions[0] < positions[1] && positions[1] < positions[2]) {
				t.Fatalf("order after rebalance = %v", positions)
			}

			lock, err := n.pool.Begin(ctx)
			requireStudioError(t, err, nil)
			defer lock.Rollback(ctx)
			var locked string
			requireStudioError(t, lock.QueryRow(ctx, organizationFixture(t, "organization-lock-project"), project).Scan(&locked), nil)
			start = time.Now()
			blocked := make(chan error, 1)
			go func() {
				_, err := s.MoveChapter(ctx, novelAuthor, project, id(size-2), orgWrite("contended", 5), studio.ChapterPlacement{
					CollectionID: volume, BeforeContentID: id(size),
				})
				blocked <- err
			}()
			n.waitForLock("name: StudioLockProject")
			otherStart := time.Now()
			_, err = s.CreateProject(ctx, "other", orgWrite("unrelated", 0), studio.OrganizationText{Title: "Parallel author's project"})
			otherTime := time.Since(otherStart)
			requireStudioError(t, err, nil)
			hold := time.Since(start)
			requireStudioError(t, lock.Commit(ctx), nil)
			requireStudioError(t, <-blocked, nil)
			contendedTime := time.Since(start)
			n.assertVersions(6, 2)
			t.Logf("PERF chapters=%d effective-public=%d ordinary=%s rebalance=%s rewritten-ranks=%d project-lock-hold=%s contended=%s independent-author=%s",
				size, 1+size/257, normalTime, rebalanceTime, writes, hold, contendedTime, otherTime)
		})
	}
}
