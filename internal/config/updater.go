/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var githubNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func githubNameValid(value string) bool {
	return value != "." && value != ".." && githubNamePattern.MatchString(value)
}

// UpdaterConfig holds the optional connection to the local updater service.
//
// It is disabled by default. The core never requires the updater to start and
// never accepts network connections from it: both processes talk through a
// local Unix socket.
type UpdaterConfig struct {
	// Enabled turns on capability queries to the local updater service.
	Enabled bool `yaml:"enabled"`
	// Socket is the path of the updater Unix socket.
	Socket string `yaml:"socket"`
	// Channel selects stable, beta or rc releases.
	Channel string `yaml:"channel"`
	// ReleaseSource is the GitHub repository URL that publishes releases.
	ReleaseSource string `yaml:"releaseSource"`
	// PublicKeys are paths of root-managed minisign public key files.
	PublicKeys []string `yaml:"publicKeys"`
	// BackupDir stores core database dumps taken before an upgrade.
	BackupDir string `yaml:"backupDir"`
	// BackupKeep is the number of database dumps kept in BackupDir.
	BackupKeep int `yaml:"backupKeep"`
}

func (c *Config) applyUpdaterDefaults() {
	if c.Updater.Socket == "" {
		c.Updater.Socket = defaultUpdaterSocket
	}
	if c.Updater.Channel == "" {
		c.Updater.Channel = defaultUpdaterChannel
	}
	if c.Updater.BackupDir == "" {
		c.Updater.BackupDir = defaultUpdaterBackupDir
	}
	if c.Updater.BackupKeep == 0 {
		c.Updater.BackupKeep = defaultUpdaterBackupKeep
	}
}

const (
	defaultUpdaterSocket     = "/run/miuno-updater/updater.sock"
	defaultUpdaterChannel    = "stable"
	defaultUpdaterBackupDir  = "/var/lib/miuno/updater-backups"
	defaultUpdaterBackupKeep = 5
)

func (c *Config) validateUpdater() error {
	switch c.Updater.Channel {
	case "stable", "beta", "rc":
	default:
		return fmt.Errorf("config: updater.channel %q must be stable, beta or rc", c.Updater.Channel)
	}
	if c.Updater.Enabled && strings.TrimSpace(c.Updater.Socket) == "" {
		return fmt.Errorf("config: updater.socket is required when updater.enabled is true")
	}
	if c.Updater.Enabled && len(c.Updater.PublicKeys) == 0 {
		return fmt.Errorf("config: updater.publicKeys requires at least one key when updater.enabled is true")
	}
	if raw := strings.TrimSpace(c.Updater.ReleaseSource); raw != "" {
		parsed, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), "github.com") || parsed.Port() != "" ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawPath != "" {
			return fmt.Errorf("config: updater.releaseSource %q must be a GitHub repository URL (https://github.com/<owner>/<repository>)", c.Updater.ReleaseSource)
		}
		repoPath := strings.TrimSuffix(strings.TrimPrefix(parsed.Path, "/"), "/")
		parts := strings.Split(repoPath, "/")
		if len(parts) != 2 || !githubNameValid(parts[0]) || !githubNameValid(parts[1]) {
			return fmt.Errorf("config: updater.releaseSource %q must be a GitHub repository URL (https://github.com/<owner>/<repository>)", c.Updater.ReleaseSource)
		}
	}
	if c.Updater.BackupKeep < 1 || c.Updater.BackupKeep > 100 {
		return fmt.Errorf("config: updater.backupKeep must be between 1 and 100")
	}
	if strings.TrimSpace(c.Updater.BackupDir) == "" {
		return fmt.Errorf("config: updater.backupDir is required")
	}
	return nil
}
