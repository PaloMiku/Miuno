//go:build linux

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package serverinfo

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// TrafficReader reads the network and storage transfer rates of the instance
// from the counters of the system.
type TrafficReader struct {
	interfaceName string

	at             time.Time
	hasPrevious    bool
	netOK          bool
	fsOK           bool
	previousNetRx  uint64
	previousNetTx  uint64
	previousFsRead uint64
	previousFsWrt  uint64
}

// NewTrafficReader returns a reader that samples the counters of the system.
func NewTrafficReader() *TrafficReader {
	return &TrafficReader{
		interfaceName: defaultInterface(),
		at:            time.Now(),
	}
}

// Read returns the transfer rates since the previous read.
func (r *TrafficReader) Read() Traffic {
	now := time.Now()
	netRx, netTx, netOK := readNetworkCounters(r.interfaceName)
	fsRead, fsWrite, fsOK := readProcessIOCounters()

	var traffic Traffic
	if r.hasPrevious {
		elapsed := now.Sub(r.at).Seconds()
		if elapsed > 0 {
			if netOK && r.netOK {
				if netRx >= r.previousNetRx {
					traffic.NetRx = float64(netRx-r.previousNetRx) / elapsed
				}
				if netTx >= r.previousNetTx {
					traffic.NetTx = float64(netTx-r.previousNetTx) / elapsed
				}
			}
			if fsOK && r.fsOK {
				if fsRead >= r.previousFsRead {
					traffic.FsRead = float64(fsRead-r.previousFsRead) / elapsed
				}
				if fsWrite >= r.previousFsWrt {
					traffic.FsWrite = float64(fsWrite-r.previousFsWrt) / elapsed
				}
			}
		}
	}

	r.at = now
	r.hasPrevious = true
	r.netOK = netOK
	r.fsOK = fsOK
	r.previousNetRx, r.previousNetTx = netRx, netTx
	r.previousFsRead, r.previousFsWrt = fsRead, fsWrite
	return traffic
}

// readNetworkCounters returns the bytes received and sent on an interface.
func readNetworkCounters(name string) (uint64, uint64, bool) {
	if name == "" {
		return 0, 0, false
	}

	file, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		iface, counters, found := strings.Cut(line, ":")
		if !found || strings.TrimSpace(iface) != name {
			continue
		}
		fields := strings.Fields(counters)
		if len(fields) < 9 {
			return 0, 0, false
		}
		rx, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, 0, false
		}
		tx, err := strconv.ParseUint(fields[8], 10, 64)
		if err != nil {
			return 0, 0, false
		}
		return rx, tx, true
	}
	return 0, 0, false
}

// readProcessIOCounters returns the bytes the process read from and wrote to
// the storage.
func readProcessIOCounters() (uint64, uint64, bool) {
	file, err := os.Open("/proc/self/io")
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()

	var readBytes, writeBytes uint64
	var haveRead, haveWrite bool
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, value, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil {
			continue
		}
		switch name {
		case "read_bytes":
			readBytes, haveRead = parsed, true
		case "write_bytes":
			writeBytes, haveWrite = parsed, true
		}
	}
	if !haveRead || !haveWrite {
		return 0, 0, false
	}
	return readBytes, writeBytes, true
}
