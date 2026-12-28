/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package metrics exposes the measures of the instance in the text format of
// Prometheus through the official Go client library.
//
// The label values are limited to a closed set that the package names itself:
// the ten queues of the upstream backend, the five states of a job, the eight
// methods of HTTP, the three digits of a status code and the five states of
// the pool of the database.
package metrics
