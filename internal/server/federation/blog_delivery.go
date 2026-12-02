/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blog"
)

// processBlogEvent moves one committed change into the existing delivery queue.
func (s *Service) processBlogEvent(ctx context.Context) (bool, error) {
	event, err := s.deps.Blog.ClaimFederationEvent(ctx)
	if err != nil || event == nil {
		return false, err
	}
	if err := s.deliverBlogEvent(ctx, event); err != nil {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if releaseErr := s.deps.Blog.ReleaseFederationEvent(releaseCtx, event); releaseErr != nil {
			s.logger.Error("release the blog federation event", "event", event.ID, "error", releaseErr)
		}
		return true, err
	}
	return true, s.deps.Blog.AckFederationEvent(ctx, event)
}

func (s *Service) deliverBlogEvent(ctx context.Context, event *blog.FederationEvent) error {
	author, err := s.findLocalUser(ctx, event.Post.UserID)
	if err != nil {
		return err
	}
	if author == nil || author.IsDeleted || (author.IsSuspended && event.Kind != "Delete") {
		return nil
	}
	document := s.renderer.RenderBlogArticle(&event.Post)
	if document == nil {
		return fmt.Errorf("federation: blog event %d has no publication", event.ID)
	}
	object := any(document)
	if event.Kind == "Delete" {
		object = activitypub.IObject{"id": document["id"], "type": "Tombstone", "formerType": "Article"}
	}
	activity := activitypub.IObject{
		"id":     s.renderer.BlogArticleURI(&event.Post) + "/activities/" + strconv.FormatInt(event.ID, 10),
		"type":   event.Kind,
		"actor":  document["attributedTo"],
		"object": object,
		"to":     document["to"],
		"cc":     document["cc"],
	}
	if event.Kind == "Create" {
		activity["id"] = s.renderer.BlogArticleURI(&event.Post) + "/activity"
	}
	if event.Kind != "Delete" {
		activity["published"] = event.Post.UpdatedAt.UTC().Format(time.RFC3339Nano)
		// Other Miuno inboxes cap the request at 64 KiB; larger articles are fetched by ID.
		if body, err := json.Marshal(activity); err != nil {
			return fmt.Errorf("federation: encode blog event: %w", err)
		} else if len(body) > 48*1024 {
			current, err := s.deps.Blog.FindVisibleByID(ctx, event.Post.ID, "")
			if errors.Is(err, blog.ErrNoSuchPost) {
				return nil
			}
			if err != nil {
				return err
			}
			if current.PublishedAt == nil || current.PublishedAt.UnixMicro() != event.Post.PublishedAt.UnixMicro() {
				return nil
			}
			activity["object"] = document["id"]
		}
	}
	activity = s.renderer.AddContext(activity)
	if s.deliverer == nil {
		return fmt.Errorf("federation: blog delivery is unavailable")
	}
	if err := s.deliverer.DeliverToFollowers(ctx, event.Post.UserID, activity); err != nil {
		return fmt.Errorf("federation: queue blog delivery: %w", err)
	}
	if s.deps.FederatedInstances != nil && (event.Kind == "Delete" || event.Post.Visibility == blog.VisibilityPublic || event.PreviousVisibility == blog.VisibilityPublic) {
		if err := s.deliverToRelays(ctx, event.Post.UserID, activity, "public"); err != nil {
			return fmt.Errorf("federation: queue blog relay delivery: %w", err)
		}
		// Relays that did not receive an unlisted Create need a publication
		// when the article first becomes public. The Update still reaches
		// recipients that knew an earlier public version.
		if event.Kind == "Update" && event.PreviousVisibility == blog.VisibilityUnlisted && event.Post.Visibility == blog.VisibilityPublic {
			create := make(activitypub.IObject, len(activity))
			for key, value := range activity {
				create[key] = value
			}
			create["id"] = activity["id"].(string) + "/relay-create"
			create["type"] = "Create"
			if err := s.deliverToRelays(ctx, event.Post.UserID, create, "public"); err != nil {
				return fmt.Errorf("federation: queue blog relay publication: %w", err)
			}
		}
	}
	return nil
}
