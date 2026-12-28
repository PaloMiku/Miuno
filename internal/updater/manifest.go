/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package updater

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

// ManifestSchemaVersion is the schema of a signed release manifest.
const ManifestSchemaVersion = 1

// Manifest is the signed description of one release.
type Manifest struct {
	SchemaVersion               int    `json:"schemaVersion"`
	Version                     string `json:"version"`
	Channel                     string `json:"channel"`
	PackageURL                  string `json:"packageUrl"`
	SHA256                      string `json:"sha256"`
	Size                        int64  `json:"size"`
	MinSupportedVersion         string `json:"minSupportedVersion"`
	MigrationRollbackCompatible bool   `json:"migrationRollbackCompatible"`
	ReleaseNotes                string `json:"releaseNotes,omitempty"`
}

// VerifyManifests authenticates the complete document before interpreting any
// entry. A channel publishes either a single v1 manifest or an array of them.
func VerifyManifests(keys []TrustedKey, data, signature []byte) ([]Manifest, error) {
	if _, err := VerifyDetached(keys, data, signature); err != nil {
		return nil, err
	}
	data = bytes.TrimSpace(data)
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var manifests []Manifest
	if bytes.HasPrefix(data, []byte("[")) {
		if err := dec.Decode(&manifests); err != nil {
			return nil, fmt.Errorf("updater: invalid release list: %w", err)
		}
	} else {
		var manifest Manifest
		if err := dec.Decode(&manifest); err != nil {
			return nil, fmt.Errorf("updater: invalid manifest: %w", err)
		}
		manifests = []Manifest{manifest}
	}
	if !errors.Is(dec.Decode(new(any)), io.EOF) {
		return nil, errors.New("updater: manifest has trailing data")
	}
	seen := make(map[string]bool, len(manifests))
	for _, m := range manifests {
		if err := m.Validate(); err != nil {
			return nil, err
		}
		if m.Channel != manifests[0].Channel || seen[m.Version] {
			return nil, errors.New("updater: mixed channels or duplicate version in release list")
		}
		seen[m.Version] = true
	}
	return manifests, nil
}

// SelectManifest matches the exact version in an authenticated document.
func SelectManifest(manifests []Manifest, version string) (Manifest, bool) {
	for _, m := range manifests {
		if m.Version == version {
			return m, true
		}
	}
	return Manifest{}, false
}

// ReadManifestFile reads and strictly validates one unsigned pinned manifest.
func ReadManifestFile(filePath string) (Manifest, []byte, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("updater: read manifest: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(data)))
	dec.DisallowUnknownFields()
	var manifest Manifest
	if err := dec.Decode(&manifest); err != nil {
		return Manifest{}, nil, fmt.Errorf("updater: invalid manifest: %w", err)
	}
	if !errors.Is(dec.Decode(new(any)), io.EOF) {
		return Manifest{}, nil, errors.New("updater: manifest has trailing data")
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, nil, err
	}
	return manifest, data, nil
}

// Validate reports whether the manifest is complete and safe to act on.
func (m Manifest) Validate() error {
	if m.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("updater: manifest schemaVersion %d is not supported", m.SchemaVersion)
	}
	if !ValidVersion(m.Version) {
		return errors.New("updater: manifest version is invalid")
	}
	if !ValidChannel(m.Channel) {
		return fmt.Errorf("updater: manifest channel %q is not supported", m.Channel)
	}
	parsed, err := url.Parse(m.PackageURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return errors.New("updater: manifest packageUrl must be an absolute https URL")
	}
	if len(m.SHA256) != sha256.Size*2 {
		return errors.New("updater: manifest sha256 must be 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(m.SHA256); err != nil {
		return errors.New("updater: manifest sha256 must be hexadecimal")
	}
	if m.Size <= 0 {
		return errors.New("updater: manifest size must be positive")
	}
	if !ValidVersion(m.MinSupportedVersion) {
		return errors.New("updater: manifest minSupportedVersion is invalid")
	}
	if len(m.ReleaseNotes) > MaxReleaseNotesBytes {
		return errors.New("updater: manifest releaseNotes is too large")
	}
	return nil
}

// Release returns the public release view of the manifest.
func (m Manifest) Release() Release {
	return Release{
		Version:                     m.Version,
		Channel:                     m.Channel,
		PackageURL:                  m.PackageURL,
		SHA256:                      strings.ToLower(m.SHA256),
		Size:                        m.Size,
		MinSupportedVersion:         m.MinSupportedVersion,
		MigrationRollbackCompatible: m.MigrationRollbackCompatible,
		ReleaseNotes:                m.ReleaseNotes,
	}
}
