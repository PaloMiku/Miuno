/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package updater

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	// ReleaseManifestName is the pinned manifest filename used for staging.
	ReleaseManifestName = "manifest.json"
	// OnlineCheckTimeout bounds one explicit online update check.
	OnlineCheckTimeout = 45 * time.Second
	// OnlineFetchTimeout bounds one GitHub API request.
	OnlineFetchTimeout = 15 * time.Second
	// OnlineDownloadTimeout bounds one online package download.
	OnlineDownloadTimeout = 10 * time.Minute
	// TrustedReleaseSourcePath is the root-owned file read by the privileged
	// helper to independently verify unsigned manifests generated from GitHub.
	TrustedReleaseSourcePath = "/etc/miuno-updater/release-source"
)

const (
	githubAPIBase        = "https://api.github.com"
	maxGitHubAPIBytes    = int64(8 << 20)
	maxGitHubReleasePage = 10
)

var (
	// ErrReleaseSource reports a release source or asset URL outside the
	// configured GitHub repository.
	ErrReleaseSource = errors.New("updater: release URL does not match the configured GitHub repository")
	// ErrReleaseNetwork reports a failed GitHub API or package request.
	ErrReleaseNetwork = errors.New("updater: release network request failed")
	// ErrReleaseTooLarge reports a response exceeding its allowed size.
	ErrReleaseTooLarge = errors.New("updater: release response is too large")
	// ErrReleaseVerification reports invalid GitHub release metadata or a
	// downloaded package failing size or hash checks.
	ErrReleaseVerification = errors.New("updater: release metadata or package failed verification")
)

var githubNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// GitHubRepo identifies the trusted GitHub repository that publishes releases.
type GitHubRepo struct {
	Owner string
	Repo  string
}

// String returns the normalized repository URL.
func (r GitHubRepo) String() string {
	return "https://github.com/" + r.Owner + "/" + r.Repo
}

// ParseReleaseSource parses and validates a GitHub repository URL such as
// https://github.com/owner/repository.
func ParseReleaseSource(raw string) (GitHubRepo, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return GitHubRepo{}, fmt.Errorf("%w: release source is not configured", ErrReleaseSource)
	}
	parsed, err := url.Parse(value)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), "github.com") ||
		parsed.Port() != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" ||
		parsed.RawPath != "" {
		return GitHubRepo{}, fmt.Errorf("%w: release source must be a GitHub repository URL (https://github.com/<owner>/<repository>)", ErrReleaseSource)
	}
	repoPath := strings.TrimPrefix(parsed.Path, "/")
	if strings.HasSuffix(repoPath, "/") {
		repoPath = strings.TrimSuffix(repoPath, "/")
	}
	parts := strings.Split(repoPath, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || parts[0] == "." || parts[0] == ".." || parts[1] == "." || parts[1] == ".." ||
		!githubNamePattern.MatchString(parts[0]) || !githubNamePattern.MatchString(parts[1]) {
		return GitHubRepo{}, fmt.Errorf("%w: release source must be a GitHub repository URL (https://github.com/<owner>/<repository>)", ErrReleaseSource)
	}
	return GitHubRepo{Owner: parts[0], Repo: parts[1]}, nil
}

// ValidateReleaseSource validates the configured GitHub repository URL.
func ValidateReleaseSource(raw string) error {
	_, err := ParseReleaseSource(raw)
	return err
}

// LoadTrustedReleaseSource reads the root-owned GitHub repository URL used
// independently by the privileged helper.
func LoadTrustedReleaseSource(filePath string) (string, error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		return "", fmt.Errorf("read trusted release source: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&0o022 != 0 {
		return "", errors.New("trusted release source must be a root-owned regular file that is not group or world writable")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != 0 {
		return "", errors.New("trusted release source must be owned by root")
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("read trusted release source: %w", err)
	}
	value := strings.TrimSpace(string(data))
	if err := ValidateReleaseSource(value); err != nil {
		return "", err
	}
	return value, nil
}

type githubReleaseResponse struct {
	TagName    string              `json:"tag_name"`
	Draft      bool                `json:"draft"`
	Prerelease bool                `json:"prerelease"`
	Body       string              `json:"body"`
	Assets     []githubAssetRecord `json:"assets"`
}

type githubAssetRecord struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	State              string `json:"state"`
	Digest             string `json:"digest"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func githubChannel(version string) (string, bool) {
	base := version
	if index := strings.IndexByte(base, '+'); index >= 0 {
		base = base[:index]
	}
	_, prerelease, hasPrerelease := strings.Cut(base, "-")
	if !hasPrerelease {
		return ChannelStable, true
	}
	for _, channel := range []string{ChannelBeta, ChannelRC} {
		prefix := channel + "."
		if strings.HasPrefix(prerelease, prefix) && numericSuffix(prerelease[len(prefix):]) {
			return channel, true
		}
	}
	return "", false
}

func numericSuffix(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func versionFromGitHubTag(tag string) (string, string, bool) {
	if !strings.HasPrefix(tag, "v") {
		return "", "", false
	}
	version := strings.TrimPrefix(tag, "v")
	if !ValidVersion(version) {
		return "", "", false
	}
	channel, ok := githubChannel(version)
	if !ok {
		return "", "", false
	}
	return version, channel, true
}

func githubReleaseAssetName(version string) string {
	return fmt.Sprintf("miuno-v%s-linux-%s-full.tar.gz", version, runtime.GOARCH)
}

func parseGitHubDigest(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(strings.ToLower(value), "sha256:") {
		return "", false
	}
	digest := strings.ToLower(strings.TrimPrefix(value, value[:len("sha256:")]))
	if len(digest) != sha256.Size*2 {
		return "", false
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", false
	}
	return digest, true
}

func truncateReleaseNotes(value string) string {
	if len(value) <= MaxReleaseNotesBytes {
		return value
	}
	data := []byte(value[:MaxReleaseNotesBytes])
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
	}
	return string(data)
}

func githubReleaseFromAPI(repo GitHubRepo, raw githubReleaseResponse, version, channel string) (Release, error) {
	if raw.Draft {
		return Release{}, fmt.Errorf("%w: release is a draft", ErrReleaseVerification)
	}
	if !strings.HasPrefix(raw.TagName, "v") || strings.TrimPrefix(raw.TagName, "v") != version {
		return Release{}, fmt.Errorf("%w: release tag %q does not match version %q", ErrReleaseVerification, raw.TagName, version)
	}
	assetName := githubReleaseAssetName(version)
	var asset *githubAssetRecord
	for i := range raw.Assets {
		if raw.Assets[i].Name == assetName {
			if asset != nil {
				return Release{}, fmt.Errorf("%w: duplicate release asset %q", ErrReleaseVerification, assetName)
			}
			asset = &raw.Assets[i]
		}
	}
	if asset == nil {
		return Release{}, fmt.Errorf("%w: release %s has no %s asset", ErrReleaseVerification, version, assetName)
	}
	if asset.State != "" && asset.State != "uploaded" {
		return Release{}, fmt.Errorf("%w: release asset %q is not uploaded", ErrReleaseVerification, assetName)
	}
	if asset.Size <= 0 || asset.Size == math.MaxInt64 {
		return Release{}, fmt.Errorf("%w: release asset %q has an invalid size", ErrReleaseVerification, assetName)
	}
	digest, ok := parseGitHubDigest(asset.Digest)
	if !ok {
		return Release{}, fmt.Errorf("%w: release asset %q has no valid sha256 digest", ErrReleaseVerification, assetName)
	}
	if err := validateGitHubAssetURL(repo, asset.BrowserDownloadURL, version, assetName); err != nil {
		return Release{}, err
	}
	return Release{
		Version:                     version,
		Channel:                     channel,
		PackageURL:                  asset.BrowserDownloadURL,
		SHA256:                      digest,
		Size:                        asset.Size,
		MinSupportedVersion:         "0.0.0",
		MigrationRollbackCompatible: false,
		ReleaseNotes:                truncateReleaseNotes(raw.Body),
	}, nil
}

func validateGitHubAssetURL(repo GitHubRepo, target, version, assetName string) error {
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), "github.com") ||
		parsed.Port() != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawPath != "" {
		return ErrReleaseSource
	}
	expected := "/" + repo.Owner + "/" + repo.Repo + "/releases/download/v" + version + "/" + assetName
	if !strings.EqualFold(parsed.Path, expected) {
		return ErrReleaseSource
	}
	return nil
}

// ValidateReleaseURL reports whether target is a GitHub release download URL
// in the configured repository.
func ValidateReleaseURL(releaseSource, target string) error {
	repo, err := ParseReleaseSource(releaseSource)
	if err != nil {
		return err
	}
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), "github.com") ||
		parsed.Port() != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawPath != "" {
		return ErrReleaseSource
	}
	prefix := "/" + repo.Owner + "/" + repo.Repo + "/releases/download/"
	if !strings.HasPrefix(strings.ToLower(parsed.Path), strings.ToLower(prefix)) || len(parsed.Path) <= len(prefix) {
		return ErrReleaseSource
	}
	return nil
}

func githubAPIClient() *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: OnlineFetchTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   OnlineFetchTimeout,
		ResponseHeaderTimeout: OnlineFetchTimeout,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          4,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("%w: too many redirects", ErrReleaseSource)
			}
			if !strings.EqualFold(request.URL.Scheme, "https") || !strings.EqualFold(request.URL.Hostname(), "api.github.com") || request.URL.User != nil {
				return ErrReleaseSource
			}
			return nil
		},
	}
}

func fetchGitHubAPI(ctx context.Context, target string, maxBytes int64) ([]byte, int, error) {
	requestCtx, cancel := context.WithTimeout(ctx, OnlineFetchTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", "miuno-updater")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	client := githubAPIClient()
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, ErrReleaseSource) {
			return nil, 0, err
		}
		return nil, 0, fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return nil, response.StatusCode, fmt.Errorf("%w: GitHub API status %d", ErrReleaseNetwork, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return nil, response.StatusCode, fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, response.StatusCode, ErrReleaseTooLarge
	}
	return data, response.StatusCode, nil
}

// ListGitHubReleases returns the complete valid release list for the selected
// channel from GitHub Releases, newest first. Drafts, unsupported tags,
// releases for other channels and releases without a complete package asset
// for the current architecture are omitted.
func ListGitHubReleases(ctx context.Context, releaseSource, channel string) ([]Release, error) {
	repo, err := ParseReleaseSource(releaseSource)
	if err != nil {
		return nil, err
	}
	if !ValidChannel(channel) {
		return nil, fmt.Errorf("updater: channel %q is not supported", channel)
	}
	releases := make([]Release, 0)
	seen := make(map[string]struct{})
	for page := 1; page <= maxGitHubReleasePage; page++ {
		target := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=100&page=%d", githubAPIBase, url.PathEscape(repo.Owner), url.PathEscape(repo.Repo), page)
		data, _, err := fetchGitHubAPI(ctx, target, maxGitHubAPIBytes)
		if err != nil {
			return nil, err
		}
		var records []githubReleaseResponse
		if err := json.Unmarshal(data, &records); err != nil {
			return nil, fmt.Errorf("%w: decode GitHub releases: %v", ErrReleaseVerification, err)
		}
		if len(records) == 0 {
			break
		}
		for _, record := range records {
			if record.Draft {
				continue
			}
			version, releaseChannel, ok := versionFromGitHubTag(record.TagName)
			if !ok || releaseChannel != channel {
				continue
			}
			if _, duplicate := seen[version]; duplicate {
				continue
			}
			release, err := githubReleaseFromAPI(repo, record, version, releaseChannel)
			if err != nil {
				continue
			}
			seen[version] = struct{}{}
			releases = append(releases, release)
		}
		if len(records) < 100 {
			break
		}
	}
	sort.Slice(releases, func(i, j int) bool {
		order, err := CompareVersions(releases[i].Version, releases[j].Version)
		if err != nil {
			return releases[i].Version > releases[j].Version
		}
		return order > 0
	})
	return releases, nil
}

// FetchGitHubRelease reads the verified metadata of one exact GitHub Release.
func FetchGitHubRelease(ctx context.Context, releaseSource, version string) (Release, error) {
	repo, err := ParseReleaseSource(releaseSource)
	if err != nil {
		return Release{}, err
	}
	if strings.HasPrefix(version, "v") || !ValidVersion(version) {
		return Release{}, fmt.Errorf("%w: version %q is invalid", ErrReleaseVerification, version)
	}
	releaseChannel, ok := githubChannel(version)
	if !ok {
		return Release{}, fmt.Errorf("%w: release version %q has an unsupported channel", ErrReleaseVerification, version)
	}
	target := fmt.Sprintf("%s/repos/%s/%s/releases/tags/v%s", githubAPIBase, url.PathEscape(repo.Owner), url.PathEscape(repo.Repo), url.PathEscape(version))
	data, status, err := fetchGitHubAPI(ctx, target, maxGitHubAPIBytes)
	if err != nil {
		if status == http.StatusNotFound || status == http.StatusUnprocessableEntity {
			return Release{}, fmt.Errorf("%w: GitHub release %s was not found", ErrReleaseVerification, version)
		}
		return Release{}, err
	}
	var record githubReleaseResponse
	if err := json.Unmarshal(data, &record); err != nil {
		return Release{}, fmt.Errorf("%w: decode GitHub release: %v", ErrReleaseVerification, err)
	}
	return githubReleaseFromAPI(repo, record, version, releaseChannel)
}

// DownloadReleaseFile downloads a GitHub release asset into destPath, enforcing
// the verified size and SHA-256 digest before atomically installing the file.
func DownloadReleaseFile(ctx context.Context, releaseSource, target, destPath string, expectedSize int64, expectedSHA256 string, headerTimeout time.Duration) error {
	if expectedSize <= 0 || expectedSize == math.MaxInt64 || headerTimeout <= 0 {
		return errors.New("updater: invalid release download limits")
	}
	if err := ValidateReleaseURL(releaseSource, target); err != nil {
		return err
	}
	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	decoded, err := hex.DecodeString(expected)
	if err != nil || len(decoded) != sha256.Size {
		return fmt.Errorf("%w: invalid expected digest", ErrReleaseVerification)
	}
	downloadCtx, cancel := context.WithTimeout(ctx, OnlineDownloadTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(downloadCtx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", "miuno-updater")
	httpClient := downloadHTTPClient(headerTimeout)
	defer httpClient.CloseIdleConnections()
	response, err := httpClient.Do(request)
	if err != nil {
		if errors.Is(err, ErrReleaseSource) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP status %d", ErrReleaseNetwork, response.StatusCode)
	}
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(destPath)+".part-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o640); err != nil {
		temp.Close()
		return err
	}
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(temp, hash), io.LimitReader(response.Body, expectedSize+1))
	if err != nil {
		temp.Close()
		return fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	if written != expectedSize {
		temp.Close()
		return fmt.Errorf("%w: package size does not match the release metadata", ErrReleaseVerification)
	}
	if subtle.ConstantTimeCompare(hash.Sum(nil), decoded) != 1 {
		temp.Close()
		return fmt.Errorf("%w: package SHA-256 does not match the release metadata", ErrReleaseVerification)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, destPath); err != nil {
		return err
	}
	return nil
}

func downloadHTTPClient(headerTimeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: OnlineFetchTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   OnlineFetchTimeout,
		ResponseHeaderTimeout: headerTimeout,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          4,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("%w: too many redirects", ErrReleaseSource)
			}
			return validateGitHubDownloadRedirect(request.URL)
		},
	}
}

func validateGitHubDownloadRedirect(parsed *url.URL) error {
	if parsed == nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil || parsed.Fragment != "" || parsed.Hostname() == "" {
		return ErrReleaseSource
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com") {
		return ErrReleaseSource
	}
	return nil
}
