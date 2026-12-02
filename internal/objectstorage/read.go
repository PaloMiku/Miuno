/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package objectstorage

import (
	"context"
	"fmt"
	"net/http"
)

type StatusError int

func (s StatusError) Error() string { return fmt.Sprintf("objectstorage: HTTP %d", s) }

// Namespace names the target without any credentials or public CDN URL.
func (c *Client) Namespace() string {
	namespace := *c
	namespace.cfg.ForcePathStyle = true
	return namespace.objectURL("").String()
}

func (c *Client) Read(ctx context.Context, method, key string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.objectURL(key).String(), nil)
	if err != nil {
		return nil, err
	}
	if err := c.signer().sign(req, emptyPayloadHash, nil); err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, StatusError(resp.StatusCode)
	}
	return resp, nil
}
