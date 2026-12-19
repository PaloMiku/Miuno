/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"crypto/md5" //nolint:gosec // The API compatibility digest is computed beside SHA-256.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"strings"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// The limits of a request that carries a file.
//
// The upstream backend limits the files of a request with the setting
// maxFileSize of the configuration, and it reads only the first file of the
// request.
const (
	// defaultMaxFileSize is the number of the bytes a file of a request may
	// hold when the configuration names no limit.
	defaultMaxFileSize = 50 * 1024 * 1024
	// maxFieldSize is the number of the bytes a field of a request may hold.
	maxFieldSize = 1024 * 1024
	// maxFieldBytes is the number of the bytes all fields of a request may
	// hold together.
	//
	// The upstream backend bounds no field and no request, so a caller that
	// has not signed in yet could make the parser read a body of any size
	// before the credential of the body was read. The fields of a call are
	// small, and one field of the largest size is the room the whole call
	// is given.
	maxFieldBytes = maxFieldSize
	// maxFields is the number of the fields a request may carry.
	maxFields = 64
	// maxParts is the number of the parts of a request: the fields and the
	// one file the port reads.
	maxParts = maxFields + 1
	// maxPartOverhead is the number of the bytes the headers of the parts
	// may hold, so that a request of the largest file and the largest
	// fields still fits in the limit of the body.
	maxPartOverhead = 1024 * 1024
	// maxConcurrentUploads is the number of the requests that may carry a
	// file at the same time.
	//
	// A file is written to a temporary file, and the parser holds the
	// fields of the request in memory; the number bounds what the callers
	// that have not signed in yet can ask of the disk and of the memory of
	// the instance at once.
	maxConcurrentUploads = 16
)

// errNotMultipart reports that the request does not carry a file.
var errNotMultipart = errors.New("server: the request does not carry a file")

// errFileTooLarge reports that the file of the request is too big.
var errFileTooLarge = errors.New("server: the file of the request is too big")

// errRequestTooLarge reports that the request holds more bytes or more parts
// than a request may.
var errRequestTooLarge = errors.New("server: the request holds too much")

// parseMultipart reads the file and the fields of a request.
//
// The rules are the ones of the upstream ApiCallService.handleMultipartRequest:
// the first file of the request is written to a temporary file, and the fields
// of the request become the parameters of the call.
//
// The caller has to remove the temporary file when it is done with it.
func parseMultipart(r *http.Request, maxSize int64) (*api.File, api.Params, error) {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return nil, nil, errNotMultipart
	}
	if !strings.HasPrefix(mediaType, "multipart/") {
		return nil, nil, errNotMultipart
	}

	boundary, ok := params["boundary"]
	if !ok || boundary == "" {
		return nil, nil, errNotMultipart
	}

	// The body is read through a reader that counts what the parser takes,
	// so that a request is refused once it holds more than the file, the
	// fields and the headers of the parts may hold. The parts that follow
	// the one file are discarded by the parser, and the limit bounds them
	// as well.
	body := &countedReader{reader: r.Body}
	total := maxSize + maxFieldBytes + maxPartOverhead
	reader := multipart.NewReader(io.LimitReader(body, total+1), boundary)
	fields := api.Params{}

	var file *api.File
	var fieldBytes int64
	parts := 0
	fieldCount := 0
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			removeFile(file)
			if body.read > total {
				return nil, nil, errRequestTooLarge
			}
			return nil, nil, errNotMultipart
		}

		parts++
		if parts > maxParts {
			removeFile(file)
			return nil, nil, errRequestTooLarge
		}

		// A part without a name of a file is a field of the request.
		if part.FileName() == "" {
			fieldCount++
			if fieldCount > maxFields {
				removeFile(file)
				return nil, nil, errRequestTooLarge
			}

			value, err := io.ReadAll(io.LimitReader(part, maxFieldSize+1))
			if err != nil {
				removeFile(file)
				if body.read > total {
					return nil, nil, errRequestTooLarge
				}
				return nil, nil, errNotMultipart
			}
			if len(value) > maxFieldSize {
				removeFile(file)
				return nil, nil, errRequestTooLarge
			}
			fieldBytes += int64(len(value))
			if fieldBytes > maxFieldBytes {
				removeFile(file)
				return nil, nil, errRequestTooLarge
			}
			if _, known := fields[part.FormName()]; !known {
				fields[part.FormName()] = string(value)
			}
			continue
		}

		// The upstream backend reads only the first file of the request.
		if file != nil {
			continue
		}

		written, md5Digest, sha256Digest, err := writePartToTemp(part, maxSize)
		if err != nil {
			removeFile(file)
			if body.read > total {
				return nil, nil, errRequestTooLarge
			}
			return nil, nil, err
		}

		file = &api.File{
			Path:   written,
			Name:   part.FileName(),
			Size:   sizeOf(written),
			MD5:    md5Digest,
			SHA256: sha256Digest,
		}
	}

	if body.read > total {
		removeFile(file)
		return nil, nil, errRequestTooLarge
	}

	if file == nil {
		return nil, fields, nil
	}
	return file, fields, nil
}

// countedReader counts the bytes a reader answers with.
type countedReader struct {
	reader io.Reader
	read   int64
}

// Read reads the bytes of the underlying reader and counts them.
func (c *countedReader) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	c.read += int64(n)
	return n, err
}

// writePartToTemp writes the contents of a part of a request to a temporary
// file.
//
// The file is removed when it is too big, so that a request that is too large
// leaves nothing behind.
func writePartToTemp(part *multipart.Part, maxSize int64) (string, string, string, error) {
	out, err := os.CreateTemp("", "miuno-upload-*")
	if err != nil {
		return "", "", "", fmt.Errorf("server: create the temporary file: %w", err)
	}

	md5Hash := md5.New()
	sha256Hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, md5Hash, sha256Hash), io.LimitReader(part, maxSize+1))
	if err != nil {
		_ = out.Close()
		_ = os.Remove(out.Name())
		return "", "", "", fmt.Errorf("server: write the temporary file: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(out.Name())
		return "", "", "", fmt.Errorf("server: write the temporary file: %w", err)
	}

	if written > maxSize {
		_ = os.Remove(out.Name())
		return "", "", "", errFileTooLarge
	}

	return out.Name(), hex.EncodeToString(md5Hash.Sum(nil)), hex.EncodeToString(sha256Hash.Sum(nil)), nil
}

// sizeOf returns the number of the bytes the file holds.
func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// removeFile throws the temporary file of a request away.
func removeFile(file *api.File) {
	if file == nil || file.Path == "" {
		return
	}
	_ = os.Remove(file.Path)
}
