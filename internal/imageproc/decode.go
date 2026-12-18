/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package imageproc

import (
	"image"
	"io"

	"github.com/gen2brain/avif"
	"github.com/sergeymakinen/go-ico"
)

// DecodeConfig reads the size of a picture of the kind.
func DecodeConfig(mime string, r io.Reader) (image.Config, error) {
	switch mime {
	case "image/avif":
		return avif.DecodeConfig(r)
	case "image/x-icon", "image/vnd.microsoft.icon":
		return ico.DecodeConfig(r)
	}
	config, _, err := image.DecodeConfig(r)
	return config, err
}

// Decode reads the picture of a file of the kind.
func Decode(mime string, r io.Reader) (image.Image, error) {
	switch mime {
	case "image/avif":
		return avif.Decode(r, avif.Options{AutoRotate: true})
	case "image/x-icon", "image/vnd.microsoft.icon":
		return ico.Decode(r)
	}
	picture, _, err := image.Decode(r)
	return picture, err
}
