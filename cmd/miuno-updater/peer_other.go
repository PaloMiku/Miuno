//go:build !linux

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package main

import (
	"errors"
	"net"
	"syscall"
)

var errConnectionRefused = syscall.ECONNREFUSED

func peerUID(*net.UnixConn) (uint32, error) {
	return 0, errors.New("peer credential checks are only supported on Linux")
}
