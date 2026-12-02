/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package web renders the pages of the instance.
//
// The upstream backend renders the pages of the browser on the server, and it
// answers with them to the callers that ask for a page of the web. The port
// renders them the same way, because the browser of the upstream frontend
// expects a document that carries the settings of the instance and the object
// of the page in it.
//
// The package holds the templates of the pages and the routes that serve
// them.
//
// Source: packages/backend/src/server/web/ClientServerService.ts,
// packages/backend/src/server/web/HtmlTemplateService.ts
package web

import (
	"bytes"
	"encoding/json"
	"strings"
)

// The escapes of the JSON that goes into a document.
//
// The rules are the ones of the upstream misc/json-stringify-html-safe: the
// JSON goes into a script of the document, so the characters that would end
// the script or the line early have to be written as an escape of the JSON.
//
// The upstream implementation escapes the ampersand, the greater than sign,
// the less than sign and the two line separators, and nothing else. The port
// escapes the same four. The backslash and the quote of the JSON are not
// escaped, because they are the escapes of the JSON itself, and escaping them
// again would change the text that the browser reads.
//
// Source: packages/backend/src/misc/json-stringify-html-safe.ts
var jsonEscapes = strings.NewReplacer(
	`&`, `\u0026`,
	`>`, `\u003e`,
	`<`, `\u003c`,
	"\u2028", `\u2028`,
	"\u2029", `\u2029`,
)

// htmlSafeJSON writes the given value as JSON that is safe to put into a
// script of a document.
//
// The rules are the ones of the upstream misc/json-stringify-html-safe.
//
// Source: packages/backend/src/misc/json-stringify-html-safe.ts
func htmlSafeJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return jsonEscapes.Replace(string(raw)), nil
}

// jsonString writes the given value as JSON that is safe to put into a script
// of a document, without the escapes of the HTML.
//
// The upstream implementation puts JSON.stringify into a script of the
// document, and the result of JSON.stringify of a string is quoted. The
// browser reads the script as JavaScript, so the string of the JSON has to
// stay a JavaScript string.
//
// Source: packages/backend/src/server/web/views/base.tsx
func jsonString(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}

	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		return "", err
	}
	return out.String(), nil
}
