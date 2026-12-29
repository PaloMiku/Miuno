/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package filetype tells the kind of the contents of a file.
//
// Detection is delegated to the mimetype library. The kinds that the drive
// treats specially are kept as the port expects them: the documents of the XML,
// including the SVG, are reported as application/xml so that the caller can
// validate them with IsSVG.
package filetype

import (
	"bytes"
	"io"
	"mime"
	"strings"

	"github.com/gabriel-vasile/mimetype"
)

// umdMagic is the signature of a text UMD e-book.
var umdMagic = []byte{0x89, 0x9b, 0x9a, 0xde}

// Kind is the kind of the contents of a file.
type Kind struct {
	// Mime is the name of the kind of the contents.
	Mime string
	// Ext is the extension of a file of that kind, or an empty string when the
	// kind of the contents has no extension.
	Ext string
}

// Detect returns the kind of the contents of a file.
//
// The head holds the beginning of the file. The archive and the size are kept
// for the callers of the previous implementation; detection reads the head.
func Detect(head []byte, _ io.ReaderAt, _ int64) (Kind, bool) {
	if len(head) == 0 {
		return Kind{}, false
	}
	if bytes.HasPrefix(head, umdMagic) {
		return Kind{Mime: "application/x-umd", Ext: "umd"}, true
	}

	found := mimetype.Detect(head)
	mimeType, _, err := mime.ParseMediaType(found.String())
	if err != nil || mimeType == "" || mimeType == "application/octet-stream" || mimeType == "text/plain" {
		return Kind{}, false
	}

	switch mimeType {
	case "application/xml", "text/xml", "image/svg+xml":
		return Kind{Mime: "application/xml", Ext: "xml"}, true
	}

	return Kind{Mime: found.String(), Ext: strings.TrimPrefix(found.Extension(), ".")}, true
}
