//go:build dbtest

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package blog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/PaloMiku/miuno/internal/core/blog"
	"github.com/PaloMiku/miuno/internal/dbtest"
)

func TestPublishedPostCannotBeSavedWithoutTitleOrBody(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	service := blog.NewService(pool, sqlcQueries(pool))
	author := anAccount(t, ctx, pool, "writer")
	post := aDraft(t, ctx, service, author, "Published")
	post, err := service.Publish(ctx, author, post.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		title   string
		content string
		want    error
	}{
		{"missing title", "", "<p>body</p>", blog.ErrTitleRequired},
		{"missing body", "Title", "<p></p>", blog.ErrContentRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.Update(ctx, author, post.ID, blog.UpdateOptions{
				Title: tc.title, Content: tc.content, Visibility: blog.VisibilityPublic, Version: post.ContentVersion,
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("update error = %v, want %v", err, tc.want)
			}
		})
	}

	current, err := service.FindVisibleByID(ctx, post.ID, "")
	if err != nil || current.Title != post.Title || current.Content != post.Content {
		t.Fatalf("published post changed after invalid saves: post = %+v, error = %v", current, err)
	}
}
