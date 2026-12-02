/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// The service that turns the HTML of the notes of the other instances into
// the markup of Misskey.
//
// The upstream backend turns it with the service `ApMfmService`, which reads
// the topics of the note out of the tags of its document and asks the service
// `MfmService` of it to do the work.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
package activitypub

import (
	"github.com/PaloMiku/miuno/internal/mfm"
)

// MfmFromHTMLService turns the HTML of a document of the federation into the
// markup of Misskey.
//
// The port holds the conversion of the markup of a note into the HTML of it
// as a function of the package of the federation, and the conversion of the
// HTML of a note of another instance into the markup of it as a service of
// its own, because the services of the notes and of the accounts of the port
// take the conversion as a part of their own.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
type MfmFromHTMLService struct{}

// HTMLToMFM turns the HTML of a text into the markup of Misskey.
//
// The upstream backend reads the topics of the note out of the tags of the
// document of it, cuts the mark that stands for a topic off the name of each
// of them, and hands the names of them to the conversion.
//
// Source: packages/backend/src/core/activitypub/ApMfmService.ts
func (MfmFromHTMLService) HTMLToMFM(html string, tags APObject) string {
	hashtagNames := ExtractApHashtags(tags)
	return mfm.FromHTML(html, hashtagNames)
}
