/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package proxy

import (
	"context"
	"image"
	"net/http"
	"strings"

	"github.com/PaloMiku/miuno/internal/imageproc"
)

// The sizes of the pictures of the proxy.
//
// The rules are the ones of the FileServerProxyHandler of the upstream backend.
const (
	// emojiHeight is the height of the picture of a word of the language.
	emojiHeight = 128
	// avatarHeight is the height of the picture of an account.
	avatarHeight = 320
	// staticWidth and staticHeight are the size of the picture of a word of
	// the language that does not move.
	staticWidth  = 498
	staticHeight = 422
	// previewWidth and previewHeight are the size of the little picture of a
	// page of the web.
	previewWidth  = 200
	previewHeight = 200
)

// Query is what the caller of the proxy asks for.
//
// The rules are the ones of the query of the FileServerProxyHandler of the
// upstream backend.
type Query struct {
	// Emoji tells that the picture is the picture of a word of the language.
	Emoji bool
	// Avatar tells that the picture is the picture of an account.
	Avatar bool
	// Static tells that the picture is the picture of a word of the language
	// that does not move.
	Static bool
	// Preview tells that the picture is the little picture of a page of the
	// web.
	Preview bool
	// Badge tells that the picture is the mark of an account.
	Badge bool
}

// Result is the picture that the proxy answers with.
type Result struct {
	// Data holds the bytes of the picture.
	Data []byte
	// Mime is the kind of the contents of the picture.
	Mime string
	// Ext is the extension of the picture.
	Ext string
	// Raw tells whether the bytes are the bytes of the file itself.
	Raw bool
}

// Convert makes the picture of the proxy.
//
// The rules are the ones of the processImage of the FileServerProxyHandler of
// the upstream backend: a picture that is asked to be made smaller is made
// smaller, a picture of a kind that may not be made smaller is refused, and a
// picture of a kind that the browser may not show is refused.
func Convert(ctx context.Context, file *File, query Query) (*Result, error) {
	requiresConversion := query.Emoji || query.Avatar || query.Static || query.Preview || query.Badge
	if requiresConversion && !isConvertibleImage(file.Mime) {
		return nil, &StatusError{
			StatusCode: http.StatusNotFound,
			Message:    "Unexpected mime",
		}
	}

	if query.Emoji || query.Avatar {
		return convertEmojiOrAvatar(ctx, file, query)
	}

	if query.Static {
		return convertToBox(ctx, file, staticWidth, staticHeight)
	}

	if query.Preview {
		return convertToBox(ctx, file, previewWidth, previewHeight)
	}

	if query.Badge {
		return convertToBadge(ctx, file)
	}

	// The upstream backend draws the drawings of the vector on a picture at
	// two thousand and forty eight pixels at most, because a drawing of the
	// vector may hold scripts that the browser would run.
	if file.Mime == "image/svg+xml" {
		picture, err := decode(ctx, file)
		if err != nil {
			return nil, err
		}
		return write(imageproc.Resize(picture, maximumSVGSide, maximumSVGSide, false), file.Mime)
	}

	if !strings.HasPrefix(file.Mime, "image/") || !isBrowserSafe(file.Mime) {
		return nil, &StatusError{
			StatusCode: http.StatusForbidden,
			Message:    "Rejected type",
		}
	}

	return &Result{Data: file.Data, Mime: file.Mime, Ext: file.Ext, Raw: true}, nil
}

// convertEmojiOrAvatar makes the picture of a word of the language or the
// picture of an account.
//
// The rules are the ones of the processEmojiOrAvatar of the
// FileServerProxyHandler of the upstream backend: the picture keeps its shape
// and it is made to fit inside a height, and a picture that the library of the
// images of the upstream backend cannot turn into a picture that does not move
// is answered as it is.
//
// The upstream backend turns an animated picture into an animated picture of
// the WebP, which the standard library of Go cannot write. The port answers the
// picture of an animation as it is instead, because the picture it can write is
// the first frame of the animation and a frame of an animation is a picture
// that does not move.
func convertEmojiOrAvatar(ctx context.Context, file *File, query Query) (*Result, error) {
	if !query.Static && isAnimated(file) {
		return &Result{Data: file.Data, Mime: file.Mime, Ext: file.Ext, Raw: true}, nil
	}

	if !isAnimationConvertibleImage(file.Mime) && !query.Static {
		return &Result{Data: file.Data, Mime: file.Mime, Ext: file.Ext, Raw: true}, nil
	}

	height := avatarHeight
	if query.Emoji {
		height = emojiHeight
	}

	return convertToHeight(ctx, file, height)
}

// convertToBox makes a picture fit inside a box.
//
// The rules are the ones of the convertSharpToWebpStream of the
// ImageProcessingService of the upstream backend: the picture keeps its shape,
// it is made to fit inside the box, and it is not made bigger when it is
// smaller than the box.
func convertToBox(ctx context.Context, file *File, width, height int) (*Result, error) {
	picture, err := decode(ctx, file)
	if err != nil {
		return nil, err
	}

	return write(imageproc.Resize(picture, width, height, false), file.Mime)
}

// convertToHeight makes a picture fit inside a height.
//
// The rules are the ones of the resize of the library of the images of the
// upstream backend: the picture keeps its shape, the width of it follows the
// height, and the picture is not made bigger when it is smaller than the
// height.
func convertToHeight(ctx context.Context, file *File, height int) (*Result, error) {
	picture, err := decode(ctx, file)
	if err != nil {
		return nil, err
	}

	return write(imageproc.Resize(picture, 0, height, false), file.Mime)
}

// write writes a picture down.
//
// The upstream backend writes its pictures of the WebP, which the standard
// library of Go cannot write. The port writes them down in the format of the
// PNG when the picture holds a transparency, and in the format of the JPEG
// when it does not, the way the port writes the pictures of the drive.
func write(picture *image.NRGBA, mime string) (*Result, error) {
	data, kind, err := imageproc.Encode(picture, mime)
	if err != nil {
		return nil, err
	}

	return &Result{Data: data, Mime: kind, Ext: extensionOf(kind)}, nil
}

// extensionOf returns the extension of a picture.
//
// The rules are the ones of the misc/extension of the upstream backend, which
// names the pictures the way the browser does.
func extensionOf(mime string) string {
	switch mime {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "image/avif":
		return "avif"
	}
	return ""
}
