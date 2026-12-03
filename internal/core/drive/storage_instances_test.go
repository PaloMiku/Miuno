/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

func TestCurrentStorageUsesSelectedInstanceIDAndProvider(t *testing.T) {
	service := NewServiceWithStorageRegistry(nil, nil, &config.Config{URL: "https://miuno.example"}, nil,
		NewStorageRegistry(DefaultStorageBackends()...))
	settings := json.RawMessage(`{"driveFolder":"/tmp/miuno-instance","instances":[{"id":"store_local_a","name":"local A","kind":"local","purpose":"media","enabled":true,"config":{"driveFolder":"/tmp/miuno-instance"}}],"defaultInstanceId":"store_local_a"}`)
	backend, store, err := service.currentStorage(&meta.Meta{DriveStorageConfig: settings})
	if err != nil {
		t.Fatal(err)
	}
	if backend.Kind() != "local" || store.Kind() != "local" || store.ID() != "store_local_a" {
		t.Fatalf("selected backend/store = %q/%q/%q", backend.Kind(), store.Kind(), store.ID())
	}
	if got := store.(publicstorage.CapabilityReporter).Capabilities().RangeRead; got != publicstorage.CapabilitySupported {
		t.Fatalf("range capability = %q", got)
	}
}

func TestCurrentStorageRejectsDisabledSelectedInstance(t *testing.T) {
	service := NewServiceWithStorageRegistry(nil, nil, &config.Config{URL: "https://miuno.example"}, nil,
		NewStorageRegistry(DefaultStorageBackends()...))
	settings := json.RawMessage(`{"instances":[{"id":"store_local_a","name":"local A","kind":"local","enabled":false,"config":{"driveFolder":"/tmp/miuno-instance"}}],"defaultInstanceId":"store_local_a"}`)
	_, _, err := service.currentStorage(&meta.Meta{DriveStorageConfig: settings})
	if !errors.Is(err, ErrStorageInstanceDefault) {
		t.Fatalf("error = %v, want disabled default error", err)
	}
}

func TestStoragePurposeSelectsOneEnabledInstance(t *testing.T) {
	service := NewServiceWithStorageRegistry(nil, nil, &config.Config{URL: "https://miuno.example"}, nil,
		NewStorageRegistry(DefaultStorageBackends()...))
	settings := json.RawMessage(`{"instances":[{"id":"store_images","kind":"local","purpose":"images","enabled":true,"config":{"driveFolder":"/tmp/miuno-images"}},{"id":"store_videos","kind":"local","purpose":"videos","enabled":true,"config":{"driveFolder":"/tmp/miuno-videos"}}],"defaultInstanceId":"store_images"}`)
	backend, store, err := service.storageForPurpose(&meta.Meta{DriveStorageConfig: settings}, " Videos ")
	if err != nil {
		t.Fatal(err)
	}
	if backend.Kind() != "local" || store.ID() != "store_videos" {
		t.Fatalf("purpose selected backend/store = %q/%q", backend.Kind(), store.ID())
	}
	_, store, err = service.currentStorage(&meta.Meta{DriveStorageConfig: settings})
	if err != nil || store.ID() != "store_images" {
		t.Fatalf("default store = %v, %v", store, err)
	}
}

func TestStoragePurposeRejectsAmbiguousInstances(t *testing.T) {
	service := NewServiceWithStorageRegistry(nil, nil, &config.Config{URL: "https://miuno.example"}, nil,
		NewStorageRegistry(DefaultStorageBackends()...))
	settings := json.RawMessage(`{"instances":[{"id":"store_a","kind":"local","purpose":"media","enabled":true,"config":{"driveFolder":"/tmp/a"}},{"id":"store_b","kind":"s3","purpose":"MEDIA","enabled":true,"config":{"bucket":"b","region":"x"}}]}`)
	if _, _, err := service.storageForPurpose(&meta.Meta{DriveStorageConfig: settings}, "media"); !errors.Is(err, ErrStoragePurposeAmbiguous) {
		t.Fatalf("ambiguous purpose error = %v", err)
	}
}

func TestStorageInstanceSettingsRedactAndPreserveSecrets(t *testing.T) {
	stored := json.RawMessage(`{"url":"https://dav.example","password":"secret-value","privateKey":"private-value"}`)
	visible := redactStorageConfig(stored)
	if string(visible) != `{"password":"[redacted]","privateKey":"[redacted]","url":"https://dav.example"}` {
		t.Fatalf("redacted settings = %s", visible)
	}
	merged, err := mergeStorageSecrets(json.RawMessage(`{"url":"https://dav-new.example","password":"[redacted]"}`), stored)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatal(err)
	}
	if got["url"] != "https://dav-new.example" || got["password"] != "secret-value" || got["privateKey"] != "private-value" {
		t.Fatalf("merged settings = %#v", got)
	}
}

func TestStorageInstanceViewDoesNotExposeProviderCredentials(t *testing.T) {
	view := StorageInstance{ID: "store_a", Config: redactStorageConfig(json.RawMessage(`{"secretKey":"private"}`))}
	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	config, ok := response["config"].(map[string]any)
	if !ok || config["secretKey"] != "[redacted]" {
		t.Fatalf("response config = %#v", response["config"])
	}
}

func TestConfiguredStorageSettingsRemainReadableBesideLegacySettings(t *testing.T) {
	root, configured, hasInstances, err := readConfiguredStorage(json.RawMessage(`{"legacy":"preserved","instances":[{"id":"store_a","kind":"local","name":"A","purpose":"media","enabled":true,"config":{"driveFolder":"/tmp/a"}}],"defaultInstanceId":"store_a"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !hasInstances || configured.DefaultInstanceID != "store_a" || len(configured.Instances) != 1 || string(root["legacy"]) != `"preserved"` {
		t.Fatalf("configured=%#v, hasInstances=%v, legacy=%s", configured, hasInstances, root["legacy"])
	}
}
