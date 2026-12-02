/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package metrics exposes the measures of the instance in the text format of
// Prometheus.
//
// The package writes the format by hand instead of pulling in the client
// library of Prometheus, because the port keeps its dependencies at nine and
// a registry of counters, gauges and histograms is a few hundred lines. The
// price of the hand written format is that the format itself has to be
// written correctly, so the rules of the exposition format of Prometheus are
// pinned by `prometheus_test.go` rather than by review.
//
// The label values are limited to a closed set that the package names itself:
// the ten queues of the upstream backend, the five states of a job, the eight
// methods of HTTP, the three digits of a status code and the five states of
// the pool of the database. An open label, such as a path or a host, would let
// the number of the series grow with the traffic of the instance, and the
// process that scrapes them would die of it before the instance does.
//
// The package depends on the standard library, the domain of the queues and
// the metadata of the port, and on nothing else: it must not import the
// server, because every part of the server imports it.
package metrics
