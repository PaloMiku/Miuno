//go:build linux

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package serverinfo

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// cpuModel returns the name of the processor of the machine.
//
// The name is the one the system tells in the file of the processors.
func cpuModel() string {
	file, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, value, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		if strings.TrimSpace(name) == "model name" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// memoryTotal returns the number of the bytes of the memory of the machine.
//
// The number is the one the system tells in the file of the memory.
func memoryTotal() uint64 {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, value, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		if strings.TrimSpace(name) != "MemTotal" {
			continue
		}

		fields := strings.Fields(value)
		if len(fields) < 1 {
			return 0
		}
		kilobytes, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0
		}
		return kilobytes * 1024
	}
	return 0
}

// filesystemTotal returns the number of the bytes of the disk of the machine.
func filesystemTotal() uint64 {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return 0
	}
	return stat.Blocks * uint64(stat.Bsize)
}

// filesystemUsed returns the number of the bytes of the disk of the machine
// that are in use.
func filesystemUsed() uint64 {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil {
		return 0
	}
	return (stat.Blocks - stat.Bfree) * uint64(stat.Bsize)
}
