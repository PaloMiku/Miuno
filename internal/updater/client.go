/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package updater

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// Client talks to the updater over its Unix socket.
type Client struct {
	Socket  string
	Timeout time.Duration
}

// NewClient returns a client with the default timeout.
func NewClient(socket string) *Client {
	return &Client{Socket: socket, Timeout: DefaultTimeout}
}

// Status asks the updater for its capabilities and recent task summaries.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var status Status
	if err := c.call(ctx, ActionStatus, nil, &status); err != nil {
		return Status{}, err
	}
	if status.PublicKeys == nil {
		status.PublicKeys = []PublicKeyInfo{}
	}
	if status.Capabilities == nil {
		status.Capabilities = []string{}
	}
	if status.Tasks == nil {
		status.Tasks = []TaskSummary{}
	}
	return status, nil
}

// Check asks the updater to read all releases of one channel from the
// configured GitHub repository.
func (c *Client) Check(ctx context.Context, channel string) (CheckResult, error) {
	client := *c
	if client.Timeout < OnlineCheckTimeout {
		client.Timeout = OnlineCheckTimeout
	}
	var result CheckResult
	if err := client.call(ctx, ActionCheck, CheckParams{Channel: channel}, &result); err != nil {
		return CheckResult{}, err
	}
	// Protocol v1 peers with a single manifest only send release.
	if result.Releases == nil && result.Release != nil {
		result.Releases = []Release{*result.Release}
	}
	return result, nil
}

// CreateTask submits one explicit upgrade or rollback to the local updater.
func (c *Client) CreateTask(ctx context.Context, params CreateTaskParams) (TaskSummary, error) {
	client := *c
	if client.Timeout < OnlineCheckTimeout {
		client.Timeout = OnlineCheckTimeout
	}
	var result CreateTaskResult
	if err := client.call(ctx, ActionCreateTask, params, &result); err != nil {
		return TaskSummary{}, err
	}
	return result.Task, nil
}

// Releases lists the verified release manifests of a channel.
func (c *Client) Releases(ctx context.Context, channel string) (ReleasesResult, error) {
	var result ReleasesResult
	if err := c.call(ctx, ActionReleases, ReleasesParams{Channel: channel}, &result); err != nil {
		return ReleasesResult{}, err
	}
	if result.Releases == nil {
		result.Releases = []Release{}
	}
	return result, nil
}

func (c *Client) call(ctx context.Context, action string, params any, out any) error {
	socket := c.Socket
	if socket == "" {
		socket = DefaultSocketPath
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "unix", socket)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer conn.Close()

	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	id, err := newRequestID()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var rawParams json.RawMessage
	if params != nil {
		encoded, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("updater: encode params: %w", err)
		}
		rawParams = encoded
	}
	request := Request{
		Protocol: ProtocolVersion,
		ID:       id,
		Action:   action,
		Params:   rawParams,
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("updater: encode request: %w", err)
	}
	if len(payload) > MaxFrameBytes {
		return errors.New("updater: request is too large")
	}
	payload = append(payload, '\n')
	if _, err := conn.Write(payload); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	reader := io.LimitReader(conn, MaxFrameBytes+1)
	data, err := io.ReadAll(reader)
	if err != nil {
		if isTimeoutOrContext(err, ctx) {
			return fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		return fmt.Errorf("%w: read: %v", ErrIncompatible, err)
	}
	if len(data) > MaxFrameBytes {
		return fmt.Errorf("%w: response is too large", ErrIncompatible)
	}
	if len(data) == 0 {
		return fmt.Errorf("%w: empty response", ErrIncompatible)
	}
	var response Response
	if err := json.Unmarshal(data, &response); err != nil {
		return fmt.Errorf("%w: malformed response", ErrIncompatible)
	}
	if response.Protocol != ProtocolVersion {
		return fmt.Errorf("%w: peer protocol %q", ErrIncompatible, response.Protocol)
	}
	if response.ID != id {
		return fmt.Errorf("%w: response identifier does not match", ErrIncompatible)
	}
	if !response.OK {
		if response.Error == nil || response.Error.Code == "" {
			return fmt.Errorf("%w: missing error", ErrIncompatible)
		}
		if response.Error.Code == ErrorIncompatibleProtocol || response.Error.Code == ErrorUnsupportedAction {
			return fmt.Errorf("%w: %s", ErrIncompatible, response.Error.Code)
		}
		return response.Error
	}
	if len(response.Result) == 0 {
		return fmt.Errorf("%w: missing result", ErrIncompatible)
	}
	if err := json.Unmarshal(response.Result, out); err != nil {
		return fmt.Errorf("%w: malformed result", ErrIncompatible)
	}
	return nil
}

func newRequestID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func isTimeoutOrContext(err error, ctx context.Context) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
