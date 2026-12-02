/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"time"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// registerBlog adds the endpoints of Miuno Blog.
//
// The endpoints live in the namespace of the port: the upstream backend has
// no blog, so there is nothing of it to be compatible with. Published posts
// are exchanged with other instances as ActivityPub Articles. The
// write endpoints take the native token of the account alone, the way the
// endpoints of the market do, because the editor of the blog is the client of
// the instance and an application was never granted a scope that covers it.
func registerBlog(r *api.Registry) {
	r.Register(api.Spec{
		Name:              "miuno/blog/post/create",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 120},
		Description:       "Write a new draft of Miuno Blog.",
		Handler:           miunoBlogPostCreate,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/update",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 120},
		Description:       "Write the fields and the body of a blog post of the caller.",
		Handler:           miunoBlogPostUpdate,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/delete",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Limit:             &api.Limit{Duration: time.Hour, Max: 120},
		Description:       "Take a blog post of the caller away.",
		Handler:           miunoBlogPostDelete,
	})

	r.Register(api.Spec{
		Name:        "miuno/blog/post/show",
		Tags:        []string{"blog"},
		AllowGet:    true,
		Description: "Show one blog post. A request of the author reads a draft as well.",
		Handler:     miunoBlogPostShow,
	})

	r.Register(api.Spec{
		Name:        "miuno/blog/post/list",
		Tags:        []string{"blog"},
		AllowGet:    true,
		Limit:       &api.Limit{Duration: time.Minute, Max: 300},
		Description: "List a page of the feeds of Miuno Blog.",
		Handler:     miunoBlogPostList,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/mine",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		Limit:             &api.Limit{Duration: time.Minute, Max: 120},
		Description:       "List a page of the posts of the caller, drafts included.",
		Handler:           miunoBlogPostMine,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/publish",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Description:       "Publish a blog post of the caller.",
		Handler:           miunoBlogPostPublish,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/unpublish",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Description:       "Return a published blog post of the caller to the drafts.",
		Handler:           miunoBlogPostUnpublish,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/archive",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Description:       "Archive a blog post of the caller.",
		Handler:           miunoBlogPostArchive,
	})

	r.Register(api.Spec{
		Name:              "miuno/blog/post/pin",
		Tags:              []string{"blog"},
		RequireCredential: true,
		Secure:            true,
		ProhibitMoved:     true,
		Description:       "Pin a published blog post of the caller or take the pin away.",
		Handler:           miunoBlogPostPin,
	})

	r.Register(api.Spec{
		Name:        "miuno/blog/author",
		Tags:        []string{"blog"},
		AllowGet:    true,
		Description: "Show the blog space of an account of the instance.",
		Handler:     miunoBlogAuthor,
	})

	r.Register(api.Spec{
		Name:        "miuno/blog/tags",
		Tags:        []string{"blog"},
		AllowGet:    true,
		Description: "List the tags of the public blog, or of the blog of one author.",
		Handler:     miunoBlogTags,
	})
}
