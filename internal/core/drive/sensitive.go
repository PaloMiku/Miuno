/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package drive

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/sensitivedetect"
	"github.com/PaloMiku/miuno/internal/videoproc"

	"github.com/jackc/pgx/v5"
)

// videoPornThreshold is how sure the service has to be of a frame that is
// porn for the video to count as porn.
//
// The value is the one of the upstream DriveService.
const videoPornThreshold = 0.75

// detectSensitive asks the service of the instance whether the picture of a
// file is sensitive, and it tells whether the file is marked as sensitive
// whatever the caller says.
//
// The rules are the ones of the upstream DriveService and the upstream
// FileInfoService, which ask the service of the instance about the pictures of
// the drive. They ask nothing when the file belongs to no account, when the
// account may see the sensitive pictures anyway, when the instance asks about
// no account, and when the file holds no picture of the kinds that the service
// knows.
func (s *Service) detectSensitive(ctx context.Context, path, mime string, orientation *int, picture image.Image, user *sqlc.User, instance *meta.Meta, policies map[string]any) (bool, bool, bool, error) {
	// A file of the instance itself belongs to no account, and the upstream
	// backend asks nothing about it.
	if user == nil || instance == nil {
		return false, false, false, nil
	}

	settings := sensitiveSettings(instance)

	// The instance asks about no account.
	if settings.Mode == "none" {
		return false, false, false, nil
	}

	// The port has no other instance, so the instance that asks about the
	// accounts of the other instances asks about nobody.
	if settings.Mode == "remote" {
		return false, false, false, nil
	}

	// The role of the account marks every file of it as sensitive, and the
	// upstream backend asks the service about nothing.
	always, _ := policies["alwaysMarkNsfw"].(bool)

	// The profile of the account marks every file of it as sensitive, and the
	// profile may mark the sensitive pictures of it as sensitive too.
	profileAlways, profileAuto, err := s.profileOf(ctx, user.ID)
	if err != nil {
		return false, false, false, err
	}

	// The instance marks the pictures that the service of it holds sensitive as
	// sensitive.
	forced := always || profileAlways

	sensitive, porn := false, false

	// The service knows only the pictures of certain kinds, and the frames
	// of a video of certain kinds when the instance asks about the videos.
	analyzeVideo := instance.EnableSensitiveMediaDetectionForVideos &&
		(mime == "image/apng" || strings.HasPrefix(mime, "video/"))

	if settings.Enabled() && !always {
		switch {
		case analyzeVideo:
			frames, err := videoproc.Frames(ctx, path)
			if err != nil {
				// The upstream backend warns about the failure and keeps
				// the file, because a video that nothing can read is not a
				// video that is known to be sensitive.
				slog.Default().Warn("the frames of the video were not read", "path", path, "error", err)
				break
			}

			guesses := sensitivedetect.NewClient(settings).Detect(ctx, frames)
			sensitive, porn = judgeFrames(guesses, settings.Threshold())

		case isPictureOfTheService(mime) && picture != nil:
			turned := 0
			if orientation != nil {
				turned = *orientation
			}

			prepared, err := sensitivedetect.Normalise(picture, turned)
			if err != nil {
				return false, false, false, err
			}

			client := sensitivedetect.NewClient(settings)
			guesses := client.Detect(ctx, [][]byte{prepared})
			if len(guesses) != 1 {
				return false, false, false, nil
			}

			sensitive, porn = sensitivedetect.Judge(guesses[0], settings.Threshold())
		}
	}

	if sensitive && (profileAuto || instance.SetSensitiveFlagAutomatically) {
		forced = true
	}

	return sensitive, porn, forced, nil
}

// judgeFrames aggregates the guesses about the frames of a video.
//
// The rules are the ones of the upstream FileInfoService: a frame that the
// service could not tell anything about is left out, and the video is
// sensitive when enough of the frames that were judged are sensitive. A video
// whose frames were all left out is not sensitive.
func judgeFrames(guesses [][]sensitivedetect.Prediction, sensitiveThreshold float64) (bool, bool) {
	judged := 0
	sensitive := 0
	porn := 0

	for _, guess := range guesses {
		if len(guess) == 0 {
			continue
		}
		judged++
		isSensitive, isPorn := sensitivedetect.Judge(guess, sensitiveThreshold)
		if isSensitive {
			sensitive++
		}
		if isPorn {
			porn++
		}
	}

	if judged == 0 {
		return false, false
	}

	return sensitive >= int(math.Ceil(float64(judged)*sensitiveThreshold)),
		porn >= int(math.Ceil(float64(judged)*videoPornThreshold))
}

// sensitiveSettings returns the settings of the detection of the sensitive
// pictures.
//
// The rules are the ones of the upstream settings of the instance.
func sensitiveSettings(instance *meta.Meta) sensitivedetect.Settings {
	return sensitivedetect.Settings{
		Mode:                instance.SensitiveMediaDetection,
		Sensitivity:         instance.SensitiveMediaDetectionSensitivity,
		APIURL:              deref(instance.SensitiveMediaDetectionAPIURL),
		APIKey:              deref(instance.SensitiveMediaDetectionAPIKey),
		Timeout:             time.Duration(instance.SensitiveMediaDetectionTimeout) * time.Millisecond,
		MaxImagesPerRequest: instance.SensitiveMediaDetectionMaxImagesPerRequest,
	}
}

// profileOf reads the settings of the profile of an account that tell whether
// the sensitive pictures of it are marked.
//
// The rules are the ones of the upstream DriveService, which reads them out of
// the profile of the account.
func (s *Service) profileOf(ctx context.Context, userID string) (alwaysMarkNsfw bool, autoSensitive bool, err error) {
	profile, err := s.queries.UserProfileOfUser(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// An account without a profile holds no such settings.
			return false, false, nil
		}
		return false, false, fmt.Errorf("drive: read the profile of the account: %w", err)
	}

	return profile.AlwaysMarkNsfw, profile.AutoSensitive, nil
}

// isPictureOfTheService reports whether the kind of the contents is one of the
// kinds whose picture the service of the instance knows.
//
// The rules are the ones of the upstream FileInfoService, which asks the
// service about the pictures of the JPEG, of the TIFF, of the PNG, of the GIF,
// of the APNG, of the WebP, of the AVIF, of the SVG, of the icon and of the
// BMP.
func isPictureOfTheService(kind string) bool {
	switch kind {
	case "image/jpeg", "image/tiff", "image/png", "image/gif", "image/apng",
		"image/vnd.mozilla.apng", "image/webp", "image/avif", "image/svg+xml",
		"image/x-icon", "image/bmp":
		return true
	}

	return false
}
