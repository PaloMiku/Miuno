/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaloMiku/miuno/internal/core/activitypub"
	"github.com/PaloMiku/miuno/internal/core/blog"
)

func (a *inboxActions) updateRemoteArticle(ctx context.Context, actor *activitypub.RemoteAccount, object activitypub.IObject, resolver activitypub.Resolver) (string, error) {
	if !ownsRemoteArticle(actor, object) {
		return "skip: invalid article author", nil
	}
	uri, _ := activitypub.APID(object)
	target, err := a.noteOf(ctx, uri)
	if err != nil || target == nil {
		return "message not found", err
	}
	if target.UserID != actor.ID || a.notes == nil || a.audience == nil {
		return "skip: invalid article author", nil
	}
	audience, err := a.audience.ParseAudience(ctx, actor, object["to"], object["cc"], resolver)
	if err != nil {
		return "", fmt.Errorf("federation: read article audience: %w", err)
	}
	updated := articleMoment(object["updated"], articleMoment(object["published"], time.Now()))
	content, _ := object["content"].(string)
	textValue := (activitypub.MfmFromHTMLService{}).HTMLToMFM(content, object["tag"])
	var text, cw *string
	if textValue != "" {
		text = &textValue
	}
	if summary, ok := object["summary"].(string); ok && summary != "" {
		cw = &summary
	}
	visibleUsers := make([]string, 0, len(audience.VisibleUsers))
	for _, user := range audience.VisibleUsers {
		visibleUsers = append(visibleUsers, user.ID)
	}
	if err := a.notes.ApplyRemoteArticleEdit(ctx, target, text, cw, updated, audience.Visibility, visibleUsers); err != nil {
		return "", err
	}
	if err := a.syncRemoteBlog(ctx, actor, object, resolver); err != nil {
		return "", err
	}
	return "ok: Article updated", nil
}

func (a *inboxActions) syncRemoteBlog(ctx context.Context, actor *activitypub.RemoteAccount, object activitypub.IObject, resolver activitypub.Resolver) error {
	if a.deps == nil || a.deps.Blog == nil || a.audience == nil || !ownsRemoteArticle(actor, object) {
		return nil
	}
	uri, _ := activitypub.APID(object)
	audience, err := a.audience.ParseAudience(ctx, actor, object["to"], object["cc"], resolver)
	if err != nil {
		return fmt.Errorf("federation: read article audience: %w", err)
	}
	published := articleMoment(object["published"], time.Now())
	updated := articleMoment(object["updated"], published)
	if audience.Visibility != "public" && audience.Visibility != "home" {
		return a.deps.Blog.HideRemote(ctx, uri, actor.ID, updated)
	}
	visibility := blog.VisibilityPublic
	if audience.Visibility == "home" {
		visibility = blog.VisibilityUnlisted
	}
	page, _ := activitypub.OneAPHrefNullable(object["url"])
	if !httpsArticleURL(page) {
		page = uri
	}
	title, _ := object["name"].(string)
	summary, _ := object["summary"].(string)
	body, _ := object["content"].(string)
	cover := ""
	if image, ok := object["image"].(map[string]any); ok {
		cover, _ = activitypub.OneAPHrefNullable(image["url"])
	}
	if !httpsArticleURL(cover) {
		cover = ""
	}
	tags := make([]string, 0, 10)
	for _, tag := range activitypub.ExtractApHashtags(object["tag"]) {
		if utf8.RuneCountInString(tag) <= 32 && len(tags) < 10 {
			tags = append(tags, tag)
		}
	}
	article := blog.RemoteArticle{
		URI: uri, URL: page, UserID: actor.ID, Title: truncateArticleText(title, 256),
		Summary: truncateArticleText(summary, 1024), Content: activitypub.AbsoluteBlogHTML(body, page),
		CoverURL: cover, Visibility: visibility, Tags: tags, PublishedAt: published, UpdatedAt: updated,
	}
	if err := a.deps.Blog.SaveRemote(ctx, article); err != nil {
		if errors.Is(err, blog.ErrInvalidInput) {
			return nil
		}
		return err
	}
	return nil
}

func ownsRemoteArticle(actor *activitypub.RemoteAccount, object activitypub.IObject) bool {
	if actor == nil {
		return false
	}
	uri, err := activitypub.APID(object)
	if err != nil || !httpsArticleURL(uri) || !strings.EqualFold(hostOfAddress(uri), actor.Host) {
		return false
	}
	attributed, err := activitypub.APID(object["attributedTo"])
	return err == nil && attributed == actor.URI
}

func articleTombstone(value any) bool {
	object, ok := value.(map[string]any)
	if !ok {
		return false
	}
	kind, _ := activitypub.APType(object)
	if kind == "Article" {
		return true
	}
	return kind == "Tombstone" && object["formerType"] == "Article"
}

func httpsArticleURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && len(value) <= 2048
}

func articleMoment(value any, fallback time.Time) time.Time {
	if moment, state := activitypub.APMoment(value); state == activitypub.APMomentValid {
		return moment
	}
	return fallback
}

func truncateArticleText(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}
