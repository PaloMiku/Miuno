/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Command miuno-updater is the optional local privilege-separation service for
// Miuno upgrades. It does not listen on any network address and only serves
// local requests authenticated with peer credentials.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/PaloMiku/miuno/internal/appinfo"
	"github.com/PaloMiku/miuno/internal/updater"
)

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "miuno-updater:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("miuno-updater", flag.ContinueOnError)
	socket := flags.String("socket", updater.DefaultSocketPath, "Unix socket path for local core requests")
	stateDir := flags.String("state-dir", "/var/lib/miuno-updater", "directory for updater state")
	manifestDir := flags.String("manifest-dir", "", "directory of signed release manifests (default <state-dir>/releases)")
	allowedUIDsFlag := flags.String("allowed-uids", "miuno", "comma-separated core UIDs or user names allowed to call the updater")
	channel := flags.String("channel", updater.ChannelStable, "default release channel: stable, beta or rc")
	releaseSource := flags.String("release-source", "", "GitHub repository URL (https://github.com/<owner>/<repo>) used as the release source")
	helperPath := flags.String("helper-path", "/opt/miuno-updater/bin/miuno-updater-helper", "root-owned helper invoked through sudo without a password")
	sudoPath := flags.String("sudo-path", "/usr/bin/sudo", "sudo executable used to invoke the helper")
	healthTimeout := flags.Duration("health-timeout", 45*time.Second, "time to wait for the restarted service to become healthy")
	showVersion := flags.Bool("version", false, "print updater version and exit")
	var publicKeyPaths stringList
	flags.Var(&publicKeyPaths, "public-key", "path to a root-managed minisign public key (repeatable)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if *showVersion {
		fmt.Println("miuno-updater", appinfo.Version)
		return nil
	}
	if !updater.ValidChannel(*channel) {
		return fmt.Errorf("channel %q must be stable, beta or rc", *channel)
	}
	if strings.TrimSpace(*socket) == "" {
		return errors.New("socket path is required")
	}
	if strings.TrimSpace(*stateDir) == "" {
		return errors.New("state directory is required")
	}
	if strings.TrimSpace(*releaseSource) != "" {
		if err := updater.ValidateReleaseSource(*releaseSource); err != nil {
			return fmt.Errorf("release source: %w", err)
		}
	}

	keys, err := updater.LoadPublicKeys(publicKeyPaths)
	if err != nil {
		return err
	}
	allowedUIDs, err := parseAllowedUIDs(*allowedUIDsFlag)
	if err != nil {
		return err
	}

	if *manifestDir == "" {
		*manifestDir = filepath.Join(*stateDir, "releases")
	}
	if err := os.MkdirAll(*stateDir, 0o750); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if err := os.MkdirAll(*manifestDir, 0o750); err != nil {
		return fmt.Errorf("create manifest directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(*socket), 0o750); err != nil {
		return fmt.Errorf("create socket directory: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	service := &service{
		channel:       *channel,
		releaseSource: *releaseSource,
		manifestDir:   *manifestDir,
		stateDir:      *stateDir,
		helperPath:    *helperPath,
		sudoPath:      *sudoPath,
		healthTimeout: *healthTimeout,
		keys:          keys,
		logger:        logger,
	}
	if err := service.loadTasks(); err != nil {
		return err
	}
	service.startTaskLifecycle()
	defer service.stopTasks(60 * time.Second)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	logger.Info("starting miuno-updater",
		"socket", *socket,
		"channel", *channel,
		"releaseSource", *releaseSource,
		"publicKeyCount", len(keys),
		"allowedUIDCount", len(allowedUIDs),
		"manifestDir", *manifestDir,
		"version", appinfo.Version,
	)
	if err := serve(ctx, *socket, allowedUIDs, service, logger); err != nil {
		return err
	}
	logger.Info("miuno-updater stopped")
	return nil
}

func parseAllowedUIDs(raw string) (map[uint32]struct{}, error) {
	result := make(map[uint32]struct{})
	for _, item := range strings.Split(raw, ",") {
		value := strings.TrimSpace(item)
		if value == "" {
			continue
		}
		if numeric, err := strconv.ParseUint(value, 10, 32); err == nil {
			result[uint32(numeric)] = struct{}{}
			continue
		}
		account, err := user.Lookup(value)
		if err != nil {
			return nil, fmt.Errorf("resolve allowed uid %q: %w", value, err)
		}
		numeric, err := strconv.ParseUint(account.Uid, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("allowed uid %q has invalid numeric uid %q", value, account.Uid)
		}
		result[uint32(numeric)] = struct{}{}
	}
	if len(result) == 0 {
		return nil, errors.New("at least one allowed uid is required")
	}
	return result, nil
}
