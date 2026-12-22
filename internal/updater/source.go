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
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// ReleaseManifestName is the signed manifest filename below a channel path.
	ReleaseManifestName = "manifest.json"
	// OnlineCheckTimeout bounds one explicit online update check.
	OnlineCheckTimeout = 45 * time.Second
	// OnlineFetchTimeout bounds one manifest or signature HTTP request.
	OnlineFetchTimeout = 15 * time.Second
	// OnlineDownloadTimeout bounds one online package download.
	OnlineDownloadTimeout = 10 * time.Minute
)

var (
	// ErrReleaseSource reports a release URL outside the configured HTTPS source.
	ErrReleaseSource = errors.New("updater: release URL does not match the configured release source")
	// ErrReleaseNetwork reports a failed release network request.
	ErrReleaseNetwork = errors.New("updater: release network request failed")
	// ErrReleaseTooLarge reports a response exceeding its allowed size.
	ErrReleaseTooLarge = errors.New("updater: release response is too large")
	// ErrReleaseVerification reports a downloaded package failing signed size or hash checks.
	ErrReleaseVerification = errors.New("updater: downloaded release failed verification")
)

// ValidateReleaseSource validates the configured HTTPS release source and
// returns its normalized URL.
func ValidateReleaseSource(raw string) (*url.URL, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, errors.New("updater: release source is not configured")
	}
	parsed, err := url.Parse(value)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("updater: release source must be an absolute HTTPS URL without user information, query or fragment")
	}
	if _, err := normalizedPort(parsed); err != nil {
		return nil, err
	}
	parsed.Scheme = "https"
	parsed.Host = normalizedHost(parsed)
	parsed.Path = cleanReleasePath(parsed.Path)
	parsed.RawPath = ""
	return parsed, nil
}

// ReleaseManifestURL returns the manifest URL of one channel under the
// configured HTTPS source.
func ReleaseManifestURL(releaseSource, channel string) (string, error) {
	if !ValidChannel(channel) {
		return "", fmt.Errorf("updater: channel %q is not supported", channel)
	}
	base, err := ValidateReleaseSource(releaseSource)
	if err != nil {
		return "", err
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + "/" + channel + "/" + ReleaseManifestName
	base.RawPath = ""
	return base.String(), nil
}

// ValidateReleaseURL reports whether target is an HTTPS URL on the same origin
// as releaseSource and below its path prefix.
func ValidateReleaseURL(releaseSource, target string) error {
	base, err := ValidateReleaseSource(releaseSource)
	if err != nil {
		return err
	}
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return ErrReleaseSource
	}
	if _, err := normalizedPort(parsed); err != nil {
		return ErrReleaseSource
	}
	if !strings.EqualFold(base.Hostname(), parsed.Hostname()) || base.Port() != parsed.Port() && !(isDefaultHTTPSPort(base.Port()) && isDefaultHTTPSPort(parsed.Port())) {
		return ErrReleaseSource
	}
	if parsed.RawPath != "" || cleanReleasePath(parsed.Path) != parsed.Path {
		return ErrReleaseSource
	}
	basePrefix := strings.TrimSuffix(base.Path, "/") + "/"
	if basePrefix != "/" && !strings.HasPrefix(parsed.Path, basePrefix) {
		return ErrReleaseSource
	}
	return nil
}

// FetchReleaseFile fetches one bounded release file from the configured source.
func FetchReleaseFile(ctx context.Context, releaseSource, target string, maxBytes int64, timeout time.Duration) ([]byte, error) {
	if maxBytes <= 0 || maxBytes == math.MaxInt64 || timeout <= 0 {
		return nil, errors.New("updater: invalid release fetch limits")
	}
	if err := ValidateReleaseURL(releaseSource, target); err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	request.Header.Set("Accept-Encoding", "identity")
	httpClient := releaseHTTPClient(releaseSource, 0)
	defer httpClient.CloseIdleConnections()
	response, err := httpClient.Do(request)
	if err != nil {
		if errors.Is(err, ErrReleaseSource) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP status %d", ErrReleaseNetwork, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReleaseNetwork, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrReleaseTooLarge
	}
	return data, nil
}

// DownloadReleaseFile downloads target into destPath, enforcing the signed
// size and SHA-256 digest before atomically installing the file.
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
	httpClient := releaseHTTPClient(releaseSource, headerTimeout)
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
		return fmt.Errorf("%w: package size does not match the signed manifest", ErrReleaseVerification)
	}
	if subtle.ConstantTimeCompare(hash.Sum(nil), decoded) != 1 {
		temp.Close()
		return fmt.Errorf("%w: package SHA-256 does not match the signed manifest", ErrReleaseVerification)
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

func releaseHTTPClient(releaseSource string, headerTimeout time.Duration) *http.Client {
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
			return ValidateReleaseURL(releaseSource, request.URL.String())
		},
	}
}

func normalizedPort(parsed *url.URL) (string, error) {
	port := parsed.Port()
	if port == "" {
		return "443", nil
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", errors.New("updater: release URL port is invalid")
	}
	return port, nil
}

func isDefaultHTTPSPort(port string) bool {
	return port == "" || port == "443"
}

func normalizedHost(parsed *url.URL) string {
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if port != "" && port != "443" {
		return net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func cleanReleasePath(value string) string {
	if value == "" {
		return "/"
	}
	return path.Clean("/" + strings.TrimPrefix(value, "/"))
}
