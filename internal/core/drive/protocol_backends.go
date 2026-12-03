/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"encoding/json"

	"github.com/PaloMiku/miuno/internal/storage"
)

type protocolConfig struct {
	DriveStorageBackend  string          `json:"driveStorageBackend"`
	DriveStorageConfig   json.RawMessage `json:"driveStorageConfig"`
	DrivePreviousStorage json.RawMessage `json:"drivePreviousStorage"`
}

type previousProtocolConfig struct {
	Kind   string          `json:"kind"`
	Config json.RawMessage `json:"config"`
}

func selectedProtocol(settings StorageConfig, kind string) bool {
	var selected protocolConfig
	return settings.Decode(&selected) == nil && selected.DriveStorageBackend == kind
}

func decodeProtocolConfig[T any](settings StorageConfig) (T, error) {
	var selection protocolConfig
	if err := settings.Decode(&selection); err != nil {
		return *new(T), err
	}
	var config T
	if len(selection.DriveStorageConfig) == 0 || string(selection.DriveStorageConfig) == "null" {
		return config, storage.ErrConfig
	}
	if err := json.Unmarshal(selection.DriveStorageConfig, &config); err != nil {
		return config, storage.ErrConfig
	}
	return config, nil
}

func decodeDirectProtocolConfig[T any](settings StorageConfig) (T, error) {
	var config T
	if err := settings.Decode(&config); err != nil {
		return config, storage.ErrConfig
	}
	return config, nil
}

func protocolPrevious[T any](settings StorageConfig, kind string, baseURL string, build func(T, string) (storage.Store, error)) []storage.Store {
	var selection protocolConfig
	if settings.Decode(&selection) != nil || len(selection.DrivePreviousStorage) == 0 {
		return nil
	}
	var previous []previousProtocolConfig
	if json.Unmarshal(selection.DrivePreviousStorage, &previous) != nil {
		return nil
	}
	stores := make([]storage.Store, 0, len(previous))
	for _, item := range previous {
		if item.Kind != kind || len(item.Config) == 0 {
			continue
		}
		var config T
		if json.Unmarshal(item.Config, &config) != nil {
			continue
		}
		store, err := build(config, baseURL)
		if err == nil && store != nil && store.Kind() == kind {
			stores = append(stores, store)
		}
	}
	return stores
}

type webdavBackend struct{}

func (webdavBackend) Kind() string { return "webdav" }
func (webdavBackend) Matches(settings StorageConfig) bool {
	return selectedProtocol(settings, "webdav")
}
func (webdavBackend) SelectionPriority() int { return 10 }
func (webdavBackend) Current(settings StorageConfig, baseURL string) (storage.Store, error) {
	config, err := decodeProtocolConfig[storage.WebDAVConfig](settings)
	if err != nil {
		return nil, err
	}
	return storage.NewWebDAV(config, baseURL)
}
func (webdavBackend) NewInstance(settings StorageConfig, baseURL string) (storage.Store, error) {
	config, err := decodeDirectProtocolConfig[storage.WebDAVConfig](settings)
	if err != nil {
		return nil, err
	}
	return storage.NewWebDAV(config, baseURL)
}
func (webdavBackend) Previous(settings StorageConfig, baseURL string) []storage.Store {
	return protocolPrevious(settings, "webdav", baseURL, func(config storage.WebDAVConfig, base string) (storage.Store, error) {
		return storage.NewWebDAV(config, base)
	})
}
func (webdavBackend) ObjectID(mime, name string) (string, error) {
	id, err := newUUID()
	if err != nil {
		return "", err
	}
	return id + keyExtension(mime, name), nil
}
func (webdavBackend) StoredInternal() bool { return true }

type sftpBackend struct{}

func (sftpBackend) Kind() string                        { return "sftp" }
func (sftpBackend) Matches(settings StorageConfig) bool { return selectedProtocol(settings, "sftp") }
func (sftpBackend) SelectionPriority() int              { return 10 }
func (sftpBackend) Current(settings StorageConfig, baseURL string) (storage.Store, error) {
	config, err := decodeProtocolConfig[storage.SFTPConfig](settings)
	if err != nil {
		return nil, err
	}
	return storage.NewSFTP(config, baseURL)
}
func (sftpBackend) NewInstance(settings StorageConfig, baseURL string) (storage.Store, error) {
	config, err := decodeDirectProtocolConfig[storage.SFTPConfig](settings)
	if err != nil {
		return nil, err
	}
	return storage.NewSFTP(config, baseURL)
}
func (sftpBackend) Previous(settings StorageConfig, baseURL string) []storage.Store {
	return protocolPrevious(settings, "sftp", baseURL, func(config storage.SFTPConfig, base string) (storage.Store, error) {
		return storage.NewSFTP(config, base)
	})
}
func (sftpBackend) ObjectID(mime, name string) (string, error) {
	id, err := newUUID()
	if err != nil {
		return "", err
	}
	return id + keyExtension(mime, name), nil
}
func (sftpBackend) StoredInternal() bool { return true }

type ftpsBackend struct{}

func (ftpsBackend) Kind() string                        { return "ftps" }
func (ftpsBackend) Matches(settings StorageConfig) bool { return selectedProtocol(settings, "ftps") }
func (ftpsBackend) SelectionPriority() int              { return 10 }
func (ftpsBackend) Current(settings StorageConfig, baseURL string) (storage.Store, error) {
	config, err := decodeProtocolConfig[storage.FTPSConfig](settings)
	if err != nil {
		return nil, err
	}
	return storage.NewFTPS(config, baseURL)
}
func (ftpsBackend) NewInstance(settings StorageConfig, baseURL string) (storage.Store, error) {
	config, err := decodeDirectProtocolConfig[storage.FTPSConfig](settings)
	if err != nil {
		return nil, err
	}
	return storage.NewFTPS(config, baseURL)
}
func (ftpsBackend) Previous(settings StorageConfig, baseURL string) []storage.Store {
	return protocolPrevious(settings, "ftps", baseURL, func(config storage.FTPSConfig, base string) (storage.Store, error) {
		return storage.NewFTPS(config, base)
	})
}
func (ftpsBackend) ObjectID(mime, name string) (string, error) {
	id, err := newUUID()
	if err != nil {
		return "", err
	}
	return id + keyExtension(mime, name), nil
}
func (ftpsBackend) StoredInternal() bool { return true }

var _ StorageBackend = webdavBackend{}
var _ StorageBackend = sftpBackend{}
var _ StorageBackend = ftpsBackend{}
