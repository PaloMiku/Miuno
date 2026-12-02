/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

type articleAnnouncements interface {
	CreateArticleAnnouncement(context.Context, *sqlc.Queries, string, string) (string, func(context.Context), error)
	UpdateArticleAnnouncement(context.Context, *sqlc.Queries, string, string, string) (func(context.Context), error)
	DeleteArticleAnnouncement(context.Context, *sqlc.Queries, string, string) (func(context.Context), error)
}

// SharePublications connects the local timeline to the blog at startup.
func (s *Service) SharePublications(notes articleAnnouncements, instanceURL string) *Service {
	s.notes = notes
	s.instanceURL = strings.TrimRight(instanceURL, "/")
	return s
}

// syncTimeline runs under the article row lock, alongside the article write
// and its federation event. Any returned effect must run after commit.
func (s *Service) syncTimeline(ctx context.Context, q *sqlc.Queries, before, after *Post) (func(context.Context), error) {
	if s.notes == nil {
		return nil, nil
	}
	wasPublic := before.State == StatePublished && before.Visibility == VisibilityPublic
	isPublic := after != nil && after.State == StatePublished && after.Visibility == VisibilityPublic
	switch {
	case isPublic && !wasPublic:
		noteID, effect, err := s.notes.CreateArticleAnnouncement(ctx, q, after.UserID, s.announcementText(after))
		if err != nil {
			return nil, err
		}
		if err := setTimelineNote(ctx, q, after.ID, &noteID); err != nil {
			return nil, err
		}
		after.timelineNoteID = &noteID
		return effect, nil
	case isPublic && wasPublic && before.timelineNoteID != nil && before.Title != after.Title:
		return s.notes.UpdateArticleAnnouncement(ctx, q, after.UserID, *before.timelineNoteID, s.announcementText(after))
	case !isPublic && before.timelineNoteID != nil:
		effect, err := s.notes.DeleteArticleAnnouncement(ctx, q, before.UserID, *before.timelineNoteID)
		if err != nil {
			return nil, err
		}
		if after != nil {
			if err := setTimelineNote(ctx, q, after.ID, nil); err != nil {
				return nil, err
			}
			after.timelineNoteID = nil
		}
		return effect, nil
	default:
		return nil, nil
	}
}

func setTimelineNote(ctx context.Context, q *sqlc.Queries, postID string, noteID *string) error {
	if err := q.BlogPostSetTimelineNote(ctx, sqlc.BlogPostSetTimelineNoteParams{
		ID: postID, TimelineNoteID: noteID,
	}); err != nil {
		return fmt.Errorf("blog: link the article to its timeline note: %w", err)
	}
	return nil
}

func (s *Service) announcementText(post *Post) string {
	// Split any literal closing tag across two plain-text spans.
	title := strings.ReplaceAll(post.Title, "</plain>", "</pl</plain><plain>ain>")
	return "<plain>" + title + "</plain>\n" + s.instanceURL + "/labs/blog/post/" + url.PathEscape(post.Slug)
}

func announceTimelineChange(ctx context.Context, effect func(context.Context)) {
	if effect != nil {
		effect(context.WithoutCancel(ctx))
	}
}
