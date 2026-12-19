/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package objectstorage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
)

type StatusError int

func (s StatusError) Error() string { return fmt.Sprintf("objectstorage: HTTP %d", s) }

var ErrRangeUnsupported = errors.New("objectstorage: range reads are unsupported")

// Namespace names the target without any credentials or public CDN URL.
func (c *Client) Namespace() string {
	namespace := *c
	namespace.cfg.ForcePathStyle = true
	return namespace.objectURL("").String()
}

func (c *Client) Read(ctx context.Context, method, key string) (*http.Response, error) {
	return c.read(ctx, method, key, "", http.StatusOK)
}

func (c *Client) ReadRange(ctx context.Context, key string, start, length int64) (*http.Response, error) {
	if start < 0 || length <= 0 || start > math.MaxInt64-(length-1) {
		return nil, fmt.Errorf("objectstorage: invalid byte range")
	}
	end := start + length - 1
	return c.read(ctx, http.MethodGet, key, fmt.Sprintf("bytes=%d-%d", start, end), http.StatusPartialContent)
}

func (c *Client) read(ctx context.Context, method, key, byteRange string, successStatus int) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.objectURL(key).String(), nil)
	if err != nil {
		return nil, err
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	if err := c.signer().sign(req, emptyPayloadHash, nil); err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if byteRange != "" && resp.StatusCode == http.StatusOK {
		_ = resp.Body.Close()
		return nil, ErrRangeUnsupported
	}
	if resp.StatusCode != successStatus {
		_ = resp.Body.Close()
		return nil, StatusError(resp.StatusCode)
	}
	return resp, nil
}
