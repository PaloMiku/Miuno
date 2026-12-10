/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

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
	case isPublic && wasPublic && before.timelineNoteID != nil &&
		(before.Title != after.Title || before.Content != after.Content):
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

// announcementTextLimit keeps the generated note inside the client limit
// for a note body, whatever the title and address lengths are.
const announcementTextLimit = 2900

// announcementText answers the text of the timeline note of an article: the
// title, a plain-text excerpt of the body, and the address of the article.
// Both spans are plain text so the words of the article cannot act as note
// markup in the timeline.
func (s *Service) announcementText(post *Post) string {
	// Split any literal closing tag across two plain-text spans.
	plain := func(text string) string {
		return "<plain>" + strings.ReplaceAll(text, "</plain>", "</pl</plain><plain>ain>") + "</plain>"
	}
	head := plain(post.Title)
	link := s.instanceURL + "/blog/" + url.PathEscape(post.Slug)
	text := head
	if budget := announcementTextLimit -
		utf8.RuneCountInString(head) - utf8.RuneCountInString(link) - len("\n<plain></plain>\n"); budget > 0 {
		if excerpt := truncateRunes(textOfHTML(post.Content), budget); excerpt != "" {
			text += "\n" + plain(excerpt)
		}
	}
	return text + "\n" + link
}

// truncateRunes answers at most limit runes of text, marked with an ellipsis
// when the text continues past the limit.
func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

func announceTimelineChange(ctx context.Context, effect func(context.Context)) {
	if effect != nil {
		effect(context.WithoutCancel(ctx))
	}
}
