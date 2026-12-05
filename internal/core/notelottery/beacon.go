/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notelottery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxBeaconResponseSize = 1 << 20

// BeaconClient fetches a signature for one exact beacon round.
type BeaconClient interface {
	Fetch(context.Context, uint64) (string, error)
}

type quicknetBeaconClient struct {
	client  *http.Client
	baseURL []string
}

func newQuicknetBeaconClient(client *http.Client, baseURLs []string) *quicknetBeaconClient {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &quicknetBeaconClient{client: client, baseURL: append([]string(nil), baseURLs...)}
}

// NewQuicknetBeaconClient returns a client for the pinned drand Quicknet v2
// relays. Each relay is asked for the same precommitted round.
func NewQuicknetBeaconClient() BeaconClient {
	return newQuicknetBeaconClient(&http.Client{Timeout: 5 * time.Second}, []string{
		"https://api.drand.sh",
		"https://api2.drand.sh",
		"https://api3.drand.sh",
	})
}

func (c *quicknetBeaconClient) Fetch(ctx context.Context, round uint64) (string, error) {
	if round == 0 {
		return "", fmt.Errorf("note lottery: fetch Quicknet beacon: round must be positive")
	}
	var failures []error
	for _, baseURL := range c.baseURL {
		signature, err := c.fetchFrom(ctx, baseURL, round)
		if err == nil {
			return signature, nil
		}
		failures = append(failures, err)
		if ctx.Err() != nil {
			break
		}
	}
	if len(failures) == 0 {
		return "", fmt.Errorf("note lottery: no Quicknet beacon relays configured")
	}
	return "", fmt.Errorf("note lottery: fetch Quicknet round %d: %w", round, errors.Join(failures...))
}

func (c *quicknetBeaconClient) fetchFrom(ctx context.Context, baseURL string, round uint64) (string, error) {
	url := strings.TrimRight(baseURL, "/") + "/v2/beacons/quicknet/rounds/" + strconv.FormatUint(round, 10)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("build relay request: %w", err)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("request %s: %w", baseURL, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("request %s returned HTTP %d", baseURL, response.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxBeaconResponseSize))
	var beacon struct {
		Round     uint64 `json:"round"`
		Signature string `json:"signature"`
	}
	if err := decoder.Decode(&beacon); err != nil {
		return "", fmt.Errorf("decode response from %s: %w", baseURL, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("decode response from %s: trailing data", baseURL)
	}
	if beacon.Round != round || beacon.Signature == "" {
		return "", fmt.Errorf("response from %s does not contain round %d and a signature", baseURL, round)
	}
	return beacon.Signature, nil
}
