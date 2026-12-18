/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"math"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/kolesa-team/go-webp/v2/decoder"
	"github.com/kolesa-team/go-webp/v2/webp"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// maximumSVGSide is the biggest side of the picture the port draws of a
// drawing of the vector.
//
// The value is the one of the upstream backend, which draws an SVG at 2048 by
// 2048 at most.
const maximumSVGSide = 2048

// ffmpegEnv names the program of the machine that reads the pictures the
// standard library of Go cannot read.
const ffmpegEnv = "MIUNO_FFMPEG"

// ffmpegTimeout is the time the program may take to read one picture.
const ffmpegTimeout = 20 * time.Second

// decode reads the picture of a file.
//
// The rules are the ones of the library of the images of the upstream backend,
// which reads the pictures of the PNG, of the JPEG, of the GIF, of the BMP, of
// the TIFF, of the WebP, of the AVIF, of the icon of the Windows and of the
// vector.
//
// The AVIF and the icon of the Windows are read by the FFmpeg of the machine,
// because the standard library of Go reads neither of them. The vector is
// drawn by the port itself, which runs no script of the drawing, the way the
// upstream backend draws it rather than handing it to the browser.
func decode(ctx context.Context, file *File) (image.Image, error) {
	reader := bytes.NewReader(file.Data)

	var (
		picture image.Image
		err     error
	)

	switch file.Mime {
	case "image/png", "image/apng", "image/vnd.mozilla.apng":
		picture, err = png.Decode(reader)
	case "image/jpeg":
		picture, err = jpeg.Decode(reader)
	case "image/gif":
		picture, err = gif.Decode(reader)
	case "image/bmp":
		picture, err = bmp.Decode(reader)
	case "image/tiff":
		picture, err = tiff.Decode(reader)
	case "image/webp":
		picture, err = webp.Decode(reader, &decoder.Options{})
	case "image/svg+xml":
		return decodeSVG(file.Data)
	case "image/avif", "image/x-icon", "image/vnd.microsoft.icon":
		return decodeWithFFmpeg(ctx, file.Data)
	default:
		return nil, unexpectedMime()
	}

	if err != nil {
		return nil, err
	}

	return picture, nil
}

// decodeSVG draws the picture of a drawing of the vector.
//
// It draws the drawing at its own size, or at the biggest size the upstream
// backend draws it at when the drawing is bigger. A drawing that the port
// cannot read is a picture of a kind that nothing knows, which is what the
// upstream backend answers for a drawing that the library of it cannot read.
func decodeSVG(data []byte) (picture image.Image, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			picture = nil
			err = unexpectedMime()
		}
	}()

	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, unexpectedMime()
	}

	width, height := icon.ViewBox.W, icon.ViewBox.H
	if width <= 0 || height <= 0 {
		width, height = 512, 512
	}

	scale := math.Min(1, maximumSVGSide/math.Max(width, height))
	width = math.Max(1, math.Ceil(width*scale))
	height = math.Max(1, math.Ceil(height*scale))

	icon.SetTarget(0, 0, width, height)

	target := image.NewNRGBA(image.Rect(0, 0, int(width), int(height)))
	raster := rasterx.NewDasher(int(width), int(height), rasterx.NewScannerGV(int(width), int(height), target, target.Bounds()))
	icon.Draw(raster, 1)

	return target, nil
}

// decodeWithFFmpeg reads a picture with the FFmpeg of the machine.
//
// The FFmpeg is a program of the machine rather than a library in the tree,
// the way it is for the thumbnails of the videos. An instance that holds no
// FFmpeg answers the picture the way it answered it before the program was
// read.
func decodeWithFFmpeg(ctx context.Context, data []byte) (image.Image, error) {
	ffmpeg := os.Getenv(ffmpegEnv)
	if ffmpeg == "" {
		found, err := exec.LookPath("ffmpeg")
		if err != nil {
			return nil, unexpectedMime()
		}
		ffmpeg = found
	}

	ctx, cancel := context.WithTimeout(ctx, ffmpegTimeout)
	defer cancel()

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-nostdin",
		"-v", "error",
		"-i", "pipe:0",
		"-frames:v", "1",
		"-f", "image2pipe",
		"-vcodec", "png",
		"pipe:1",
	)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = &stderr

	output, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return nil, unexpectedMime()
		}
		return nil, fmt.Errorf("proxy: read the picture with ffmpeg: %w: %s", err, stderr.String())
	}

	picture, err := png.Decode(bytes.NewReader(output))
	if err != nil {
		return nil, unexpectedMime()
	}
	return picture, nil
}

// unexpectedMime is the failure of a picture of a kind that nothing can read.
func unexpectedMime() error {
	return &StatusError{
		StatusCode: http.StatusNotFound,
		Message:    "Unexpected mime",
	}
}
