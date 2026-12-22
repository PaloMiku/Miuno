/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/updater"
)

const connectionTimeout = 3 * time.Second

type service struct {
	channel       string
	releaseSource string
	manifestDir   string
	stateDir      string
	helperPath    string
	sudoPath      string
	healthTimeout time.Duration
	keys          []updater.TrustedKey
	logger        *slog.Logger

	onlineMu sync.Mutex

	tasksMu  sync.Mutex
	tasks    map[string]*storedTask
	activeID string

	taskWG      sync.WaitGroup
	taskCtx     context.Context
	cancelTasks context.CancelFunc
}

func serve(ctx context.Context, socket string, allowedUIDs map[uint32]struct{}, svc *service, logger *slog.Logger) error {
	if err := prepareSocket(socket); err != nil {
		return err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return fmt.Errorf("listen on updater socket: %w", err)
	}
	listener.SetUnlinkOnClose(false)
	defer func() {
		if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Warn("failed to remove updater socket", "socket", socket, "error", err)
		}
	}()
	if err := os.Chmod(socket, 0o660); err != nil {
		_ = listener.Close()
		return fmt.Errorf("set updater socket permissions: %w", err)
	}
	logger.Info("listening on local updater socket", "socket", socket)

	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	var workers sync.WaitGroup
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				workers.Wait()
				return nil
			}
			return fmt.Errorf("accept updater connection: %w", err)
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer conn.Close()
			handleConnection(ctx, conn, allowedUIDs, svc, logger)
		}()
	}
}

func prepareSocket(socket string) error {
	info, err := os.Lstat(socket)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect updater socket: %w", err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("socket path %s exists and is not a socket", socket)
	}
	probe, err := net.DialTimeout("unix", socket, 300*time.Millisecond)
	if err == nil {
		_ = probe.Close()
		return fmt.Errorf("another updater is already listening on %s", socket)
	}
	if !errors.Is(err, errConnectionRefused) && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect existing updater socket %s: %w", socket, err)
	}
	if err := os.Remove(socket); err != nil {
		return fmt.Errorf("remove stale updater socket: %w", err)
	}
	return nil
}

func handleConnection(ctx context.Context, conn *net.UnixConn, allowedUIDs map[uint32]struct{}, svc *service, logger *slog.Logger) {
	uid, err := peerUID(conn)
	if err != nil {
		logger.Warn("rejected updater connection without peer credentials", "error", err)
		return
	}
	if _, allowed := allowedUIDs[uid]; !allowed {
		logger.Warn("rejected updater connection from disallowed uid", "uid", uid)
		return
	}
	if err := conn.SetDeadline(time.Now().Add(connectionTimeout)); err != nil {
		logger.Warn("failed to set updater connection deadline", "error", err)
		return
	}

	reader := bufio.NewReaderSize(io.LimitReader(conn, updater.MaxFrameBytes+1), 4096)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		writeResponse(conn, updater.Response{
			Protocol: updater.ProtocolVersion,
			OK:       false,
			Error:    &updater.ResponseError{Code: updater.ErrorInvalidRequest, Message: "incomplete request frame"},
		}, logger)
		return
	}
	if len(line) > updater.MaxFrameBytes {
		writeResponse(conn, updater.Response{
			Protocol: updater.ProtocolVersion,
			OK:       false,
			Error:    &updater.ResponseError{Code: updater.ErrorInvalidRequest, Message: "request frame is too large"},
		}, logger)
		return
	}

	var request updater.Request
	if err := decodeStrict(line, &request); err != nil {
		writeResponse(conn, updater.Response{
			Protocol: updater.ProtocolVersion,
			OK:       false,
			Error:    &updater.ResponseError{Code: updater.ErrorInvalidRequest, Message: "malformed request"},
		}, logger)
		return
	}
	response := updater.Response{
		Protocol: updater.ProtocolVersion,
		ID:       request.ID,
	}
	if request.Protocol != updater.ProtocolVersion {
		response.Error = &updater.ResponseError{
			Code:    updater.ErrorIncompatibleProtocol,
			Message: fmt.Sprintf("unsupported protocol %q", request.Protocol),
		}
		writeResponse(conn, response, logger)
		return
	}
	if request.ID == "" {
		response.Error = &updater.ResponseError{Code: updater.ErrorInvalidRequest, Message: "request id is required"}
		writeResponse(conn, response, logger)
		return
	}

	callCtx := ctx
	callCancel := func() {}
	if request.Action == updater.ActionCheck {
		if err := conn.SetDeadline(time.Now().Add(updater.OnlineCheckTimeout + 5*time.Second)); err != nil {
			writeResponse(conn, updater.Response{
				Protocol: updater.ProtocolVersion,
				ID:       request.ID,
				OK:       false,
				Error:    &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to extend check deadline"},
			}, logger)
			return
		}
		callCtx, callCancel = context.WithTimeout(ctx, updater.OnlineCheckTimeout)
	}
	result, apiErr := svc.call(callCtx, request.Action, request.Params)
	callCancel()
	if apiErr != nil {
		response.Error = apiErr
	} else {
		encoded, err := json.Marshal(result)
		if err != nil {
			response.Error = &updater.ResponseError{Code: updater.ErrorInternal, Message: "failed to encode result"}
		} else {
			response.OK = true
			response.Result = encoded
		}
	}
	writeResponse(conn, response, logger)
}

func (s *service) call(ctx context.Context, action string, params json.RawMessage) (any, *updater.ResponseError) {
	switch action {
	case updater.ActionStatus:
		keys := make([]updater.PublicKeyInfo, 0, len(s.keys))
		for _, key := range s.keys {
			keys = append(keys, key.Info())
		}
		return updater.Status{
			UpdaterVersion: appinfo.Version,
			Channel:        s.channel,
			ReleaseSource:  s.releaseSource,
			PublicKeys:     keys,
			Capabilities:   []string{updater.CapabilityStatus, updater.CapabilityReleases, updater.CapabilityCheck, updater.CapabilityTasks},
			Tasks:          s.taskSummaries(),
		}, nil
	case updater.ActionReleases:
		request := updater.ReleasesParams{Channel: s.channel}
		if len(params) > 0 && !bytes.Equal(bytes.TrimSpace(params), []byte("null")) {
			if err := decodeStrict(params, &request); err != nil {
				return nil, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "malformed releases parameters"}
			}
		}
		if request.Channel == "" {
			request.Channel = s.channel
		}
		if !updater.ValidChannel(request.Channel) {
			return nil, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "unsupported channel"}
		}
		releases, err := s.listReleases(request.Channel)
		if err != nil {
			s.logger.Warn("failed to verify release manifests", "error", err)
			return nil, &updater.ResponseError{Code: updater.ErrorVerificationFailed, Message: "release manifest verification failed"}
		}
		return updater.ReleasesResult{Channel: request.Channel, Releases: releases}, nil
	case updater.ActionCheck:
		request := updater.CheckParams{Channel: s.channel}
		if len(params) > 0 && !bytes.Equal(bytes.TrimSpace(params), []byte("null")) {
			if err := decodeStrict(params, &request); err != nil {
				return nil, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "malformed check parameters"}
			}
		}
		if request.Channel == "" {
			request.Channel = s.channel
		}
		if !updater.ValidChannel(request.Channel) {
			return nil, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "unsupported channel"}
		}
		result, err := s.checkUpdates(ctx, request.Channel)
		if err != nil {
			s.logger.Warn("release check failed", "channel", request.Channel, "error", err)
			return nil, checkResponseError(err)
		}
		return result, nil
	case updater.ActionCreateTask:
		var request updater.CreateTaskParams
		if err := decodeStrict(params, &request); err != nil {
			return nil, &updater.ResponseError{Code: updater.ErrorInvalidParams, Message: "malformed create task parameters"}
		}
		task, apiErr := s.createTask(ctx, request)
		if apiErr != nil {
			return nil, apiErr
		}
		return updater.CreateTaskResult{Task: task}, nil
	default:
		return nil, &updater.ResponseError{Code: updater.ErrorUnsupportedAction, Message: "action is not supported"}
	}
}

func (s *service) checkUpdates(ctx context.Context, channel string) (updater.CheckResult, error) {
	manifestURL, err := updater.ReleaseManifestURL(s.releaseSource, channel)
	if err != nil {
		return updater.CheckResult{}, fmt.Errorf("%w: %v", updater.ErrReleaseSource, err)
	}
	manifestData, err := updater.FetchReleaseFile(ctx, s.releaseSource, manifestURL, updater.MaxFrameBytes, updater.OnlineFetchTimeout)
	if err != nil {
		return updater.CheckResult{}, err
	}
	signatureData, err := updater.FetchReleaseFile(ctx, s.releaseSource, manifestURL+".minisig", 16<<10, updater.OnlineFetchTimeout)
	if err != nil {
		return updater.CheckResult{}, err
	}
	manifests, err := updater.VerifyManifests(s.keys, manifestData, signatureData)
	if err != nil {
		return updater.CheckResult{}, err
	}
	releases := make([]updater.Release, 0, len(manifests))
	var latest *updater.Release
	for _, manifest := range manifests {
		if manifest.Channel != channel {
			return updater.CheckResult{}, errors.New("release manifest channel does not match the checked channel")
		}
		if err := updater.ValidateReleaseURL(s.releaseSource, manifest.PackageURL); err != nil {
			return updater.CheckResult{}, fmt.Errorf("%w: %v", updater.ErrReleaseSource, err)
		}
		release := manifest.Release()
		releases = append(releases, release)
		if latest == nil {
			latest = &release
			continue
		}
		order, err := updater.CompareVersions(release.Version, latest.Version)
		if err != nil {
			return updater.CheckResult{}, err
		}
		if order > 0 {
			latest = &release
		}
	}
	cacheDir := filepath.Join(s.stateDir, "online", channel)
	s.onlineMu.Lock()
	defer s.onlineMu.Unlock()
	if err := updater.AtomicWriteFile(filepath.Join(cacheDir, updater.ReleaseManifestName), manifestData, 0o640); err != nil {
		return updater.CheckResult{}, fmt.Errorf("cache verified manifest: %w", err)
	}
	if err := updater.AtomicWriteFile(filepath.Join(cacheDir, updater.ReleaseManifestName+".minisig"), signatureData, 0o640); err != nil {
		return updater.CheckResult{}, fmt.Errorf("cache verified manifest signature: %w", err)
	}
	return updater.CheckResult{
		Channel:        channel,
		ReleaseSource:  s.releaseSource,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
		SignatureValid: true,
		Release:        latest,
		Releases:       releases,
	}, nil
}

func checkResponseError(err error) *updater.ResponseError {
	switch {
	case errors.Is(err, updater.ErrReleaseSource):
		return &updater.ResponseError{Code: updater.ErrorSourceMismatch, Message: "release source or package URL is outside the configured HTTPS source"}
	case errors.Is(err, updater.ErrReleaseNetwork):
		return &updater.ResponseError{Code: updater.ErrorNetwork, Message: "release source could not be reached or returned an error"}
	case errors.Is(err, updater.ErrReleaseTooLarge):
		return &updater.ResponseError{Code: updater.ErrorCheckFailed, Message: "release manifest exceeds the allowed size"}
	default:
		return &updater.ResponseError{Code: updater.ErrorVerificationFailed, Message: "release manifest signature, channel or package source verification failed"}
	}
}

func (s *service) listReleases(channel string) ([]updater.Release, error) {
	entries, err := os.ReadDir(s.manifestDir)
	if errors.Is(err, os.ErrNotExist) {
		return []updater.Release{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read manifest directory: %w", err)
	}
	releases := make([]updater.Release, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		manifestPath := filepath.Join(s.manifestDir, entry.Name())
		// Paths come from the root-managed manifest directory.
		data, err := os.ReadFile(manifestPath) //nolint:gosec
		if err != nil {
			return nil, fmt.Errorf("read manifest %s: %w", entry.Name(), err)
		}
		// Paths come from the root-managed manifest directory.
		signature, err := os.ReadFile(manifestPath + ".minisig") //nolint:gosec
		if err != nil {
			return nil, fmt.Errorf("read signature for %s: %w", entry.Name(), err)
		}
		manifests, err := updater.VerifyManifests(s.keys, data, signature)
		if err != nil {
			return nil, fmt.Errorf("verify %s: %w", entry.Name(), err)
		}
		for _, manifest := range manifests {
			if manifest.Channel == channel {
				releases = append(releases, manifest.Release())
			}
		}
	}
	return releases, nil
}

func writeResponse(conn *net.UnixConn, response updater.Response, logger *slog.Logger) {
	payload, err := json.Marshal(response)
	if err != nil {
		logger.Warn("failed to encode updater response", "error", err)
		return
	}
	if len(payload)+1 > updater.MaxFrameBytes {
		payload, err = json.Marshal(updater.Response{
			Protocol: updater.ProtocolVersion,
			ID:       response.ID,
			OK:       false,
			Error:    &updater.ResponseError{Code: updater.ErrorInternal, Message: "response frame is too large"},
		})
		if err != nil {
			return
		}
	}
	payload = append(payload, '\n')
	if _, err := conn.Write(payload); err != nil {
		logger.Warn("failed to write updater response", "error", err)
	}
}

func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON data")
	}
	return nil
}
