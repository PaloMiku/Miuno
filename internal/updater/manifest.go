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

// VerifyManifest checks a detached minisign signature and validates the signed manifest.
func VerifyManifest(keys []TrustedKey, data, signature []byte) (Manifest, error) {
	if _, err := VerifyDetached(keys, data, signature); err != nil {
		return Manifest{}, err
	}
	manifest, err := ParseManifest(data)
	if err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// ParseManifest decodes and validates a release manifest.
func ParseManifest(data []byte) (Manifest, error) {
	var manifest Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("updater: invalid manifest JSON: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return Manifest{}, errors.New("updater: manifest has trailing data")
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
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
