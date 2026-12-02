/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federation

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/PaloMiku/miuno/internal/core/blog"
)

func (s *Service) serveBlogArticle(w http.ResponseWriter, r *http.Request) {
	if s.refuseWhenFederationIsOff(w, r) {
		return
	}
	if s.deps == nil || s.deps.Blog == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	post, err := s.deps.Blog.FindVisibleByID(r.Context(), r.PathValue("post"), "")
	if errors.Is(err, blog.ErrNoSuchPost) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		s.logger.Error("read the blog article", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if post.PublishedAt == nil || r.PathValue("publication") != strconv.FormatInt(post.PublishedAt.UnixMicro(), 10) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	author, err := s.findLocalUser(r.Context(), post.UserID)
	if err != nil {
		s.logger.Error("read the blog article author", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if author == nil || author.IsSuspended || author.IsDeleted {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.writeDocument(w, r, s.renderer.AddContext(s.renderer.RenderBlogArticle(post)))
}
