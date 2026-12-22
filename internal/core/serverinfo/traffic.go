/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package serverinfo

// Traffic holds the current network and storage transfer rates of the
// instance, in bytes per second.
type Traffic struct {
	NetRx   float64
	NetTx   float64
	FsRead  float64
	FsWrite float64
}
