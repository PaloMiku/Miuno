//go:build !linux

/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package serverinfo

// cpuModel returns the name of the processor of the machine.
//
// The port does not know the name of the processor outside of Linux, so it
// leaves it empty.
func cpuModel() string {
	return ""
}

// memoryTotal returns the number of the bytes of the memory of the machine.
//
// The port does not know the size of the memory outside of Linux, so it leaves
// it at zero.
func memoryTotal() uint64 {
	return 0
}

// filesystemTotal returns the number of the bytes of the disk of the machine.
//
// The port does not know the size of the disk outside of Linux, so it leaves it
// at zero.
func filesystemTotal() uint64 {
	return 0
}

// filesystemUsed returns the number of the bytes of the disk of the machine
// that are in use.
//
// The port does not know the size of the disk outside of Linux, so it leaves it
// at zero.
func filesystemUsed() uint64 {
	return 0
}
