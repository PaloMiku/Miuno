/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"

	"github.com/PaloMiku/miuno/internal/objectstorage"
	"github.com/PaloMiku/miuno/internal/storage"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
	"golang.org/x/crypto/ssh"
)

func TestProviderCapabilitiesMatchImplementedOperations(t *testing.T) {
	hostKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encodedHostKey, err := ssh.NewPublicKey(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	s3, err := storage.NewS3(objectstorage.Config{Bucket: "bucket", Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	webdav, err := storage.NewWebDAV(storage.WebDAVConfig{URL: "https://dav.example", Root: "/files"}, "")
	if err != nil {
		t.Fatal(err)
	}
	sftp, err := storage.NewSFTP(storage.SFTPConfig{
		Address: "sftp.example", Port: 22, Username: "miuno", Password: "secret",
		HostKey: string(ssh.MarshalAuthorizedKey(encodedHostKey)),
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	ftps, err := storage.NewFTPS(storage.FTPSConfig{Address: "ftp.example", Port: 21, Username: "miuno"}, "")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		store publicstorage.Store
		want  publicstorage.Capabilities
	}{
		{name: "local", store: storage.NewLocal(t.TempDir(), ""), want: publicstorage.Capabilities{RangeRead: publicstorage.CapabilitySupported}},
		{name: "s3", store: s3, want: publicstorage.Capabilities{RangeRead: publicstorage.CapabilitySupported, MultipartWrite: publicstorage.CapabilitySupported}},
		{name: "webdav", store: webdav, want: publicstorage.Capabilities{RangeRead: publicstorage.CapabilityConditional}},
		{name: "sftp", store: sftp, want: publicstorage.Capabilities{RangeRead: publicstorage.CapabilitySupported}},
		{name: "ftps", store: ftps, want: publicstorage.Capabilities{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reporter, ok := test.store.(publicstorage.CapabilityReporter)
			if !ok {
				t.Fatal("provider does not report capabilities")
			}
			if got := reporter.Capabilities(); got != test.want {
				t.Fatalf("capabilities = %+v, want %+v", got, test.want)
			}
		})
	}
}
