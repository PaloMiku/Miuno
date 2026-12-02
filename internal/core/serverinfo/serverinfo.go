/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package serverinfo reads the state of the machine the instance runs on.
//
// The upstream backend reads it with the package of the system information.
// This port reads the same values from the system of the instance, and it
// leaves the values it cannot read at zero.
package serverinfo

import (
	"context"
	"fmt"
	"net"
	"os"
	"runtime"

	"github.com/PaloMiku/miuno/internal/db/sqlc"
)

// Info holds the state of the machine the instance runs on.
type Info struct {
	// Machine is the name of the machine.
	Machine string
	// OS is the system the instance runs on.
	OS string
	// Node is the version of the runtime of the instance.
	Node string
	// CPUModel is the name of the processor of the machine.
	CPUModel string
	// CPUCores is the number of the cores of the processor.
	CPUCores int
	// MemoryTotal is the number of the bytes of the memory of the machine.
	MemoryTotal uint64
	// FilesystemTotal is the number of the bytes of the disk of the machine.
	FilesystemTotal uint64
	// FilesystemUsed is the number of the bytes of the disk of the machine that
	// are in use.
	FilesystemUsed uint64
	// NetworkInterface is the name of the interface the instance talks through.
	NetworkInterface string
}

// Read returns the state of the machine the instance runs on.
//
// The rules are the ones of the upstream server-info endpoint.
func Read() Info {
	machine, err := os.Hostname()
	if err != nil {
		machine = "?"
	}

	model := cpuModel()
	if model == "" {
		model = "?"
	}

	return Info{
		Machine:          machine,
		OS:               runtime.GOOS,
		Node:             runtime.Version(),
		CPUModel:         model,
		CPUCores:         runtime.NumCPU(),
		MemoryTotal:      memoryTotal(),
		FilesystemTotal:  filesystemTotal(),
		FilesystemUsed:   filesystemUsed(),
		NetworkInterface: defaultInterface(),
	}
}

// DatabaseVersion returns the version of the database of the instance.
//
// The upstream backend reads it from the server of the database.
func DatabaseVersion(ctx context.Context, queries *sqlc.Queries) (string, error) {
	version, err := queries.ServerInfoDatabaseVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("serverinfo: read the version of the database: %w", err)
	}
	return version, nil
}

// Pack renders the state of the machine in the shape that the API returns.
//
// The rules are the ones of the upstream admin/server-info endpoint.
func Pack(info Info, databaseVersion string) map[string]any {
	return map[string]any{
		"machine": info.Machine,
		"os":      info.OS,
		"node":    info.Node,
		"psql":    databaseVersion,
		"cpu": map[string]any{
			"model": info.CPUModel,
			"cores": info.CPUCores,
		},
		"mem": map[string]any{
			"total": info.MemoryTotal,
		},
		"fs": map[string]any{
			"total": info.FilesystemTotal,
			"used":  info.FilesystemUsed,
		},
		"net": map[string]any{
			"interface": info.NetworkInterface,
		},
	}
}

// defaultInterface returns the name of the interface the instance talks
// through.
func defaultInterface() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}

	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		return iface.Name
	}
	return ""
}
