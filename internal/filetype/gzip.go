/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

import (
	"compress/gzip"
	"io"
)

// The number of the bytes of the contents of the archive of the gzip that the
// port reads to tell the kind of them.
const maximumGzipProbeSize = 4096

// detectGzip tells the kind of the contents of a file of the archive of the
// gzip.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which opens the archive and looks at the kind of the
// contents of it, and which names the archive of the tar of the gzip with
// the name of both of them.
func (d *detector) detectGzip() (Kind, bool) {
	if d.archive != nil && d.size > 0 {
		reader, err := gzip.NewReader(io.NewSectionReader(d.archive, 0, d.size))
		if err == nil {
			defer reader.Close()

			contents := make([]byte, maximumGzipProbeSize)
			read, _ := io.ReadFull(reader, contents)
			if read > 0 {
				if isTar(contents[:read]) {
					return kind("application/gzip", "tar.gz"), true
				}
			}
		}
	}

	return kind("application/gzip", "gz"), true
}
