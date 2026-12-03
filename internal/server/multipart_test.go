/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"bytes"
	"crypto/md5" //nolint:gosec // The upload API preserves its compatibility digest.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
)

// uploadRequest writes a multipart request with the parts the test names.
func uploadRequest(t *testing.T, parts func(*multipart.Writer)) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	parts(writer)
	if err := writer.Close(); err != nil {
		t.Fatalf("write the request: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/drive/files/create", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

// TestTheFieldsOfARequestAreBoundedInTotal checks that the fields of a request
// are held to a limit together, not only one by one: a request of a tiny file
// and fields that are each under the limit of a field is refused when the
// fields are too many bytes together.
func TestTheFieldsOfARequestAreBoundedInTotal(t *testing.T) {
	request := uploadRequest(t, func(writer *multipart.Writer) {
		file, err := writer.CreateFormFile("file", "a.txt")
		if err != nil {
			t.Fatalf("write the file: %v", err)
		}
		if _, err := file.Write([]byte("12345678")); err != nil {
			t.Fatalf("write the file: %v", err)
		}

		for i := 0; i < 2; i++ {
			field, err := writer.CreateFormField(fmt.Sprintf("field%d", i))
			if err != nil {
				t.Fatalf("write the field: %v", err)
			}
			if _, err := field.Write(bytes.Repeat([]byte("x"), 700*1024)); err != nil {
				t.Fatalf("write the field: %v", err)
			}
		}
	})

	if _, _, err := parseMultipart(request, 8); !errors.Is(err, errRequestTooLarge) {
		t.Fatalf("the request is refused with %v, want the error of a request that is too large", err)
	}
}

// TestTheFieldsOfARequestAreCounted checks that a request may not carry more
// fields than a call needs.
func TestTheFieldsOfARequestAreCounted(t *testing.T) {
	request := uploadRequest(t, func(writer *multipart.Writer) {
		for i := 0; i <= maxFields; i++ {
			field, err := writer.CreateFormField(fmt.Sprintf("field%d", i))
			if err != nil {
				t.Fatalf("write the field: %v", err)
			}
			if _, err := field.Write([]byte("x")); err != nil {
				t.Fatalf("write the field: %v", err)
			}
		}
	})

	if _, _, err := parseMultipart(request, 8); !errors.Is(err, errRequestTooLarge) {
		t.Fatalf("the request is refused with %v, want the error of a request that is too large", err)
	}
}

// TestThePartsAfterTheFileAreBounded checks that the file the port does not
// read is still held to the size of the request: the parser discards it, and
// the limit of the body bounds the discard.
func TestThePartsAfterTheFileAreBounded(t *testing.T) {
	request := uploadRequest(t, func(writer *multipart.Writer) {
		first, err := writer.CreateFormFile("file", "a.txt")
		if err != nil {
			t.Fatalf("write the file: %v", err)
		}
		if _, err := first.Write([]byte("12345678")); err != nil {
			t.Fatalf("write the file: %v", err)
		}

		second, err := writer.CreateFormFile("file", "b.txt")
		if err != nil {
			t.Fatalf("write the second file: %v", err)
		}
		if _, err := second.Write(bytes.Repeat([]byte("x"), 3*1024*1024)); err != nil {
			t.Fatalf("write the second file: %v", err)
		}
	})

	if _, _, err := parseMultipart(request, 8); !errors.Is(err, errRequestTooLarge) {
		t.Fatalf("the request is refused with %v, want the error of a request that is too large", err)
	}
}

// TestTheFileAndTheFieldsOfARequestAreRead checks that the limits do not
// refuse a request a call may send.
func TestTheFileAndTheFieldsOfARequestAreRead(t *testing.T) {
	request := uploadRequest(t, func(writer *multipart.Writer) {
		file, err := writer.CreateFormFile("file", "a.txt")
		if err != nil {
			t.Fatalf("write the file: %v", err)
		}
		if _, err := file.Write([]byte("12345678")); err != nil {
			t.Fatalf("write the file: %v", err)
		}
		if err := writer.WriteField("name", "a.txt"); err != nil {
			t.Fatalf("write the field: %v", err)
		}
		if err := writer.WriteField("comment", "a file"); err != nil {
			t.Fatalf("write the field: %v", err)
		}
	})

	file, params, err := parseMultipart(request, 8)
	if err != nil {
		t.Fatalf("read the request: %v", err)
	}
	defer removeFile(file)

	if file == nil || file.Size != 8 {
		t.Fatalf("the file is %v, want the file of eight bytes", file)
	}
	md5Digest := md5.Sum([]byte("12345678"))
	sha256Digest := sha256.Sum256([]byte("12345678"))
	if file.MD5 != hex.EncodeToString(md5Digest[:]) || file.SHA256 != hex.EncodeToString(sha256Digest[:]) {
		t.Fatalf("streamed digests = %q/%q", file.MD5, file.SHA256)
	}
	if params["name"] != "a.txt" || params["comment"] != "a file" {
		t.Fatalf("the fields are %v, want the two fields of the request", params)
	}
}

func TestMultipartEndpointLimitOverridesServerDefault(t *testing.T) {
	request := uploadRequest(t, func(writer *multipart.Writer) {
		file, err := writer.CreateFormFile("file", "a.txt")
		if err != nil {
			t.Fatalf("write the file: %v", err)
		}
		if _, err := file.Write([]byte("12345678")); err != nil {
			t.Fatalf("write the file: %v", err)
		}
	})
	server := New(&config.Config{MaxFileSize: 4})
	file, _, err := server.decodeMultipart(request, 8)
	if err != nil {
		t.Fatalf("read the multipart request with its endpoint limit: %v", err)
	}
	defer removeFile(file)
	if file == nil || file.Size != 8 {
		t.Fatalf("decoded file = %+v, want eight bytes", file)
	}
}

// TestTheUploadsOfTheInstanceAreBounded checks that the uploads that are read
// at once are bounded and that a released slot is free again.
func TestTheUploadsOfTheInstanceAreBounded(t *testing.T) {
	server := New(&config.Config{})

	releases := make([]func(), 0, maxConcurrentUploads)
	for i := 0; i < maxConcurrentUploads; i++ {
		release, ok := server.acquireUpload()
		if !ok {
			t.Fatalf("the upload %d found no free slot", i)
		}
		releases = append(releases, release)
	}

	if _, ok := server.acquireUpload(); ok {
		t.Fatal("an upload found a slot although every slot was taken")
	}

	releases[0]()
	release, ok := server.acquireUpload()
	if !ok {
		t.Fatal("an upload found no slot although one was released")
	}
	release()

	for _, release := range releases[1:] {
		release()
	}
}
