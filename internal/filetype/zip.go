/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package filetype

import (
	"archive/zip"
	"io"
	"strings"
)

// The number of the bytes of the head of the archive of the zip that the port
// reads.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the head of the text of the archive only when
// it is short enough.
const maximumZipTextEntrySize = 4096

// detectZip tells the kind of the contents of a file of the archive of the
// zip, which may be a kind of its own, the way the library of the kinds of
// the files of the upstream backend tells it by the names of the members of
// the archive.
//
// The rules are the ones of that library: the archive of the office of the
// word and of the tables and of the slides is told by the directories of the
// members of it, the archive of the books of the electronic is told by the
// member that names the kind of it, and the archive of the java and of the
// android is told by the members of the manifest of them.
func (d *detector) detectZip() (Kind, bool) {
	if d.archive == nil {
		return kind("application/zip", "zip"), true
	}

	reader, err := zip.NewReader(d.archive, d.size)
	if err != nil {
		return kind("application/zip", "zip"), true
	}

	var hasDocument, hasMasterSlide, hasTables bool

	for _, member := range reader.File {
		name := member.Name

		switch {
		case name == "Index/Document.iwa":
			hasDocument = true
		case strings.HasPrefix(name, "Index/MasterSlide"):
			hasMasterSlide = true
		case strings.HasPrefix(name, "Index/Tables/"):
			hasTables = true
		}

		// The library of the kinds of the files of the upstream backend stops
		// at the member that tells the kind of the archive.
		if hasDocument && (hasMasterSlide || hasTables) {
			break
		}

		switch name {
		case "META-INF/mozilla.rsa":
			return kind("application/x-xpinstall", "xpi"), true
		case "META-INF/MANIFEST.MF":
			return kind("application/java-archive", "jar"), true
		case "mimetype":
			text, ok := readZipText(member)
			if !ok {
				break
			}
			if found, ok := kindOfMimeType(text); ok {
				return found, true
			}
			return kind("application/zip", "zip"), true
		case "[Content_Types].xml":
			text, ok := readZipText(member)
			if !ok {
				break
			}
			if found, ok := kindOfContentTypes(text); ok {
				return found, true
			}
		}

		if isDexFile(name) {
			return kind("application/vnd.android.package-archive", "apk"), true
		}
	}

	// The library of the kinds of the files of the upstream backend looks at
	// the directories of the members of the archive only when the archive
	// breaks before it reaches the member that names the kind of it, and the
	// port does not look for the members of an archive that it cannot read.
	if hasDocument {
		if hasMasterSlide {
			return kind("application/vnd.apple.keynote", "key"), true
		}
		if hasTables {
			return kind("application/vnd.apple.numbers", "numbers"), true
		}
	}

	return kind("application/zip", "zip"), true
}

// readZipText reads the text of a member of the archive of the zip.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the member only when it is short enough.
func readZipText(member *zip.File) (string, bool) {
	if member.UncompressedSize64 > maximumZipTextEntrySize {
		return "", false
	}

	file, err := member.Open()
	if err != nil {
		return "", false
	}
	defer file.Close()

	text, err := io.ReadAll(io.LimitReader(file, maximumZipTextEntrySize))
	if err != nil {
		return "", false
	}

	return string(text), true
}

// kindOfMimeType tells the kind of the contents of an archive of the zip by
// the name of the kind of it that the member of it names.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which names the kinds it knows.
func kindOfMimeType(mimeType string) (Kind, bool) {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "application/epub+zip":
		return kind("application/epub+zip", "epub"), true
	case "application/vnd.oasis.opendocument.text":
		return kind("application/vnd.oasis.opendocument.text", "odt"), true
	case "application/vnd.oasis.opendocument.text-template":
		return kind("application/vnd.oasis.opendocument.text-template", "ott"), true
	case "application/vnd.oasis.opendocument.spreadsheet":
		return kind("application/vnd.oasis.opendocument.spreadsheet", "ods"), true
	case "application/vnd.oasis.opendocument.spreadsheet-template":
		return kind("application/vnd.oasis.opendocument.spreadsheet-template", "ots"), true
	case "application/vnd.oasis.opendocument.presentation":
		return kind("application/vnd.oasis.opendocument.presentation", "odp"), true
	case "application/vnd.oasis.opendocument.presentation-template":
		return kind("application/vnd.oasis.opendocument.presentation-template", "otp"), true
	case "application/vnd.oasis.opendocument.graphics":
		return kind("application/vnd.oasis.opendocument.graphics", "odg"), true
	case "application/vnd.oasis.opendocument.graphics-template":
		return kind("application/vnd.oasis.opendocument.graphics-template", "otg"), true
	case "application/vnd.openxmlformats-officedocument.presentationml.slideshow":
		return kind("application/vnd.openxmlformats-officedocument.presentationml.slideshow", "ppsx"), true
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return kind("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "xlsx"), true
	case "application/vnd.ms-excel.sheet.macroenabled":
		return kind("application/vnd.ms-excel.sheet.macroenabled.12", "xlsm"), true
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.template":
		return kind("application/vnd.openxmlformats-officedocument.spreadsheetml.template", "xltx"), true
	case "application/vnd.ms-excel.template.macroenabled":
		return kind("application/vnd.ms-excel.template.macroenabled.12", "xltm"), true
	case "application/vnd.ms-powerpoint.slideshow.macroenabled":
		return kind("application/vnd.ms-powerpoint.slideshow.macroenabled.12", "ppsm"), true
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return kind("application/vnd.openxmlformats-officedocument.wordprocessingml.document", "docx"), true
	case "application/vnd.ms-word.document.macroenabled":
		return kind("application/vnd.ms-word.document.macroenabled.12", "docm"), true
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.template":
		return kind("application/vnd.openxmlformats-officedocument.wordprocessingml.template", "dotx"), true
	case "application/vnd.ms-word.template.macroenabledtemplate":
		return kind("application/vnd.ms-word.template.macroenabled.12", "dotm"), true
	case "application/vnd.openxmlformats-officedocument.presentationml.template":
		return kind("application/vnd.openxmlformats-officedocument.presentationml.template", "potx"), true
	case "application/vnd.ms-powerpoint.template.macroenabled":
		return kind("application/vnd.ms-powerpoint.template.macroenabled.12", "potm"), true
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return kind("application/vnd.openxmlformats-officedocument.presentationml.presentation", "pptx"), true
	case "application/vnd.ms-powerpoint.presentation.macroenabled":
		return kind("application/vnd.ms-powerpoint.presentation.macroenabled.12", "pptm"), true
	case "application/vnd.ms-visio.drawing":
		return kind("application/vnd.visio", "vsdx"), true
	case "application/vnd.ms-package.3dmanufacturing-3dmodel+xml":
		return kind("model/3mf", "3mf"), true
	}

	return kind("", ""), false
}

// kindOfContentTypes tells the kind of the contents of an archive of the zip
// by the kinds of the documents that the member of the types of it names.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks for the end of the name of the kind of the
// document of the first part of it, and which takes the name of the kind from
// the text that lies before it.
func kindOfContentTypes(text string) (Kind, bool) {
	end := strings.Index(text, ".main+xml\"")
	if end < 0 {
		mime := "application/vnd.ms-package.3dmanufacturing-3dmodel+xml"
		if strings.Contains(text, "ContentType=\""+mime+"\"") {
			return kindOfMimeType(mime)
		}
		return kind("", ""), false
	}

	truncated := text[:end]
	quote := strings.LastIndex(truncated, "\"")

	return kindOfMimeType(truncated[quote+1:])
}

// isDexFile reports whether the name of a member of an archive of the zip is
// the name of a file of the code of the android.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks for the name of the code with the digits
// behind it.
func isDexFile(name string) bool {
	if !strings.HasSuffix(name, ".dex") {
		return false
	}

	base := strings.TrimSuffix(name, ".dex")
	if base == "classes" {
		return true
	}

	for _, character := range base[len("classes"):] {
		if character < '0' || character > '9' {
			return false
		}
	}

	return strings.HasPrefix(base, "classes")
}
