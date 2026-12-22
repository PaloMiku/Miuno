//go:build !linux

/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package serverinfo

// TrafficReader reads the network and storage transfer rates of the instance.
//
// Outside of Linux the port does not read the counters of the system and tells
// zero.
type TrafficReader struct{}

// NewTrafficReader returns a reader that tells zero.
func NewTrafficReader() *TrafficReader {
	return &TrafficReader{}
}

// Read returns zero transfer rates.
func (r *TrafficReader) Read() Traffic {
	return Traffic{}
}
