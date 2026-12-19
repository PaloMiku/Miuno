/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/proxy"
)

// The header that holds the rules of the contents of the answers of the proxy
// and of the files of the drive.
//
// The rules are the ones of the FileServerService of the upstream backend,
// which keeps the browser from running the scripts of the answers.
const fileServerContentSecurityPolicy = "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'"

// The caches of the answers of the proxy.
//
// The rules are the ones of the FileServerProxyHandler and of the
// FileServerService of the upstream backend.
const (
	// proxyCache is the cache of a picture that was answered.
	proxyCache = "max-age=31536000, immutable"
	// proxyErrorCache is the cache of the failure of a picture.
	proxyErrorCache = "max-age=300"
	// proxyMissingCache is the cache of a picture that is not there.
	proxyMissingCache = "max-age=86400"
)

// errPictureUnavailable is the failure of a file of the drive that is not
// there.
//
// The rules are the ones of the unavailable of the FileServerFileResolver of
// the upstream backend.
var errPictureUnavailable = errors.New("server: the picture is not there")

// serveProxy answers the picture of the outside.
//
// The rules are the ones of the FileServerProxyHandler of the upstream backend:
// the address of the picture is named in the query of the call or in the path
// of it, the agent of the caller must be there and must not be the agent of
// the upstream backend, and the picture is made smaller when the caller asks
// for it.
func (s *Server) serveProxy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", fileServerContentSecurityPolicy)

	query := r.URL.Query()

	addresses, named := query["url"]
	if named && len(addresses) != 1 {
		// The upstream backend refuses a call that names the address of the
		// picture more than once, for the query of the call holds a list of
		// addresses then. The answer holds no body and no cache, for the
		// upstream backend answers it right away.
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	path := r.PathValue("path")

	address := "https://" + path
	if named {
		address = addresses[0]
	}

	// The upstream backend sends the calls of the proxy of the media to the
	// proxy of the outside, unless the caller needs the picture itself.
	if s.cfg.ExternalMediaProxyEnabled() {
		if _, mustOrigin := query["origin"]; !mustOrigin {
			s.redirectToExternalProxy(w, r, path, query)
			return
		}
	}

	// The upstream backend refuses a call of a client that names no agent, and
	// it refuses the call of another proxy of the upstream backend, for the
	// proxies to keep each other away.
	agent := r.Header.Get("User-Agent")
	if agent == "" {
		s.failProxy(w, query, http.StatusBadRequest)
		return
	}
	if strings.Contains(strings.ToLower(agent), "misskey/") {
		s.failProxy(w, query, http.StatusForbidden)
		return
	}

	file, missing, err := s.pictureOfProxy(r.Context(), address)
	if err != nil {
		if errors.Is(err, errPictureUnavailable) {
			// The upstream backend answers with nothing at all when the file of
			// the drive is not there.
			w.Header().Set("Cache-Control", proxyMissingCache)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.logger.Warn("failed to read the picture of the request", "url", address, "error", err)
		s.failProxy(w, query, statusOfProxy(err))
		return
	}
	if missing {
		// The upstream backend answers with the picture of the assets of the
		// instance when the file of the drive is not there.
		w.Header().Set("Content-Type", proxy.DummyMime)
		w.Header().Set("Cache-Control", proxyMissingCache)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(proxy.Dummy())
		return
	}

	result, err := proxy.Convert(file, proxyQueryOf(query))
	if err != nil {
		s.logger.Warn("failed to make the picture of the request", "url", address, "error", err)
		s.failProxy(w, query, statusOfProxy(err))
		return
	}

	w.Header().Set("Content-Type", result.Mime)
	w.Header().Set("Cache-Control", proxyCache)
	w.Header().Set("Content-Disposition", contentDisposition(drive.CorrectFilename(file.Name, result.Ext)))

	size := int64(len(result.Data))

	// The upstream backend answers a part of the picture when the client asks
	// for one.
	if result.Raw {
		if start, end, ok := parseRange(r.Header.Get("Range"), size); ok {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
			w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(result.Data[start : end+1])
			return
		}
	}

	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result.Data)
}

// failProxy answers the failure of a picture.
//
// The rules are the ones of the errorHandler of the FileServerService of the
// upstream backend: the failure of the client keeps its status, any other
// failure is the failure of the instance, and a caller that asks for a picture
// in place of the failure gets the picture of the assets of the instance.
func (s *Server) failProxy(w http.ResponseWriter, query url.Values, status int) {
	w.Header().Set("Cache-Control", proxyErrorCache)

	if _, fallback := query["fallback"]; fallback {
		// The upstream backend answers with the picture of the assets of the
		// instance, and the status of the answer is the status of the picture.
		w.Header().Set("Content-Type", proxy.DummyMime)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(proxy.Dummy())
		return
	}

	w.WriteHeader(status)
}

// redirectToExternalProxy sends the call to the proxy of the outside.
//
// The rules are the ones of the redirectToExternalProxy of the
// FileServerProxyHandler of the upstream backend: the address of the proxy of
// the outside holds the path of the call and the query of it, and the answer
// keeps the call for three days.
func (s *Server) redirectToExternalProxy(w http.ResponseWriter, r *http.Request, path string, query url.Values) {
	target, err := url.Parse(strings.TrimSuffix(s.cfg.MediaProxy, "/") + "/" + path)
	if err != nil {
		s.failProxy(w, query, http.StatusInternalServerError)
		return
	}

	values := target.Query()
	for key, list := range query {
		for _, value := range list {
			values.Add(key, value)
		}
	}
	target.RawQuery = values.Encode()

	w.Header().Set("Cache-Control", "public, max-age=259200")
	http.Redirect(w, r, target.String(), http.StatusMovedPermanently)
}

// pictureOfProxy reads the picture of an address.
//
// The rules are the ones of the getStreamAndTypeFromUrl of the
// FileServerProxyHandler of the upstream backend: an address that names a file
// of the drive is read out of the drive, and any other address is read out of
// the server of the web.
//
// The second answer tells that the file of the drive is not there.
func (s *Server) pictureOfProxy(ctx context.Context, address string) (*proxy.File, bool, error) {
	key, ofDrive, err := s.driveKeyOf(address)
	if err != nil {
		return nil, false, err
	}
	if ofDrive {
		return s.pictureOfDrive(ctx, key)
	}

	file, err := s.proxy.Fetch(ctx, address)
	if err != nil {
		return nil, false, err
	}
	return file, false, nil
}

// driveKeyOf tells the key of the file of the drive that an address names.
//
// The rules are the ones of the getStreamAndTypeFromUrl of the
// FileServerProxyHandler of the upstream backend: an address of the files of
// the instance names the file of the drive by its key.
func (s *Server) driveKeyOf(address string) (string, bool, error) {
	prefix := strings.TrimSuffix(s.cfg.URL, "/") + "/files/"
	if !strings.HasPrefix(address, prefix) {
		return "", false, nil
	}

	key, _, _ := strings.Cut(strings.TrimPrefix(address, prefix), "/")
	if key == "" {
		return "", false, &proxy.StatusError{
			StatusCode: http.StatusBadRequest,
			Message:    "Invalid File Key",
		}
	}

	return key, true, nil
}

// pictureOfDrive reads the picture of a file of the drive.
//
// The rules are the ones of the resolveFileByAccessKey of the
// FileServerFileResolver of the upstream backend: a file that is a link is
// read out of the server of the web, and a file that is not there is told
// apart from a file that may not be read.
func (s *Server) pictureOfDrive(ctx context.Context, key string) (*proxy.File, bool, error) {
	if s.deps == nil || s.deps.Pool == nil {
		return nil, false, errors.New("server: the drive of the instance is not there")
	}

	service := s.deps.Drives

	object, err := service.FindObject(ctx, key)
	if err != nil {
		return nil, false, err
	}
	if object == nil {
		return nil, true, nil
	}
	file := &object.File

	role, ok := roleOfFile(file, key)
	if !ok {
		return nil, true, nil
	}

	if file.IsLink {
		if file.URL == "" || file.StoredInternal {
			// The upstream backend answers with nothing at all when the file of
			// the drive is not there.
			return nil, false, errPictureUnavailable
		}

		read, err := s.proxy.Fetch(ctx, file.URL)
		if err != nil {
			return nil, false, err
		}
		read.Name = file.Name
		return read, false, nil
	}

	if !file.StoredInternal {
		return nil, false, errPictureUnavailable
	}
	reader, _, err := service.OpenObject(ctx, object, key)
	if err != nil {
		return nil, false, err
	}
	defer reader.Close()
	limit := s.maxFileSize()
	contents, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(contents)) > limit {
		return nil, false, proxy.ErrTooLarge
	}

	mime, ext := "", ""
	if role == roleOriginal {
		// The kind of the file itself is the kind it was uploaded with.
		mime = proxy.FixMime(file.Type)
	} else {
		// The kind of the thumbnail and of the copy for the public preview is
		// the kind of the picture they hold.
		mime, ext = proxy.DetectType(contents)
	}

	return &proxy.File{
		Name: file.Name,
		Mime: mime,
		Ext:  ext,
		Data: contents,
	}, false, nil
}

// proxyQueryOf tells what the caller of the proxy asks for.
//
// The rules are the ones of the query of the FileServerProxyHandler of the
// upstream backend, which reads the fields of it by their names.
func proxyQueryOf(query url.Values) proxy.Query {
	return proxy.Query{
		Emoji:   hasField(query, "emoji"),
		Avatar:  hasField(query, "avatar"),
		Static:  hasField(query, "static"),
		Preview: hasField(query, "preview"),
		Badge:   hasField(query, "badge"),
	}
}

// hasField tells whether the query of a call holds the field.
//
// The rules are the ones of the upstream backend, which looks for the name of
// the field in the query of the call and not for its value.
func hasField(query url.Values, name string) bool {
	_, ok := query[name]
	return ok
}

// statusOfProxy tells the status of the failure of a picture.
//
// The rules are the ones of the errorHandler of the FileServerService of the
// upstream backend: the failure of the client keeps its status, and any other
// failure is the failure of the instance.
func statusOfProxy(err error) int {
	var failure *proxy.StatusError
	if errors.As(err, &failure) && failure.IsClientError() {
		return failure.StatusCode
	}
	return http.StatusInternalServerError
}
