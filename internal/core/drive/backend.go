/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/storage"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

var (
	ErrStorageBackendNotConfigured = errors.New("drive: no storage backend matches the current settings")
	ErrStorageBackendAmbiguous     = errors.New("drive: multiple storage backends match the current settings")
)

// StorageBackend adapts one storage implementation to Drive configuration
// and upload naming. Implementations are registered on a Drive service; they
// own how their settings select and construct current and retained stores.
// StorageBackend and StorageConfig are public aliases so backend packages can
// implement the extension contract without importing Miuno internal packages.
type StorageBackend = publicstorage.Backend
type StorageConfig = publicstorage.Settings

func storageConfig(instance *meta.Meta) (StorageConfig, error) {
	encoded, err := json.Marshal(instance)
	if err != nil {
		return nil, err
	}
	var settings StorageConfig
	if err := json.Unmarshal(encoded, &settings); err != nil {
		return nil, err
	}
	return settings, nil
}

func storageMeta(settings StorageConfig) (*meta.Meta, error) {
	var instance meta.Meta
	if err := publicstorage.Settings(settings).Decode(&instance); err != nil {
		return nil, err
	}
	return &instance, nil
}

// StorageRegistry is an immutable, instance-owned set of storage backends.
// It has no package-level registration state, so tests and multiple app
// instances can use different backend sets safely.
type StorageRegistry struct {
	byKind   map[string]StorageBackend
	backends []StorageBackend
	err      error
}

func NewStorageRegistry(backends ...StorageBackend) *StorageRegistry {
	r := &StorageRegistry{byKind: make(map[string]StorageBackend, len(backends)), backends: append([]StorageBackend(nil), backends...)}
	for _, backend := range backends {
		if backend == nil || backend.Kind() == "" {
			r.err = errors.Join(r.err, errors.New("drive: storage backend must have a kind"))
			continue
		}
		if _, exists := r.byKind[backend.Kind()]; exists {
			r.err = errors.Join(r.err, fmt.Errorf("drive: duplicate storage backend kind %q", backend.Kind()))
			continue
		}
		r.byKind[backend.Kind()] = backend
	}
	return r
}

// DefaultStorageBackends returns the built-in backend adapters. Callers may
// append implementations before constructing a registry.
func DefaultStorageBackends() []StorageBackend {
	return []StorageBackend{localBackend{}, s3Backend{}, webdavBackend{}, sftpBackend{}, ftpsBackend{}}
}

func (r *StorageRegistry) Current(instance *meta.Meta, baseURL string) (StorageBackend, storage.Store, error) {
	if r == nil {
		return nil, nil, ErrStorageBackendNotConfigured
	}
	if instance == nil {
		return nil, nil, storage.ErrConfig
	}
	if r.err != nil {
		return nil, nil, r.err
	}
	settings, err := storageConfig(instance)
	if err != nil {
		return nil, nil, err
	}
	var selected StorageBackend
	var priority int
	hasSelection := false
	for _, backend := range r.backends {
		if backend.Matches(settings) {
			candidatePriority := backend.SelectionPriority()
			if !hasSelection || candidatePriority > priority {
				selected = backend
				priority = candidatePriority
				hasSelection = true
				continue
			}
			if candidatePriority == priority {
				return nil, nil, ErrStorageBackendAmbiguous
			}
		}
	}
	if selected == nil {
		return nil, nil, ErrStorageBackendNotConfigured
	}
	store, err := selected.Current(settings, baseURL)
	if err != nil {
		return nil, nil, err
	}
	if store == nil || store.Kind() != selected.Kind() {
		return nil, nil, fmt.Errorf("drive: backend %q returned a store with a mismatched kind", selected.Kind())
	}
	return selected, store, nil
}

func (r *StorageRegistry) ByKind(kind string) (StorageBackend, bool) {
	if r == nil || r.err != nil {
		return nil, false
	}
	backend, ok := r.byKind[kind]
	return backend, ok
}

// Instance builds one independently configured provider instance.
func (r *StorageRegistry) Instance(kind string, settings StorageConfig, baseURL, id string) (storage.Store, error) {
	backend, ok := r.ByKind(kind)
	if !ok {
		return nil, ErrStorageBackendNotConfigured
	}
	factory, ok := backend.(publicstorage.InstanceFactory)
	if !ok {
		return nil, publicstorage.ErrUnsupported
	}
	store, err := factory.NewInstance(settings, baseURL)
	if err != nil {
		return nil, err
	}
	if store == nil || store.Kind() != kind || id == "" {
		return nil, fmt.Errorf("drive: backend %q returned an invalid instance", kind)
	}
	config, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	return identifiedStore{Store: store, id: id, config: config}, nil
}

func (r *StorageRegistry) StoresOfKind(instance *meta.Meta, baseURL, kind string) []storage.Store {
	backend, ok := r.ByKind(kind)
	if !ok {
		return nil
	}
	settings, err := storageConfig(instance)
	if err != nil {
		return nil
	}
	stores := make([]storage.Store, 0, 1)
	if current, err := backend.Current(settings, baseURL); err == nil && current != nil && current.Kind() == kind {
		stores = append(stores, current)
	}
	for _, previous := range backend.Previous(settings, baseURL) {
		if previous != nil && previous.Kind() == kind {
			stores = append(stores, previous)
		}
	}
	return stores
}

// StoresForLegacy returns every registered backend whose historical files
// share the legacy StoredInternal marker. The old Drive row records only that
// boolean, so callers must verify bytes before binding a location.
func (r *StorageRegistry) StoresForLegacy(instance *meta.Meta, baseURL string, internal bool) []storage.Store {
	if r == nil || r.err != nil || instance == nil {
		return nil
	}
	seen := make(map[string]bool)
	var stores []storage.Store
	settings, err := storageConfig(instance)
	if err != nil {
		return nil
	}
	for _, backend := range r.backends {
		if backend == nil || backend.StoredInternal() != internal {
			continue
		}
		for _, store := range r.storesOfKind(settings, baseURL, backend) {
			if !seen[store.ID()] {
				seen[store.ID()] = true
				stores = append(stores, store)
			}
		}
	}
	return stores
}

func (r *StorageRegistry) storesOfKind(settings StorageConfig, baseURL string, backend StorageBackend) []storage.Store {
	stores := make([]storage.Store, 0, 1)
	if current, err := backend.Current(settings, baseURL); err == nil && current != nil && current.Kind() == backend.Kind() {
		stores = append(stores, current)
	}
	for _, previous := range backend.Previous(settings, baseURL) {
		if previous != nil && previous.Kind() == backend.Kind() {
			stores = append(stores, previous)
		}
	}
	return stores
}

type localBackend struct{}

func (localBackend) Kind() string { return "local" }
func (localBackend) Matches(settings StorageConfig) bool {
	instance, err := storageMeta(settings)
	return err == nil && ((instance.DriveStorageBackend == "" && !instance.UseObjectStorage) || instance.DriveStorageBackend == "local")
}
func (localBackend) SelectionPriority() int { return 0 }
func (localBackend) Current(settings StorageConfig, baseURL string) (storage.Store, error) {
	instance, err := storageMeta(settings)
	if err != nil {
		return nil, err
	}
	return localStoreOf(instance, baseURL), nil
}
func (localBackend) NewInstance(settings StorageConfig, baseURL string) (storage.Store, error) {
	instance, err := storageMeta(settings)
	if err != nil {
		return nil, err
	}
	return localStoreOf(instance, baseURL), nil
}
func (localBackend) Previous(settings StorageConfig, baseURL string) []storage.Store {
	instance, err := storageMeta(settings)
	if err != nil {
		return nil
	}
	stores := make([]storage.Store, 0, len(instance.DrivePreviousFolders))
	for _, folder := range instance.DrivePreviousFolders {
		stores = append(stores, storage.NewLocal(folder, baseURL))
	}
	for _, previous := range previousMetaSettings(settings, "local") {
		stores = append(stores, storage.NewLocal(previous.DriveFolder, baseURL))
	}
	return uniqueStores(stores)
}
func (localBackend) ObjectID(string, string) (string, error) { return NewKey() }
func (localBackend) StoredInternal() bool                    { return true }

type s3Backend struct{}

func (s3Backend) Kind() string { return "s3" }
func (s3Backend) Matches(settings StorageConfig) bool {
	instance, err := storageMeta(settings)
	return err == nil && ((instance.DriveStorageBackend == "" && instance.UseObjectStorage) || instance.DriveStorageBackend == "s3")
}
func (s3Backend) SelectionPriority() int { return 0 }
func (s3Backend) Current(settings StorageConfig, _ string) (storage.Store, error) {
	instance, err := storageMeta(settings)
	if err != nil {
		return nil, err
	}
	return objectStoreOf(instance)
}

func (s3Backend) NewInstance(settings StorageConfig, _ string) (storage.Store, error) {
	instance, err := storageMeta(settings)
	if err != nil {
		return nil, err
	}
	return objectStoreOf(instance)
}

func (s3Backend) Previous(settings StorageConfig, _ string) []storage.Store {
	instance, err := storageMeta(settings)
	if err != nil {
		return nil
	}
	locations := instance.PreviousS3Locations()
	stores := make([]storage.Store, 0, len(locations))
	for _, location := range locations {
		store, err := previousStoreOf(location)
		if err == nil {
			stores = append(stores, store)
		}
	}
	for _, previous := range previousMetaSettings(settings, "s3") {
		store, err := objectStoreOf(&previous)
		if err == nil {
			stores = append(stores, store)
		}
	}
	return uniqueStores(stores)
}
func (s3Backend) ObjectID(mime, name string) (string, error) {
	id, err := newUUID()
	if err != nil {
		return "", err
	}
	return id + keyExtension(mime, name), nil
}
func (s3Backend) StoredInternal() bool { return false }

func previousMetaSettings(settings StorageConfig, kind string) []meta.Meta {
	var selection protocolConfig
	if settings.Decode(&selection) != nil || len(selection.DrivePreviousStorage) == 0 {
		return nil
	}
	var previous []previousProtocolConfig
	if json.Unmarshal(selection.DrivePreviousStorage, &previous) != nil {
		return nil
	}
	instances := make([]meta.Meta, 0, len(previous))
	for _, item := range previous {
		if item.Kind != kind || len(item.Config) == 0 {
			continue
		}
		var instance meta.Meta
		if json.Unmarshal(item.Config, &instance) == nil {
			instances = append(instances, instance)
		}
	}
	return instances
}

func uniqueStores(stores []storage.Store) []storage.Store {
	seen := make(map[string]bool, len(stores))
	unique := make([]storage.Store, 0, len(stores))
	for _, store := range stores {
		if store == nil || seen[store.ID()] {
			continue
		}
		seen[store.ID()] = true
		unique = append(unique, store)
	}
	return unique
}
