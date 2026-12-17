/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"encoding/json"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/meta"
)

// configuresStorageProvider reports whether the configuration file names a
// storage provider. A provider named there takes precedence over the
// administration settings stored in the database.
func (s *Service) configuresStorageProvider() bool {
	return s != nil && s.cfg != nil && s.cfg.Drive.ConfiguresStorageProvider()
}

// effectiveMeta applies the storage settings of the configuration file to a
// snapshot of the instance settings. Fields the file leaves out keep the
// value of the database.
func (s *Service) effectiveMeta(instance *meta.Meta) *meta.Meta {
	if instance == nil || s == nil || s.cfg == nil {
		return instance
	}
	driveCfg := s.cfg.Drive
	result := *instance
	if driveCfg.Folder != "" {
		result.DriveFolder = driveCfg.Folder
	}
	if driveCfg.BaseURL != "" {
		baseURL := driveCfg.BaseURL
		result.DriveBaseURL = &baseURL
	}
	if driveCfg.AllowNonDurableWrites != nil {
		result.DriveAllowNonDurableWrites = *driveCfg.AllowNonDurableWrites
	}
	if driveCfg.ConfiguresStorageProvider() {
		result.DriveStorageBackend = ""
		if driveCfg.StorageBackend != nil {
			result.DriveStorageBackend = *driveCfg.StorageBackend
		}
		result.DriveStorageConfig = s.configuredStorageConfig(nil)
		switch {
		case driveCfg.UseObjectStorage != nil:
			result.UseObjectStorage = *driveCfg.UseObjectStorage
		case driveCfg.StorageBackend == nil && driveCfg.ObjectStorage != nil:
			result.UseObjectStorage = true
		default:
			result.UseObjectStorage = false
		}
		if object := driveCfg.ObjectStorage; object != nil {
			applyObjectStorageConfig(&result, object)
		}
	}
	return &result
}

func applyObjectStorageConfig(result *meta.Meta, object *config.DriveObjectStorageConfig) {
	if object.Bucket != nil {
		value := *object.Bucket
		result.ObjectStorageBucket = &value
	}
	if object.Prefix != nil {
		value := *object.Prefix
		result.ObjectStoragePrefix = &value
	}
	if object.BaseURL != nil {
		value := *object.BaseURL
		result.ObjectStorageBaseURL = &value
	}
	if object.Endpoint != nil {
		value := *object.Endpoint
		result.ObjectStorageEndpoint = &value
	}
	if object.Region != nil {
		value := *object.Region
		result.ObjectStorageRegion = &value
	}
	if object.AccessKey != nil {
		value := *object.AccessKey
		result.ObjectStorageAccessKey = &value
	}
	if object.SecretKey != nil {
		value := *object.SecretKey
		result.ObjectStorageSecretKey = &value
	}
	if object.Port != nil {
		value := *object.Port
		result.ObjectStoragePort = &value
	}
	if object.UseSSL != nil {
		result.ObjectStorageUseSSL = *object.UseSSL
	}
	if object.UseProxy != nil {
		result.ObjectStorageUseProxy = *object.UseProxy
	}
	if object.SetPublicRead != nil {
		result.ObjectStorageSetPublicRead = *object.SetPublicRead
	}
	if object.S3ForcePathStyle != nil {
		result.ObjectStorageS3ForcePathStyle = *object.S3ForcePathStyle
	}
}

func (s *Service) loadMeta(ctx context.Context) (*meta.Meta, error) {
	instance, err := meta.Load(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	return s.effectiveMeta(instance), nil
}

// configuredStorageConfig returns the storage configuration of the
// configuration file when it names one, and the database configuration
// otherwise.
func (s *Service) configuredStorageConfig(database json.RawMessage) json.RawMessage {
	if s != nil && s.cfg != nil && s.cfg.Drive.StorageConfig != nil {
		if encoded, err := json.Marshal(s.cfg.Drive.StorageConfig); err == nil {
			return encoded
		}
	}
	if database == nil {
		return json.RawMessage(`{}`)
	}
	return database
}

// metaSnapshots returns the effective settings followed by the database
// settings. Both are needed while files written under the previous provider
// remain readable after the configuration file takes over.
func (s *Service) metaSnapshots(instance *meta.Meta) []*meta.Meta {
	effective := s.effectiveMeta(instance)
	if effective == instance {
		return []*meta.Meta{instance}
	}
	return []*meta.Meta{effective, instance}
}
