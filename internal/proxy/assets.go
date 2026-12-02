/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import _ "embed"

// DummyMime is the kind of the contents of the picture that the proxy answers
// with when the picture the caller asked for is not there.
const DummyMime = "image/png"

// dummyPicture is the picture that the proxy answers with when the picture the
// caller asked for is not there.
//
// The rules are the ones of the FileServerService of the upstream backend,
// which answers with the picture of the assets of the instance.
//
//go:embed assets/dummy.png
var dummyPicture []byte

// Dummy returns the picture that the proxy answers with when the picture the
// caller asked for is not there.
//
// The rules are the ones of the FileServerService of the upstream backend,
// which answers with the picture of the assets of the instance.
func Dummy() []byte {
	return dummyPicture
}
