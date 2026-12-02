/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package videoproc makes the thumbnail of a video of the drive.
//
// The upstream backend makes it with FFmpeg: it takes one frame out of the
// video and hands it to the library of the images, which scales it the way it
// scales a picture. The port calls the FFmpeg of the machine and then scales
// the frame with its own library, so that a video of the drive gets the same
// thumbnail the upstream backend gives it.
//
// The FFmpeg is a program of the machine rather than a library in the tree, so
// every function of this package says whether it found one before it runs.
// An instance that holds no FFmpeg keeps working: the video of the drive gets
// no thumbnail, and the client shows the picture of the kind of the file, the
// way it does for the upstream backend when the generation fails.
package videoproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/png" // the decoder of the frame that FFmpeg writes
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/imageproc"
)

// ErrUnavailable reports that the machine holds no FFmpeg.
var ErrUnavailable = errors.New("videoproc: ffmpeg is not on the machine")

// ffmpegEnv names the program of the machine.
//
// The path of a program may be named by the environment rather than by the
// PATH of the process, because a Windows deployment of the port has no PATH
// entry for the build of FFmpeg it downloaded.
const ffmpegEnv = "MIUNO_FFMPEG"

// probeEnv names the program that reads the length of a video.
const probeEnv = "MIUNO_FFPROBE"

// framePosition is the place of the video that the thumbnail is taken at.
//
// The rules are the ones of the upstream VideoProcessingService, which asks
// for the frame of five percent of the video: the first frame of a video is
// often black or a title card, and the frame of the fifth percent is a frame
// of the contents.
//
// Source: packages/backend/src/core/VideoProcessingService.ts
const framePosition = 0.05

// commandTimeout is the time a program of the machine may take.
//
// A video of a broken container makes FFmpeg wait for bytes that never come,
// and the upload of the file would wait with it.
const commandTimeout = 20 * time.Second

// durationLine finds the length of the video in what FFmpeg says about it.
//
// FFmpeg writes the length as `Duration: 00:00:12.34` when it reads the head
// of a file, which is what the port reads when the machine holds no ffprobe.
var durationLine = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)

// Available reports whether the machine holds an FFmpeg.
func Available() bool {
	_, err := command()
	return err == nil
}

// Thumbnail makes the thumbnail of the video at the given path.
//
// It returns the contents of the thumbnail and the kind of them, or
// ErrUnavailable when the machine holds no FFmpeg.
//
// The rules are the ones of the upstream VideoProcessingService.
// generateVideoThumbnail: the frame of the fifth percent of the video is
// taken, and it is scaled to the size of a thumbnail.
func Thumbnail(ctx context.Context, path string) ([]byte, string, error) {
	ffmpeg, err := command()
	if err != nil {
		return nil, "", err
	}

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "miuno-videoproc-")
	if err != nil {
		return nil, "", fmt.Errorf("videoproc: make the directory of the frame: %w", err)
	}
	defer os.RemoveAll(dir)

	// The frame is written as a picture of the PNG, which is the format the
	// upstream backend asks FFmpeg for, and it is written before the port
	// reads it because the standard library of Go decodes a picture of the
	// PNG and not a stream of the frames of a video.
	frame := filepath.Join(dir, "frame.png")
	args := []string{
		// The program reads no terminal: an upload may be running in a
		// process that holds no terminal at all.
		"-nostdin",
		"-v", "error",
		"-y",
		// The length of the video is read from the head of the file, so
		// that the program does not decode the whole of it to reach the
		// place of the frame.
		"-ss", strconv.FormatFloat(seekOf(ctx, path), 'f', 3, 64),
		"-i", path,
		"-frames:v", "1",
		"-f", "image2",
		frame,
	}
	if err := run(ctx, ffmpeg, args...); err != nil {
		return nil, "", err
	}

	contents, err := os.ReadFile(frame)
	if err != nil {
		return nil, "", fmt.Errorf("videoproc: read the frame: %w", err)
	}

	picture, _, err := image.Decode(bytes.NewReader(contents))
	if err != nil {
		return nil, "", fmt.Errorf("videoproc: decode the frame: %w", err)
	}

	// The frame of a video holds no transparency, so the thumbnail of it is
	// written as a picture of the JPEG, which is smaller than the picture of
	// the PNG the frame came in.
	return imageproc.Thumbnail(picture, "image/jpeg")
}

// frameTimeout is the time the extraction of the frames of a video may take.
//
// The length of a video is not bounded by the upload, and a long video needs
// more than the time a thumbnail needs.
const frameTimeout = 2 * time.Minute

// Frames takes the frames of the video that the service of the instance is
// asked about.
//
// The rules are the ones of the upstream FileInfoService.detectSensitivity:
// the frames that start a group of pictures are decoded at a low resolution,
// the frames that are mostly black are dropped, and the rest are sampled by a
// Fibonacci sequence so that a long video is not sent to the service whole.
// Every frame is a picture of 299 by 299 pixels, which is the size the service
// reads.
//
// It returns no frame when the machine holds no FFmpeg.
func Frames(ctx context.Context, path string) ([][]byte, error) {
	ffmpeg, err := command()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, frameTimeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "miuno-frames-")
	if err != nil {
		return nil, fmt.Errorf("videoproc: make the directory of the frames: %w", err)
	}
	defer os.RemoveAll(dir)

	filter := "select='eq(pict_type,PICT_TYPE_I)'," +
		"blackframe=amount=0," +
		"metadata=select:key=lavfi.blackframe.pblack:value=50:function=less," +
		"scale=299:299"

	args := []string{
		"-nostdin",
		"-v", "error",
		"-y",
		"-skip_frame", "nokey",
		"-lowres", "3",
		"-i", path,
		"-an",
		"-vf", filter,
		"-fps_mode", "passthrough",
		"-f", "image2",
		filepath.Join(dir, "%d.png"),
	}
	if err := run(ctx, ffmpeg, args...); err != nil {
		return nil, err
	}

	files, err := frameFiles(dir)
	if err != nil {
		return nil, err
	}

	// The frames are sampled the way the upstream backend samples them: the
	// first frame, the second one, and then the frames of the Fibonacci
	// sequence of the index. A long video is therefore sent as a handful of
	// frames rather than as thousands of them.
	out := make([][]byte, 0, len(files))
	previous, next := 0, 1
	for index, file := range files {
		if index != 0 && index != next {
			continue
		}
		if index == 0 {
			previous, next = 1, 1
		} else {
			previous, next = next, previous+next
		}

		contents, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return nil, fmt.Errorf("videoproc: read the frame: %w", err)
		}
		out = append(out, contents)
	}

	return out, nil
}

// frameFiles returns the frames of the directory in the order of the numbers
// they are named by.
func frameFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("videoproc: read the frames: %w", err)
	}

	type frame struct {
		name   string
		number int
	}

	frames := make([]frame, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		number, err := strconv.Atoi(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
		if err != nil {
			continue
		}
		frames = append(frames, frame{name: entry.Name(), number: number})
	}

	sort.Slice(frames, func(i, j int) bool { return frames[i].number < frames[j].number })

	out := make([]string, len(frames))
	for i := range frames {
		out[i] = frames[i].name
	}
	return out, nil
}

// HasVideoTrack reports whether the file holds a video track.
//
// The rules are the ones of the upstream FileInfoService: a file of a video
// container that holds no video track is an audio file, and a file whose track
// nothing can read is taken as a video, because a wrong kind of the contents
// is better than a file that the instance refuses.
func HasVideoTrack(ctx context.Context, path string) bool {
	probe := os.Getenv(probeEnv)
	if probe == "" {
		found, err := exec.LookPath("ffprobe")
		if err != nil {
			return true
		}
		probe = found
	}

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, probe,
		"-v", "error",
		"-select_streams", "v",
		"-show_entries", "stream=codec_type",
		"-of", "default=nw=1:nk=1",
		path)
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return true
	}

	return strings.Contains(stdout.String(), "video")
}

// command returns the path of the FFmpeg of the machine.
func command() (string, error) {
	if name := os.Getenv(ffmpegEnv); name != "" {
		return name, nil
	}
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", ErrUnavailable
	}
	return path, nil
}

// seekOf returns the place of the video the frame is taken at.
//
// The length of the video is read by ffprobe, which is installed with FFmpeg
// on most machines, and out of what FFmpeg says about the file when the
// machine holds no ffprobe. A video whose length the port cannot read is read
// from the beginning, which is the frame the upstream backend would have taken
// had it known no length at all.
func seekOf(ctx context.Context, path string) float64 {
	if length, err := lengthOf(ctx, path); err == nil && length > 0 {
		return length * framePosition
	}
	return 0
}

// lengthOf returns the length of the video in seconds.
func lengthOf(ctx context.Context, path string) (float64, error) {
	probe := os.Getenv(probeEnv)
	if probe == "" {
		found, err := exec.LookPath("ffprobe")
		if err != nil {
			return lengthOfFromFFmpeg(ctx, path)
		}
		probe = found
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, probe,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=nw=1:nk=1",
		path)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return lengthOfFromFFmpeg(ctx, path)
	}

	length, err := strconv.ParseFloat(strings.TrimSpace(stdout.String()), 64)
	if err != nil {
		return 0, fmt.Errorf("videoproc: read the length: %w", err)
	}
	return length, nil
}

// lengthOfFromFFmpeg returns the length of the video out of what FFmpeg says
// about the file when it is asked to read it.
//
// FFmpeg answers with a status of failure when it is given no place to write
// anything, and the port reads the length out of what it says before that.
func lengthOfFromFFmpeg(ctx context.Context, path string) (float64, error) {
	ffmpeg := os.Getenv(ffmpegEnv)
	if ffmpeg == "" {
		found, err := exec.LookPath("ffmpeg")
		if err != nil {
			return 0, ErrUnavailable
		}
		ffmpeg = found
	}

	// The command is expected to fail, because it is given no place to write
	// anything, so the status of it says nothing about the length of the
	// video.
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "info", "-i", path)
	cmd.Stderr = &stderr
	_ = cmd.Run()

	length, ok := parseDurationLine(stderr.String())
	if !ok {
		return 0, fmt.Errorf("videoproc: read the length of %s", filepath.Base(path))
	}
	return length, nil
}

// parseDurationLine reads the length of a video out of what FFmpeg says about
// it.
func parseDurationLine(text string) (float64, bool) {
	match := durationLine.FindStringSubmatch(text)
	if match == nil {
		return 0, false
	}

	hours, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, false
	}
	minutes, err := strconv.Atoi(match[2])
	if err != nil {
		return 0, false
	}
	seconds, err := strconv.ParseFloat(match[3], 64)
	if err != nil {
		return 0, false
	}

	return float64(hours)*3600 + float64(minutes)*60 + seconds, true
}

// run runs a program of the machine and keeps what it says about a failure.
func run(ctx context.Context, name string, args ...string) error {
	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return fmt.Errorf("videoproc: %s: %w", filepath.Base(name), err)
		}
		return fmt.Errorf("videoproc: %s: %w: %s", filepath.Base(name), err, message)
	}
	return nil
}
