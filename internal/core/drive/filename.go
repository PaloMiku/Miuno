/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"regexp"
	"strings"
)

// extPattern matches the extension of a file name.
//
// The rules are the ones of the upstream correct-filename, which looks for a
// dot and the letters that follow it at the end of the name.
var extPattern = regexp.MustCompile(`\.[0-9a-zA-Z]+$`)

// skippedExts are the extensions the name of a file is not changed for.
//
// The rules are the ones of the upstream correct-filename: a file that looks
// like an archive keeps its name, because the kind of the contents is often
// wrong for it.
var skippedExts = map[string]bool{
	".gz":  true,
	".tar": true,
	".tgz": true,
	".bz2": true,
	".xz":  true,
	".zip": true,
	".7z":  true,
}

// CorrectFilename gives a file the extension of its kind.
//
// The rules are the ones of the upstream correct-filename: a name that holds
// no extension gets one, a name whose extension does not match the kind of the
// contents keeps its extension and gets the right one as well, and the name of
// an archive is left alone.
//
// An empty extension means that the kind of the contents is not known, and the
// name of a file that holds no extension gets the extension of an unknown kind,
// while the name of a file that holds one is left alone.
func CorrectFilename(filename, ext string) string {
	dotExt := ".unknown"
	unknown := ext == ""
	if !unknown {
		if ext[0] == '.' {
			dotExt = ext
		} else {
			dotExt = "." + ext
		}
	}

	match := extPattern.FindString(filename)
	if match == "" {
		// The name of the file holds no extension, so it gets one.
		return filename + dotExt
	}

	if unknown {
		// The kind of the contents is not known, and the name says more
		// about the file than the port does: it is left alone, the way the
		// upstream `ext === null` branch leaves it.
		return filename
	}

	filenameExt := strings.ToLower(match)

	switch {
	case filenameExt == dotExt:
		return filename
	case dotExt == ".jpg" && filenameExt == ".jpeg":
		return filename
	case dotExt == ".tif" && filenameExt == ".tiff":
		return filename
	case dotExt == ".exe" && filenameExt == ".dll":
		return filename
	case skippedExts[dotExt]:
		// The name of an archive is left alone.
		return filename
	}

	// The name holds an extension that does not match the kind of the
	// contents, so the right one is added to it.
	return filename + dotExt
}
