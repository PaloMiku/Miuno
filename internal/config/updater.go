/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package config

import (
	"fmt"
	"net/url"
	"strings"
)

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
	// ReleaseSource is the HTTPS base URL of signed online release manifests.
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
	if c.Updater.ReleaseSource != "" {
		parsed, err := url.Parse(strings.TrimSpace(c.Updater.ReleaseSource))
		if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("config: updater.releaseSource %q must be an absolute HTTPS URL without user information, query or fragment", c.Updater.ReleaseSource)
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
