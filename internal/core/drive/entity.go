/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/filetype"
	"github.com/PaloMiku/miuno/internal/mid"
)

// imageTypes are the types of the files that the library of the images of the
// upstream backend knows.
//
// The rules are the ones of the upstream is-mime-image, which names the kinds
// of the images the library may read.
var imageTypes = []string{
	"image/jpeg",
	"image/tiff",
	"image/png",
	"image/gif",
	"image/apng",
	"image/vnd.mozilla.apng",
	"image/webp",
	"image/avif",
	"image/svg+xml",
}

// FindByIDs returns the files with the given identifiers.
//
// The result keeps the order of the identifiers and holds one entry per
// identifier that exists.
func (s *Service) FindByIDs(ctx context.Context, ids []string) ([]*sqlc.DriveFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	files, err := s.queries.DriveFilesOfIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("drive: read the files: %w", err)
	}

	found := map[string]*sqlc.DriveFile{}
	for i := range files {
		found[files[i].ID] = &files[i]
	}

	out := make([]*sqlc.DriveFile, 0, len(ids))
	for _, id := range ids {
		if file, ok := found[id]; ok {
			out = append(out, file)
		}
	}
	return out, nil
}

// PackOptions configures the packing of a drive file.
type PackOptions struct {
	// WithUser adds the identifier of the user of the file.
	//
	// The user itself is added by the caller, because the drive domain may
	// not know the user domain.
	WithUser bool
	// Self packs the file for its owner, so that it holds the private
	// address of the file.
	Self bool
	// Detail adds the folder of the file.
	//
	// The folder itself is added by the caller, because the drive domain
	// may not know the folder domain.
	Detail bool
	// VideoThumbnailGenerator is the address of the service that makes the
	// thumbnails of the videos of the instance.
	//
	// An empty address means that the instance makes the thumbnails itself,
	// which is the setting of an instance that holds an FFmpeg.
	VideoThumbnailGenerator string
	// InstanceURL is the address of the instance, such as
	// `https://misskey.example.com`.
	InstanceURL string
	// MediaProxy is the address of the proxy of the media of the outside.
	//
	// An empty address means that the instance serves the proxy itself.
	MediaProxy string
	// ProxyRemoteFiles tells that the linked files of the other instances are
	// served through the proxy of the media of the instance.
	ProxyRemoteFiles bool
}

// Pack renders a drive file in the packed form that the API returns.
//
// The rules are the ones of the upstream DriveFileEntityService. The parts
// that only exist for federation are gone, so the address of the file is
// always the address of this instance.
func Pack(file *sqlc.DriveFile, opts PackOptions) (map[string]any, error) {
	if file == nil {
		return nil, fmt.Errorf("drive: cannot pack a missing file")
	}

	createdAt, err := mid.ParseAID(file.ID)
	if err != nil {
		return nil, fmt.Errorf("drive: read the creation time: %w", err)
	}

	out := map[string]any{
		"id":           file.ID,
		"createdAt":    createdAt.UTC().Truncate(time.Millisecond).Format("2006-01-02T15:04:05.000Z"),
		"name":         file.Name,
		"type":         file.Type,
		"md5":          file.MD5,
		"size":         file.Size,
		"isSensitive":  file.IsSensitive,
		"blurhash":     file.Blurhash,
		"properties":   publicProperties(file),
		"url":          publicURL(file, opts),
		"thumbnailUrl": thumbnailURL(file, opts),
		"comment":      file.Comment,
		"folderId":     file.FolderID,
		"folder":       nil,
		"userId":       nil,
		"user":         nil,
	}

	if opts.WithUser {
		out["userId"] = file.UserID
	}

	return out, nil
}

// PackMany renders every file of a list in the packed form that the API
// returns.
//
// The rules are the ones of the upstream DriveFileEntityService.packMany.
func PackMany(files []*sqlc.DriveFile, opts PackOptions) ([]any, error) {
	out := make([]any, 0, len(files))
	for _, file := range files {
		packed, err := Pack(file, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, packed)
	}
	return out, nil
}

// publicProperties returns the properties of a file that everybody may see.
//
// The upstream implementation turns the image around when the orientation
// says so and drops the orientation.
func publicProperties(file *sqlc.DriveFile) map[string]any {
	properties := map[string]any{}
	if len(file.Properties) > 0 {
		if err := json.Unmarshal(file.Properties, &properties); err != nil {
			return map[string]any{}
		}
	}

	orientation, ok := properties["orientation"].(float64)
	if !ok {
		return properties
	}

	if orientation >= 5 {
		width, height := properties["width"], properties["height"]
		properties["width"] = height
		properties["height"] = width
	}
	delete(properties, "orientation")

	return properties
}

// PublicURL returns the address of a file.
//
// The upstream implementation asks the media proxy for the address of an
// avatar. This port has no media proxy, so it always answers with the
// address of the file itself.
func PublicURL(file *sqlc.DriveFile) string {
	return publicURL(file, PackOptions{})
}

// publicURL returns the address of a file.
//
// The rules are the ones of the upstream DriveFileEntityService.getPublicUrl:
// the owner of the file sees the address of the file itself, a remote file is
// served through the proxy of the media when the instance asks for it, and the
// others see the address of the preview of it.
func publicURL(file *sqlc.DriveFile, opts PackOptions) string {
	if opts.Self {
		return file.URL
	}
	// The proxy of the media answers a picture and refuses every other kind,
	// so a remote file that is not a picture keeps its own address.
	if proxyServesPicture(file.Type) {
		if url, ok := proxiedRemoteURL(file, opts, ""); ok {
			return url
		}
	}
	if file.WebpublicURL != nil && *file.WebpublicURL != "" {
		return *file.WebpublicURL
	}
	return file.URL
}

// thumbnailURL returns the address of the preview of a file.
//
// The rules are the ones of the upstream DriveFileEntityService.getThumbnailUrl:
// a video has the thumbnail of its own, or the one of the service that makes
// the thumbnails of the instance when the administration names one, and a
// file that is not a picture has no preview at all.
func thumbnailURL(file *sqlc.DriveFile, opts PackOptions) *string {
	if strings.HasPrefix(file.Type, "video/") {
		if file.ThumbnailURL != nil {
			return file.ThumbnailURL
		}
		return externalVideoThumbnailURL(opts.VideoThumbnailGenerator, rawPublicURL(file))
	}

	if proxyServesPicture(file.Type) {
		if url, ok := proxiedRemoteURL(file, opts, "static"); ok {
			return &url
		}
	}

	if file.ThumbnailURL != nil {
		return file.ThumbnailURL
	}

	if isImage(file.Type) {
		url := publicURL(file, opts)
		return &url
	}
	return nil
}

// proxiedRemoteURL returns the address of a remote file at the proxy of the
// media of the instance, and it tells whether the proxy serves the file.
//
// The rules are the ones of the upstream DriveFileEntityService.getPublicUrl
// and getThumbnailUrl: the proxy of the outside serves every remote file, and
// the proxy of the instance serves the linked files when the administration
// asks for it.
func proxiedRemoteURL(file *sqlc.DriveFile, opts PackOptions, mode string) (string, bool) {
	if !isRemoteFile(file) {
		return "", false
	}

	if opts.MediaProxy != "" {
		return proxiedURL(opts.MediaProxy, *file.URI, mode), true
	}
	if !file.IsLink || !opts.ProxyRemoteFiles || opts.InstanceURL == "" {
		return "", false
	}
	return proxiedURL(opts.InstanceURL+"/proxy", *file.URI, mode), true
}

// proxiedURL builds the address of a file at the proxy of the media.
//
// The rules are the ones of the upstream DriveFileEntityService.getProxiedUrl:
// the address of the proxy is followed by the mode of the picture and by the
// address of the file.
func proxiedURL(base, target, mode string) string {
	base = strings.TrimSuffix(base, "/")
	name := "image"
	if mode != "" {
		name = mode
	}

	query := "url=" + url.QueryEscape(target)
	if mode != "" {
		query += "&" + mode + "=1"
	}
	return base + "/" + name + ".webp?" + query
}

// isRemoteFile reports whether the file lives on another instance.
func isRemoteFile(file *sqlc.DriveFile) bool {
	return file.URI != nil && *file.URI != "" &&
		file.UserHost != nil && *file.UserHost != ""
}

// proxyServesPicture reports whether the proxy of the media answers a file of
// the kind as a picture.
func proxyServesPicture(mime string) bool {
	return strings.HasPrefix(mime, "image/") &&
		(filetype.IsBrowserSafe(mime) || mime == "image/svg+xml")
}

// rawPublicURL returns the address of a file itself, or the address of its
// preview for the public.
func rawPublicURL(file *sqlc.DriveFile) string {
	if file.WebpublicURL != nil && *file.WebpublicURL != "" {
		return *file.WebpublicURL
	}
	return file.URL
}

// externalVideoThumbnailURL returns the address of the thumbnail of a video at
// the service that makes the thumbnails of the instance.
//
// It returns nil when the instance makes the thumbnails itself, because a
// video without a thumbnail of its own has no preview at all in that case.
//
// The query is written the way the upstream `appendQuery` and `query` write
// it: the parameters in order, with the value of the address escaped.
//
// Source: packages/backend/src/core/VideoProcessingService.ts
// (getExternalVideoThumbnailUrl)
func externalVideoThumbnailURL(generator, target string) *string {
	if generator == "" {
		return nil
	}

	base := strings.TrimSuffix(generator, "/") + "/thumbnail.webp"
	separator := "?"
	if strings.Contains(base, "?") {
		separator = "&"
		if strings.HasSuffix(base, "?") || strings.HasSuffix(base, "&") {
			separator = ""
		}
	}

	address := base + separator + "thumbnail=1&url=" + url.QueryEscape(target)
	return &address
}

// isImage reports whether the type belongs to an image.
func isImage(mime string) bool {
	for _, candidate := range imageTypes {
		if strings.HasPrefix(mime, candidate) {
			return true
		}
	}
	return false
}
