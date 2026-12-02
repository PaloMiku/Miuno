/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"sort"
)

// ErrNotAnObject is returned when the manifest of the build of the frontend
// is not an object.
var ErrNotAnObject = errors.New("web: the manifest of the build of the frontend is not an object")

// manifestEntry is one chunk of the manifest of the build of the frontend.
//
// The rules are the ones of the manifest that the build of the frontend
// writes.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
type manifestEntry struct {
	// Key is the name of the chunk.
	Key string
	// Chunk holds the files of the chunk.
	Chunk viteChunk
}

// viteChunk is one chunk of the manifest of the build of the frontend.
//
// The rules are the ones of the manifest that the build of the frontend
// writes.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
type viteChunk struct {
	// File is the name of the file of the chunk.
	File string `json:"file"`
	// CSS holds the names of the files of the style of the chunk.
	CSS []string `json:"css"`
	// Imports holds the names of the chunks that the chunk imports.
	Imports []string `json:"imports"`
	// IsEntry tells whether the chunk starts the client of the frontend.
	IsEntry bool `json:"isEntry"`
}

// parseManifest reads the manifest of the build of the frontend and keeps the
// order of its chunks.
//
// The order matters, because the upstream backend takes the first chunk that
// is an entry point, and the manifest of the build of the frontend holds the
// entry point of the client and the entry point of the translations. A parser
// that loses the order would hand the translations to the browser.
//
// The upstream backend reads the manifest with JSON.parse, and the order of
// the keys of an object of the JSON is the order that they are written in.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func parseManifest(raw []byte) ([]manifestEntry, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))

	// The token that opens the manifest is the beginning of the object.
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, ErrNotAnObject
	}

	var entries []manifestEntry
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, ErrNotAnObject
		}

		var chunk viteChunk
		if err := decoder.Decode(&chunk); err != nil {
			return nil, err
		}

		entries = append(entries, manifestEntry{Key: key, Chunk: chunk})
	}

	return entries, nil
}

// readManifest reads the manifest of the build of the frontend at the given
// path.
//
// The upstream backend reads the manifest of the build of the frontend, and
// it carries on without it when it is not there.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func readManifest(path string) ([]manifestEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseManifest(raw)
}

// collectViteAssetFiles collects the files that the document has to load.
//
// The rules are the ones of the upstream
// HtmlTemplateService.collectViteAssetFiles: the entry point of the build is
// the file that the document loads, the style sheets of it and of the chunks
// that it loads are the style sheets of the document, and the chunks that it
// loads directly are the ones that the document loads before the entry point.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func collectViteAssetFiles(manifest []manifestEntry) (entry string, css []string, preloads []string) {
	files := &ViteFiles{CSS: []string{}, ModulePreloads: []string{}}

	// The upstream backend takes the first chunk of the manifest that is an
	// entry point, and the order of the chunks of the manifest is the order
	// that the build of the frontend wrote them in.
	var entryChunk *viteChunk
	for i := range manifest {
		if manifest[i].Chunk.IsEntry {
			chunk := manifest[i].Chunk
			entryChunk = &chunk
			break
		}
	}
	if entryChunk == nil {
		return "", files.CSS, files.ModulePreloads
	}

	files.EntryJS = entryChunk.File

	chunks := map[string]viteChunk{}
	for _, item := range manifest {
		chunks[item.Key] = item.Chunk
	}

	seen := map[string]bool{}
	styles := map[string]bool{}
	for _, file := range entryChunk.CSS {
		styles[file] = true
	}

	var collect func(imports []string, recursive bool)
	collect = func(imports []string, recursive bool) {
		for _, id := range imports {
			if seen[id] {
				continue
			}
			seen[id] = true

			imported, ok := chunks[id]
			if !ok {
				return
			}

			for _, file := range imported.CSS {
				styles[file] = true
			}

			if len(imported.Imports) > 0 {
				collect(imported.Imports, true)
			}

			if !recursive {
				files.ModulePreloads = append(files.ModulePreloads, imported.File)
			}
		}
	}
	collect(entryChunk.Imports, false)

	// The order of the style sheets of the document matters, and the upstream
	// backend adds the style sheets of the entry point first and the style
	// sheets of the chunks that it loads after them.
	files.CSS = append(files.CSS, orderCSS(chunks, *entryChunk, styles)...)

	return files.EntryJS, files.CSS, files.ModulePreloads
}

// orderCSS sorts the style sheets of the document into the order that the
// entry point of the build names them in.
//
// The upstream backend adds the style sheets of the entry point first and the
// style sheets of the chunks that it loads after them, and the order of the
// chunks is the order of the imports of the entry point.
func orderCSS(chunks map[string]viteChunk, entry viteChunk, styles map[string]bool) []string {
	ordered := make([]string, 0, len(styles))
	seen := map[string]bool{}

	var add = func(chunk viteChunk) {
		for _, file := range chunk.CSS {
			if styles[file] && !seen[file] {
				seen[file] = true
				ordered = append(ordered, file)
			}
		}
	}

	add(entry)

	var walk func(imports []string)
	walk = func(imports []string) {
		for _, id := range imports {
			imported, ok := chunks[id]
			if !ok {
				continue
			}
			add(imported)
			walk(imported.Imports)
		}
	}
	walk(entry.Imports)

	// The style sheets that no chunk names come last, so that no style
	// sheet is lost.
	for _, file := range sortedKeys(styles) {
		if !seen[file] {
			seen[file] = true
			ordered = append(ordered, file)
		}
	}

	return ordered
}

// sortedKeys returns the keys of the given set in a stable order.
//
// The manifest of the build of the frontend is read into a table, and the
// order of the keys of a table of Go is not stable, so the keys are sorted to
// keep the document of the instance the same from one page to the next.
func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
