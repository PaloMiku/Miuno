/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"image"
	"log/slog"
	"strings"

	"github.com/PaloMiku/miuno/internal/imageproc"
	"github.com/PaloMiku/miuno/internal/videoproc"
)

// The prefixes of the keys of the other pictures of a file.
//
// The rules are the ones of the upstream InternalStorageService, which names
// the thumbnail of a file and the copy of it for the public preview with these
// prefixes.
const (
	thumbnailPrefix = "thumbnail-"
	webpublicPrefix = "webpublic-"
)

const maxImageProcessingPixels int64 = 16 << 20

// alts holds the other pictures of a file.
//
// The upstream backend makes a thumbnail of every picture of the drive, and a
// copy of it for the public preview when the picture is too big for it.
type alts struct {
	// thumbnail holds the contents of the thumbnail.
	thumbnail []byte
	// thumbnailType is the kind of the thumbnail.
	thumbnailType string
	// webpublic holds the contents of the copy for the public preview.
	webpublic []byte
	// webpublicType is the kind of the copy.
	webpublicType string
}

// savedAlts holds the other pictures of a file after they were written down.

// makeAlts makes the thumbnail of a picture and, when the picture is too big
// for the public preview, a copy of it.
//
// The rules are the ones of the upstream DriveService.generateAlts: every
// picture of the drive gets a thumbnail, and a picture that is too big for the
// public preview gets a copy of it.
//
// A video gets the thumbnail of its fifth percent and no copy for the public
// preview, because the copy is the picture itself scaled down and a video is
// not a picture. The thumbnail needs the FFmpeg of the machine, which an
// instance may not hold; a video then gets no thumbnail at all, and the
// upload of it goes on.
//
// A file that holds no picture the port knows gets neither of them. The
// upstream backend also reads the pictures of the formats it knows and the port
// does not, which are the pictures of AVIF and the pictures of SVG.
func (s *Service) makeAlts(ctx context.Context, path, mime string) (*alts, error) {
	if strings.HasPrefix(mime, "video/") {
		return s.videoAlts(ctx, path)
	}
	release, ok := s.acquireImageProcessing(ctx)
	if !ok {
		return nil, ctx.Err()
	}
	defer release()
	return s.makeAltsWithPicture(ctx, path, mime, decodePicture(path))
}

func (s *Service) makeAltsWithPicture(ctx context.Context, path, mime string, picture image.Image) (*alts, error) {
	if strings.HasPrefix(mime, "video/") {
		return s.videoAlts(ctx, path)
	}
	if picture == nil {
		return nil, nil
	}

	thumbnail, thumbnailType, err := imageproc.Thumbnail(picture, mime)
	if err != nil {
		return nil, err
	}

	result := &alts{
		thumbnail:     thumbnail,
		thumbnailType: thumbnailType,
	}

	if imageproc.NeedsWebpublic(picture) {
		webpublic, webpublicType, err := imageproc.Webpublic(picture, mime)
		if err != nil {
			return nil, err
		}
		result.webpublic = webpublic
		result.webpublicType = webpublicType
	}

	return result, nil
}

// videoAlts makes the thumbnail of a video.
//
// The rules are the ones of the upstream DriveService.generateAlts: an
// instance that names a generator of the thumbnails of the videos makes none
// of them itself, because the address of the thumbnail is the one of that
// generator, and a video whose thumbnail cannot be made is still a file of the
// drive.
//
// Source: packages/backend/src/core/DriveService.ts (generateAlts)
func (s *Service) videoAlts(ctx context.Context, path string) (*alts, error) {
	if s.cfg != nil && s.cfg.VideoThumbnailGenerator != "" {
		return nil, nil
	}

	thumbnail, thumbnailType, err := videoproc.Thumbnail(ctx, path)
	if err != nil {
		// The upstream backend warns about the failure and keeps the file,
		// because a video without a thumbnail is a video the client shows
		// the icon of. An upload that failed on the thumbnail would keep
		// the client from storing the video at all.
		slog.Default().Warn("the thumbnail of the video was not made", "path", path, "error", err)
		return nil, nil
	}

	return &alts{thumbnail: thumbnail, thumbnailType: thumbnailType}, nil
}
