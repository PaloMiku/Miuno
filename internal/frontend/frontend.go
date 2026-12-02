/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package frontend tells whether the instance has the frontend of it, and
// reads the files of the build of the frontend that the instance needs.
//
// The frontend of the instance lives in a repository of its own, and the
// build of it is copied into the directory that the setting `frontend.dir`
// names. The instance serves the build of the frontend out of that
// directory, and the browser of the user asks for it by name.
//
// The upstream backend reads the build of the frontend out of the directory
// of the build of the instance, and it reads the manifest of the build at the
// start up to know the files of the build. The port reads the same manifest
// out of the same directory, because the manifest of the build is what names
// the files of the build.
//
// Source: packages/backend/src/config.ts,
// packages/backend/src/server/web/HtmlTemplateService.ts
package frontend

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The names of the files of the build of the frontend.
//
// The upstream backend reads the manifest of the build of the frontend to
// know the files of the build, and it reads the bootloader of it to put it
// into the page that it renders.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
const (
	// manifestName is the name of the manifest of the build.
	manifestName = "manifest.json"

	// bootloaderName is the name of the bootloader of the build.
	bootloaderName = "loader/boot.js"

	// bootloaderStyleName is the name of the style of the bootloader.
	bootloaderStyleName = "loader/style.css"
)

// The trees of the build of the frontend.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which serves the build of the frontend under the path /vite, the build of
// the embedded frontend under the path /embed_vite, the build that the
// service worker reads under the path /assets and the service worker itself
// under the path /sw.js.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
const (
	// ViteDir is the name of the directory of the build of the frontend.
	ViteDir = "vite"

	// EmbedViteDir is the name of the directory of the build of the embedded
	// frontend.
	EmbedViteDir = "embed_vite"

	// DistDir is the name of the directory of the build that the service
	// worker reads.
	DistDir = "dist"

	// ServiceWorkerDir is the name of the directory of the build of the
	// service worker.
	ServiceWorkerDir = "sw"

	// ClientDir is the name of the directory of the files that the frontend
	// carries with it.
	ClientDir = "client"
)

// The trees of the pictures of the emoji.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which serves the pictures of the emoji of Fluent under the path
// /fluent-emoji and the pictures of the emoji of Twemoji under the path
// /twemoji.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
const (
	// FluentEmojiDir is the name of the directory of the pictures of the
	// emoji of Fluent.
	FluentEmojiDir = "fluent-emoji"

	// TwemojiDir is the name of the directory of the pictures of the emoji of
	// Twemoji.
	TwemojiDir = "twemoji"
)

// Status says what the instance has of the frontend.
type Status struct {
	// Dir is the directory that holds the build of the frontend.
	Dir string

	// Trees holds the trees of the build of the frontend that are not there.
	Trees []string

	// Emoji holds the trees of the pictures of the emoji that are not there.
	Emoji []string

	// Manifest says whether the manifest of the build of the frontend is
	// there.
	//
	// The upstream backend tells the build of the frontend from the manifest
	// of it, and it proxies the build to the server of the development when
	// the manifest is not there.
	Manifest bool

	// EmbedManifest says whether the manifest of the build of the embedded
	// frontend is there.
	EmbedManifest bool
}

// OK reports whether the instance has the frontend of it.
//
// The instance needs the build of the frontend to answer the page that the
// browser of the user asks for, and it needs the pictures of the emoji to
// answer the emoji of the notes.
func (s Status) OK() bool {
	return len(s.Trees) == 0 && len(s.Emoji) == 0
}

// Describe tells what the instance lacks, in a text that a human reads.
func (s Status) Describe() string {
	if s.OK() {
		return "the frontend of the instance is there"
	}

	missing := "the trees of the static files " + join(s.Trees) + " are not there"
	if len(s.Emoji) > 0 {
		missing += ", the trees of the pictures of the emoji " + join(s.Emoji) + " are not there"
	}
	return missing
}

// join puts the names of the trees of the frontend into one text.
func join(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	default:
		out := names[0]
		for _, name := range names[1:] {
			out += ", " + name
		}
		return out
	}
}

// Files are the files of the build of the frontend that the instance reads.
//
// The rules are the ones of the HtmlTemplateService of the upstream backend,
// which collects the files that the page of the instance loads when it
// starts.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
type Files struct {
	// EntryJS is the file that starts the client of the frontend.
	EntryJS string

	// CSS holds the files of the style of the client of the frontend.
	CSS []string

	// ModulePreloads holds the files that the browser of the user loads
	// before the client of the frontend starts.
	ModulePreloads []string

	// BootloaderJS is the bootloader of the frontend.
	BootloaderJS string

	// BootloaderCSS is the style of the bootloader of the frontend.
	BootloaderCSS string
}

// Assets holds what the instance knows of the frontend of it.
type Assets struct {
	// Status says what the instance has of the frontend.
	Status Status

	// Files holds the files of the build of the frontend.
	Files Files
}

// Prepare reads the files of the build of the frontend.
//
// The manifest of the build and the bootloader of it are read once, because
// the upstream backend reads them once at the start up and keeps them
// (packages/backend/src/server/web/HtmlTemplateService.ts).
//
// The instance runs without the frontend of it, because a backend without the
// build of the frontend still serves the API, and the upstream backend
// serves the API in the same way when the build of the frontend is not there.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func Prepare(dir, emojiDir string) Assets {
	assets := Assets{Status: Check(dir, emojiDir)}

	if !assets.Status.Manifest {
		return assets
	}

	manifest, err := ReadManifest(dir)
	if err != nil {
		return assets
	}

	assets.Files = Files{
		BootloaderJS:  readFile(filepath.Join(dir, ViteDir, bootloaderName)),
		BootloaderCSS: readFile(filepath.Join(dir, ViteDir, bootloaderStyleName)),
	}

	entry, css, preloads := manifest.collect()
	assets.Files.EntryJS = entry
	assets.Files.CSS = css
	assets.Files.ModulePreloads = preloads

	return assets
}

// chunk is one chunk of the build of the frontend.
type chunk struct {
	// file is the name of the file of the chunk.
	file string

	// css holds the names of the files of the style of the chunk.
	css []string

	// imports holds the names of the chunks that the chunk imports.
	imports []string

	// entry tells whether the chunk starts the client of the frontend.
	entry bool
}

// Manifest is the manifest of the build of the frontend.
//
// The manifest is a table of the chunks of the build, and the name of every
// chunk is the name of it.
//
// The order of the chunks is kept, because the upstream backend takes the
// first chunk of the manifest that is an entry of the build, and the manifest
// of the build holds more than one entry.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
type Manifest struct {
	// order holds the names of the chunks in the order of the manifest.
	order []string

	// chunks holds the chunks of the build by their names.
	chunks map[string]chunk
}

// ReadManifest reads the manifest of the build of the frontend.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func ReadManifest(dir string) (*Manifest, error) {
	file, err := os.Open(filepath.Join(dir, ViteDir, manifestName))
	if err != nil {
		return nil, fmt.Errorf("frontend: read the manifest of the build of the frontend: %w", err)
	}
	defer file.Close()

	manifest, err := decodeManifest(file)
	if err != nil {
		return nil, fmt.Errorf("frontend: parse the manifest of the build of the frontend: %w", err)
	}

	return manifest, nil
}

// decodeManifest reads the manifest of the build of the frontend.
//
// The manifest is read by hand, because the order of the chunks of it
// decides which chunk of the build starts the client of the frontend, and a
// table of Go loses that order.
func decodeManifest(reader io.Reader) (*Manifest, error) {
	decoder := json.NewDecoder(reader)

	// The manifest is a table of the chunks, so the reader is asked for the
	// opening brace of it.
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("the manifest of the build of the frontend is not a table")
	}

	manifest := &Manifest{chunks: map[string]chunk{}}

	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("the manifest of the build of the frontend holds a name that is not a name")
		}

		var raw struct {
			File    string   `json:"file"`
			CSS     []string `json:"css"`
			Imports []string `json:"imports"`
			IsEntry bool     `json:"isEntry"`
		}
		if err := decoder.Decode(&raw); err != nil {
			return nil, err
		}

		manifest.order = append(manifest.order, name)
		manifest.chunks[name] = chunk{
			file:    raw.File,
			css:     raw.CSS,
			imports: raw.Imports,
			entry:   raw.IsEntry,
		}
	}

	return manifest, nil
}

// collect gathers the files that the page of the instance loads when it
// starts.
//
// The rules are the ones of the HtmlTemplateService of the upstream backend:
// the file that starts the client of the frontend is the file of the first
// chunk of the manifest that is an entry of the build, the files of the style
// are the files of the style of that chunk and of the chunks it imports, and
// the files that the browser of the user loads before the client starts are
// the files of the chunks that the entry imports directly.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func (m *Manifest) collect() (entry string, css []string, preloads []string) {
	var entryChunk *chunk
	for _, name := range m.order {
		c := m.chunks[name]
		if c.entry {
			found := c
			entryChunk = &found
			break
		}
	}
	if entryChunk == nil {
		return "", nil, nil
	}

	entry = entryChunk.file

	// The order of the files of the style is the order in which they are
	// found, and the upstream backend keeps them in a set that keeps that
	// order.
	seen := map[string]bool{}
	styles := map[string]bool{}
	styleOrder := []string{}

	addStyle := func(name string) {
		if styles[name] {
			return
		}
		styles[name] = true
		styleOrder = append(styleOrder, name)
	}

	for _, name := range entryChunk.css {
		addStyle(name)
	}

	// The chunks that the entry imports are loaded by the browser of the
	// user before the client of the frontend starts, so their names are
	// gathered here.
	//
	// The upstream backend collects them once, and it names the ones that the
	// entry imports directly. The parameter says whether the walk is at the
	// first level or below it, and the name of upstream is the opposite of
	// it, so the name here is the one of upstream.
	var walk func(names []string, recursive bool)
	walk = func(names []string, recursive bool) {
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true

			imported, ok := m.chunks[name]
			if !ok {
				// The upstream backend stops the walk of the imports when a
				// chunk of the manifest is not there, because the manifest
				// names the chunks that the build has and a chunk that is
				// not there is a chunk that the build lost.
				return
			}

			for _, style := range imported.css {
				addStyle(style)
			}

			if !recursive && imported.file != "" {
				preloads = append(preloads, imported.file)
			}

			walk(imported.imports, true)
		}
	}
	walk(entryChunk.imports, false)

	return entry, styleOrder, preloads
}

// Check tells what the instance has of the frontend.
//
// The trees of the build of the frontend are looked for in the directory that
// the setting `frontend.dir` names, and the pictures of the emoji are looked
// for in the directory that the setting `frontend.emojiDir` names.
//
// The rules are the ones of the ClientServerService of the upstream backend,
// which serves the trees of the static files that are there and warns about
// the ones that are not, because a backend without the build of the frontend
// still serves the API.
//
// Source: packages/backend/src/server/web/ClientServerService.ts
func Check(dir, emojiDir string) Status {
	status := Status{Dir: dir}

	for _, tree := range []string{
		ViteDir,
		EmbedViteDir,
		DistDir,
		ServiceWorkerDir,
		ClientDir,
	} {
		if !isDir(filepath.Join(dir, tree)) {
			status.Trees = append(status.Trees, tree)
		}
	}

	// The manifest of the build of the frontend is what tells the build of the
	// frontend from a directory that holds nothing, and the upstream backend
	// reads it to know the files of the build.
	//
	// Source: packages/backend/src/config.ts
	status.Manifest = isFile(filepath.Join(dir, ViteDir, manifestName))
	status.EmbedManifest = isFile(filepath.Join(dir, EmbedViteDir, manifestName))

	// The pictures of the emoji are read out of the directory of the assets
	// of the emoji, and the upstream backend keeps them in the package of the
	// emoji. The port reads them out of the directory that the operator
	// names, and it serves no emoji when the operator names none.
	if emojiDir != "" {
		for _, tree := range []string{FluentEmojiDir, TwemojiDir} {
			if !isDir(filepath.Join(emojiDir, tree)) {
				status.Emoji = append(status.Emoji, tree)
			}
		}
	} else {
		status.Emoji = []string{FluentEmojiDir, TwemojiDir}
	}

	return status
}

// readFile reads a file of the build of the frontend.
//
// It answers with nothing when the file is not there, because the upstream
// backend reads the files of the build of the frontend with a catch that
// leaves the file out when it cannot be read.
func readFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}

// isDir tells whether the path names a directory that is there.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// isFile tells whether the path names a file that is there.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
