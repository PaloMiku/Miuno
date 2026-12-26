/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package assets serves the static files of the instance.
//
// The upstream backend serves five trees of static files, each under a prefix
// of its own:
//
//	/static-assets/  the files the backend carries with it
//	/client-assets/  the files the frontend carries with it
//	/vite/           the build of the frontend
//	/embed_vite/     the build of the embedded frontend
//	/assets/         the build of the frontend that the service worker reads
//
// It serves two more trees of pictures of emoji under prefixes of their own,
// and three files that lie outside of a tree.
//
// The port keeps the prefixes, because the frontend of the upstream backend
// asks for them by name and the port does not change the names that are a
// contract.
package assets

import (
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// The caches of the answers of the static files.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which gives the trees of the static files a cache of seven days, the build
// of the frontend a cache of thirty days that never changes, the pictures of
// the emoji a cache of thirty days and the script of the embedding a cache of
// one day.
const (
	// TreeMaxAge is the cache of the trees of the static files.
	TreeMaxAge = 7 * 24 * 60 * 60

	// BuildMaxAge is the cache of the build of the frontend.
	BuildMaxAge = 30 * 24 * 60 * 60

	// EmojiMaxAge is the cache of the pictures of the emoji.
	EmojiMaxAge = 30 * 24 * 60 * 60

	// EmbedScriptMaxAge is the cache of the script of the embedding.
	EmbedScriptMaxAge = 24 * 60 * 60
)

// The header that keeps the browser from framing the answers of the static
// files.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which refuses every answer of it to be put into a frame.
const frameOptions = "DENY"

// The header that keeps the browser from running anything of the answers of
// the pictures of the emoji.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which allows only the style of them.
const emojiContentSecurityPolicy = "default-src 'none'; style-src 'unsafe-inline'"

// The name of the file that a tree answers with when the caller asks for the
// tree itself.
//
// The rules are the ones of the @fastify/send of the upstream backend, which
// answers a directory with the file of it that is named index.html.
const indexName = "index.html"

// Tree is a tree of static files under a prefix of its own.
//
// The rules are the ones of the @fastify/static of the upstream backend: the
// files of the tree are answered with the cache that the upstream backend
// gives them, a path that leaves the tree is refused, and a file that is not
// there is answered with the not found of the upstream backend.
type Tree struct {
	// Prefix is the text that the path of the request begins with.
	Prefix string

	// FS holds the files of the tree.
	FS fs.FS

	// MaxAge is the number of the seconds that the client may keep the file.
	MaxAge int

	// Immutable tells the client that the file never changes under the same
	// address.
	//
	// The upstream backend sets it on the trees whose files carry a hash of
	// their contents in their name.
	Immutable bool
}

// Options are the settings of the trees of the static files.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which reads the trees of the static files out of the directories of the
// build of the instance.
type Options struct {
	// Backend holds the files that the backend carries with it.
	//
	// The upstream backend reads them out of the directory of the assets of
	// its own package. The port carries them inside of itself, because the
	// files of the backend belong to the backend.
	Backend fs.FS

	// ClientDir holds the files that the frontend carries with it.
	ClientDir string

	// ViteDir holds the build of the frontend.
	ViteDir string

	// EmbedViteDir holds the build of the embedded frontend.
	EmbedViteDir string

	// DistDir holds the build of the frontend that the service worker reads.
	DistDir string
}

// New returns the trees of the static files of the instance.
//
// The trees whose directory is not there are left out, and the caller is told
// which ones they are. The upstream backend warns about a tree of the static
// files that is not there and serves the rest of them, because a backend
// without the build of the frontend still serves the API.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func New(opts Options) ([]Tree, error) {
	trees := []Tree{
		{Prefix: "/static-assets/", FS: opts.Backend, MaxAge: TreeMaxAge},
		{Prefix: "/client-assets/", FS: Directory(opts.ClientDir), MaxAge: TreeMaxAge},
		{Prefix: "/vite/", FS: Directory(opts.ViteDir), MaxAge: BuildMaxAge, Immutable: true},
		{Prefix: "/embed_vite/", FS: Directory(opts.EmbedViteDir), MaxAge: BuildMaxAge, Immutable: true},
		{Prefix: "/assets/", FS: Directory(opts.DistDir), MaxAge: TreeMaxAge},
	}

	present := make([]Tree, 0, len(trees))
	var missing []string
	for _, tree := range trees {
		if tree.FS == nil {
			missing = append(missing, tree.Prefix)
			continue
		}
		present = append(present, tree)
	}

	if len(missing) > 0 {
		return present, &MissingError{Trees: missing}
	}
	return present, nil
}

// Directory returns the files of a directory.
//
// It answers with nothing when the directory is not there, because the
// upstream backend serves the trees of the static files that are there and
// warns about the ones that are not.
func Directory(dir string) fs.FS {
	if dir == "" {
		return nil
	}

	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil
	}
	return os.DirFS(dir)
}

// MissingError names the trees of the static files that are not there.
type MissingError struct {
	// Trees holds the prefixes of the trees that are not there.
	Trees []string
}

// Error answers with the description of the failure.
func (e *MissingError) Error() string {
	return "assets: the trees " + strings.Join(e.Trees, ", ") + " are not there"
}

// Handler serves the files of the tree.
//
// The rules are the ones of the @fastify/static and of the @fastify/send of
// the upstream backend: the name of the file is the part of the path that
// follows the prefix of the tree, a name that leaves the tree is refused with
// the forbidden of the upstream backend, and a file that is not there is
// answered with the not found of the upstream backend.
//
// The tree is served outside of the router of the framework of the port,
// because the framework of the port makes the path of a request clean before
// it hands it over, and the upstream backend refuses a path that is not in
// its canonical form rather than sending the client to another address.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (t Tree) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The upstream backend serves the trees of the static files with the
		// methods of reading only.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		name, ok := strings.CutPrefix(r.URL.Path, t.Prefix)
		if !ok {
			http.NotFound(w, r)
			return
		}

		// The caller asked for the tree itself, and the upstream backend
		// answers with the file of it that is named index.html.
		if name == "" {
			name = indexName
		}

		// A name that walks out of the tree is refused with the forbidden of
		// the upstream backend, and so is one that is not in its canonical
		// form, so that the address of a file is one address only.
		if !canonical(name) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		file, info, err := open(t.FS, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()

		w.Header().Set("Content-Type", contentTypeOf(name))
		w.Header().Set("Cache-Control", t.cacheControl())
		w.Header().Set("ETag", etagOf(info))
		w.Header().Set("X-Frame-Options", frameOptions)

		serve(w, r, file, info)
	})
}

// cacheControl returns the header of the cache of the answers of the tree.
//
// The rules are the ones of the @fastify/send of the upstream backend, which
// writes the age of the cache and marks the files that carry a hash of their
// contents in their name as never changing.
func (t Tree) cacheControl() string {
	cache := "public, max-age=" + strconv.Itoa(t.MaxAge)
	if t.Immutable {
		cache += ", immutable"
	}
	return cache
}

// canonical reports whether the name of a file of a tree is a name that may
// be served.
//
// The rules are the ones of the @fastify/static of the upstream backend,
// which refuses a name that walks out of the tree and a name that is not in
// its canonical form.
func canonical(name string) bool {
	// The name of a file of a tree is a relative path of the tree, so it may
	// not hold a separator of another system, and it may not be empty.
	if name == "" || strings.Contains(name, `\`) {
		return false
	}

	// A name that is not in its canonical form is refused, so that the
	// address of a file is one address only.
	return fs.ValidPath(name)
}

// Emoji is a tree of the pictures of the emoji of the instance.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which refuses a name that is not the name of a picture of the tree, and
// which keeps the browser from running anything of them but the style.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
type Emoji struct {
	// Prefix is the text that the path of the request begins with.
	Prefix string

	// FS holds the pictures of the tree.
	FS fs.FS

	// Suffix is the end of the name of a picture of the tree.
	Suffix string
}

// emojiName is the name of a picture of a tree of emoji.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which accepts a name that holds only the signs of a code point and the
// separators of the name.
var emojiName = regexp.MustCompile(`^[0-9a-f-]+$`)

// Handler serves the pictures of the tree.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func (e Emoji) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		name, ok := strings.CutPrefix(r.URL.Path, e.Prefix)
		if !ok {
			http.NotFound(w, r)
			return
		}

		// The upstream backend refuses a name that is not the name of a
		// picture of the tree, and it answers with the not found of it.
		base, ok := strings.CutSuffix(name, e.Suffix)
		if !ok || !emojiName.MatchString(base) {
			http.NotFound(w, r)
			return
		}

		file, info, err := open(e.FS, base+e.Suffix)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()

		w.Header().Set("Content-Type", contentTypeOf(base+e.Suffix))
		w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(EmojiMaxAge))
		w.Header().Set("Content-Security-Policy", emojiContentSecurityPolicy)
		w.Header().Set("ETag", etagOf(info))
		w.Header().Set("X-Frame-Options", frameOptions)

		serve(w, r, file, info)
	})
}

// File serves a single file of a tree.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which serves a file that lies outside of a tree under a path of its own, and
// which answers a call that is not a call of reading with the not found of it.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func File(tree fs.FS, name string, maxAge int) http.Handler {
	return fileHandler(tree, name, "public, max-age="+strconv.Itoa(maxAge))
}

// RevalidatedFile serves a single file of a tree that the browser has to check
// with the instance before it uses the copy of it.
//
// The name of the file of such a tree does not change when the file does, so a
// cache that answers without asking the instance would keep the browser on a
// file that the instance no longer serves.
func RevalidatedFile(tree fs.FS, name string) http.Handler {
	return fileHandler(tree, name, "no-cache")
}

// fileHandler serves a single file of a tree with the given cache.
func fileHandler(tree fs.FS, name, cacheControl string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		file, info, err := open(tree, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()

		w.Header().Set("Content-Type", contentTypeOf(name))
		w.Header().Set("Cache-Control", cacheControl)
		w.Header().Set("ETag", etagOf(info))
		w.Header().Set("X-Frame-Options", frameOptions)

		serve(w, r, file, info)
	})
}

// open opens a file of a tree and tells what is known about it.
func open(tree fs.FS, name string) (fs.File, fs.FileInfo, error) {
	if tree == nil {
		return nil, nil, fs.ErrNotExist
	}

	file, err := tree.Open(name)
	if err != nil {
		return nil, nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}

	// A directory is not a file, and the upstream backend answers a directory
	// with the not found of it.
	if info.IsDir() {
		_ = file.Close()
		return nil, nil, fs.ErrNotExist
	}

	return file, info, nil
}

// serve writes a file of a tree into the answer of the request.
//
// The rules are the ones of the @fastify/send of the upstream backend, which
// answers with the kind of the contents of the file, with the time of its last
// change, with a sign that names it, and which lets the client ask for a part
// of it.
func serve(w http.ResponseWriter, r *http.Request, file fs.File, info fs.FileInfo) {
	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		http.NotFound(w, r)
		return
	}

	if compressible(info.Name()) {
		w.Header().Add("Vary", "Accept-Encoding")
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
			r.Header.Get("Range") == "" &&
			acceptsGzip(r.Header.Get("Accept-Encoding")) &&
			info.Size() >= compressMinSize {
			gw := &gzipResponseWriter{ResponseWriter: w}
			if r.Method == http.MethodGet {
				writer := gzipPool.Get().(*gzip.Writer)
				writer.Reset(w)
				gw.writer = writer
				defer func() {
					_ = writer.Close()
					gzipPool.Put(writer)
				}()
			}
			http.ServeContent(gw, r, info.Name(), info.ModTime(), seeker)
			return
		}
	}

	http.ServeContent(w, r, info.Name(), info.ModTime(), seeker)
}

// compressMinSize is the smallest file that is worth compressing.
const compressMinSize = 1024

// compressible reports whether the kind of the contents of a file is one that
// gzip makes smaller.
func compressible(name string) bool {
	kind, ok := contentTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		return false
	}
	return textKind(kind) || kind == "image/svg+xml" || kind == "application/manifest+json"
}

// gzipPool holds the writers of the compressed static files.
var gzipPool = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// gzipResponseWriter writes a compressed answer and drops the length of the
// uncompressed file, which would no longer match the body.
type gzipResponseWriter struct {
	http.ResponseWriter
	writer *gzip.Writer
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	// A not modified answer carries no body and must not carry a coding.
	if code != http.StatusNotModified {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Del("Content-Length")
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	return w.writer.Write(p)
}

// acceptsGzip reports whether the client accepts a gzip answer.
func acceptsGzip(header string) bool {
	wildcard := false
	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(item, ";")
		coding := strings.ToLower(strings.TrimSpace(parts[0]))
		q := 1.0
		for _, param := range parts[1:] {
			param = strings.TrimSpace(param)
			if value, ok := strings.CutPrefix(param, "q="); ok {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					q = parsed
				}
			}
		}
		switch coding {
		case "gzip":
			return q > 0
		case "*":
			wildcard = q > 0
		}
	}
	return wildcard
}

// etagOf returns the sign that names a file of a tree.
//
// The rules are the ones of the @fastify/send of the upstream backend, which
// names a file by the size of it and by the time of its last change.
func etagOf(info fs.FileInfo) string {
	return "W/\"" +
		strconv.FormatInt(info.Size(), 16) + "-" +
		strconv.FormatInt(info.ModTime().UnixMilli(), 16) + "\""
}

// The kinds of the contents of the files of the trees.
//
// The rules are the ones of the mime of the @fastify/send of the upstream
// backend, which names the kind of the contents of a file by the end of its
// name. The table is written out, because the kind of the contents of a file
// is a part of the contract of the instance and may not change with the
// machine that serves it.
//
// The kinds are the ones of the mime 3.0.0 of the upstream backend.
var contentTypes = map[string]string{
	".avif":        "image/avif",
	".css":         "text/css",
	".gif":         "image/gif",
	".htm":         "text/html",
	".html":        "text/html",
	".ico":         "image/vnd.microsoft.icon",
	".jpeg":        "image/jpeg",
	".jpg":         "image/jpeg",
	".js":          "application/javascript",
	".json":        "application/json",
	".map":         "application/json",
	".mjs":         "application/javascript",
	".mp3":         "audio/mpeg",
	".mp4":         "video/mp4",
	".ogg":         "audio/ogg",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".ttf":         "font/ttf",
	".txt":         "text/plain",
	".wasm":        "application/wasm",
	".webm":        "video/webm",
	".webmanifest": "application/manifest+json",
	".webp":        "image/webp",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".xml":         "text/xml",
	".yaml":        "text/yaml",
	".yml":         "text/yaml",
}

// contentTypeOf returns the kind of the contents of a file of a tree.
//
// The rules are the ones of the @fastify/send of the upstream backend, which
// names the kind of the contents of the file by the end of its name, and
// which adds the sign of the text of the file when the kind of it is one that
// holds text.
func contentTypeOf(name string) string {
	kind, ok := contentTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		return "application/octet-stream"
	}

	if textKind(kind) {
		return kind + "; charset=utf-8"
	}
	return kind
}

// textKind reports whether the kind of the contents of a file holds text.
//
// The rules are the ones of the @fastify/send of the upstream backend, which
// adds the sign of the text to the kinds that hold it.
func textKind(kind string) bool {
	return strings.HasPrefix(kind, "text/") ||
		strings.HasPrefix(kind, "application/json") ||
		strings.HasPrefix(kind, "application/javascript")
}
