/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package filetype tells the kind of the contents of a file.
//
// The upstream backend tells the kind of a file of the drive with the library
// of the kinds of the files of Node, and the port tells it the same way, so
// that the files of the drive of the port are named, stored and served the
// way the files of the drive of the upstream backend are.
//
// The rules are the ones of that library: the kind of a file is told by the
// bytes at the beginning of it, and the few kinds that hide in the middle of
// the file are looked for there.
package filetype

import (
	"encoding/json"
	"io"
	"strings"
)

// Kind is the kind of the contents of a file.
type Kind struct {
	// Mime is the name of the kind of the contents, the way the library of the
	// upstream backend names it.
	Mime string
	// Ext is the extension of a file of that kind, or an empty string when the
	// kind of the contents has no extension.
	Ext string
}

// Detect returns the kind of the contents of a file.
//
// The head holds the beginning of the file. The archive holds the whole of the
// file, for the kinds that hide in the middle of it, and the size is the
// number of the bytes of the file. The archive and the size may be empty, and
// then the kinds that hide in the middle of the file are not looked for.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks at the bytes at the beginning of the file and
// at a few places in the middle of it.
func Detect(head []byte, archive io.ReaderAt, size int64) (Kind, bool) {
	d := &detector{head: head, archive: archive, size: size}
	return d.detect()
}

// detector looks at the bytes of a file.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which keeps the bytes of the file in a buffer of four
// thousand and one hundred bytes and leaves the bytes that lie past the end
// of the file at zero.
type detector struct {
	head    []byte
	archive io.ReaderAt
	size    int64
}

// check reports whether the bytes of the file at the offset begin with the
// signature.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which compares the bytes of the file with the signature
// byte by byte. The bytes that lie past the end of the file are the zeroes,
// the way the buffer of that library holds them.
func (d *detector) check(offset int, signature ...byte) bool {
	for index, byte := range signature {
		if d.byteAt(offset+index) != byte {
			return false
		}
	}
	return true
}

// checkString reports whether the bytes of the file at the offset begin with
// the text.
func (d *detector) checkString(offset int, text string) bool {
	for index := range len(text) {
		if d.byteAt(offset+index) != text[index] {
			return false
		}
	}
	return true
}

// checkMask reports whether the byte of the file at the offset, with the bits
// of the mask kept, is the value.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which keeps the bits of the mask and compares the rest
// with the value.
func (d *detector) checkMask(offset int, mask, value byte) bool {
	return d.byteAt(offset)&mask == value
}

// byteAt returns the byte of the file at the offset.
//
// The bytes that lie past the end of the file are the zeroes, the way the
// buffer of the library of the kinds of the files of the upstream backend
// holds them.
func (d *detector) byteAt(offset int) byte {
	if offset < 0 || offset >= len(d.head) {
		return 0
	}
	return d.head[offset]
}

// uintAt returns the number of the bytes of the file at the offset, read the
// way the name of the order says.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the bytes of the file with the tokens of the
// library of the tokens of Node.
func (d *detector) uintAt(offset int, size int, bigEndian bool) uint64 {
	var value uint64
	for index := range size {
		byte := d.byteAt(offset + index)
		if bigEndian {
			value = value<<8 | uint64(byte)
			continue
		}
		value |= uint64(byte) << (8 * index)
	}
	return value
}

// detect tells the kind of the contents of the file.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks at the bytes of the file with a long chain of
// signatures, from the shortest ones to the longest ones, and which looks at
// a few places in the middle of the file at the end of the chain.
func (d *detector) detect() (Kind, bool) {
	// The library of the kinds of the files of the upstream backend strips the
	// mark of the order of the bytes of the UTF-8 and looks again.
	if d.check(0, 0xef, 0xbb, 0xbf) {
		return d.detectAfter(3)
	}

	// -- 2-byte signatures --

	if d.check(0, 0x42, 0x4d) {
		return kind("image/bmp", "bmp"), true
	}

	if d.check(0, 0x0b, 0x77) {
		return kind("audio/vnd.dolby.dd-raw", "ac3"), true
	}

	if d.check(0, 0x78, 0x01) {
		return kind("application/x-apple-diskimage", "dmg"), true
	}

	if d.check(0, 0x4d, 0x5a) {
		return kind("application/x-msdownload", "exe"), true
	}

	if d.check(0, 0x25, 0x21) {
		if d.checkString(2, "PS-Adobe-") && d.checkString(14, " EPSF-") {
			return kind("application/eps", "eps"), true
		}
		return kind("application/postscript", "ps"), true
	}

	if d.check(0, 0x1f, 0xa0) || d.check(0, 0x1f, 0x9d) {
		return kind("application/x-compress", "Z"), true
	}

	if d.check(0, 0xc7, 0x71) {
		return kind("application/x-cpio", "cpio"), true
	}

	if d.check(0, 0x60, 0xea) {
		return kind("application/x-arj", "arj"), true
	}

	// -- 3-byte signatures --

	if d.check(0, 0x47, 0x49, 0x46) {
		return kind("image/gif", "gif"), true
	}

	if d.check(0, 0x49, 0x49, 0xbc) {
		return kind("image/vnd.ms-photo", "jxr"), true
	}

	if d.check(0, 0x1f, 0x8b, 0x08) {
		return d.detectGzip()
	}

	if d.check(0, 0x42, 0x5a, 0x68) {
		return kind("application/x-bzip2", "bz2"), true
	}

	if d.checkString(0, "ID3") {
		return d.detectAfterID3()
	}

	// Musepack, SV7
	if d.checkString(0, "MP+") {
		return kind("audio/x-musepack", "mpc"), true
	}

	if (d.byteAt(0) == 0x43 || d.byteAt(0) == 0x46) && d.check(1, 0x57, 0x53) {
		return kind("application/x-shockwave-flash", "swf"), true
	}

	// -- 4-byte signatures --

	if d.check(0, 0xff, 0xd8, 0xff) {
		// JPG7/SOF55, indicating a ISO/IEC 14495 / JPEG-LS file
		if d.check(3, 0xf7) {
			return kind("image/jls", "jls"), true
		}
		return kind("image/jpeg", "jpg"), true
	}

	if d.check(0, 0x4f, 0x62, 0x6a, 0x01) {
		return kind("application/avro", "avro"), true
	}

	if d.checkString(0, "FLIF") {
		return kind("image/flif", "flif"), true
	}

	if d.checkString(0, "8BPS") {
		return kind("image/vnd.adobe.photoshop", "psd"), true
	}

	// Musepack, SV8
	if d.checkString(0, "MPCK") {
		return kind("audio/x-musepack", "mpc"), true
	}

	if d.checkString(0, "FORM") {
		return kind("audio/aiff", "aif"), true
	}

	if d.checkString(0, "icns") {
		return kind("image/icns", "icns"), true
	}

	// The kinds that hide in the archives of the zip.
	if d.check(0, 0x50, 0x4b, 0x03, 0x04) {
		return d.detectZip()
	}

	if d.checkString(0, "OggS") {
		return d.detectOgg()
	}

	if d.check(0, 0x50, 0x4b) &&
		(d.byteAt(2) == 0x3 || d.byteAt(2) == 0x5 || d.byteAt(2) == 0x7) &&
		(d.byteAt(3) == 0x4 || d.byteAt(3) == 0x6 || d.byteAt(3) == 0x8) {
		return kind("application/zip", "zip"), true
	}

	if d.checkString(0, "MThd") {
		return kind("audio/midi", "mid"), true
	}

	if d.checkString(0, "wOFF") &&
		(d.check(4, 0x00, 0x01, 0x00, 0x00) || d.checkString(4, "OTTO")) {
		return kind("font/woff", "woff"), true
	}

	if d.checkString(0, "wOF2") &&
		(d.check(4, 0x00, 0x01, 0x00, 0x00) || d.checkString(4, "OTTO")) {
		return kind("font/woff2", "woff2"), true
	}

	if d.check(0, 0xd4, 0xc3, 0xb2, 0xa1) || d.check(0, 0xa1, 0xb2, 0xc3, 0xd4) {
		return kind("application/vnd.tcpdump.pcap", "pcap"), true
	}

	// Sony DSD Stream File (DSF)
	if d.checkString(0, "DSD ") {
		return kind("audio/x-dsf", "dsf"), true
	}

	if d.checkString(0, "LZIP") {
		return kind("application/lzip", "lz"), true
	}

	if d.checkString(0, "fLaC") {
		return kind("audio/flac", "flac"), true
	}

	if d.check(0, 0x42, 0x50, 0x47, 0xfb) {
		return kind("image/bpg", "bpg"), true
	}

	if d.checkString(0, "wvpk") {
		return kind("audio/wavpack", "wv"), true
	}

	if d.checkString(0, "%PDF") {
		return kind("application/pdf", "pdf"), true
	}

	if d.check(0, 0x00, 0x61, 0x73, 0x6d) {
		return kind("application/wasm", "wasm"), true
	}

	// TIFF, little-endian type
	if d.check(0, 0x49, 0x49) {
		if found, ok := d.detectTiff(false); ok {
			return found, true
		}
	}

	// TIFF, big-endian type
	if d.check(0, 0x4d, 0x4d) {
		if found, ok := d.detectTiff(true); ok {
			return found, true
		}
	}

	if d.checkString(0, "MAC ") {
		return kind("audio/ape", "ape"), true
	}

	if d.check(0, 0x1a, 0x45, 0xdf, 0xa3) {
		return d.detectEbml()
	}

	if d.checkString(0, "SQLi") {
		return kind("application/x-sqlite3", "sqlite"), true
	}

	if d.check(0, 0x4e, 0x45, 0x53, 0x1a) {
		return kind("application/x-nintendo-nes-rom", "nes"), true
	}

	if d.checkString(0, "Cr24") {
		return kind("application/x-google-chrome-extension", "crx"), true
	}

	if d.checkString(0, "MSCF") || d.checkString(0, "ISc(") {
		return kind("application/vnd.ms-cab-compressed", "cab"), true
	}

	if d.check(0, 0xed, 0xab, 0xee, 0xdb) {
		return kind("application/x-rpm", "rpm"), true
	}

	if d.check(0, 0xc5, 0xd0, 0xd3, 0xc6) {
		return kind("application/eps", "eps"), true
	}

	if d.check(0, 0x28, 0xb5, 0x2f, 0xfd) {
		return kind("application/zstd", "zst"), true
	}

	if d.check(0, 0x7f, 0x45, 0x4c, 0x46) {
		return kind("application/x-elf", "elf"), true
	}

	if d.check(0, 0x21, 0x42, 0x44, 0x4e) {
		return kind("application/vnd.ms-outlook", "pst"), true
	}

	if d.checkString(0, "PAR1") || d.checkString(0, "PARE") {
		return kind("application/vnd.apache.parquet", "parquet"), true
	}

	if d.checkString(0, "ttcf") {
		return kind("font/collection", "ttc"), true
	}

	if d.check(0, 0xfe, 0xed, 0xfa, 0xce) ||
		d.check(0, 0xfe, 0xed, 0xfa, 0xcf) ||
		d.check(0, 0xce, 0xfa, 0xed, 0xfe) ||
		d.check(0, 0xcf, 0xfa, 0xed, 0xfe) {
		return kind("application/x-mach-binary", "macho"), true
	}

	if d.check(0, 0x04, 0x22, 0x4d, 0x18) {
		return kind("application/x-lz4", "lz4"), true
	}

	if d.checkString(0, "regf") {
		return kind("application/x-ft-windows-registry-hive", "dat"), true
	}

	// SPSS Statistical Data File
	if d.checkString(0, "$FL2") || d.checkString(0, "$FL3") {
		return kind("application/x-spss-sav", "sav"), true
	}

	// -- 5-byte signatures --

	if d.check(0, 0x4f, 0x54, 0x54, 0x4f, 0x00) {
		return kind("font/otf", "otf"), true
	}

	if d.checkString(0, "#!AMR") {
		return kind("audio/amr", "amr"), true
	}

	if d.checkString(0, "{\\rtf") {
		return kind("application/rtf", "rtf"), true
	}

	if d.check(0, 0x46, 0x4c, 0x56, 0x01) {
		return kind("video/x-flv", "flv"), true
	}

	if d.checkString(0, "IMPM") {
		return kind("audio/x-it", "it"), true
	}

	if d.checkString(2, "-lh0-") || d.checkString(2, "-lh1-") ||
		d.checkString(2, "-lh2-") || d.checkString(2, "-lh3-") ||
		d.checkString(2, "-lh4-") || d.checkString(2, "-lh5-") ||
		d.checkString(2, "-lh6-") || d.checkString(2, "-lh7-") ||
		d.checkString(2, "-lzs-") || d.checkString(2, "-lz4-") ||
		d.checkString(2, "-lz5-") || d.checkString(2, "-lhd-") {
		return kind("application/x-lzh-compressed", "lzh"), true
	}

	// MPEG program stream (PS or MPEG-PS)
	if d.check(0, 0x00, 0x00, 0x01, 0xba) {
		// MPEG-PS, MPEG-1 Part 1
		if d.checkMask(4, 0xf1, 0x21) {
			return kind("video/MP1S", "mpg"), true
		}
		// MPEG-PS, MPEG-2 Part 1
		if d.checkMask(4, 0xc4, 0x44) {
			return kind("video/MP2P", "mpg"), true
		}
	}

	if d.checkString(0, "ITSF") {
		return kind("application/vnd.ms-htmlhelp", "chm"), true
	}

	if d.check(0, 0xca, 0xfe, 0xba, 0xbe) {
		// Java bytecode and Mach-O universal binaries have the same magic
		// number. The library of the kinds of the files of the upstream backend
		// tells them apart with the four bytes that follow.
		architectureCount := d.uintAt(4, 4, true)
		majorVersion := d.uintAt(6, 2, true)

		if architectureCount > 0 && architectureCount <= 30 {
			return kind("application/x-mach-binary", "macho"), true
		}
		if majorVersion > 30 {
			return kind("application/java-vm", "class"), true
		}
	}

	if d.checkString(0, ".RMF") {
		return kind("application/vnd.rn-realmedia", "rm"), true
	}

	// -- 5-byte signatures --

	if d.checkString(0, "DRACO") {
		return kind("application/x-ft-draco", "drc"), true
	}

	// -- 6-byte signatures --

	if d.check(0, 0xfd, 0x37, 0x7a, 0x58, 0x5a, 0x00) {
		return kind("application/x-xz", "xz"), true
	}

	if d.checkString(0, "<?xml ") {
		return kind("application/xml", "xml"), true
	}

	if d.check(0, 0x37, 0x7a, 0xbc, 0xaf, 0x27, 0x1c) {
		return kind("application/x-7z-compressed", "7z"), true
	}

	if d.check(0, 0x52, 0x61, 0x72, 0x21, 0x1a, 0x07) &&
		(d.byteAt(6) == 0x0 || d.byteAt(6) == 0x1) {
		return kind("application/x-rar-compressed", "rar"), true
	}

	if d.checkString(0, "solid ") {
		return kind("model/stl", "stl"), true
	}

	if d.checkString(0, "AC") {
		version := d.stringAt(2, 4)
		if isDigits(version) && version >= "1000" && version <= "1050" {
			return kind("image/vnd.dwg", "dwg"), true
		}
	}

	if d.checkString(0, "070707") {
		return kind("application/x-cpio", "cpio"), true
	}

	// -- 7-byte signatures --

	if d.checkString(0, "BLENDER") {
		return kind("application/x-blender", "blend"), true
	}

	if d.checkString(0, "!<arch>") {
		// The library of the kinds of the files of the upstream backend skips
		// the eight bytes of the head of the archive, which hold the name and
		// the line that follows it, and reads the name of the first member.
		if d.stringAt(8, 13) == "debian-binary" {
			return kind("application/x-deb", "deb"), true
		}
		return kind("application/x-unix-archive", "ar"), true
	}

	if d.checkString(0, "WEBVTT") &&
		(d.check(6, '\n') || d.check(6, '\r') || d.check(6, '\t') ||
			d.check(6, ' ') || d.check(6, 0)) {
		return kind("text/vtt", "vtt"), true
	}

	// -- 8-byte signatures --

	if d.check(0, 0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a) {
		return d.detectPng()
	}

	if d.check(0, 0x41, 0x52, 0x52, 0x4f, 0x57, 0x31, 0x00, 0x00) {
		return kind("application/vnd.apache.arrow.file", "arrow"), true
	}

	if d.check(0, 0x67, 0x6c, 0x54, 0x46, 0x02, 0x00, 0x00, 0x00) {
		return kind("model/gltf-binary", "glb"), true
	}

	// The kinds of the movies of the quick time
	if d.check(4, 0x66, 0x72, 0x65, 0x65) ||
		d.check(4, 0x6d, 0x64, 0x61, 0x74) ||
		d.check(4, 0x6d, 0x6f, 0x6f, 0x76) ||
		d.check(4, 0x77, 0x69, 0x64, 0x65) {
		return kind("video/quicktime", "mov"), true
	}

	// -- 9-byte signatures --

	if d.check(0, 0x49, 0x49, 0x52, 0x4f, 0x08, 0x00, 0x00, 0x00, 0x18) {
		return kind("image/x-olympus-orf", "orf"), true
	}

	if d.checkString(0, "gimp xcf ") {
		return kind("image/x-xcf", "xcf"), true
	}

	// The box of the kind of the files, which is not always the first one of
	// the file, but which is the first one of almost every file of the base
	// media file format.
	if d.checkString(4, "ftyp") && d.byteAt(8)&0x60 != 0x00 {
		return d.detectBrand(), true
	}

	// -- 10-byte signatures --

	if d.checkString(0, "REGEDIT4\r\n") {
		return kind("application/x-ms-regedit", "reg"), true
	}

	// -- 12-byte signatures --

	// The RIFF file format, which might be AVI, WAV, QCP, etc
	if d.check(0, 0x52, 0x49, 0x46, 0x46) {
		if d.checkString(8, "WEBP") {
			return kind("image/webp", "webp"), true
		}
		if d.check(8, 0x41, 0x56, 0x49) {
			return kind("video/vnd.avi", "avi"), true
		}
		if d.check(8, 0x57, 0x41, 0x56, 0x45) {
			return kind("audio/wav", "wav"), true
		}
		// QLCM, QCP file
		if d.check(8, 0x51, 0x4c, 0x43, 0x4d) {
			return kind("audio/qcelp", "qcp"), true
		}
	}

	if d.check(0, 0x49, 0x49, 0x55, 0x00, 0x18, 0x00, 0x00, 0x00, 0x88, 0xe7, 0x74, 0xd8) {
		return kind("image/x-panasonic-rw2", "rw2"), true
	}

	if d.check(0, 0x30, 0x26, 0xb2, 0x75, 0x8e, 0x66, 0xcf, 0x11, 0xa6, 0xd9) {
		return d.detectAsf()
	}

	if d.check(0, 0xab, 0x4b, 0x54, 0x58, 0x20, 0x31, 0x31, 0xbb, 0x0d, 0x0a, 0x1a, 0x0a) {
		return kind("image/ktx", "ktx"), true
	}

	if (d.check(0, 0x7e, 0x10, 0x04) || d.check(0, 0x7e, 0x18, 0x04)) &&
		d.check(4, 0x30, 0x4d, 0x49, 0x45) {
		return kind("application/x-mie", "mie"), true
	}

	if d.check(2, 0x27, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00) {
		return kind("application/x-esri-shape", "shp"), true
	}

	if d.check(0, 0xff, 0x4f, 0xff, 0x51) {
		return kind("image/j2c", "j2c"), true
	}

	// JPEG-2000 family
	if d.check(0, 0x00, 0x00, 0x00, 0x0c, 0x6a, 0x50, 0x20, 0x20, 0x0d, 0x0a, 0x87, 0x0a) {
		switch d.stringAt(20, 4) {
		case "jp2 ":
			return kind("image/jp2", "jp2"), true
		case "jpx ":
			return kind("image/jpx", "jpx"), true
		case "jpm ":
			return kind("image/jpm", "jpm"), true
		case "mjp2":
			return kind("image/mj2", "mj2"), true
		}
	}

	if d.check(0, 0xff, 0x0a) ||
		d.check(0, 0x00, 0x00, 0x00, 0x0c, 0x4a, 0x58, 0x4c, 0x20, 0x0d, 0x0a, 0x87, 0x0a) {
		return kind("image/jxl", "jxl"), true
	}

	if d.check(0, 0xfe, 0xff) {
		// UTF-16-BOM-BE
		if d.checkStringUTF16(2, "<?xml ", true) {
			return kind("application/xml", "xml"), true
		}
		return kind("", ""), false
	}

	if d.check(0, 0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1) {
		return kind("application/x-cfb", "cfb"), true
	}

	// The library of the kinds of the files of the upstream backend looks at
	// more of the file from here on.
	if d.check(36, 0x61, 0x63, 0x73, 0x70) {
		return kind("application/vnd.iccprofile", "icc"), true
	}

	// ACE: requires 14 bytes in the buffer
	if d.checkString(7, "**ACE") && d.checkString(12, "**") {
		return kind("application/x-ace-compressed", "ace"), true
	}

	// -- 15-byte signatures --

	if d.checkString(0, "BEGIN:") {
		if d.checkString(6, "VCARD") {
			return kind("text/vcard", "vcf"), true
		}
		if d.checkString(6, "VCALENDAR") {
			return kind("text/calendar", "ics"), true
		}
	}

	if d.checkString(0, "FUJIFILMCCD-RAW") {
		return kind("image/x-fujifilm-raf", "raf"), true
	}

	if d.checkString(0, "Extended Module:") {
		return kind("audio/x-xm", "xm"), true
	}

	if d.checkString(0, "Creative Voice File") {
		return kind("audio/x-voc", "voc"), true
	}

	if d.check(0, 0x04, 0x00, 0x00, 0x00) && len(d.head) >= 16 {
		size := d.uintAt(12, 4, false)
		if size > 12 && uint64(len(d.head)) >= size+16 {
			if isAsar(d.head[16 : 16+size]) {
				return kind("application/x-asar", "asar"), true
			}
		}
	}

	if d.check(0, 0x06, 0x0e, 0x2b, 0x34, 0x02, 0x05, 0x01, 0x01, 0x0d, 0x01, 0x02, 0x01, 0x01, 0x02) {
		return kind("application/mxf", "mxf"), true
	}

	if d.checkString(44, "SCRM") {
		return kind("audio/x-s3m", "s3m"), true
	}

	// Raw MPEG-2 transport stream (188-byte packets)
	if d.check(0, 0x47) && d.check(188, 0x47) {
		return kind("video/mp2t", "mts"), true
	}

	// The MPEG-2 transport stream of the Blu-ray has four bytes of the head
	// of the packet before each packet of a hundred and eighty eight bytes.
	if d.check(4, 0x47) && d.check(196, 0x47) {
		return kind("video/mp2t", "mts"), true
	}

	if d.check(60, 0x42, 0x4f, 0x4f, 0x4b, 0x4d, 0x4f, 0x42, 0x49) {
		return kind("application/x-mobipocket-ebook", "mobi"), true
	}

	if d.check(128, 0x44, 0x49, 0x43, 0x4d) {
		return kind("application/dicom", "dcm"), true
	}

	if d.check(0, 0x4c, 0x00, 0x00, 0x00, 0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46) {
		return kind("application/x-ms-shortcut", "lnk"), true
	}

	if d.check(0, 0x62, 0x6f, 0x6f, 0x6b, 0x00, 0x00, 0x00, 0x00, 0x6d, 0x61, 0x72, 0x6b, 0x00, 0x00, 0x00, 0x00) {
		return kind("application/x-ft-apple.alias", "alias"), true
	}

	if d.checkString(0, "Kaydara FBX Binary  ") {
		return kind("application/x-ft-fbx", "fbx"), true
	}

	if d.check(34, 0x4c, 0x50) &&
		(d.check(8, 0x00, 0x00, 0x01) || d.check(8, 0x01, 0x00, 0x02) ||
			d.check(8, 0x02, 0x00, 0x02)) {
		return kind("application/vnd.ms-fontobject", "eot"), true
	}

	if d.check(0, 0x06, 0x06, 0xed, 0xf5, 0xd8, 0x1d, 0x46, 0xe5, 0xbd, 0x31, 0xef, 0xe7, 0xfe, 0x74, 0xb7, 0x1d) {
		return kind("application/x-indesign", "indd"), true
	}

	// -- 16-byte signatures --

	// The files of the jump, in the little order of the bytes and in the big
	// one of them.
	if d.check(0, 0xff, 0xff, 0x00, 0x00, 0x07, 0x00, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00) ||
		d.check(0, 0x00, 0x00, 0xff, 0xff, 0x00, 0x00, 0x00, 0x07, 0x00, 0x00, 0x00, 0x04, 0x00, 0x01, 0x00, 0x01) {
		return kind("application/x-jmp-data", "jmp"), true
	}

	// The archives of the tar
	if isTar(d.head) {
		return kind("application/x-tar", "tar"), true
	}

	if d.check(0, 0xff, 0xfe) {
		// UTF-16-BOM-LE
		if d.checkStringUTF16(2, "<?xml ", false) {
			return kind("application/xml", "xml"), true
		}
		if d.check(2, 0xff, 0x0e) && d.checkStringUTF16(4, "SketchUp Model", false) {
			return kind("application/vnd.sketchup.skp", "skp"), true
		}
		if d.checkStringUTF16(2, "Windows Registry Editor Version 5.00\r\n", false) {
			return kind("application/x-ms-regedit", "reg"), true
		}
		return kind("", ""), false
	}

	if d.checkString(0, "-----BEGIN PGP MESSAGE-----") {
		return kind("application/pgp-encrypted", "pgp"), true
	}

	// The image of the disc of the ISO 9660, whose name lies in the sector
	// that follows the first sixteen sectors of the file.
	if found, ok := d.detectIso(); ok {
		return found, true
	}

	return d.detectImprecise()
}

// detectImprecise tells the kind of the contents of a file with the signs that
// are weak, which the library of the kinds of the files of the upstream
// backend looks for at the end of its chain, because the other signs of those
// kinds are the signs of other kinds as well.
func (d *detector) detectImprecise() (Kind, bool) {
	if d.check(0, 0x00, 0x00, 0x01, 0xba) || d.check(0, 0x00, 0x00, 0x01, 0xb3) {
		return kind("video/mpeg", "mpg"), true
	}

	if d.check(0, 0x00, 0x01, 0x00, 0x00, 0x00) {
		return kind("font/ttf", "ttf"), true
	}

	if d.check(0, 0x00, 0x00, 0x01, 0x00) {
		return kind("image/x-icon", "ico"), true
	}

	if d.check(0, 0x00, 0x00, 0x02, 0x00) {
		return kind("image/x-icon", "cur"), true
	}

	return d.scanMpeg(0)
}

// scanMpeg tells whether the file begins with the head of a frame of the MPEG
// audio, and which layer it is of.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which keeps the bits of the head of the frame and looks at
// them one by one.
func (d *detector) scanMpeg(offset int) (Kind, bool) {
	if !d.checkMask(offset, 0xff, 0xff) || !d.checkMask(offset+1, 0xe0, 0xe0) {
		return kind("", ""), false
	}

	// Both the MPEG-2 and the MPEG-4 of the ADTS are the AAC
	if d.checkMask(offset+1, 0x16, 0x10) {
		return kind("audio/aac", "aac"), true
	}

	// The head of the layer one of the MPEG-1 with the check of the sum is the
	// same as the mark of the order of the bytes of the UTF-16, so the text
	// and the sound cannot be told apart. The library of the kinds of the
	// files of the upstream backend lets that one go.
	if d.check(offset, 0xff, 0xfe) {
		return kind("", ""), false
	}

	// The version of the MPEG that is kept in reserve
	if d.checkMask(offset+1, 0x18, 0x08) {
		return kind("", ""), false
	}

	// The speed of the bits that is kept in reserve
	if d.checkMask(offset+2, 0xf0, 0xf0) {
		return kind("", ""), false
	}

	// The rate of the samples that is kept in reserve
	if d.checkMask(offset+2, 0x0c, 0x0c) {
		return kind("", ""), false
	}

	// The head of the layer three of the MPEG 1 or 2
	if d.checkMask(offset+1, 0x06, 0x02) {
		return kind("audio/mpeg", "mp3"), true
	}

	// The head of the layer two
	if d.checkMask(offset+1, 0x06, 0x04) {
		return kind("audio/mpeg", "mp2"), true
	}

	// The head of the layer one
	if d.checkMask(offset+1, 0x06, 0x06) {
		return kind("audio/mpeg", "mp1"), true
	}

	return kind("", ""), false
}

// detectAfter looks for the kind of the contents of a file whose beginning the
// library of the kinds of the files of the upstream backend has read past.
func (d *detector) detectAfter(offset int) (Kind, bool) {
	rest := &detector{head: d.head[offset:], archive: d.archive, size: d.size}
	return rest.detect()
}

// detectAfterID3 looks for the kind of the contents of a file that begins with
// the head of the tags of the ID3.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the size of the tags, skips them and looks
// again. A file whose tags run past the end of it is a song.
func (d *detector) detectAfterID3() (Kind, bool) {
	if len(d.head) < 10 {
		return kind("", ""), false
	}

	// The size of the tags of the ID3 is written in the way that keeps the
	// bits of the order of the bytes apart, the way the library of the kinds
	// of the files of the upstream backend reads it.
	size := uint32(d.byteAt(9)&0x7f) | uint32(d.byteAt(8)&0x7f)<<7 |
		uint32(d.byteAt(7)&0x7f)<<14 | uint32(d.byteAt(6)&0x7f)<<21

	// The tags of the file run past the end of it, so the file is a song.
	if 10+int(size) > len(d.head) {
		return kind("audio/mpeg", "mp3"), true
	}

	return d.detectAfter(10 + int(size))
}

// detectBrand tells the kind of the contents of a file of the base media file
// format by the name of the brand of its box of the kind.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which names every brand of its own.
func (d *detector) detectBrand() Kind {
	brand := d.stringAt(8, 4)
	brand = strings.Replace(brand, "\x00", " ", 1)
	brand = strings.TrimSpace(brand)

	switch brand {
	case "avif", "avis":
		return kind("image/avif", "avif")
	case "mif1":
		return kind("image/heif", "heic")
	case "msf1":
		return kind("image/heif-sequence", "heic")
	case "heic", "heix":
		return kind("image/heic", "heic")
	case "hevc", "hevx":
		return kind("image/heic-sequence", "heic")
	case "qt":
		return kind("video/quicktime", "mov")
	case "M4V", "M4VH", "M4VP":
		return kind("video/x-m4v", "m4v")
	case "M4P":
		return kind("video/mp4", "m4p")
	case "M4B":
		return kind("audio/mp4", "m4b")
	case "M4A":
		return kind("audio/x-m4a", "m4a")
	case "F4V":
		return kind("video/mp4", "f4v")
	case "F4P":
		return kind("video/mp4", "f4p")
	case "F4A":
		return kind("audio/mp4", "f4a")
	case "F4B":
		return kind("audio/mp4", "f4b")
	case "crx":
		return kind("image/x-canon-cr3", "cr3")
	}

	if strings.HasPrefix(brand, "3g") {
		if strings.HasPrefix(brand, "3g2") {
			return kind("video/3gpp2", "3g2")
		}
		return kind("video/3gpp", "3gp")
	}

	return kind("video/mp4", "mp4")
}

// detectOgg tells the kind of the contents of a file of the container of the
// Ogg by the name of the codec of its first page.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks at the seven bytes that follow the head of
// the page.
func (d *detector) detectOgg() (Kind, bool) {
	switch {
	case d.check(28, 0x4f, 0x70, 0x75, 0x73, 0x48, 0x65, 0x61, 0x64):
		return kind("audio/ogg; codecs=opus", "opus"), true
	case d.check(28, 0x80, 0x74, 0x68, 0x65, 0x6f, 0x72, 0x61):
		return kind("video/ogg", "ogv"), true
	case d.check(28, 0x01, 0x76, 0x69, 0x64, 0x65, 0x6f, 0x00):
		return kind("video/ogg", "ogm"), true
	case d.check(28, 0x7f, 0x46, 0x4c, 0x41, 0x43):
		return kind("audio/ogg", "oga"), true
	case d.check(28, 0x53, 0x70, 0x65, 0x65, 0x78, 0x20, 0x20):
		return kind("audio/ogg", "spx"), true
	case d.check(28, 0x01, 0x76, 0x6f, 0x72, 0x62, 0x69, 0x73):
		return kind("audio/ogg", "ogg"), true
	}

	return kind("application/ogg", "ogx"), true
}

// detectIso tells the kind of the contents of a file of the image of the disc
// of the ISO 9660.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which looks at the name of the standard in the sector that
// follows the first sixteen sectors of the file.
func (d *detector) detectIso() (Kind, bool) {
	const offset = 32769
	const length = 5

	if d.archive == nil || d.size < offset+length {
		return kind("", ""), false
	}

	identifier := make([]byte, length)
	if _, err := d.archive.ReadAt(identifier, offset); err != nil {
		return kind("", ""), false
	}

	if string(identifier) != "CD001" {
		return kind("", ""), false
	}

	return kind("application/x-iso9660-image", "iso"), true
}

// stringAt returns the text of the bytes of the file at the offset.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the bytes of the file in the order of the
// latin letters, and which keeps the zeroes of the bytes that lie past the
// end of the file.
func (d *detector) stringAt(offset int, length int) string {
	bytes := make([]byte, length)
	for index := range length {
		bytes[index] = d.byteAt(offset + index)
	}
	return string(bytes)
}

// checkStringUTF16 reports whether the bytes of the file at the offset begin
// with the text, written in the way of the UTF-16.
func (d *detector) checkStringUTF16(offset int, text string, bigEndian bool) bool {
	for index := range len(text) {
		low := text[index]
		high := byte(uint16(text[index]) >> 8)

		if bigEndian {
			if d.byteAt(offset+index*2) != high || d.byteAt(offset+index*2+1) != low {
				return false
			}
			continue
		}

		if d.byteAt(offset+index*2) != low || d.byteAt(offset+index*2+1) != high {
			return false
		}
	}

	return true
}

// kind returns the kind of the contents of a file.
func kind(mime string, ext string) Kind {
	return Kind{Mime: mime, Ext: ext}
}

// isDigits reports whether the text holds nothing but the digits.
func isDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, character := range text {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

// isAsar reports whether the text holds the head of an archive of the ASAR.
//
// The rules are the ones of the library of the kinds of the files of the
// upstream backend, which reads the head as a document of the JSON and looks
// at the files of the archive in it.
func isAsar(text []byte) bool {
	var head struct {
		Files map[string]any `json:"files"`
	}
	if err := json.Unmarshal(text, &head); err != nil {
		return false
	}
	return head.Files != nil
}
