/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package activitypub

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	coreuser "github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/mid"
)

// PublicCollection is the address of the collection of the items that every
// account of the federation holds.
//
// The upstream backend writes it into the documents of the accounts and of
// the activities, and the instances of the other networks read it to know
// where the items of the account are.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
const PublicCollection = "https://www.w3.org/ns/activitystreams#Public"

// The kind of the choice of a question.
//
// The upstream backend writes the choices of a question as notes, because
// the instances of the other networks read a question as a note with a list
// of the choices in it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
const questionChoiceType = "Note"

// Renderer builds the documents of the federation.
//
// The upstream backend writes the documents of the federation with the
// service `ApRendererService`, which holds the repositories of the accounts,
// of the notes, of the files and of the questions of the instance, and which
// reads the key pair of the account out of the database.
//
// The port does not hold one service with all of that in it, because the
// models of the instance are still being ported, and because the service of
// the upstream backend reaches into the database from six directions. The
// port asks the caller for the parts that it needs instead, through the
// shapes of the file `models.go` and through the arguments of the methods,
// so that the caller holds the queries and the port holds the rules of the
// documents.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
type Renderer struct {
	// InstanceURL is the address of the instance, such as
	// `https://misskey.example.com`.
	InstanceURL string

	// Host is the name of the host of the instance, such as
	// `misskey.example.com`.
	Host string

	// SystemAvatarURL is the address of the picture of the account of the
	// system of the instance.
	SystemAvatarURL string

	// SystemBannerURL is the address of the banner of the instance, and it
	// is empty when the instance holds no banner.
	//
	// The upstream backend reads the banner of the instance out of the
	// settings of the instance.
	SystemBannerURL string

	// Now returns the moment of the port.
	//
	// The upstream backend writes the moment of the present into the
	// activities that it builds, with the class `Date` of the runtime of
	// Node. The port takes the clock of it as an argument, so that the
	// documents that it builds can be compared with the documents of the
	// upstream backend.
	Now func() time.Time
}

// now returns the moment of the port.
func (r *Renderer) now() time.Time {
	if r.Now == nil {
		return time.Now().UTC()
	}
	return r.Now().UTC()
}

// userURI returns the address of the account of the instance.
//
// The upstream backend writes the address of the account of the instance as
// the address of the account itself followed by the identifier of it.
//
// Source: packages/backend/src/core/entities/UserEntityService.ts
func (r *Renderer) userURI(userID string) string {
	return r.InstanceURL + "/users/" + userID
}

// noteURI returns the address of a note of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) noteURI(noteID string) string {
	return r.InstanceURL + "/notes/" + noteID
}

// published writes the moment of the creation of a note into the document
// of it.
//
// The upstream backend reads the moment out of the identifier of the note,
// and the port takes it out of the note itself, because the caller of the
// renderer holds the note and it reads the moment out of the identifier of
// it with the way of writing that the instance uses.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func published(note *Note) string {
	if note.Published.IsZero() {
		return ""
	}
	return note.Published.UTC().Format("2006-01-02T15:04:05.000Z")
}

// RenderNote builds the document of a note of the instance.
//
// The upstream backend writes the markup of the note into the field
// `content` of the document of it, and it writes the markup itself into the
// field `_misskey_content` of it when the markup holds something that the
// other instances cannot read.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderNote(note *Note, includeReply bool) (IObject, error) {
	if note == nil {
		return nil, newAPError("renderNote: the note is missing")
	}

	attributedTo := r.userURI(note.UserID)

	mentions := make([]any, 0, len(note.MentionedRemoteUsers))
	for _, user := range note.MentionedRemoteUsers {
		mentions = append(mentions, user.URI)
	}

	var to []any
	var cc []any

	// The upstream backend writes the addresses of the audience of the note
	// into the fields `to` and `cc` of it, and the visibility of the note
	// tells which of the two holds them.
	switch note.Visibility {
	case "public":
		to = []any{PublicCollection}
		cc = append([]any{attributedTo + "/followers"}, mentions...)
	case "home":
		to = []any{attributedTo + "/followers"}
		cc = append([]any{PublicCollection}, mentions...)
	case "followers":
		to = []any{attributedTo + "/followers"}
		cc = mentions
	default:
		to = mentions
		// The upstream backend holds the fields of the audience of the note
		// as lists from the moment it declares them, so a note for the users
		// it names holds no accounts besides them in the field `cc` of it as
		// an empty list rather than as nothing: a reader of the documents of
		// the federation that reads no list out of nothing would miss the
		// audience of the note.
		//
		// Source: packages/backend/src/core/activitypub/ApRendererService.ts (renderNote)
		cc = []any{}
	}

	// The upstream backend writes the quote of the note into the field
	// `_misskey_quote` of the document of it, and it writes the address of
	// the quote into the field `quoteUrl` of it.
	var quote string
	if note.QuoteURI != nil {
		quote = *note.QuoteURI
	}

	// The upstream backend writes the topic of the note into the field
	// `summary` of the document of it, and it writes the empty word of the
	// zero width space when the topic of the note is the empty text, so
	// that the instances of the other networks read a summary in the
	// document of it.
	//
	// A note that holds no topic at all has no field `summary` in the
	// document of it, because the upstream backend writes nothing for the
	// topic that it does not have.
	var summary any
	if note.CW != nil {
		if *note.CW == "" {
			summary = "\u200B"
		} else {
			summary = *note.CW
		}
	}

	// The upstream backend writes the quote of the note into the HTML of it,
	// because the instances of the other networks read only the HTML.
	var extraHTML string
	if quote != "" {
		extraHTML = `<br><br><span class="quote-inline">RE: <a href="` + escapeHTML(quote) + `">` + escapeHTML(quote) + "</a></span>"
	}

	content := ToHTML(note.Text, note.MentionedRemoteUsers, extraHTML, r.InstanceURL)

	// The upstream backend writes the tags of the note into the field `tag`
	// of the document of it, and the topics and the mentions and the emojis
	// of the note are the tags of it.
	tags := make([]any, 0, len(note.Tags)+len(note.Mentions)+len(note.Emojis))
	for _, tag := range note.Tags {
		tags = append(tags, r.RenderHashtag(tag))
	}
	for _, mention := range note.Mentions {
		tags = append(tags, r.RenderMention(mention))
	}
	for i := range note.Emojis {
		tags = append(tags, r.RenderEmoji(&note.Emojis[i]))
	}

	// The upstream backend marks a note as sensitive when the note holds a
	// topic or when any of the files of it is marked as sensitive, because the
	// instances of the other networks read the flag of the note rather than
	// the flag of the file: a note whose only warning is on its file reaches
	// Mastodon without a warning at all.
	//
	// Source: packages/backend/src/core/activitypub/ApRendererService.ts
	sensitive := note.CW != nil
	for i := range note.Attachments {
		if note.Attachments[i].IsSensitive {
			sensitive = true
			break
		}
	}

	document := IObject{
		"id":           r.noteURI(note.ID),
		"type":         "Note",
		"attributedTo": attributedTo,
		"content":      content.Content,
		"published":    published(note),
		"to":           to,
		"cc":           cc,
		"attachment":   r.renderAttachments(note.Attachments),
		"sensitive":    sensitive,
		"tag":          tags,
	}

	if includeReply {
		document["inReplyTo"] = note.InReplyTo
	}

	// The upstream backend writes no field `summary` into the document of
	// a note that holds no topic.
	if summary != nil {
		document["summary"] = summary
	}

	// The upstream backend leaves the field `_misskey_content` and the
	// field `source` out when the markup of the note holds nothing that the
	// other instances cannot read.
	if !content.NoMisskeyContent {
		document["_misskey_content"] = note.Text
		document["source"] = map[string]any{
			"content":   note.Text,
			"mediaType": "text/x.misskeymarkdown",
		}
	}

	if note.QuoteURI != nil {
		document["_misskey_quote"] = *note.QuoteURI
		document["quoteUrl"] = *note.QuoteURI

		// The upstream backend writes the quote in the two fields that
		// Misskey and the forks of Mastodon read. The port writes the field
		// `quote` of FEP-044f and the field `quoteUri` of Fedibird as well,
		// because Mastodon, Sharkey and Iceshrimp.NET read the quote there:
		// a note that carries only the two fields of Misskey loses its
		// quote on those instances.
		//
		// Source: https://w3id.org/fep/044f
		document["quote"] = *note.QuoteURI
		document["quoteUri"] = *note.QuoteURI
	}

	if note.Poll != nil {
		renderPoll(document, note.Poll, r.now())
	}

	if note.UpdatedAt != nil {
		document["updated"] = note.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z")
	}

	return document, nil
}

// renderAttachments writes the files of a note into the document of it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) renderAttachments(files []DriveFile) []any {
	attachments := make([]any, 0, len(files))
	for i := range files {
		attachments = append(attachments, r.RenderDocument(&files[i]))
	}
	return attachments
}

// renderPoll writes the question of a note into the document of it.
//
// The upstream backend writes the question of a note into the fields `oneOf`
// and `anyOf` of the document of it, and it writes the moment of the end of
// the question into the field `endTime` of it, or into the field `closed` of
// it when the question is already closed.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func renderPoll(document IObject, poll *Poll, now time.Time) {
	field := "oneOf"
	if poll.Multiple {
		field = "anyOf"
	}

	choices := make([]any, 0, len(poll.Choices))
	for i, choice := range poll.Choices {
		votes := 0
		if i < len(poll.Votes) {
			votes = poll.Votes[i]
		}

		choices = append(choices, map[string]any{
			"type": questionChoiceType,
			"name": choice,
			"replies": map[string]any{
				"type":       "Collection",
				"totalItems": votes,
			},
		})
	}

	document["type"] = "Question"
	document[field] = choices

	if poll.ExpiresAt != nil {
		if poll.ExpiresAt.Before(now) {
			document["closed"] = poll.ExpiresAt.UTC().Format("2006-01-02T15:04:05.000Z")
		} else {
			document["endTime"] = poll.ExpiresAt.UTC().Format("2006-01-02T15:04:05.000Z")
		}
	}
}

// RenderQuestion builds the document of a question of the instance.
//
// The upstream backend writes the question of a note into a document of its
// own, whose address is the address of the question.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderQuestion(userID string, note *Note, poll *Poll) IObject {
	field := "oneOf"
	if poll.Multiple {
		field = "anyOf"
	}

	choices := make([]any, 0, len(poll.Choices))
	for i, choice := range poll.Choices {
		votes := 0
		if i < len(poll.Votes) {
			votes = poll.Votes[i]
		}

		choices = append(choices, map[string]any{
			"name":           choice,
			"_misskey_votes": votes,
			"replies": map[string]any{
				"type":       "Collection",
				"totalItems": votes,
			},
		})
	}

	return IObject{
		"type":    "Question",
		"id":      r.InstanceURL + "/questions/" + note.ID,
		"actor":   r.userURI(userID),
		"content": note.Text,
		field:     choices,
	}
}

// RenderPerson builds the document of an account of the instance.
//
// The upstream backend writes the document of the account of the instance
// with the address of the account, the address of the inbox of it, the
// address of the outbox of it and the key of it.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderPerson(user *LocalUser) (IObject, error) {
	if user == nil {
		return nil, newAPError("renderPerson: the account is missing")
	}

	id := r.userURI(user.ID)

	// The upstream backend writes the account of the system as an
	// application, because the account of the system acts for the instance
	// itself.
	kind := "Person"
	switch {
	case coreuser.IsSystemAccountUsername(user.Username):
		kind = "Application"
	case user.IsBot:
		kind = "Service"
	}

	document := IObject{
		"type":                                  kind,
		"id":                                    id,
		"inbox":                                 id + "/inbox",
		"outbox":                                id + "/outbox",
		"followers":                             id + "/followers",
		"following":                             id + "/following",
		"featured":                              id + "/collections/featured",
		"sharedInbox":                           r.InstanceURL + "/inbox",
		"endpoints":                             map[string]any{"sharedInbox": r.InstanceURL + "/inbox"},
		"url":                                   r.InstanceURL + "/@" + user.Username,
		"preferredUsername":                     user.Username,
		"name":                                  unwrap(user.Name),
		"summary":                               r.renderSummary(user),
		"_misskey_summary":                      unwrap(user.Description),
		"_misskey_followedMessage":              unwrap(user.FollowedMessage),
		"_misskey_requireSigninToViewContents":  user.RequireSigninToViewContents,
		"_misskey_makeNotesFollowersOnlyBefore": unwrap(user.MakeNotesFollowersOnlyBefore),
		"_misskey_makeNotesHiddenBefore":        unwrap(user.MakeNotesHiddenBefore),
		"manuallyApprovesFollowers":             user.IsLocked,
		"discoverable":                          user.IsExplorable,
		"isCat":                                 user.IsCat,
	}

	// The upstream backend writes the picture of the account of the
	// instance into the field `icon` of the document of it, and it writes
	// the image that stands for the account when the account holds no
	// picture of its own.
	switch {
	case user.Avatar != nil:
		document["icon"] = r.RenderImage(user.Avatar)
	case kind == "Application":
		document["icon"] = r.RenderSystemAvatar()
	default:
		document["icon"] = r.RenderIdenticon(user)
	}

	// The upstream backend writes the banner of the account into the field
	// `image` of the document of it, and it writes nothing when the
	// account holds no banner of its own.
	switch {
	case user.Banner != nil:
		document["image"] = r.RenderImage(user.Banner)
	case kind == "Application":
		document["image"] = r.RenderSystemBanner()
	default:
		document["image"] = nil
	}

	// The upstream backend writes the key of the account into the
	// document of it, and it writes it always, because the account of the
	// instance always holds a key.
	document["publicKey"] = r.RenderKey(user, "#main-key")

	tags := make([]any, 0, len(user.Emojis)+len(user.Tags))
	for i := range user.Emojis {
		tags = append(tags, r.RenderEmoji(&user.Emojis[i]))
	}
	for _, tag := range user.Tags {
		tags = append(tags, r.RenderHashtag(tag))
	}
	document["tag"] = tags

	// The upstream backend writes the fields of the profile of the account
	// into the field `attachment` of the document of it, and it writes the
	// address of the page of the field when the field holds one.
	attachments := make([]any, 0, len(user.Fields))
	for _, field := range user.Fields {
		value := field.Value
		if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
			value = rewriteURL(value)
		}

		attachments = append(attachments, map[string]any{
			"type":  "PropertyValue",
			"name":  field.Name,
			"value": value,
		})
	}
	if len(attachments) > 0 {
		document["attachment"] = attachments
	}

	if user.MovedToURI != nil {
		document["movedTo"] = *user.MovedToURI
	}

	if user.AlsoKnownAs != nil {
		aliases := make([]any, 0, len(user.AlsoKnownAs))
		for _, alias := range user.AlsoKnownAs {
			aliases = append(aliases, alias)
		}
		document["alsoKnownAs"] = aliases
	}

	if user.Birthday != nil {
		document["vcard:bday"] = *user.Birthday
	}

	if user.Location != nil {
		document["vcard:Address"] = *user.Location
	}

	return document, nil
}

// renderSummary writes the description of an account into the document of
// it as the HTML of it.
//
// The upstream backend writes the description of the account of the instance
// into the field `summary` of the document of it as the HTML of the markup
// of the description, and it writes nothing when the account holds no
// description.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) renderSummary(user *LocalUser) any {
	if user.Description == nil || *user.Description == "" {
		return nil
	}

	return ToHTML(*user.Description, nil, "", r.InstanceURL).Content
}

// RenderCreate builds the activity of the creation of a note.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderCreate(object IObject, note *Note) IObject {
	activity := IObject{
		"id":        r.noteURI(note.ID) + "/activity",
		"actor":     r.userURI(note.UserID),
		"type":      "Create",
		"published": published(note),
		"object":    object,
	}

	// The upstream backend copies the addresses of the audience of the note
	// into the activity of it, so that the instances of the other networks
	// read the audience of the activity and not only the one of the note.
	if to, ok := object["to"]; ok {
		activity["to"] = to
	}
	if cc, ok := object["cc"]; ok {
		activity["cc"] = cc
	}

	return activity
}

// RenderAnnounce builds the activity of the sharing of a note.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderAnnounce(object any, note *Note) (IObject, error) {
	attributedTo := r.userURI(note.UserID)

	var to []any
	var cc []any

	switch note.Visibility {
	case "public":
		to = []any{PublicCollection}
		cc = []any{attributedTo + "/followers"}
	case "home":
		to = []any{attributedTo + "/followers"}
		cc = []any{PublicCollection}
	case "followers":
		to = []any{attributedTo + "/followers"}
		// The upstream backend holds the field `cc` of the sharing as an
		// empty list for the sharing of a note of the followers of the
		// account, and the port holds it the same way: a reader of the
		// activities of the federation that reads no list out of nothing
		// would miss the audience of the sharing.
		//
		// Source: packages/backend/src/core/activitypub/ApRendererService.ts (renderAnnounce)
		cc = []any{}
	default:
		return nil, newAPError("renderAnnounce: cannot render non-public note")
	}

	return IObject{
		"id":        r.noteURI(note.ID) + "/activity",
		"actor":     attributedTo,
		"type":      "Announce",
		"published": published(note),
		"to":        to,
		"cc":        cc,
		"object":    object,
	}, nil
}

// RenderFollow builds the activity of the following of an account.
//
// The upstream backend writes the address of the following into the
// identifier of the activity, and it takes the address that the request of
// the following carries when the request holds one.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderFollow(followerID string, followerURI string, followeeID string, followeeURI string, requestID string) IObject {
	id := requestID
	if id == "" {
		id = r.InstanceURL + "/follows/" + followerID + "/" + followeeID
	} else if followerURI == r.userURI(followerID) && mid.AIDRe.MatchString(id) {
		// Local pending requests can supply the database row ID.
		id = r.InstanceURL + "/follows/" + id
	}

	return IObject{
		"id":     id,
		"type":   "Follow",
		"actor":  followerURI,
		"object": followeeURI,
	}
}

// RenderFollowUser returns the address of the account that the following
// concerns.
//
// The upstream backend reads the account out of the database and writes its
// address, and the port asks the caller for the account, because the port
// does not read the database of the instance from the renderer.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderFollowUser(userID string, host string, uri string) string {
	// The upstream backend writes the address of the account of another
	// instance as the address that the other instance gave for it, and it
	// writes the address of the account of the instance as the address of
	// the account itself followed by the identifier of it.
	if host != "" {
		return uri
	}
	return r.userURI(userID)
}

// RenderAccept builds the activity of the accepting of a following.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderAccept(object any, userID string) IObject {
	return IObject{
		"type":   "Accept",
		"actor":  r.userURI(userID),
		"object": object,
	}
}

// RenderReject builds the activity of the refusing of a following.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderReject(object any, userID string) IObject {
	return IObject{
		"type":   "Reject",
		"actor":  r.userURI(userID),
		"object": object,
	}
}

// RenderUndo builds the activity of the taking back of an activity.
//
// The upstream backend writes the identifier of the activity that is taken
// back into the identifier of the undo, when the activity lies on the
// instance itself.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderUndo(object any, userID string) IObject {
	document := IObject{
		"type":      "Undo",
		"actor":     r.userURI(userID),
		"object":    object,
		"published": r.now().Format("2006-01-02T15:04:05.000Z"),
	}

	if inner, ok := object.(map[string]any); ok {
		if objectID, ok := inner["id"].(string); ok && r.isLocalURI(objectID) {
			document["id"] = objectID + "/undo"
		}
	}

	return document
}

// RenderDelete builds the activity of the deletion of an object.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderDelete(object any, userID string) IObject {
	return IObject{
		"type":      "Delete",
		"actor":     r.userURI(userID),
		"object":    object,
		"published": r.now().Format("2006-01-02T15:04:05.000Z"),
	}
}

// RenderUpdate builds the activity of the change of an object.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderUpdate(object any, userID string) IObject {
	// The upstream backend names the activity after the moment the note was
	// edited, so that an activity that is sent again is of no account to the
	// instance that heard it already.
	updated := r.now()
	if document, ok := object.(map[string]any); ok {
		if raw, ok := document["updated"].(string); ok {
			if moment, ok := ParseAPTime(raw); ok {
				updated = moment
			}
		}
	}

	return IObject{
		"id":        r.InstanceURL + "/users/" + userID + "#updates/" + strconv.FormatInt(updated.UnixMilli(), 10),
		"actor":     r.userURI(userID),
		"type":      "Update",
		"to":        []any{PublicCollection},
		"object":    object,
		"published": r.now().Format("2006-01-02T15:04:05.000Z"),
	}
}

// RenderMove builds the activity of the moving of an account.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderMove(srcID string, srcURI string, dstID string, dstURI string) IObject {
	return IObject{
		"id":     r.InstanceURL + "/moves/" + srcID + "/" + dstID,
		"actor":  srcURI,
		"type":   "Move",
		"object": srcURI,
		"target": dstURI,
	}
}

// RenderBlock builds the activity of the blocking of an account.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderBlock(blockerID string, blockeeURI string, blockID string) (IObject, error) {
	if blockeeURI == "" {
		return nil, newAPError("renderBlock: missing blockee uri")
	}

	return IObject{
		"type":   "Block",
		"id":     r.InstanceURL + "/blocks/" + blockID,
		"actor":  r.userURI(blockerID),
		"object": blockeeURI,
	}, nil
}

// RenderFlag builds the activity of the report of an object.
//
// The upstream backend writes the account of the system as the actor of the
// report, so that the account that reports it stays hidden.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderFlag(userID string, object any, content string) IObject {
	return IObject{
		"type":    "Flag",
		"actor":   r.userURI(userID),
		"content": content,
		"object":  object,
	}
}

// RenderAdd builds the activity of the adding of an object.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderAdd(userID string, target any, object any) IObject {
	return IObject{
		"type":   "Add",
		"actor":  r.userURI(userID),
		"target": target,
		"object": object,
	}
}

// RenderRemove builds the activity of the removing of an object.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderRemove(userID string, target any, object any) IObject {
	return IObject{
		"type":   "Remove",
		"actor":  r.userURI(userID),
		"target": target,
		"object": object,
	}
}

// RenderLike builds the activity of the liking of a note.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderLike(reactionID string, userID string, noteID string, noteURI string, reaction string) IObject {
	object := noteURI
	if object == "" {
		object = r.noteURI(noteID)
	}

	return IObject{
		"type":              "Like",
		"id":                r.InstanceURL + "/likes/" + reactionID,
		"actor":             r.InstanceURL + "/users/" + userID,
		"object":            object,
		"content":           reaction,
		"_misskey_reaction": reaction,
	}
}

// RenderDocument builds the document of a file of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderDocument(file *DriveFile) IObject {
	return IObject{
		"type":      "Document",
		"mediaType": file.MediaType,
		"url":       file.URL,
		"name":      unwrap(file.Comment),
		"width":     unwrap(file.Width),
		"height":    unwrap(file.Height),
		"sensitive": file.IsSensitive,
	}
}

// unwrap returns the value that the pointer holds, and nothing when the
// pointer holds nothing.
//
// The upstream backend writes the fields of a document that it does not have
// as nothing, and the port writes them the same way, so that the JSON of the
// document of the port and the JSON of the document of the upstream backend
// hold the same fields.
func unwrap(value any) any {
	switch typed := value.(type) {
	case *string:
		if typed == nil {
			return nil
		}
		return *typed
	case *int:
		if typed == nil {
			return nil
		}
		return *typed
	case *int64:
		if typed == nil {
			return nil
		}
		return *typed
	}
	return value
}

// RenderImage builds the document of an image of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderImage(file *DriveFile) IObject {
	return IObject{
		"type":      "Image",
		"url":       file.URL,
		"sensitive": file.IsSensitive,
		"name":      unwrap(file.Comment),
	}
}

// RenderIdenticon builds the document of the image that stands for the
// account of the instance.
//
// The upstream backend writes the image of the identicon of the account when
// the account holds no picture of its own.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderIdenticon(user *LocalUser) IObject {
	return IObject{
		"type":      "Image",
		"url":       r.IdenticonURL(user),
		"sensitive": false,
		"name":      nil,
	}
}

// IdenticonURL returns the address of the image that stands for the
// account of the instance.
//
// The upstream backend writes the name of the account of the instance in
// small letters and the name of the host of the instance behind it.
//
// Source: packages/backend/src/core/entities/UserEntityService.ts
func (r *Renderer) IdenticonURL(user *LocalUser) string {
	return r.InstanceURL + "/identicon/" + strings.ToLower(user.Username) + "@" + r.Host
}

// RenderSystemAvatar builds the document of the picture of the account of
// the system of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderSystemAvatar() IObject {
	return IObject{
		"type":      "Image",
		"url":       r.SystemAvatarURL,
		"sensitive": false,
		"name":      nil,
	}
}

// RenderSystemBanner builds the document of the banner of the instance.
//
// The upstream backend writes the banner of the instance into the document
// of the account of the system, and it writes nothing when the instance
// holds no banner.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderSystemBanner() IObject {
	if r.SystemBannerURL == "" {
		return nil
	}

	return IObject{
		"type":      "Image",
		"url":       r.SystemBannerURL,
		"sensitive": false,
		"name":      nil,
	}
}

// RenderEmoji builds the document of an emoji of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderEmoji(emoji *Emoji) IObject {
	updated := emoji.Updated
	if updated == "" {
		updated = r.now().Format("2006-01-02T15:04:05.000Z")
	}

	mediaType := "image/png"
	if emoji.MediaType != nil {
		mediaType = *emoji.MediaType
	}

	return IObject{
		"id":      r.InstanceURL + "/emojis/" + emoji.Name,
		"type":    "Emoji",
		"name":    ":" + emoji.Name + ":",
		"updated": updated,
		"icon": map[string]any{
			"type":      "Image",
			"mediaType": mediaType,
			"url":       emoji.URL,
		},
		"_misskey_license": map[string]any{
			"freeText": unwrap(emoji.License),
		},
	}
}

// RenderHashtag builds the document of a topic of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderHashtag(tag string) IObject {
	return IObject{
		"type": "Hashtag",
		"href": r.InstanceURL + "/tags/" + encodeURIComponent(tag),
		"name": "#" + tag,
	}
}

// RenderMention builds the document of a mention of an account.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderMention(mention Mention) IObject {
	name := "@" + mention.Username
	if mention.Host != "" {
		name += "@" + mention.Host
	}

	href := mention.URI
	if href == "" {
		href = r.userURI(mention.ID)
	}

	return IObject{
		"type": "Mention",
		"href": href,
		"name": name,
	}
}

// RenderKey builds the document of the key of an account of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderKey(user *LocalUser, postfix string) IObject {
	return IObject{
		"id":           r.InstanceURL + "/users/" + user.ID + postfix,
		"type":         "Key",
		"owner":        r.userURI(user.ID),
		"publicKeyPem": user.PublicKeyPEM,
	}
}

// RenderTombstone builds the document of the tombstone of a note of the
// instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderTombstone(id string) IObject {
	return IObject{
		"id":   id,
		"type": "Tombstone",
	}
}

// RenderFollowRelay builds the activity of the following of the relay of
// the instance.
//
// The upstream backend writes the activity of the following of the relay of
// the instance, and the relay of the instance follows the collection of the
// items that every account of the federation holds.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderFollowRelay(relayID string, relayActorID string) IObject {
	return IObject{
		"id":     r.InstanceURL + "/activities/follow-relay/" + relayID,
		"type":   "Follow",
		"actor":  r.userURI(relayActorID),
		"object": PublicCollection,
	}
}

// RenderVote builds the activity of a vote of a question of the instance.
//
// The upstream backend writes the vote of a question as the creation of a
// note, because the instances of the other networks read a vote of a
// question as a note that answers the question.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderVote(userID string, voteID string, choice int, poll *Poll, noteURI string, pollOwnerURI string) IObject {
	name := ""
	if choice >= 0 && choice < len(poll.Choices) {
		name = poll.Choices[choice]
	}

	return IObject{
		"id":        r.InstanceURL + "/users/" + userID + "#votes/" + voteID + "/activity",
		"actor":     r.userURI(userID),
		"type":      "Create",
		"to":        []any{pollOwnerURI},
		"published": r.now().Format("2006-01-02T15:04:05.000Z"),
		"object": IObject{
			"id":           r.InstanceURL + "/users/" + userID + "#votes/" + voteID,
			"type":         "Note",
			"attributedTo": r.userURI(userID),
			"to":           []any{pollOwnerURI},
			"inReplyTo":    noteURI,
			"name":         name,
		},
	}
}

// RenderOrderedCollectionPage builds the page of an ordered collection of
// the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderOrderedCollectionPage(id string, totalItems any, orderedItems any, partOf string, prev string, next string) IObject {
	page := IObject{
		"id":           id,
		"partOf":       partOf,
		"type":         "OrderedCollectionPage",
		"totalItems":   totalItems,
		"orderedItems": orderedItems,
	}

	if prev != "" {
		page["prev"] = prev
	}
	if next != "" {
		page["next"] = next
	}

	return page
}

// RenderOrderedCollection builds an ordered collection of the instance.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) RenderOrderedCollection(id string, totalItems int, first string, last string, orderedItems []IObject) IObject {
	collection := IObject{
		"id":         id,
		"type":       "OrderedCollection",
		"totalItems": totalItems,
	}

	if first != "" {
		collection["first"] = first
	}
	if last != "" {
		collection["last"] = last
	}
	if orderedItems != nil {
		items := make([]any, 0, len(orderedItems))
		for _, item := range orderedItems {
			items = append(items, item)
		}
		collection["orderedItems"] = items
	}

	return collection
}

// AddContext writes the contexts of the federation into a document.
//
// The upstream backend writes the contexts of the federation into the front
// of every document that it builds, and it gives a document that holds no
// identifier an identifier of its own.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func (r *Renderer) AddContext(document IObject) IObject {
	out := make(IObject, len(document)+1)
	for key, value := range document {
		out[key] = value
	}

	if id, ok := out["id"]; !ok || id == nil {
		out["id"] = r.InstanceURL + "/" + newUUID()
	}

	out["@context"] = Context()

	return out
}

// isLocalURI reports whether an address lies on the instance.
//
// The upstream backend tells the addresses of the instance apart by the name
// of the host of them.
//
// Source: packages/backend/src/core/UtilityService.ts
func (r *Renderer) isLocalURI(uri string) bool {
	parsed, err := parseAPURL(uri)
	if err != nil {
		return false
	}

	host := parsed.host
	if index := strings.LastIndex(host, ":"); index >= 0 && !strings.Contains(host[index+1:], "]") {
		host = host[:index]
	}

	return strings.EqualFold(host, r.Host)
}

// rewriteURL writes the address of a field of the profile of an account as a
// link.
//
// The upstream backend writes the address of a field of the profile of an
// account as a link, so that the instances of the other networks show it as
// one.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func rewriteURL(value string) string {
	href, ok := normaliseURL(value)
	if !ok {
		return value
	}

	return `<a href="` + escapeHTML(href) + `" rel="me nofollow noopener" target="_blank">` + escapeHTML(value) + "</a>"
}

// newUUID returns an identifier that no other document holds.
//
// The upstream backend gives a document that holds no identifier an
// identifier of its own with the function `randomUUID` of the runtime of
// Node, which holds sixteen random bytes.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func newUUID() string {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}

	// The function `randomUUID` of the runtime of Node writes the bytes of
	// the identifier in the form of a version four of the standard of the
	// identifiers, and the port writes them the same way.
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80

	text := hex.EncodeToString(buffer[:])
	return text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32]
}

// MarshalDocument writes a document of the federation into the JSON of it.
//
// The upstream backend writes the documents of the federation as the JSON of
// the language of the scripts.
//
// The port writes the documents of the federation as the JSON of Go, which
// writes the keys of the fields of an object in the order of the letters of
// them, and not in the order in which the renderer wrote them. The
// instances of the other networks do not care about the order of the keys,
// and the signature of the documents of the federation is made over the
// compacted form of them, which the port computes on its own.
//
// Source: packages/backend/src/core/activitypub/ApRendererService.ts
func MarshalDocument(document IObject) ([]byte, error) {
	return json.Marshal(document)
}
