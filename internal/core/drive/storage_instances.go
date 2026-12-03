/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/storage"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

var (
	ErrStorageInstanceNotFound = errors.New("drive: storage instance not found")
	ErrStorageInstanceInUse    = errors.New("drive: storage instance is referenced by files")
	ErrStorageInstanceDefault  = errors.New("drive: select another default before removing or disabling this instance")
	ErrStorageInstanceChanged  = errors.New("drive: storage instance settings changed during upload")
	ErrStoragePurposeNotFound  = errors.New("drive: no enabled storage instance has this purpose")
	ErrStoragePurposeAmbiguous = errors.New("drive: multiple storage instances have this purpose")
	ErrStoragePurposeInUse     = errors.New("drive: another storage instance already has this purpose")
)

const maxStorageInstances = 32

type configuredStorageInstance struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Kind    string          `json:"kind"`
	Purpose string          `json:"purpose"`
	Enabled bool            `json:"enabled"`
	Config  json.RawMessage `json:"config"`
}

type configuredStorageSet struct {
	DefaultInstanceID string                      `json:"defaultInstanceId"`
	Instances         []configuredStorageInstance `json:"instances"`
}

// StorageInstance is the administrator-facing, secret-safe view of a store.
type StorageInstance struct {
	ID           string                     `json:"id"`
	Name         string                     `json:"name"`
	Kind         string                     `json:"kind"`
	Purpose      string                     `json:"purpose"`
	Enabled      bool                       `json:"enabled"`
	IsDefault    bool                       `json:"isDefault"`
	Capabilities publicstorage.Capabilities `json:"capabilities"`
	Config       json.RawMessage            `json:"config"`
}

type identifiedStore struct {
	storage.Store
	id     string
	config json.RawMessage
}

func (s identifiedStore) ID() string { return s.id }
func (s identifiedStore) InstanceConfig() json.RawMessage {
	return append(json.RawMessage(nil), s.config...)
}

func (s identifiedStore) OpenRange(ctx context.Context, key string, start, length int64) (io.ReadCloser, storage.Info, error) {
	ranged, ok := s.Store.(publicstorage.RangeStore)
	if !ok {
		return nil, storage.Info{}, publicstorage.ErrUnsupported
	}
	return ranged.OpenRange(ctx, key, start, length)
}

func (s identifiedStore) Capabilities() publicstorage.Capabilities {
	if reporter, ok := s.Store.(publicstorage.CapabilityReporter); ok {
		return reporter.Capabilities()
	}
	return publicstorage.Capabilities{}
}

func readConfiguredStorage(raw json.RawMessage) (map[string]json.RawMessage, configuredStorageSet, bool, error) {
	var root map[string]json.RawMessage
	if len(raw) == 0 || string(raw) == "null" {
		return map[string]json.RawMessage{}, configuredStorageSet{}, false, nil
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, configuredStorageSet{}, false, fmt.Errorf("drive: decode storage settings: %w", err)
	}
	encoded, exists := root["instances"]
	if !exists {
		return root, configuredStorageSet{}, false, nil
	}
	var set configuredStorageSet
	if err := json.Unmarshal(encoded, &set.Instances); err != nil {
		return nil, configuredStorageSet{}, true, fmt.Errorf("drive: decode storage instances: %w", err)
	}
	if encoded, exists := root["defaultInstanceId"]; exists {
		if err := json.Unmarshal(encoded, &set.DefaultInstanceID); err != nil {
			return nil, configuredStorageSet{}, true, fmt.Errorf("drive: decode default storage instance: %w", err)
		}
	}
	if len(set.Instances) > maxStorageInstances {
		return nil, configuredStorageSet{}, true, errors.New("drive: too many storage instances")
	}
	return root, set, true, nil
}

func writeConfiguredStorage(ctx context.Context, queries *sqlc.Queries, root map[string]json.RawMessage, set configuredStorageSet) error {
	encodedInstances, err := json.Marshal(set.Instances)
	if err != nil {
		return err
	}
	encodedDefault, err := json.Marshal(set.DefaultInstanceID)
	if err != nil {
		return err
	}
	root["instances"] = encodedInstances
	root["defaultInstanceId"] = encodedDefault
	encoded, err := json.Marshal(root)
	if err != nil {
		return err
	}
	if err := meta.UpdateAdmin(ctx, queries, map[string]any{"driveStorageConfig": json.RawMessage(encoded)}); err != nil {
		return err
	}
	return nil
}

func (s *Service) StorageInstances(ctx context.Context) ([]StorageInstance, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	_, configured, hasInstances, err := readConfiguredStorage(instance.DriveStorageConfig)
	if err != nil {
		return nil, err
	}
	if !hasInstances {
		return []StorageInstance{}, nil
	}
	result := make([]StorageInstance, 0, len(configured.Instances))
	for _, item := range configured.Instances {
		result = append(result, StorageInstance{
			ID: item.ID, Name: item.Name, Kind: item.Kind, Purpose: item.Purpose,
			Enabled: item.Enabled, IsDefault: item.ID == configured.DefaultInstanceID,
			Capabilities: s.instanceCapabilities(item), Config: redactStorageConfig(item.Config),
		})
	}
	return result, nil
}

func (s *Service) CreateStorageInstance(ctx context.Context, name, kind, purpose string, config json.RawMessage) (StorageInstance, error) {
	name, purpose = strings.TrimSpace(name), strings.TrimSpace(purpose)
	if len(name) == 0 || len(name) > 100 || len(purpose) == 0 || len(purpose) > 200 || len(config) == 0 || len(config) > 16*1024 {
		return StorageInstance{}, publicstorage.ErrInvalidConfiguration
	}
	if err := validateInstanceConfig(s.storage, kind, config, s.instanceURL()); err != nil {
		return StorageInstance{}, err
	}
	id, err := NewKey()
	if err != nil {
		return StorageInstance{}, err
	}
	item := configuredStorageInstance{ID: "store_" + id, Name: name, Kind: kind, Purpose: purpose, Enabled: true, Config: append(json.RawMessage(nil), config...)}
	err = s.updateStorageSettings(ctx, func(q *sqlc.Queries, root map[string]json.RawMessage, configured *configuredStorageSet, hasInstances bool) error {
		if !hasInstances {
			*configured = configuredStorageSet{}
		}
		if len(configured.Instances) >= maxStorageInstances {
			return errors.New("drive: storage instance limit reached")
		}
		if err := ensureUniqueStoragePurpose(configured.Instances, purpose, ""); err != nil {
			return err
		}
		configured.Instances = append(configured.Instances, item)
		return writeConfiguredStorage(ctx, q, root, *configured)
	})
	if err != nil {
		return StorageInstance{}, err
	}
	return StorageInstance{ID: item.ID, Name: item.Name, Kind: kind, Purpose: item.Purpose, Enabled: true,
		Capabilities: s.instanceCapabilities(item), Config: redactStorageConfig(item.Config)}, nil
}

func (s *Service) UpdateStorageInstance(ctx context.Context, id, name, purpose string, enabled bool, config json.RawMessage) (StorageInstance, error) {
	name, purpose = strings.TrimSpace(name), strings.TrimSpace(purpose)
	if len(name) == 0 || len(name) > 100 || len(purpose) == 0 || len(purpose) > 200 || len(config) == 0 || len(config) > 16*1024 {
		return StorageInstance{}, publicstorage.ErrInvalidConfiguration
	}
	var result StorageInstance
	err := s.updateStorageSettings(ctx, func(q *sqlc.Queries, root map[string]json.RawMessage, configured *configuredStorageSet, hasInstances bool) error {
		if !hasInstances {
			return ErrStorageInstanceNotFound
		}
		for i := range configured.Instances {
			item := &configured.Instances[i]
			if item.ID != id {
				continue
			}
			if configured.DefaultInstanceID == id && !enabled {
				return ErrStorageInstanceDefault
			}
			if err := ensureUniqueStoragePurpose(configured.Instances, purpose, id); err != nil {
				return err
			}
			mergedConfig, err := mergeStorageSecrets(config, item.Config)
			if err != nil {
				return err
			}
			used, err := q.DriveStorageBackendReferenced(ctx, id)
			if err != nil {
				return err
			}
			sessions, err := q.DriveUploadSessionBackendReferenced(ctx, id)
			if err != nil {
				return err
			}
			inUse := used || sessions
			if inUse && !jsonEqual(item.Config, mergedConfig) {
				return ErrStorageInstanceInUse
			}
			if err := validateInstanceConfig(s.storage, item.Kind, mergedConfig, s.instanceURL()); err != nil {
				return err
			}
			item.Name, item.Purpose, item.Enabled = name, purpose, enabled
			if !inUse {
				item.Config = append(item.Config[:0], mergedConfig...)
			}
			result = StorageInstance{ID: item.ID, Name: item.Name, Kind: item.Kind, Purpose: item.Purpose, Enabled: item.Enabled,
				IsDefault: configured.DefaultInstanceID == item.ID, Capabilities: s.instanceCapabilities(*item), Config: redactStorageConfig(item.Config)}
			return writeConfiguredStorage(ctx, q, root, *configured)
		}
		return ErrStorageInstanceNotFound
	})
	return result, err
}

func ensureUniqueStoragePurpose(instances []configuredStorageInstance, purpose, exceptID string) error {
	for _, item := range instances {
		if item.ID != exceptID && strings.EqualFold(strings.TrimSpace(item.Purpose), strings.TrimSpace(purpose)) {
			return ErrStoragePurposeInUse
		}
	}
	return nil
}

func (s *Service) DeleteStorageInstance(ctx context.Context, id string) error {
	return s.updateStorageSettings(ctx, func(q *sqlc.Queries, root map[string]json.RawMessage, configured *configuredStorageSet, hasInstances bool) error {
		if !hasInstances {
			return ErrStorageInstanceNotFound
		}
		if configured.DefaultInstanceID == id {
			return ErrStorageInstanceDefault
		}
		used, err := q.DriveStorageBackendReferenced(ctx, id)
		if err != nil {
			return err
		}
		sessions, err := q.DriveUploadSessionBackendReferenced(ctx, id)
		if err != nil {
			return err
		}
		if used || sessions {
			return ErrStorageInstanceInUse
		}
		for i, item := range configured.Instances {
			if item.ID == id {
				configured.Instances = append(configured.Instances[:i], configured.Instances[i+1:]...)
				return writeConfiguredStorage(ctx, q, root, *configured)
			}
		}
		return ErrStorageInstanceNotFound
	})
}

func (s *Service) SetDefaultStorageInstance(ctx context.Context, id string) error {
	return s.updateStorageSettings(ctx, func(q *sqlc.Queries, root map[string]json.RawMessage, configured *configuredStorageSet, hasInstances bool) error {
		if id != "" {
			if !hasInstances {
				return ErrStorageInstanceNotFound
			}
			found := false
			for _, item := range configured.Instances {
				if item.ID == id && item.Enabled {
					found = true
					break
				}
			}
			if !found {
				return ErrStorageInstanceNotFound
			}
		}
		configured.DefaultInstanceID = id
		return writeConfiguredStorage(ctx, q, root, *configured)
	})
}

func (s *Service) CheckStorageInstance(ctx context.Context, id string) StorageCheck {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return StorageCheck{BackendID: id, Status: storageStatus(err)}
	}
	_, configured, hasInstances, err := readConfiguredStorage(instance.DriveStorageConfig)
	if err != nil || !hasInstances {
		return StorageCheck{BackendID: id, Status: storageStatus(ErrStorageLocationUnknown)}
	}
	for _, item := range configured.Instances {
		if item.ID != id {
			continue
		}
		store, err := s.storage.Instance(item.Kind, instanceSettings(item.Config), s.instanceURL(), item.ID)
		if err != nil {
			return StorageCheck{BackendID: id, Kind: item.Kind, Status: storageStatus(err), Capabilities: s.instanceCapabilities(item)}
		}
		return StorageCheck{BackendID: id, Kind: item.Kind, Status: storageStatus(store.Health(ctx)), Capabilities: store.(publicstorage.CapabilityReporter).Capabilities()}
	}
	return StorageCheck{BackendID: id, Status: storageStatus(ErrStorageLocationUnknown)}
}

func validateInstanceConfig(registry *StorageRegistry, kind string, config json.RawMessage, baseURL string) error {
	settings := instanceSettings(config)
	if len(settings) == 0 {
		return errors.New("drive: storage instance configuration must be an object")
	}
	_, err := registry.Instance(kind, settings, baseURL, "validation")
	return err
}

func instanceSettings(raw json.RawMessage) StorageConfig {
	var settings StorageConfig
	_ = json.Unmarshal(raw, &settings)
	return settings
}

func jsonEqual(a, b json.RawMessage) bool {
	var left, right any
	if json.Unmarshal(a, &left) != nil || json.Unmarshal(b, &right) != nil {
		return false
	}
	leftBytes, err := json.Marshal(left)
	if err != nil {
		return false
	}
	rightBytes, err := json.Marshal(right)
	return err == nil && bytes.Equal(leftBytes, rightBytes)
}

func redactStorageConfig(raw json.RawMessage) json.RawMessage {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	redactStorageSecrets(value)
	encoded, _ := json.Marshal(value)
	return encoded
}

func redactStorageSecrets(value any) {
	fields, ok := value.(map[string]any)
	if !ok {
		return
	}
	for key, item := range fields {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") ||
			strings.Contains(lower, "privatekey") || strings.Contains(lower, "accesskey") || strings.Contains(lower, "token") {
			fields[key] = "[redacted]"
			continue
		}
		redactStorageSecrets(item)
	}
}

func mergeStorageSecrets(incomingJSON, currentJSON json.RawMessage) (json.RawMessage, error) {
	var incoming, current map[string]any
	if json.Unmarshal(incomingJSON, &incoming) != nil || json.Unmarshal(currentJSON, &current) != nil {
		return nil, publicstorage.ErrInvalidConfiguration
	}
	mergeStorageSecretFields(incoming, current)
	encoded, err := json.Marshal(incoming)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func mergeStorageSecretFields(incoming, current map[string]any) {
	for key, oldValue := range current {
		lower := strings.ToLower(key)
		secret := strings.Contains(lower, "password") || strings.Contains(lower, "secret") ||
			strings.Contains(lower, "privatekey") || strings.Contains(lower, "accesskey") || strings.Contains(lower, "token")
		newValue, present := incoming[key]
		if secret {
			text, isString := newValue.(string)
			if !present || newValue == nil || (isString && (text == "" || text == "[redacted]" || text == "********")) {
				incoming[key] = oldValue
			}
			continue
		}
		newMap, newOK := newValue.(map[string]any)
		oldMap, oldOK := oldValue.(map[string]any)
		if present && newOK && oldOK {
			mergeStorageSecretFields(newMap, oldMap)
		}
	}
}

func (s *Service) instanceCapabilities(item configuredStorageInstance) publicstorage.Capabilities {
	store, err := s.storage.Instance(item.Kind, instanceSettings(item.Config), s.instanceURL(), item.ID)
	if err != nil {
		return publicstorage.Capabilities{}
	}
	return store.(publicstorage.CapabilityReporter).Capabilities()
}

func (s *Service) updateStorageSettings(ctx context.Context, mutate func(*sqlc.Queries, map[string]json.RawMessage, *configuredStorageSet, bool) error) error {
	err := s.inTransaction(ctx, func(q *sqlc.Queries) error {
		if _, err := q.DriveStorageSettingsLock(ctx); err != nil {
			return err
		}
		encoded, err := q.MetaAdmin(ctx)
		if err != nil {
			return err
		}
		var settings struct {
			DriveStorageConfig json.RawMessage `json:"driveStorageConfig"`
		}
		if err := json.Unmarshal(encoded, &settings); err != nil {
			return err
		}
		root, configured, hasInstances, err := readConfiguredStorage(settings.DriveStorageConfig)
		if err != nil {
			return err
		}
		return mutate(q, root, &configured, hasInstances)
	})
	if err == nil {
		meta.Forget()
	}
	return err
}

func validateStorageInstanceForUpload(ctx context.Context, queries *sqlc.Queries, id, kind string, config json.RawMessage) error {
	if _, err := queries.DriveStorageSettingsLock(ctx); err != nil {
		return err
	}
	encoded, err := queries.MetaAdmin(ctx)
	if err != nil {
		return err
	}
	var settings struct {
		DriveStorageConfig json.RawMessage `json:"driveStorageConfig"`
	}
	if err := json.Unmarshal(encoded, &settings); err != nil {
		return err
	}
	_, configured, hasInstances, err := readConfiguredStorage(settings.DriveStorageConfig)
	if err != nil {
		return err
	}
	if hasInstances {
		for _, item := range configured.Instances {
			if item.ID == id && item.Kind == kind && item.Enabled && jsonEqual(item.Config, config) {
				return nil
			}
		}
	}
	return ErrStorageInstanceChanged
}
