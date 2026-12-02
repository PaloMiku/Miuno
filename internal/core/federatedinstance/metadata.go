/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package federatedinstance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// MetadataRefresher reads the complete metadata of a remote instance.
type MetadataRefresher interface {
	RefreshIfStale(ctx context.Context, host string)
}

// NodeInfo is the software metadata reported by a remote instance.
type NodeInfo struct {
	SoftwareName      string
	SoftwareVersion   string
	OpenRegistrations *bool
}

// WithMetadata enables guarded discovery using the instance's network policy.
func (s *Service) WithMetadata(cfg *config.Config) *Service {
	var allowed []string
	var allowHTTP bool
	if cfg != nil {
		allowed, allowHTTP = cfg.AllowedPrivateNetworks, cfg.FederationAllowHTTP
	}
	return s.WithMetadataClient(&http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DialContext: netguard.New(allowed).DialContext}}, allowHTTP)
}

// WithMetadataClient supplies a guarded client to the metadata reader.
func (s *Service) WithMetadataClient(client *http.Client, allowHTTP bool) *Service {
	s.metadataClient, s.metadataAllowHTTP = client, allowHTTP
	return s
}

// RefreshMetadata reads and persists an instance's advertised software.
func (s *Service) RefreshMetadata(ctx context.Context, instance *Instance) error {
	if s.metadataClient == nil {
		return errors.New("nodeinfo: metadata client is not configured")
	}
	info, err := FetchNodeInfo(ctx, s.metadataClient, "https://"+instance.Host, false)
	if err != nil && s.metadataAllowHTTP {
		info, err = FetchNodeInfo(ctx, s.metadataClient, "http://"+instance.Host, true)
	}
	if err != nil {
		return err
	}
	now := sqlc.Now()
	sets := map[string]any{"softwareName": info.SoftwareName, "softwareVersion": info.SoftwareVersion, "infoUpdatedAt": now}
	if info.OpenRegistrations != nil {
		sets["openRegistrations"] = *info.OpenRegistrations
	}
	if err := s.Update(ctx, instance.ID, sets); err != nil {
		return err
	}
	instance.SoftwareName, instance.SoftwareVersion, instance.InfoUpdatedAt = &info.SoftwareName, &info.SoftwareVersion, &now.Time
	if info.OpenRegistrations != nil {
		instance.OpenRegistrations = info.OpenRegistrations
	}
	return nil
}

// RefreshMetadataIfNeeded refreshes stale entries with bounded time and concurrency.
func (s *Service) RefreshMetadataIfNeeded(ctx context.Context, instances []*Instance) {
	if s.metadataRefresher != nil {
		var nodeInfoPending []*Instance
		for _, instance := range instances {
			if instance == nil {
				continue
			}
			if !hasInstanceImageURL(instance.IconURL) && !hasInstanceImageURL(instance.FaviconURL) {
				s.metadataRefresher.RefreshIfStale(ctx, instance.Host)
			} else {
				nodeInfoPending = append(nodeInfoPending, instance)
			}
		}
		instances = nodeInfoPending
	}

	if s.metadataClient == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var pending sync.WaitGroup
	for _, instance := range instances {
		if instance == nil || (instance.SoftwareName != nil && instance.SoftwareVersion != nil && instance.InfoUpdatedAt != nil && time.Since(*instance.InfoUpdatedAt) < 24*time.Hour) {
			continue
		}
		select {
		case s.metadataSlots <- struct{}{}:
		case <-ctx.Done():
			pending.Wait()
			return
		}
		s.metadataMu.Lock()
		now := time.Now()
		if last, ok := s.metadataAttempts[instance.Host]; ok && now.Sub(last) < 15*time.Minute {
			s.metadataMu.Unlock()
			<-s.metadataSlots
			continue
		}
		if len(s.metadataAttempts) > 1024 {
			for host, last := range s.metadataAttempts {
				if now.Sub(last) >= 15*time.Minute {
					delete(s.metadataAttempts, host)
				}
			}
		}
		if len(s.metadataAttempts) >= 4096 {
			s.metadataMu.Unlock()
			<-s.metadataSlots
			continue
		}
		s.metadataAttempts[instance.Host] = now
		s.metadataMu.Unlock()
		pending.Add(1)
		go func(instance *Instance) {
			defer pending.Done()
			defer func() { <-s.metadataSlots }()
			_ = s.RefreshMetadata(ctx, instance)
		}(instance)
	}
	pending.Wait()
}

func hasInstanceImageURL(value *string) bool {
	return value != nil && strings.TrimSpace(*value) != ""
}

// WithMetadataRefresher uses the full federation metadata reader for instances
// without an icon or favicon, so a NodeInfo-only refresh cannot hide the
// missing image from the complete metadata reader.
func (s *Service) WithMetadataRefresher(refresher MetadataRefresher) *Service {
	s.metadataRefresher = refresher
	return s
}

// FetchNodeInfo follows the instance's discovery link to its NodeInfo document.
// The client must guard network addresses; all URLs and redirects stay on the
// original origin so a remote instance cannot use its metadata to probe others.
func FetchNodeInfo(ctx context.Context, client *http.Client, baseURL string, allowHTTP bool) (NodeInfo, error) {
	var result NodeInfo
	if client == nil {
		return result, errors.New("nodeinfo: HTTP client is missing")
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" || base.User != nil || base.Path != "" || base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "https" && (!allowHTTP || base.Scheme != "http")) {
		return result, errors.New("nodeinfo: invalid instance URL")
	}
	safeClient := *client
	safeClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != base.Scheme || !strings.EqualFold(req.URL.Host, base.Host) || req.URL.User != nil {
			return errors.New("nodeinfo: unsafe redirect")
		}
		return nil
	}
	get := func(target string, out any) error {
		u, err := url.Parse(target)
		if err != nil || u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) || u.User != nil {
			return errors.New("nodeinfo: unsafe document URL")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := safeClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("nodeinfo: HTTP %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
		if err != nil {
			return err
		}
		if len(body) > 1<<20 {
			return errors.New("nodeinfo: document too large")
		}
		return json.Unmarshal(body, out)
	}
	var discovery struct {
		Links []struct {
			Rel  string `json:"rel"`
			Href string `json:"href"`
		} `json:"links"`
	}
	origin := base.Scheme + "://" + base.Host
	if err := get(origin+"/.well-known/nodeinfo", &discovery); err != nil {
		return result, err
	}
	var address string
	for _, version := range []string{"2.1", "2.0", "1.0"} {
		for _, link := range discovery.Links {
			if link.Rel == "http://nodeinfo.diaspora.software/ns/schema/"+version {
				address = link.Href
				break
			}
		}
		if address != "" {
			break
		}
	}
	if address == "" {
		return result, errors.New("nodeinfo: no supported discovery link")
	}
	var document struct {
		Software struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"software"`
		OpenRegistrations *bool `json:"openRegistrations"`
	}
	if err := get(address, &document); err != nil {
		return result, err
	}
	name, version := strings.TrimSpace(document.Software.Name), strings.TrimSpace(document.Software.Version)
	if name == "" || version == "" || len([]rune(name)) > 64 || len([]rune(version)) > 64 {
		return result, errors.New("nodeinfo: invalid software metadata")
	}
	return NodeInfo{SoftwareName: strings.ToLower(name), SoftwareVersion: version, OpenRegistrations: document.OpenRegistrations}, nil
}
