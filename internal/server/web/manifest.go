/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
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
	// Name is the name that the build names the entry point with.
	Name string `json:"name"`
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
// the chunk named entry that is an entry point, the style sheets of it and of
// the chunks that it loads are the style sheets of the document, and the
// chunks that it loads are the ones that the document preloads before the
// entry point, except the translations.
//
// Source: packages/backend/src/server/web/HtmlTemplateService.ts
func collectViteAssetFiles(manifest []manifestEntry) (entry string, css []string, preloads []string) {
	files := &ViteFiles{CSS: []string{}, ModulePreloads: []string{}}

	chunks := map[string]viteChunk{}
	var entryKey string
	for _, item := range manifest {
		chunks[item.Key] = item.Chunk
		if entryKey == "" && item.Chunk.IsEntry && item.Chunk.Name == "entry" {
			entryKey = item.Key
		}
	}
	if entryKey == "" {
		return "", files.CSS, files.ModulePreloads
	}

	entryChunk := chunks[entryKey]
	files.EntryJS = entryChunk.File

	styles := map[string]bool{}
	for _, file := range entryChunk.CSS {
		styles[file] = true
	}
	preloaded := map[string]bool{}

	var collect func(chunk viteChunk)
	collect = func(chunk viteChunk) {
		for _, id := range chunk.Imports {
			imported, ok := chunks[id]
			if !ok || id == entryKey {
				continue
			}
			// Vite の manifest 生成後に LocaleInliner が翻訳を埋め込むため、辞書全体は先読みしない
			if imported.Name == "i18n" || preloaded[imported.File] {
				continue
			}
			preloaded[imported.File] = true
			files.ModulePreloads = append(files.ModulePreloads, imported.File)
			for _, file := range imported.CSS {
				styles[file] = true
			}
			collect(imported)
		}
	}
	collect(entryChunk)

	// The order of the style sheets of the document matters, and the upstream
	// backend adds the style sheets of the entry point first and the style
	// sheets of the chunks that it loads after them.
	ordered := make([]string, 0, len(styles))
	seen := map[string]bool{}
	addStyles := func(chunk viteChunk) {
		for _, file := range chunk.CSS {
			if styles[file] && !seen[file] {
				seen[file] = true
				ordered = append(ordered, file)
			}
		}
	}
	addStyles(entryChunk)
	walked := map[string]bool{}
	var walk func(chunk viteChunk)
	walk = func(chunk viteChunk) {
		for _, id := range chunk.Imports {
			imported, ok := chunks[id]
			if !ok || id == entryKey || imported.Name == "i18n" || imported.File == "" || walked[imported.File] {
				continue
			}
			walked[imported.File] = true
			addStyles(imported)
			walk(imported)
		}
	}
	walk(entryChunk)

	files.CSS = ordered

	return files.EntryJS, files.CSS, files.ModulePreloads
}
