/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package updater

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var versionPattern = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){1,2}([-+][0-9A-Za-z][0-9A-Za-z.-]{0,63})?$`)

// ValidVersion reports whether value is a simple release version with an
// optional v prefix and prerelease or build suffix. It contains no path parts.
func ValidVersion(value string) bool {
	return versionPattern.MatchString(value)
}

type parsedVersion struct {
	core []int
	pre  []string
}

func parseVersion(value string) (parsedVersion, error) {
	if !ValidVersion(value) {
		return parsedVersion{}, fmt.Errorf("updater: invalid version %q", value)
	}
	value = strings.TrimPrefix(value, "v")
	if index := strings.IndexByte(value, '+'); index >= 0 {
		value = value[:index]
	}
	parts := strings.SplitN(value, "-", 2)
	coreParts := strings.Split(parts[0], ".")
	core := make([]int, 3)
	for i, part := range coreParts {
		number, err := strconv.Atoi(part)
		if err != nil {
			return parsedVersion{}, fmt.Errorf("updater: invalid version %q", value)
		}
		core[i] = number
	}
	var pre []string
	if len(parts) == 2 && parts[1] != "" {
		pre = strings.Split(parts[1], ".")
	}
	return parsedVersion{core: core, pre: pre}, nil
}

// CompareVersions compares two release versions. It returns -1 when a is older
// than b, 0 when they are equal and 1 when a is newer.
func CompareVersions(a, b string) (int, error) {
	left, err := parseVersion(a)
	if err != nil {
		return 0, err
	}
	right, err := parseVersion(b)
	if err != nil {
		return 0, err
	}
	for i := range left.core {
		if left.core[i] < right.core[i] {
			return -1, nil
		}
		if left.core[i] > right.core[i] {
			return 1, nil
		}
	}
	if len(left.pre) == 0 && len(right.pre) == 0 {
		return 0, nil
	}
	if len(left.pre) == 0 {
		return 1, nil
	}
	if len(right.pre) == 0 {
		return -1, nil
	}
	for i := 0; i < len(left.pre) && i < len(right.pre); i++ {
		if left.pre[i] == right.pre[i] {
			continue
		}
		li, lerr := strconv.Atoi(left.pre[i])
		ri, rerr := strconv.Atoi(right.pre[i])
		switch {
		case lerr == nil && rerr == nil:
			if li < ri {
				return -1, nil
			}
			return 1, nil
		case lerr == nil:
			return -1, nil
		case rerr == nil:
			return 1, nil
		case left.pre[i] < right.pre[i]:
			return -1, nil
		default:
			return 1, nil
		}
	}
	if len(left.pre) < len(right.pre) {
		return -1, nil
	}
	if len(left.pre) > len(right.pre) {
		return 1, nil
	}
	return 0, nil
}

// VerifySignedManifest reads a manifest and its adjacent detached minisign
// signature and returns the validated signed manifest and raw bytes.
func VerifySignedManifest(keys []TrustedKey, manifestPath, version string) (Manifest, []byte, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("updater: read manifest: %w", err)
	}
	signature, err := os.ReadFile(manifestPath + ".minisig")
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("updater: read manifest signature: %w", err)
	}
	manifests, err := VerifyManifests(keys, data, signature)
	if err != nil {
		return Manifest{}, nil, err
	}
	manifest, ok := SelectManifest(manifests, version)
	if !ok {
		return Manifest{}, nil, fmt.Errorf("updater: release %q missing from signed manifest", version)
	}
	return manifest, data, nil
}

// HashFile computes the lowercase SHA-256, size and reads a regular file
// without following its final path component.
func HashFile(path string) (string, int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, errors.New("updater: package or manifest must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

// VerifyManifestPackage checks that a package file matches the signed manifest.
func VerifyManifestPackage(manifest Manifest, packagePath string) error {
	digest, size, err := HashFile(packagePath)
	if err != nil {
		return err
	}
	if size != manifest.Size {
		return errors.New("updater: package size does not match the signed manifest")
	}
	expected := strings.ToLower(manifest.SHA256)
	if subtle.ConstantTimeCompare([]byte(digest), []byte(expected)) != 1 {
		return errors.New("updater: package SHA-256 does not match the signed manifest")
	}
	return nil
}

// AtomicWriteFile writes a file in the same directory and renames it over the
// target, keeping permissions explicit.
func AtomicWriteFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(mode); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
