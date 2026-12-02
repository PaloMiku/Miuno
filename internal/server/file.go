/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// serveFile answers with the contents of a file of the drive.
//
// The rules are the ones of the upstream FileServerDriveHandler: the key is
// looked up in the drive, and the file is answered with its kind, its name
// and a cache that lives as long as the file.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request) {
	// The upstream backend keeps the browser from running the scripts of the
	// files of the drive, for a file of the drive may be a drawing of the
	// vector.
	w.Header().Set("Content-Security-Policy", fileServerContentSecurityPolicy)

	if s.deps == nil || s.deps.Pool == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	key := r.PathValue("key")
	if key == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	service := s.deps.Drives

	object, err := service.FindObject(r.Context(), key)
	if err != nil {
		s.logger.Error("look up the file of the request", "key", key, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// The upstream backend answers with a picture that holds nothing when
	// there is no such file, and lets the client keep it for a day.
	var file *sqlc.DriveFile
	if object != nil {
		file = &object.File
	}

	role, ok := roleOfFile(file, key)
	if !ok {
		w.Header().Set("Cache-Control", "max-age=86400")
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// The upstream backend answers with nothing when the file lives outside
	// of the instance, for the instance keeps no contents of it.
	if !file.StoredInternal {
		w.Header().Set("Cache-Control", "max-age=86400")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	contents, info, err := service.OpenObject(r.Context(), object, key)
	if err != nil {
		s.logger.Error("open the file of the request", "key", key, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer contents.Close()
	size := info.Size

	// The kind of the file itself is the kind it was uploaded with. The kind of
	// the thumbnail and of the copy for the public preview is the kind of the
	// picture they hold.
	mime := file.Type
	name := file.Name
	switch role {
	case roleThumbnail:
		mime = derivativeContentType(info.ContentType, contents)
		name = renamedFile(file.Name, "-thumb", mime)
	case roleWebpublic:
		mime = derivativeContentType(info.ContentType, contents)
		if file.WebpublicType != nil && *file.WebpublicType != "" {
			mime = *file.WebpublicType
		}
		name = renamedFile(file.Name, "-web", mime)
	}

	w.Header().Set("Content-Type", safeContentType(mime))
	w.Header().Set("Cache-Control", "max-age=31536000, immutable")
	w.Header().Set("Content-Disposition", contentDisposition(name))
	w.Header().Set("Accept-Ranges", "bytes")

	// The upstream backend answers a part of the file when the client asks
	// for one.
	if source, seekable := contents.(io.ReaderAt); seekable {
		if start, end, ok := parseRange(r.Header.Get("Range"), size); ok {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			if _, err := io.Copy(w, io.NewSectionReader(source, start, end-start+1)); err != nil {
				s.logger.Error("write the file of the request", "key", key, "error", err)
			}
			return
		}

	}
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	if _, err := io.Copy(w, contents); err != nil {
		s.logger.Error("write the file of the request", "key", key, "error", err)
	}
}

// serveFilePath sends a request for a file of the drive with a path after the
// key of it to the address of the file itself.
//
// The rules are the ones of the upstream FileServerService, which answers
// with a redirect to the file, because the key of a file is all that names
// it.
func (s *Server) serveFilePath(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if key == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	http.Redirect(w, r, s.instanceURL()+"/files/"+key, http.StatusMovedPermanently)
}

// instanceURL returns the address of the instance.
//
// The upstream backend writes the address of the instance without the slash at
// the end of it.
func (s *Server) instanceURL() string {
	if s.cfg == nil {
		return ""
	}
	return strings.TrimSuffix(s.cfg.URL, "/")
}

// The roles of the pictures of a file.
//
// The rules are the ones of the upstream FileServerFileResolver, which tells
// the file itself, its thumbnail and the copy of it for the public preview
// apart by their keys.
const (
	roleOriginal  = "original"
	roleThumbnail = "thumbnail"
	roleWebpublic = "webpublic"
)

// roleOfFile tells which picture of a file the key points at.
//
// The rules are the ones of the upstream FileServerFileResolver: the key of
// the file, the key of its thumbnail and the key of the copy of it for the
// public preview all point at the file.
func roleOfFile(file *sqlc.DriveFile, key string) (string, bool) {
	if file == nil {
		return "", false
	}
	if file.AccessKey != nil && *file.AccessKey == key {
		return roleOriginal, true
	}
	if file.ThumbnailAccessKey != nil && *file.ThumbnailAccessKey == key {
		return roleThumbnail, true
	}
	if file.WebpublicAccessKey != nil && *file.WebpublicAccessKey == key {
		return roleWebpublic, true
	}
	return "", false
}

// renamedFile names the file of a thumbnail or of a copy for the public
// preview.
//
// The rules are the ones of the upstream FileServerDriveHandler, which adds a
// suffix to the name of the file and the extension of the picture to it.
func renamedFile(name, suffix, mime string) string {
	base := name
	if index := strings.LastIndex(base, "."); index > 0 {
		base = base[:index]
	}
	return base + suffix + extensionOf(mime)
}

// extensionOf returns the extension of a picture.
//
// The rules are the ones of the upstream misc/extension, which names the
// pictures the way the browser does.
func extensionOf(mime string) string {
	switch mime {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/avif":
		return ".avif"
	case "image/svg+xml":
		return ".svg"
	}
	return ".unknown"
}

// parseRange reads the range of the file the client asks for.
//
// The rules are the ones of the upstream FileServerUtils.createRangeStream.
func parseRange(header string, size int64) (int64, int64, bool) {
	if header == "" || size <= 0 {
		return 0, 0, false
	}

	value := strings.TrimSpace(strings.TrimPrefix(header, "bytes="))
	if value == "" || strings.Contains(value, ",") {
		return 0, 0, false
	}

	parts := strings.SplitN(value, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}

	start, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false
	}

	end := size - 1
	if parts[1] != "" {
		end, err = strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil {
			return 0, 0, false
		}
	}
	if end > size-1 {
		end = size - 1
	}
	if end < start {
		return 0, 0, false
	}

	return start, end, true
}

// derivativeContentType returns the kind of a thumbnail or a public preview.
//
// An object storage reports the kind with the object itself. The internal
// storage does not read it for an original, because the Drive row names it;
// a derivative has no recorded kind, so the first bytes of the file decide.
func derivativeContentType(recorded string, contents io.ReadCloser) string {
	if recorded != "" {
		return recorded
	}
	source, ok := contents.(io.ReaderAt)
	if !ok {
		return ""
	}
	var head [512]byte
	n, err := source.ReadAt(head[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return ""
	}
	return http.DetectContentType(head[:n])
}

// safeContentType returns the kind of a file the browser may show.
//
// The rules are the ones of the upstream FileServerUtils.getSafeContentType:
// a kind that the browser may not show becomes a stream of bytes.
//
// A picture of the PNG that moves is answered as a picture of the PNG: the
// browser shows the first frame of it, and the kind it reads is a kind that
// the sniffing of the browser never turns into a page.
func safeContentType(mime string) string {
	if mime == "image/apng" {
		return "image/png"
	}

	switch mime {
	case "image/png", "image/gif", "image/jpeg", "image/webp", "image/avif",
		"image/apng", "image/bmp", "image/tiff", "image/x-icon", "image/svg+xml",
		"application/pdf", "text/plain", "application/json", "video/mp4",
		"video/webm", "audio/mpeg", "audio/ogg", "audio/wav":
		return mime
	default:
		return "application/octet-stream"
	}
}

// contentDisposition renders the header that names the file.
//
// The rules are the ones of the upstream misc/content-disposition.
func contentDisposition(name string) string {
	name = strings.ReplaceAll(name, `"`, "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	return `inline; filename="` + name + `"`
}
