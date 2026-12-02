/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/discovery"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// miunoDiscoveryNotes answers with the notes of the feed of the discovery.
//
// The endpoint is the one of the port, and it is the feed the client of the
// instance reads for every view of its page of discovery.
//
// The view of the hot notes is scored by the service of the discovery, and
// the view of the newest notes is read in the order the notes were written.
// The slice of the instance says where a note comes from: the notes of this
// instance, the notes that came from the other instances, or both of them.
//
// The feed may be narrowed to a topic, which holds the notes that carry the
// topic in their hashtags.
//
// The notes that the caller may not see are left out by the service, the same
// way the timelines and the lists of the upstream backend leave them out.
func miunoDiscoveryNotes(ctx context.Context, req *api.Request) (any, error) {
	me, err := currentUser(ctx, req)
	if err != nil {
		return nil, err
	}

	opts, err := discoveryOptions(req)
	if err != nil {
		return nil, err
	}

	service := req.Deps.Discovery

	notes, err := service.Notes(ctx, me, opts)
	if err != nil {
		return nil, err
	}

	return packNotes(ctx, req, notes, me)
}

// discoveryOptions reads the parameters of the feed of the discovery.
//
// The view and the slice are the two words the caller names, and the number of
// notes and the place of the page are the two numbers it names.
func discoveryOptions(req *api.Request) (discovery.Options, error) {
	opts := discovery.Options{
		View:   discovery.ViewHot,
		Origin: discovery.OriginCombined,
		Limit:  10,
	}

	if raw, present := req.Params["view"]; present {
		value, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		switch discovery.View(value) {
		case discovery.ViewFeatured, discovery.ViewHot, discovery.ViewLatest:
			opts.View = discovery.View(value)
		default:
			return opts, apierr.NewInvalidParam()
		}
	}

	if raw, present := req.Params["origin"]; present {
		value, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		switch discovery.Origin(value) {
		case discovery.OriginCombined, discovery.OriginLocal, discovery.OriginRemote:
			opts.Origin = discovery.Origin(value)
		default:
			return opts, apierr.NewInvalidParam()
		}
	}

	if raw, present := req.Params["limit"]; present {
		value, ok := raw.(float64)
		if !ok || value < 1 || value > 100 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Limit = int(value)
	}

	if raw, present := req.Params["offset"]; present {
		value, ok := raw.(float64)
		if !ok || value < 0 {
			return opts, apierr.NewInvalidParam()
		}
		opts.Offset = int(value)
	}

	if raw, present := req.Params["tag"]; present {
		value, ok := raw.(string)
		if !ok {
			return opts, apierr.NewInvalidParam()
		}
		tag, err := discoveryTag(value)
		if err != nil {
			return opts, err
		}
		opts.Tag = tag
	}

	sinceID, err := idParam(req.Params, "sinceId")
	if err != nil {
		return opts, err
	}
	opts.SinceID = sinceID

	untilID, err := idParam(req.Params, "untilId")
	if err != nil {
		return opts, err
	}
	opts.UntilID = untilID

	return opts, nil
}

// discoveryTag reads the topic of the feed.
//
// The topic is the name of a hashtag without the number sign, and the tags of
// the notes are written in small letters, so the name is written in small
// letters as well. A name of nothing narrows the feed to nothing, so that the
// feed of the whole of the instance is the one that is asked for.
func discoveryTag(value string) (*string, error) {
	tag := strings.TrimSpace(value)
	tag = strings.TrimPrefix(tag, "#")
	tag = strings.ToLower(tag)
	if tag == "" {
		return nil, nil
	}
	if len(tag) > maxTagLength {
		return nil, apierr.NewInvalidParam()
	}
	return &tag, nil
}

// maxTagLength is the length of the name of a hashtag.
//
// The column of the tags of a note holds a name of no more than 128
// characters, and a name of more is a name of nothing.
const maxTagLength = 128
