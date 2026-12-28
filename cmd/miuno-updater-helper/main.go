/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Command miuno-updater-helper is the root-owned helper invoked through a
// fixed sudoers entry by miuno-updater. It accepts only release activation,
// rollback, service restart and healthy-status queries for the managed layout.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/PaloMiku/miuno/internal/updater"
)

const (
	updaterStateRoot  = "/var/lib/miuno-updater"
	stagedRoot        = updaterStateRoot + "/staged"
	releasesRoot      = "/data/miuno/releases"
	frontendLink      = "/data/miuno/frontend"
	emojiLink         = "/data/miuno/emoji"
	binaryLink        = "/opt/miuno/bin/miuno"
	serviceUnit       = "miuno"
	healthURL         = "http://127.0.0.1:3000/healthz"
	metaURL           = "http://127.0.0.1:3000/api/meta"
	keysDir           = "/etc/miuno-updater/keys"
	maxManifestBytes  = int64(1 << 20)
	maxSignatureBytes = int64(64 << 10)
)

var (
	releasePattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,80}$`)
	taskIDPattern  = regexp.MustCompile(`^[0-9a-f]{24}$`)
)

type helperStatus struct {
	ServiceActive  bool   `json:"serviceActive"`
	Healthy        bool   `json:"healthy"`
	CurrentRelease string `json:"currentRelease"`
	RunningVersion string `json:"runningVersion"`
	Detail         string `json:"detail,omitempty"`
}

type codedError struct {
	code string
	err  error
}

func (e *codedError) Error() string { return e.err.Error() }

func fail(code string, format string, args ...any) error {
	return &codedError{code: code, err: fmt.Errorf(format, args...)}
}

func main() {
	if os.Geteuid() != 0 {
		writeError(fail("permission_denied", "helper must run as root"))
		os.Exit(1)
	}
	if len(os.Args) < 2 {
		writeError(fail("invalid_request", "action is required"))
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "status":
		err = requireArgs(os.Args[2:], 0)
		if err == nil {
			err = printStatus()
		}
	case "restart":
		err = requireArgs(os.Args[2:], 0)
		if err == nil {
			err = restartService()
		}
		if err == nil {
			err = printStatus()
		}
	case "activate":
		err = requireArgs(os.Args[2:], 2)
		if err == nil {
			err = activate(os.Args[2], os.Args[3])
		}
		if err == nil {
			err = printStatus()
		}
	case "rollback":
		err = requireArgs(os.Args[2:], 1)
		if err == nil {
			err = rollback(os.Args[2])
		}
		if err == nil {
			err = printStatus()
		}
	default:
		err = fail("invalid_request", "unknown action")
	}
	if err != nil {
		writeError(err)
		os.Exit(1)
	}
}

func requireArgs(args []string, count int) error {
	if len(args) != count {
		return fail("invalid_request", "expected %d arguments, got %d", count, len(args))
	}
	return nil
}

func writeError(err error) {
	code := "helper_failed"
	var coded *codedError
	if errors.As(err, &coded) {
		code = coded.code
	}
	message := strings.ReplaceAll(err.Error(), "\n", " ")
	fmt.Fprintf(os.Stderr, "%s: %s\n", code, message)
}

func trustedKeys() ([]updater.TrustedKey, error) {
	entries, err := os.ReadDir(keysDir)
	if err != nil {
		return nil, fmt.Errorf("read trusted key directory: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		paths = append(paths, filepath.Join(keysDir, entry.Name()))
	}
	keys, err := updater.LoadPublicKeys(paths)
	if err != nil {
		return nil, err
	}
	return keys, nil
}

func activate(releaseID, taskID string) error {
	if !releasePattern.MatchString(releaseID) || !taskIDPattern.MatchString(taskID) {
		return fail("invalid_request", "invalid release or task identifier")
	}
	staged, err := secureChild(stagedRoot, taskID)
	if err != nil {
		return fail("invalid_request", "invalid staged release: %v", err)
	}
	// Copy the staged inputs into a root-owned directory before verifying or
	// extracting them. The updater user owns the staged tree and could replace
	// a path between the verification and the extraction otherwise.
	verifyDir, err := os.MkdirTemp("", "miuno-updater-verify-")
	if err != nil {
		return fail("helper_failed", "create verification directory: %v", err)
	}
	defer os.RemoveAll(verifyDir)
	manifestPath := filepath.Join(verifyDir, "manifest.json")
	signaturePath := manifestPath + ".minisig"
	packagePath := filepath.Join(verifyDir, "package.tar.gz")
	if err := copyRegularFile(filepath.Join(staged, "manifest.json"), manifestPath, maxManifestBytes); err != nil {
		return fail("signature_invalid", "copy staged manifest: %v", err)
	}
	stagedSignature := filepath.Join(staged, "manifest.json.minisig")
	signatureInfo, signatureErr := os.Lstat(stagedSignature)
	var manifest updater.Manifest
	switch {
	case signatureErr == nil:
		if !signatureInfo.Mode().IsRegular() {
			return fail("signature_invalid", "staged signature is not a regular file")
		}
		keys, err := trustedKeys()
		if err != nil {
			return fail("verification_failed", "%v", err)
		}
		if err := copyRegularFile(stagedSignature, signaturePath, maxSignatureBytes); err != nil {
			return fail("signature_invalid", "copy staged signature: %v", err)
		}
		manifest, _, err = updater.VerifySignedManifest(keys, manifestPath, releaseID)
		if err != nil {
			return fail("signature_invalid", "%v", err)
		}
	case errors.Is(signatureErr, os.ErrNotExist):
		manifest, _, err = updater.ReadManifestFile(manifestPath)
		if err != nil {
			return fail("verification_failed", "read staged manifest: %v", err)
		}
		source, err := updater.LoadTrustedReleaseSource(updater.TrustedReleaseSourcePath)
		if err != nil {
			return fail("verification_failed", "%v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), updater.OnlineCheckTimeout)
		defer cancel()
		release, err := updater.FetchGitHubRelease(ctx, source, releaseID)
		if err != nil {
			switch {
			case errors.Is(err, updater.ErrReleaseSource):
				return fail("source_mismatch", "%v", err)
			case errors.Is(err, updater.ErrReleaseNetwork):
				return fail("network_error", "%v", err)
			case errors.Is(err, updater.ErrReleaseTooLarge):
				return fail("check_failed", "%v", err)
			default:
				return fail("verification_failed", "%v", err)
			}
		}
		if release.Version != manifest.Version ||
			release.Channel != manifest.Channel ||
			release.PackageURL != manifest.PackageURL ||
			!strings.EqualFold(release.SHA256, manifest.SHA256) ||
			release.Size != manifest.Size ||
			release.MinSupportedVersion != manifest.MinSupportedVersion ||
			release.MigrationRollbackCompatible != manifest.MigrationRollbackCompatible ||
			release.ReleaseNotes != manifest.ReleaseNotes {
			return fail("verification_failed", "staged manifest does not match the configured GitHub release metadata")
		}
	default:
		return fail("signature_invalid", "inspect staged signature: %v", signatureErr)
	}
	if err := copyRegularFile(filepath.Join(staged, "package.tar.gz"), packagePath, manifest.Size); err != nil {
		return fail("hash_mismatch", "copy staged package: %v", err)
	}
	if err := updater.VerifyManifestPackage(manifest, packagePath); err != nil {
		return fail("hash_mismatch", "%v", err)
	}
	if err := os.MkdirAll(releasesRoot, 0o755); err != nil {
		return fail("helper_failed", "create releases directory: %v", err)
	}
	finalPath, err := releaseTargetPath(releasesRoot, releaseID)
	if err != nil {
		return fail("invalid_request", "invalid release path: %v", err)
	}
	if info, err := os.Lstat(finalPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fail("invalid_request", "release path %s is not a real directory", releaseID)
		}
		if err := validateExistingRelease(finalPath); err != nil {
			return fail("hash_mismatch", "existing release %s is invalid: %v", releaseID, err)
		}
		version, err := releaseVersion(finalPath)
		if err != nil {
			return fail("hash_mismatch", "read existing release version: %v", err)
		}
		if version != manifest.Version {
			return fail("hash_mismatch", "existing release %s reports version %q instead of %q", releaseID, version, manifest.Version)
		}
		return switchRelease(releaseID)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fail("helper_failed", "inspect release path: %v", err)
	}
	tempDir, err := os.MkdirTemp(releasesRoot, ".staging-"+releaseID+"-")
	if err != nil {
		return fail("helper_failed", "create release staging directory: %v", err)
	}
	defer os.RemoveAll(tempDir)
	if err := extractPackage(packagePath, tempDir); err != nil {
		return fail("hash_mismatch", "extract package: %v", err)
	}
	if err := validateExtractedRelease(tempDir, manifest.Version); err != nil {
		return fail("hash_mismatch", "%v", err)
	}
	version, err := releaseVersion(tempDir)
	if err != nil {
		return fail("hash_mismatch", "read extracted release version: %v", err)
	}
	if version != manifest.Version {
		return fail("hash_mismatch", "extracted release reports version %q instead of %q", version, manifest.Version)
	}
	if err := makeRootOwned(tempDir); err != nil {
		return fail("helper_failed", "set release ownership: %v", err)
	}
	if err := os.Rename(tempDir, finalPath); err != nil {
		return fail("helper_failed", "install release directory: %v", err)
	}
	return switchRelease(releaseID)
}

func rollback(releaseID string) error {
	if !releasePattern.MatchString(releaseID) {
		return fail("invalid_request", "invalid release identifier")
	}
	resolved, err := resolveReleaseID(releaseID)
	if err != nil {
		return fail("invalid_request", "%v", err)
	}
	return switchRelease(resolved)
}

// resolveReleaseID accepts either an installed release directory name or a
// semantic version. Versions let rollback reach releases installed by the
// deploy script (whose directory names include a timestamp) and adopted
// legacy layouts.
func resolveReleaseID(releaseID string) (string, error) {
	if releasePath, err := secureChild(releasesRoot, releaseID); err == nil {
		if err := validateExistingRelease(releasePath); err != nil {
			return "", err
		}
		return releaseID, nil
	}
	entries, err := os.ReadDir(releasesRoot)
	if err != nil {
		return "", fmt.Errorf("read releases directory: %w", err)
	}
	bestID := ""
	var bestTime time.Time
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !releasePattern.MatchString(name) {
			continue
		}
		releasePath, err := secureChild(releasesRoot, name)
		if err != nil {
			continue
		}
		if err := validateExistingRelease(releasePath); err != nil {
			continue
		}
		version, err := releaseVersion(releasePath)
		if err != nil || version != releaseID {
			continue
		}
		info, err := os.Lstat(releasePath)
		if err != nil {
			continue
		}
		if bestID == "" || info.ModTime().After(bestTime) || (info.ModTime().Equal(bestTime) && name > bestID) {
			bestID = name
			bestTime = info.ModTime()
		}
	}
	if bestID == "" {
		return "", fmt.Errorf("no installed release matches %q", releaseID)
	}
	return bestID, nil
}

func releaseVersion(releasePath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, filepath.Join(releasePath, "bin", "miuno"), "version").Output()
	if err != nil {
		return "", err
	}
	version := strings.TrimSpace(string(output))
	if len(version) > 128 || strings.ContainsAny(version, "\r\n") {
		return "", errors.New("release binary returned an unexpected version")
	}
	return version, nil
}

type linkSnapshot struct {
	path    string
	existed bool
	symlink bool
	target  string
	adopted string
	changed bool
}

func captureLink(path string) (*linkSnapshot, error) {
	snapshot := &linkSnapshot{path: path}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return snapshot, nil
	}
	if err != nil {
		return nil, err
	}
	snapshot.existed = true
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return nil, err
		}
		snapshot.symlink = true
		snapshot.target = target
	}
	return snapshot, nil
}

func (snapshot *linkSnapshot) restore() error {
	if !snapshot.changed && snapshot.adopted == "" {
		return nil
	}
	if err := os.Remove(snapshot.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove switched path %s: %w", snapshot.path, err)
	}
	if !snapshot.existed {
		return nil
	}
	if snapshot.adopted != "" {
		if err := os.MkdirAll(filepath.Dir(snapshot.path), 0o755); err != nil {
			return err
		}
		return os.Rename(snapshot.adopted, snapshot.path)
	}
	if snapshot.symlink {
		return swapLink(snapshot.path, snapshot.target)
	}
	return errors.New("cannot restore a managed path that was not adopted")
}

func restoreSnapshots(snapshots []*linkSnapshot) error {
	var joined error
	for i := len(snapshots) - 1; i >= 0; i-- {
		if err := snapshots[i].restore(); err != nil {
			joined = errors.Join(joined, err)
		}
	}
	return joined
}

func switchRelease(releaseID string) error {
	targetDir := filepath.Join(releasesRoot, releaseID)
	if err := validateExistingRelease(targetDir); err != nil {
		return fail("invalid_request", "%v", err)
	}
	targetVersion, err := releaseVersion(targetDir)
	if err != nil {
		return fail("hash_mismatch", "read release %s version: %v", releaseID, err)
	}
	if strings.TrimSpace(targetVersion) == "" || (updater.ValidVersion(releaseID) && targetVersion != releaseID) {
		return fail("hash_mismatch", "release %s reports version %q", releaseID, targetVersion)
	}
	legacyID := "legacy-" + time.Now().UTC().Format("20060102-150405.000000000")
	linkPaths := []string{frontendLink, binaryLink, emojiLink}
	snapshots := make([]*linkSnapshot, 0, len(linkPaths))
	for _, path := range linkPaths {
		snapshot, err := captureLink(path)
		if err != nil {
			return fail("helper_failed", "inspect managed link %s: %v", path, err)
		}
		snapshots = append(snapshots, snapshot)
	}
	if err := systemctl("stop", serviceUnit); err != nil {
		return fail("helper_failed", "stop %s: %v", serviceUnit, err)
	}
	failSwitch := func(code, format string, args ...any) error {
		reason := fmt.Errorf(format, args...)
		restoreErr := restoreSnapshots(snapshots)
		startErr := systemctl("start", serviceUnit)
		switch {
		case startErr != nil && restoreErr != nil:
			return fail("service_start_failed", "%v; restore managed links: %v; restart previous service: %v", reason, restoreErr, startErr)
		case startErr != nil:
			return fail("service_start_failed", "%v; restart previous service: %v", reason, startErr)
		case restoreErr != nil:
			return fail(code, "%v; restored service but managed link restoration failed: %v", reason, restoreErr)
		default:
			return fail(code, "%v; previous release links restored and service restarted", reason)
		}
	}
	adopt := func(snapshot *linkSnapshot, kind string) error {
		adopted, err := adoptPath(snapshot.path, kind, legacyID)
		if err != nil {
			return err
		}
		if adopted != "" {
			snapshot.adopted = adopted
			snapshot.changed = true
		}
		return nil
	}
	if err := adopt(snapshots[0], "frontend"); err != nil {
		return failSwitch("helper_failed", "adopt frontend link: %v", err)
	}
	if err := adopt(snapshots[1], "bin/miuno"); err != nil {
		return failSwitch("helper_failed", "adopt binary link: %v", err)
	}
	emojiPath := filepath.Join(targetDir, "emoji", "fluent-emoji")
	emojiShim := filepath.Join(targetDir, "emoji", "twemoji")
	if directoryExists(emojiPath) && directoryExists(emojiShim) {
		if err := adopt(snapshots[2], "emoji"); err != nil {
			return failSwitch("helper_failed", "adopt emoji link: %v", err)
		}
		snapshots[2].changed = true
		if err := swapLink(emojiLink, filepath.Join(targetDir, "emoji")); err != nil {
			return failSwitch("helper_failed", "switch emoji link: %v", err)
		}
	}
	snapshots[0].changed = true
	if err := swapLink(frontendLink, filepath.Join(targetDir, "frontend")); err != nil {
		return failSwitch("helper_failed", "switch frontend link: %v", err)
	}
	snapshots[1].changed = true
	if err := swapLink(binaryLink, filepath.Join(targetDir, "bin", "miuno")); err != nil {
		return failSwitch("helper_failed", "switch binary link: %v", err)
	}
	if err := systemctl("start", serviceUnit); err != nil {
		return failSwitch("service_start_failed", "start %s with release %s: %v", serviceUnit, releaseID, err)
	}
	return nil
}

func restartService() error {
	if err := systemctl("restart", serviceUnit); err != nil {
		return fail("service_start_failed", "restart %s: %v", serviceUnit, err)
	}
	return nil
}

func systemctl(action, unit string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/systemctl", action, unit).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func currentRelease() string {
	target, err := os.Readlink(frontendLink)
	if err != nil {
		return ""
	}
	cleanTarget := filepath.Clean(target)
	cleanRoot := filepath.Clean(releasesRoot)
	if !strings.HasPrefix(cleanTarget, cleanRoot+string(filepath.Separator)) {
		return ""
	}
	relative := strings.TrimPrefix(cleanTarget, cleanRoot+string(filepath.Separator))
	parts := strings.Split(relative, string(filepath.Separator))
	if len(parts) < 2 || parts[0] == "" {
		return ""
	}
	return parts[0]
}

func printStatus() error {
	status := helperStatus{CurrentRelease: currentRelease()}
	activeCtx, activeCancel := context.WithTimeout(context.Background(), 3*time.Second)
	command := exec.CommandContext(activeCtx, "/usr/bin/systemctl", "is-active", "--quiet", serviceUnit)
	if err := command.Run(); err == nil {
		status.ServiceActive = true
	} else {
		status.Detail = "service is not active"
	}
	activeCancel()
	if status.ServiceActive {
		healthCtx, healthCancel := context.WithTimeout(context.Background(), 3*time.Second)
		request, err := http.NewRequestWithContext(healthCtx, http.MethodGet, healthURL, nil)
		if err == nil {
			client := &http.Client{Timeout: 3 * time.Second}
			response, reqErr := client.Do(request)
			if reqErr == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
				response.Body.Close()
				status.Healthy = response.StatusCode == http.StatusOK
				if !status.Healthy {
					status.Detail = fmt.Sprintf("health endpoint answered %d", response.StatusCode)
				}
			} else if status.Detail == "" {
				status.Detail = reqErr.Error()
			}
		}
		healthCancel()
	}
	if status.Healthy {
		versionCtx, versionCancel := context.WithTimeout(context.Background(), 3*time.Second)
		version, err := fetchRunningVersion(versionCtx)
		versionCancel()
		if err != nil {
			status.Healthy = false
			status.Detail = "running version check failed: " + err.Error()
		} else {
			status.RunningVersion = version
		}
	}
	encoded, err := json.Marshal(status)
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}

func fetchRunningVersion(ctx context.Context) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, metaURL, strings.NewReader(`{"detail":false}`))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("meta endpoint answered %d", response.StatusCode)
	}
	var payload struct {
		Version string `json:"version"`
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if err := decoder.Decode(&payload); err != nil {
		return "", fmt.Errorf("decode meta version: %w", err)
	}
	if strings.TrimSpace(payload.Version) == "" {
		return "", errors.New("meta endpoint returned no version")
	}
	return payload.Version, nil
}

// copyRegularFile copies one bounded regular file without following a symlink
// at the source path, and creates the destination exclusively so a pre-existing
// link cannot redirect the write.
func copyRegularFile(source, destination string, limit int64) error {
	if limit < 0 {
		return errors.New("invalid copy limit")
	}
	input, err := os.OpenFile(source, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("source is not a regular file")
	}
	if info.Size() < 0 || info.Size() > limit {
		return fmt.Errorf("source size %d exceeds limit %d", info.Size(), limit)
	}
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(output, io.LimitReader(input, info.Size()+1))
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != info.Size() {
		return fmt.Errorf("copied %d bytes, expected %d", written, info.Size())
	}
	return nil
}

// releaseTargetPath validates a new or existing managed release directory
// name without requiring the child to exist yet.
func releaseTargetPath(root, name string) (string, error) {
	if filepath.Base(name) != name || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return "", errors.New("path component is not a single safe name")
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("managed root is not a real directory")
	}
	return filepath.Join(root, name), nil
}

func secureChild(root, name string) (string, error) {
	if filepath.Base(name) != name || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return "", errors.New("path component is not a single safe name")
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("managed root is not a real directory")
	}
	child := filepath.Join(root, name)
	info, err := os.Lstat(child)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("managed path is a symlink")
	}
	if !info.IsDir() {
		return "", errors.New("managed path is not a directory")
	}
	return child, nil
}

func extractPackage(packagePath, destination string) error {
	packageInfo, err := os.Lstat(packagePath)
	if err != nil {
		return err
	}
	if !packageInfo.Mode().IsRegular() {
		return errors.New("package is not a regular file")
	}
	file, err := os.Open(packagePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar header: %w", err)
		}
		clean := filepath.Clean(header.Name)
		if clean == "." || filepath.IsAbs(header.Name) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || clean == ".." || strings.Contains(header.Name, "\\") {
			return fmt.Errorf("unsafe archive path %q", header.Name)
		}
		target := filepath.Join(destination, clean)
		if !strings.HasPrefix(target, filepath.Clean(destination)+string(filepath.Separator)) {
			return fmt.Errorf("archive path escapes destination %q", header.Name)
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 {
				return errors.New("negative file size in archive")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.CopyN(out, reader, header.Size); err != nil {
				out.Close()
				return fmt.Errorf("extract %q: %w", header.Name, err)
			}
			closeErr := out.Close()
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("archive entry %q has forbidden type", header.Name)
		}
	}
}

func validateExtractedRelease(root, version string) error {
	binary := filepath.Join(root, "bin", "miuno")
	info, err := os.Lstat(binary)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("bin/miuno is missing or not a regular file")
	}
	if info.Size() < 4 {
		return errors.New("bin/miuno is not an ELF executable")
	}
	file, err := os.Open(binary)
	if err != nil {
		return err
	}
	var magic [4]byte
	_, readErr := io.ReadFull(file, magic[:])
	file.Close()
	if readErr != nil || string(magic[:]) != "\x7fELF" {
		return errors.New("bin/miuno is not an ELF executable")
	}
	for _, path := range []string{"frontend/vite/manifest.json", "frontend/vite/loader/boot.js"} {
		item, err := os.Lstat(filepath.Join(root, path))
		if err != nil || !item.Mode().IsRegular() {
			return fmt.Errorf("%s is missing or not a regular file", path)
		}
	}
	for _, path := range []string{"frontend/vite", "frontend/embed_vite", "frontend/dist", "frontend/sw", "frontend/client"} {
		item, err := os.Lstat(filepath.Join(root, path))
		if err != nil || !item.IsDir() {
			return fmt.Errorf("%s is missing or not a directory", path)
		}
	}
	_ = version
	return nil
}

func validateExistingRelease(path string) error {
	if err := validateExtractedRelease(path, ""); err != nil {
		return err
	}
	info, err := os.Lstat(filepath.Join(path, "bin", "miuno"))
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("release binary is invalid")
	}
	return nil
}

func makeRootOwned(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := os.Lchown(path, 0, 0); err != nil {
			return err
		}
		if entry.IsDir() || path == filepath.Join(root, "bin", "miuno") {
			return os.Chmod(path, 0o755)
		}
		return os.Chmod(path, 0o644)
	})
}

func adoptPath(link, kind, legacyID string) (string, error) {
	info, err := os.Lstat(link)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(link); err == nil && isWithinReleases(target) {
			return "", nil
		}
	}
	adopted := filepath.Join(releasesRoot, legacyID, kind)
	if err := os.MkdirAll(filepath.Dir(adopted), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(link, adopted); err != nil {
		return "", err
	}
	return adopted, nil
}

func isWithinReleases(target string) bool {
	cleanTarget := filepath.Clean(target)
	cleanRoot := filepath.Clean(releasesRoot)
	return strings.HasPrefix(cleanTarget, cleanRoot+string(filepath.Separator))
}

func swapLink(link, target string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	temp := link + ".new-" + fmt.Sprintf("%d", os.Getpid())
	_ = os.Remove(temp)
	if err := os.Symlink(target, temp); err != nil {
		return err
	}
	if err := os.Rename(temp, link); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func directoryExists(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}
