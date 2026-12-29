/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package user

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/federatedinstance"
	"github.com/PaloMiku/miuno/internal/core/meta"
	"github.com/PaloMiku/miuno/internal/db"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/keyword"
	"github.com/PaloMiku/miuno/internal/mfm"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The reasons an account update can fail.
//
// The endpoint turns them into the errors the upstream backend answers with,
// which carry the identifiers a client matches on.
var (
	// ErrNoSuchAvatar is returned when the avatar does not exist.
	ErrNoSuchAvatar = errors.New("user: no such avatar")
	// ErrNoSuchBanner is returned when the banner does not exist.
	ErrNoSuchBanner = errors.New("user: no such banner")
	// ErrAvatarNotAnImage is returned when the avatar is not an image.
	ErrAvatarNotAnImage = errors.New("user: the avatar is not an image")
	// ErrBannerNotAnImage is returned when the banner is not an image.
	ErrBannerNotAnImage = errors.New("user: the banner is not an image")
	// ErrAvatarIsSensitive is returned when the avatar is marked sensitive.
	ErrAvatarIsSensitive = errors.New("user: the avatar is marked as sensitive")
	// ErrBannerIsSensitive is returned when the banner is marked sensitive.
	ErrBannerIsSensitive = errors.New("user: the banner is marked as sensitive")
	// ErrRestrictedByRole is returned when the role of the user does not allow
	// the change.
	ErrRestrictedByRole = errors.New("user: this feature is restricted by your role")
	// ErrTooManyMutedWords is returned when the account mutes too many words.
	ErrTooManyMutedWords = errors.New("user: too many muted words")
	// ErrInvalidRegexp is returned when a muted word is not a valid regular
	// expression.
	ErrInvalidRegexp = errors.New("user: invalid regular expression")
	// ErrInvalidChatScope is returned when the chat scope is not one the
	// upstream enum names.
	ErrInvalidChatScope = errors.New("user: invalid chat scope")
	// ErrNameContainsProhibitedWords is returned when the name of the account
	// holds a word the instance forbids.
	ErrNameContainsProhibitedWords = errors.New("user: the name contains prohibited words")
)

// Optional is the value of a parameter a client may send or leave out.
//
// The upstream endpoint keeps the three states apart: a parameter that was
// not sent leaves the value alone, a parameter that was sent as null clears
// the value, and a parameter that was sent with a value changes it.
type Optional[T any] struct {
	// Set reports whether the client sent the parameter.
	Set bool
	// Null reports whether the client sent null.
	Null bool
	// Value holds the value the client sent.
	Value T
}

// Some returns an Optional that holds a value.
func Some[T any](value T) Optional[T] {
	return Optional[T]{Set: true, Value: value}
}

// None returns an Optional that holds nothing.
func None[T any]() Optional[T] {
	return Optional[T]{}
}

// Null returns an Optional that holds null.
func Null[T any]() Optional[T] {
	return Optional[T]{Set: true, Null: true}
}

// Field is one field of the profile of an account.
type Field struct {
	// Name is the name of the field.
	Name string `json:"name"`
	// Value is the value of the field.
	Value string `json:"value"`
}

// AvatarDecoration is one decoration of the avatar of an account.
type AvatarDecoration struct {
	// ID is the identifier of the decoration.
	ID string `json:"id"`
	// Angle is the angle the decoration is turned by.
	Angle float64 `json:"angle"`
	// FlipH tells whether the decoration is mirrored.
	FlipH bool `json:"flipH"`
	// OffsetX is the horizontal offset of the decoration.
	OffsetX float64 `json:"offsetX"`
	// OffsetY is the vertical offset of the decoration.
	OffsetY float64 `json:"offsetY"`
}

// MuteWord is one entry of the muted words of an account.
//
// The upstream implementation accepts a single word and a list of words, and
// stores the entry the way the client sent it.
type MuteWord struct {
	// Words holds the words of the entry.
	Words []string
	// IsList reports whether the entry is a list of words.
	IsList bool
}

// MarshalJSON renders the entry the way the client sent it.
func (w MuteWord) MarshalJSON() ([]byte, error) {
	if w.IsList {
		return json.Marshal(w.Words)
	}
	if len(w.Words) == 0 {
		return json.Marshal("")
	}
	return json.Marshal(w.Words[0])
}

// UpdateOptions describes the changes of an account.
//
// Every field tells whether the client sent the parameter, so that a value
// that the client wants to clear can be told from one that it leaves alone.
type UpdateOptions struct {
	// Name is the display name of the account.
	Name Optional[string]
	// Description is the description of the account.
	Description Optional[string]
	// FollowedMessage is the message the account shows to its followers.
	FollowedMessage Optional[string]
	// Location is the place the account lives in.
	Location Optional[string]
	// Birthday is the day the account was born on.
	Birthday Optional[string]
	// Lang is the language of the account.
	Lang Optional[string]
	// FollowingVisibility tells who may see the accounts the account follows.
	FollowingVisibility Optional[string]
	// FollowersVisibility tells who may see the followers of the account.
	FollowersVisibility Optional[string]
	// ChatScope tells who may send the account a chat message.
	ChatScope Optional[string]
	// MutedWords are the words the account does not want to see.
	MutedWords Optional[[]MuteWord]
	// HardMutedWords are the words the account never wants to see.
	HardMutedWords Optional[[]MuteWord]
	// HardMutedEmojis are the emojis of reactions the account never wants to
	// receive.
	HardMutedEmojis Optional[[]string]
	// NotificationRecieveConfig tells which notifications the account wants.
	NotificationRecieveConfig Optional[map[string]any]
	// EmailNotificationTypes are the notifications the account wants by mail.
	EmailNotificationTypes Optional[[]string]
	// AlsoKnownAs are the addresses of the accounts the account is known as.
	//
	// The upstream endpoint reads them out of the accounts the client named,
	// and it writes their addresses. The port does the same, and it holds the
	// addresses of the accounts of the other instances in the vocabulary of
	// the federation.
	AlsoKnownAs Optional[[]string]
	// MutedInstances are the instances the account muted.
	//
	// The rules are the ones of the upstream MiUserProfile.mutedInstances,
	// which holds the names of the instances in the punycode.
	MutedInstances Optional[[]string]
	// Fields are the fields of the profile of the account.
	Fields Optional[[]Field]
	// AvatarDecorations are the decorations of the avatar of the account.
	AvatarDecorations Optional[[]AvatarDecoration]

	// IsLocked tells whether the account asks for approval.
	IsLocked Optional[bool]
	// IsExplorable tells whether the account may be found by a search.
	IsExplorable Optional[bool]
	// HideOnlineStatus tells whether the status of the account is hidden.
	HideOnlineStatus Optional[bool]
	// PublicReactions tells whether everybody may see the reactions of the
	// account.
	PublicReactions Optional[bool]
	// CarefulBot tells whether the account asks for approval when a bot
	// follows it.
	CarefulBot Optional[bool]
	// AutoAcceptFollowed tells whether the account accepts the follow
	// requests of the accounts it follows.
	AutoAcceptFollowed Optional[bool]
	// FollowApprovalLocalSeconds is the time a local account has to wait
	// before it may follow the account.
	FollowApprovalLocalSeconds Optional[int32]
	// FollowApprovalRemoteSeconds is the time an account of another instance
	// has to wait before it may follow the account.
	FollowApprovalRemoteSeconds Optional[int32]
	// NoCrawle tells whether the crawlers may index the account.
	NoCrawle Optional[bool]
	// PreventAiLearning tells whether the account may be used to train a
	// model.
	PreventAiLearning Optional[bool]
	// RequireSigninToViewContents tells whether the contents of the account
	// need a sign in.
	RequireSigninToViewContents Optional[bool]
	// MakeNotesFollowersOnlyBefore is the time before which the notes of the
	// account are only for its followers.
	MakeNotesFollowersOnlyBefore Optional[int32]
	// MakeNotesHiddenBefore is the time before which the notes of the account
	// are hidden.
	MakeNotesHiddenBefore Optional[int32]
	// IsBot tells whether the account is a bot.
	IsBot Optional[bool]
	// IsCat tells whether the account is a cat.
	IsCat Optional[bool]
	// InjectFeaturedNote tells whether a note of the account is shown on the
	// page of the instance.
	InjectFeaturedNote Optional[bool]
	// ReceiveAnnouncementEmail tells whether the account wants the
	// announcements of the instance by mail.
	ReceiveAnnouncementEmail Optional[bool]
	// AlwaysMarkNsfw tells whether the contents of the account are always
	// marked as sensitive.
	AlwaysMarkNsfw Optional[bool]
	// AutoSensitive tells whether the contents of the account are marked as
	// sensitive when they look like it.
	AutoSensitive Optional[bool]

	// AvatarID is the file the account uses as its avatar.
	AvatarID Optional[string] `param:"avatarId"`
	// BannerID is the file the account uses as its banner.
	BannerID Optional[string] `param:"bannerId"`
	// PinnedPageID is the page the profile pins, and a null clears it.
	PinnedPageID Optional[string] `param:"pinnedPageId"`
	// IncludeSecrets adds the private fields of the account to the answer.
	//
	// The upstream implementation only gives them to a caller that used the
	// native application token of the account.
	IncludeSecrets bool `param:"-"`
}

// Update applies the changes to an account.
//
// It returns the packed form of the account, the way the upstream endpoint
// does.
//
// The rules are the ones of the upstream i/update endpoint. The parts that
// only exist for federation are gone: the account cannot point at another
// account of another instance.
func (s *Service) Update(ctx context.Context, me *sqlc.User, opts UpdateOptions) (map[string]any, error) {
	profile, err := s.Profile(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, ErrNoSuchUser
	}

	policies, err := s.Policies(ctx, me.ID)
	if err != nil {
		return nil, err
	}

	userSets := map[string]any{}
	profileSets := map[string]any{}

	// The search of the users reads the moment of the change of the row to
	// tell the active accounts from the inactive ones.
	userSets["updatedAt"] = sqlc.Now()

	// newFields holds the fields of the profile, once they are filtered.
	newFields := decodeFields(profile.Fields)

	// The display name of the account is trimmed, and an empty name clears
	// it.
	//
	// The name of the account is stripped of the control characters and the
	// characters that write the direction of the text, because the name is
	// shown to the other accounts, and a name that holds U+202E turns the text
	// that follows it upside down.
	if opts.Name.Set {
		trimmed := strings.TrimSpace(StripControlCharacters(opts.Name.Value))
		if trimmed == "" {
			userSets["name"] = nil
		} else {
			userSets["name"] = trimmed
		}
	}

	setText(profileSets, "description", opts.Description)
	setText(profileSets, "followedMessage", opts.FollowedMessage)
	setText(profileSets, "location", opts.Location)
	setText(profileSets, "birthday", opts.Birthday)
	setText(profileSets, "lang", opts.Lang)
	setText(profileSets, "followingVisibility", opts.FollowingVisibility)
	setText(profileSets, "followersVisibility", opts.FollowersVisibility)

	setBool(userSets, "isLocked", opts.IsLocked)
	setBool(userSets, "isExplorable", opts.IsExplorable)
	setBool(userSets, "hideOnlineStatus", opts.HideOnlineStatus)
	setBool(profileSets, "publicReactions", opts.PublicReactions)
	setBool(profileSets, "carefulBot", opts.CarefulBot)
	setBool(profileSets, "autoAcceptFollowed", opts.AutoAcceptFollowed)
	setBool(profileSets, "noCrawle", opts.NoCrawle)
	setBool(profileSets, "preventAiLearning", opts.PreventAiLearning)
	setBool(userSets, "requireSigninToViewContents", opts.RequireSigninToViewContents)
	setBool(userSets, "isBot", opts.IsBot)
	setBool(userSets, "isCat", opts.IsCat)
	if opts.ChatScope.Set && !opts.ChatScope.Null {
		switch opts.ChatScope.Value {
		case "everyone", "followers", "following", "mutual", "none":
			userSets["chatScope"] = opts.ChatScope.Value
		default:
			return nil, ErrInvalidChatScope
		}
	}
	setBool(profileSets, "injectFeaturedNote", opts.InjectFeaturedNote)
	setBool(profileSets, "receiveAnnouncementEmail", opts.ReceiveAnnouncementEmail)
	setBool(profileSets, "autoSensitive", opts.AutoSensitive)

	setInt(profileSets, "followApprovalLocalSeconds", opts.FollowApprovalLocalSeconds)
	setInt(profileSets, "followApprovalRemoteSeconds", opts.FollowApprovalRemoteSeconds)
	setInt(userSets, "makeNotesFollowersOnlyBefore", opts.MakeNotesFollowersOnlyBefore)
	setInt(userSets, "makeNotesHiddenBefore", opts.MakeNotesHiddenBefore)

	// The account may not mark its contents as sensitive when its role does
	// not allow it.
	if opts.AlwaysMarkNsfw.Set {
		if policyBool(policies, "alwaysMarkNsfw") {
			return nil, ErrRestrictedByRole
		}
		profileSets["alwaysMarkNsfw"] = opts.AlwaysMarkNsfw.Value
	}

	// The muted words of the account are limited, and the ones that are a
	// regular expression have to compile.
	if opts.MutedWords.Set {
		if err := checkMuteWords(opts.MutedWords.Value, policyInt(policies, "wordMuteLimit")); err != nil {
			return nil, err
		}
		if err := setMuteWords(profileSets, "mutedWords", opts.MutedWords.Value); err != nil {
			return nil, err
		}
		profileSets["enableWordMute"] = len(opts.MutedWords.Value) > 0
	}
	if opts.HardMutedWords.Set {
		if err := checkMuteWords(opts.HardMutedWords.Value, policyInt(policies, "wordMuteLimit")); err != nil {
			return nil, err
		}
		if err := setMuteWords(profileSets, "hardMutedWords", opts.HardMutedWords.Value); err != nil {
			return nil, err
		}
	}
	if opts.HardMutedEmojis.Set {
		emojis := opts.HardMutedEmojis.Value
		if emojis == nil {
			emojis = []string{}
		}
		encoded, err := json.Marshal(emojis)
		if err != nil {
			return nil, fmt.Errorf("user: read the hard-muted emojis: %w", err)
		}
		profileSets["hardMutedEmojis"] = encoded
	}

	// The instances the account muted are held in the punycode, because the
	// names of the instances may be written in different ways.
	if opts.MutedInstances.Set {
		encoded, err := json.Marshal(punyHosts(opts.MutedInstances.Value))
		if err != nil {
			return nil, fmt.Errorf("user: read the muted instances: %w", err)
		}
		profileSets["mutedInstances"] = encoded
	}

	if opts.NotificationRecieveConfig.Set {
		encoded, err := json.Marshal(opts.NotificationRecieveConfig.Value)
		if err != nil {
			return nil, fmt.Errorf("user: read the notification config: %w", err)
		}
		profileSets["notificationRecieveConfig"] = encoded
	}

	if opts.EmailNotificationTypes.Set {
		encoded, err := json.Marshal(opts.EmailNotificationTypes.Value)
		if err != nil {
			return nil, fmt.Errorf("user: read the notification types: %w", err)
		}
		profileSets["emailNotificationTypes"] = encoded
	}

	if opts.Fields.Set {
		fields := make([]Field, 0, len(opts.Fields.Value))
		for _, field := range opts.Fields.Value {
			name := strings.TrimSpace(field.Name)
			value := strings.TrimSpace(field.Value)
			if name == "" || value == "" {
				continue
			}
			fields = append(fields, Field{Name: name, Value: value})
		}
		newFields = fields

		encoded, err := json.Marshal(fields)
		if err != nil {
			return nil, fmt.Errorf("user: read the fields: %w", err)
		}
		profileSets["fields"] = encoded
	}

	// The avatar of the account has to be a file of the account.
	if opts.AvatarID.Set && !opts.AvatarID.Null {
		if !policyBool(policies, "canUpdateBioMedia") {
			return nil, ErrRestrictedByRole
		}
		file, err := s.driveFile(ctx, opts.AvatarID.Value)
		if err != nil {
			return nil, err
		}
		if file == nil || file.UserID == nil || *file.UserID != me.ID {
			return nil, ErrNoSuchAvatar
		}
		if !strings.HasPrefix(file.Type, "image/") {
			return nil, ErrAvatarNotAnImage
		}
		if file.IsSensitive {
			return nil, ErrAvatarIsSensitive
		}
		url := drive.PublicURL(file)
		userSets["avatarId"] = file.ID
		userSets["avatarUrl"] = url
		userSets["avatarBlurhash"] = file.Blurhash
	} else if opts.AvatarID.Set && opts.AvatarID.Null {
		userSets["avatarId"] = nil
		userSets["avatarUrl"] = nil
		userSets["avatarBlurhash"] = nil
	}

	// The banner of the account has to be a file of the account.
	if opts.BannerID.Set && !opts.BannerID.Null {
		if !policyBool(policies, "canUpdateBioMedia") {
			return nil, ErrRestrictedByRole
		}
		file, err := s.driveFile(ctx, opts.BannerID.Value)
		if err != nil {
			return nil, err
		}
		if file == nil || file.UserID == nil || *file.UserID != me.ID {
			return nil, ErrNoSuchBanner
		}
		if !strings.HasPrefix(file.Type, "image/") {
			return nil, ErrBannerNotAnImage
		}
		if file.IsSensitive {
			return nil, ErrBannerIsSensitive
		}
		userSets["bannerId"] = file.ID
		userSets["bannerUrl"] = drive.PublicURL(file)
		userSets["bannerBlurhash"] = file.Blurhash
	} else if opts.BannerID.Set && opts.BannerID.Null {
		userSets["bannerId"] = nil
		userSets["bannerUrl"] = nil
		userSets["bannerBlurhash"] = nil
	}

	// The page the profile pins has to be a page of the account, which the
	// endpoint checks before it writes here. A null takes the pin away.
	if opts.PinnedPageID.Set {
		if opts.PinnedPageID.Null {
			profileSets["pinnedPageId"] = nil
		} else {
			profileSets["pinnedPageId"] = opts.PinnedPageID.Value
		}
	}

	// The decorations of the avatar have to be decorations of the instance
	// that the role of the account may use.
	if opts.AvatarDecorations.Set {
		limit := policyInt(policies, "avatarDecorationLimit")
		if int64(len(opts.AvatarDecorations.Value)) > limit {
			return nil, ErrRestrictedByRole
		}

		allowed, err := s.usableAvatarDecorations(ctx, me.ID)
		if err != nil {
			return nil, err
		}

		var unlocked map[string]bool
		decorations := make([]AvatarDecoration, 0, len(opts.AvatarDecorations.Value))
		for _, decoration := range opts.AvatarDecorations.Value {
			if _, builtin := builtinFrame(decoration.ID); builtin {
				if unlocked == nil {
					frames, err := s.UnlockedFrames(ctx, me.ID)
					if err != nil {
						return nil, err
					}
					unlocked = make(map[string]bool, len(frames))
					for _, frame := range frames {
						unlocked[frame.ID] = true
					}
				}
				if !unlocked[decoration.ID] {
					return nil, ErrRestrictedByRole
				}
			} else if !allowed[decoration.ID] {
				continue
			}
			decorations = append(decorations, AvatarDecoration{
				ID:      decoration.ID,
				Angle:   decoration.Angle,
				FlipH:   decoration.FlipH,
				OffsetX: decoration.OffsetX,
				OffsetY: decoration.OffsetY,
			})
		}
		encoded, err := json.Marshal(decorations)
		if err != nil {
			return nil, fmt.Errorf("user: read the avatar decorations: %w", err)
		}
		userSets["avatarDecorations"] = encoded
	}

	// The name of the account may not hold a word the instance forbids.
	newName := optionalText(opts.Name, me.Name)
	if newName != nil {
		moderator, err := s.IsModerator(ctx, me.ID)
		if err != nil {
			return nil, err
		}
		if !moderator {
			instance, err := meta.Load(ctx, s.pool)
			if err != nil {
				return nil, err
			}
			if keyword.Included(*newName, instance.ProhibitedWordsForNameOfUser) {
				return nil, ErrNameContainsProhibitedWords
			}
		}
	}

	// The emojis and the tags of the account are read out of its profile.
	emojis, tags := s.profileTags(me, profile, opts, newFields)

	userSets["emojis"] = emojis
	userSets["tags"] = tags

	// The accounts the account is known as are held by their addresses.
	//
	// The upstream backend writes nothing when the list is empty, so the
	// column holds nothing then.
	if opts.AlsoKnownAs.Set {
		joined := sqlc.JoinSimpleArray(opts.AlsoKnownAs.Value)
		if joined == nil {
			userSets["alsoKnownAs"] = nil
		} else {
			userSets["alsoKnownAs"] = *joined
		}
	}

	err = db.Transaction(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.UserUpdate(ctx, userUpdateParamsOf(userSets, me.ID)); err != nil {
			return fmt.Errorf("user: write the account: %w", err)
		}
		// The upstream implementation drops the verified links of the
		// account on every update, because it verifies them again.
		profileSets["verifiedLinks"] = []string{}
		if err := q.UserProfileUpdate(ctx, userProfileParamsOf(profileSets, me.ID)); err != nil {
			return fmt.Errorf("user: write the profile: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// The hashtags of the account are counted again.
	if err := s.updateUserHashtags(ctx, me, tags); err != nil {
		return nil, err
	}

	updated, err := s.FindByID(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrNoSuchUser
	}

	packed, err := s.Pack(ctx, updated, PackOptions{
		Schema:         SchemaMeDetailed,
		IncludeSecrets: opts.IncludeSecrets,
		Me:             updated,
	})
	if err != nil {
		return nil, err
	}

	// The account is told that it changed.
	stream.Default.Publish(stream.Event{
		Type: "mainStream",
		Body: stream.MainStreamEvent{
			UserID: me.ID,
			Type:   "meUpdated",
			Body:   packed,
		},
	})

	// The followers of the account hear of the change, so that the instances
	// of the other networks show the document of the account they read last.
	//
	// Source: packages/backend/src/server/api/endpoints/i/update.ts:575
	s.notifyFollowers(ctx, updated)

	return packed, nil
}

// notifyFollowers tells the followers of the account that its document
// changed.
//
// The upstream backend tells the followers of an account of the instance only:
// the followers of an account of another instance hear of the change from the
// instance of that account.
//
// A delivery that fails may not fail the call, because the row of the account
// is written already and the client sees the change of it.
//
// Source: packages/backend/src/core/AccountUpdateService.ts:30
func (s *Service) notifyFollowers(ctx context.Context, me *sqlc.User) {
	deliverer := s.currentDeliverer()
	if deliverer == nil || me == nil || !me.IsLocal() {
		return
	}

	if err := deliverer.DeliverAccountUpdate(ctx, me); err != nil {
		slog.Default().Warn("the change of an account was not told to the followers",
			"user", me.ID, "error", err)
	}
}

// profileTags returns the custom emojis and the hashtags of an account.
//
// The rules are the ones of the upstream i/update endpoint: the emojis are
// read out of the name, the description, the fields and the message the
// account shows to its followers, and the hashtags only out of the
// description.
func (s *Service) profileTags(me *sqlc.User, profile *sqlc.UserProfile, opts UpdateOptions, fields []Field) ([]string, []string) {
	emojis := []string{}
	tags := []string{}

	name := optionalText(opts.Name, me.Name)
	if name != nil {
		emojis = append(emojis, mfm.ExtractEmojisOfSimple(*name)...)
	}

	description := optionalText(opts.Description, profile.Description)
	if description != nil {
		emojis = append(emojis, mfm.ExtractEmojis(*description)...)
		for _, tag := range mfm.ExtractHashtags(*description) {
			tags = append(tags, mfm.NormalizeTag(tag))
		}
		if len(tags) > 32 {
			tags = tags[:32]
		}
	}

	for _, field := range fields {
		emojis = append(emojis, mfm.ExtractEmojisOfSimple(field.Name)...)
		emojis = append(emojis, mfm.ExtractEmojisOfSimple(field.Value)...)
	}

	followedMessage := optionalText(opts.FollowedMessage, profile.FollowedMessage)
	if followedMessage != nil {
		emojis = append(emojis, mfm.ExtractEmojis(*followedMessage)...)
	}

	return uniqueStrings(emojis), tags
}

// updateUserHashtags counts the hashtags of an account again.
//
// The rules are the ones of the upstream HashtagService.updateUsertags.
//
// The upstream backend lets every hashtag of the profile of an account join
// the ranking of the instance, and the charts of the instance hold it. This
// port has no Redis, so it keeps the ranking in the process.
func (s *Service) updateUserHashtags(ctx context.Context, me *sqlc.User, tags []string) error {
	for _, tag := range tags {
		if err := s.attachHashtag(ctx, me.ID, tag); err != nil {
			return err
		}
		if err := s.hashtags.Rank(ctx, me.ID, tag); err != nil {
			return err
		}
	}
	for _, tag := range me.Tags {
		if !containsString(tags, tag) {
			if err := s.detachHashtag(ctx, me.ID, tag); err != nil {
				return err
			}
			if err := s.hashtags.Rank(ctx, me.ID, tag); err != nil {
				return err
			}
		}
	}
	return nil
}

// attachHashtag counts a user at a hashtag.
func (s *Service) attachHashtag(ctx context.Context, userID, tag string) error {
	if err := s.queries.HashtagAttachUser(ctx, sqlc.HashtagAttachUserParams{
		ID:     mid.AID(time.Now()),
		Name:   tag,
		UserID: userID,
	}); err != nil {
		return fmt.Errorf("user: count the hashtag: %w", err)
	}
	return nil
}

// detachHashtag stops counting a user at a hashtag.
func (s *Service) detachHashtag(ctx context.Context, userID, tag string) error {
	if err := s.queries.HashtagDetachUser(ctx, sqlc.HashtagDetachUserParams{
		UserID: userID,
		Name:   tag,
	}); err != nil {
		return fmt.Errorf("user: count the hashtag: %w", err)
	}
	return nil
}

// usableAvatarDecorations returns the decorations of the avatar that the
// user may use.
//
// A decoration that names a role that does not exist is free to use, and a
// decoration that names a role is only free to use for the users that hold
// one of those roles.
func (s *Service) usableAvatarDecorations(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.queries.AvatarDecorationRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("user: read the avatar decorations: %w", err)
	}

	type decoration struct {
		id    string
		roles []string
	}
	decorations := make([]decoration, 0, len(rows))
	for _, row := range rows {
		decorations = append(decorations, decoration{
			id:    row.ID,
			roles: row.RoleIDsThatCanBeUsedThisDecoration,
		})
	}

	allRoles, err := s.AllRoles(ctx)
	if err != nil {
		return nil, err
	}
	roleIDs := map[string]bool{}
	for _, role := range allRoles {
		roleIDs[role.ID] = true
	}

	myRoles, err := s.Roles(ctx, userID)
	if err != nil {
		return nil, err
	}
	myRoleIDs := map[string]bool{}
	for _, role := range myRoles {
		myRoleIDs[role.ID] = true
	}

	out := map[string]bool{}
	for _, d := range decorations {
		known := 0
		for _, roleID := range d.roles {
			if roleIDs[roleID] {
				known++
			}
		}
		if known == 0 {
			out[d.id] = true
			continue
		}
		for _, roleID := range d.roles {
			if myRoleIDs[roleID] {
				out[d.id] = true
				break
			}
		}
	}
	return out, nil
}

// driveFile returns the file with the given identifier.
//
// It returns nil when no such file exists.
func (s *Service) driveFile(ctx context.Context, id string) (*sqlc.DriveFile, error) {
	file, err := s.queries.DriveFileOfID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: look up the file: %w", err)
	}
	return &file, nil
}

// setText writes a nullable text column.
func setText(sets map[string]any, column string, value Optional[string]) {
	if !value.Set {
		return
	}
	if value.Null {
		sets[column] = nil
		return
	}
	sets[column] = value.Value
}

// setBool writes a boolean column.
func setBool(sets map[string]any, column string, value Optional[bool]) {
	if !value.Set {
		return
	}
	sets[column] = value.Value
}

// setInt writes a nullable number column.
func setInt(sets map[string]any, column string, value Optional[int32]) {
	if !value.Set {
		return
	}
	if value.Null {
		sets[column] = nil
		return
	}
	sets[column] = value.Value
}

// optionalText returns the text of a parameter, or the one the account holds
// when the client did not send the parameter.
//
// It returns nil when the value is null.
func optionalText(value Optional[string], current *string) *string {
	if !value.Set {
		return current
	}
	if value.Null {
		return nil
	}
	return &value.Value
}

// checkMuteWords checks the muted words of an account.
//
// The rules are the ones of the upstream i/update endpoint: the words may not
// be more numerous than the limit of the role of the account, and the ones
// that are a regular expression have to compile.
func checkMuteWords(words []MuteWord, limit int64) error {
	length := 0
	for _, word := range words {
		for _, part := range word.Words {
			length += len(part)
		}
	}
	if int64(length) > limit {
		return ErrTooManyMutedWords
	}

	for _, word := range words {
		if word.IsList {
			continue
		}
		if len(word.Words) == 0 {
			return ErrInvalidRegexp
		}
		if err := compileMuteWord(word.Words[0]); err != nil {
			return err
		}
	}
	return nil
}

// punyHosts writes the names of the instances in the punycode.
//
// The upstream backend compares the names of the instances in the punycode,
// because the names of them may be written in different ways.
//
// Source: packages/backend/src/core/UtilityService.ts
func punyHosts(hosts []string) []string {
	out := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if host == "" {
			continue
		}
		out = append(out, federatedinstance.ToPuny(host))
	}
	return out
}

// setMuteWords writes the muted words of an account.
func setMuteWords(sets map[string]any, column string, words []MuteWord) error {
	encoded, err := json.Marshal(words)
	if err != nil {
		return fmt.Errorf("user: read the muted words: %w", err)
	}
	sets[column] = encoded
	return nil
}

// muteWordPattern matches a muted word that is a regular expression.
var muteWordPattern = regexp.MustCompile(`^/(.+)/(.*)$`)

// compileMuteWord checks a muted word that is a regular expression.
//
// The upstream implementation uses RE2, which is the engine of the regular
// expressions of Go as well.
func compileMuteWord(word string) error {
	match := muteWordPattern.FindStringSubmatch(word)
	if match == nil {
		return ErrInvalidRegexp
	}

	if _, err := keyword.Compile(match[1], match[2]); err != nil {
		return ErrInvalidRegexp
	}
	return nil
}

// updateRow writes the given columns of a row.
//
// The columns that were not given are left as they are.
// userUpdateParamsOf lays the changes of the account into the query that
// writes them.
//
// Every column that the caller named is written, and every column the caller
// left alone keeps the value it holds.
func userUpdateParamsOf(sets map[string]any, id string) sqlc.UserUpdateParams {
	params := sqlc.UserUpdateParams{ID: id}
	if at, ok := sets["updatedAt"].(pgtype.Timestamptz); ok {
		params.UpdatedAt = at
	}

	if _, ok := sets["name"]; ok {
		params.NameGiven = true
		params.Name = textValue(sets["name"])
	}
	if value, ok := sets["isLocked"].(bool); ok {
		params.IsLockedGiven = true
		params.IsLocked = value
	}
	if value, ok := sets["isExplorable"].(bool); ok {
		params.IsExplorableGiven = true
		params.IsExplorable = value
	}
	if value, ok := sets["hideOnlineStatus"].(bool); ok {
		params.HideOnlineStatusGiven = true
		params.HideOnlineStatus = value
	}
	if value, ok := sets["requireSigninToViewContents"].(bool); ok {
		params.RequireSigninGiven = true
		params.RequireSignin = value
	}
	if value, ok := sets["isBot"].(bool); ok {
		params.IsBotGiven = true
		params.IsBot = value
	}
	if value, ok := sets["isCat"].(bool); ok {
		params.IsCatGiven = true
		params.IsCat = value
	}
	if _, ok := sets["makeNotesFollowersOnlyBefore"]; ok {
		params.MakeNotesFollowersGiven = true
		params.MakeNotesFollowers = intValue(sets["makeNotesFollowersOnlyBefore"])
	}
	if _, ok := sets["makeNotesHiddenBefore"]; ok {
		params.MakeNotesHiddenGiven = true
		params.MakeNotesHidden = intValue(sets["makeNotesHiddenBefore"])
	}
	if _, ok := sets["chatScope"]; ok {
		params.ChatScopeGiven = true
		if value, ok := sets["chatScope"].(string); ok {
			params.ChatScope = value
		}
	}
	if _, ok := sets["avatarId"]; ok {
		params.AvatarGiven = true
		params.AvatarID = textValue(sets["avatarId"])
		params.AvatarURL = textValue(sets["avatarUrl"])
		params.AvatarBlurhash = textValue(sets["avatarBlurhash"])
	}
	if _, ok := sets["bannerId"]; ok {
		params.BannerGiven = true
		params.BannerID = textValue(sets["bannerId"])
		params.BannerURL = textValue(sets["bannerUrl"])
		params.BannerBlurhash = textValue(sets["bannerBlurhash"])
	}
	if value, ok := sets["avatarDecorations"].([]byte); ok {
		params.AvatarDecorationsGiven = true
		params.AvatarDecorations = value
	}
	if value, ok := sets["emojis"].([]string); ok {
		params.Emojis = value
	}
	if value, ok := sets["tags"].([]string); ok {
		params.Tags = value
	}
	if _, ok := sets["alsoKnownAs"]; ok {
		params.AlsoKnownAsGiven = true
		params.AlsoKnownAs = textValue(sets["alsoKnownAs"])
	}
	return params
}

// userProfileParamsOf lays the changes of the profile into the query that
// writes them.
func userProfileParamsOf(sets map[string]any, userID string) sqlc.UserProfileUpdateParams {
	params := sqlc.UserProfileUpdateParams{UserID: userID}

	if _, ok := sets["description"]; ok {
		params.DescriptionGiven = true
		params.Description = textValue(sets["description"])
	}
	if _, ok := sets["followedMessage"]; ok {
		params.FollowedMessageGiven = true
		params.FollowedMessage = textValue(sets["followedMessage"])
	}
	if _, ok := sets["location"]; ok {
		params.LocationGiven = true
		params.Location = textValue(sets["location"])
	}
	if _, ok := sets["birthday"]; ok {
		params.BirthdayGiven = true
		params.Birthday = textValue(sets["birthday"])
	}
	if _, ok := sets["lang"]; ok {
		params.LangGiven = true
		params.Lang = textValue(sets["lang"])
	}
	if _, ok := sets["pinnedPageId"]; ok {
		params.PinnedPageIDGiven = true
		params.PinnedPageID = textValue(sets["pinnedPageId"])
	}
	if value, ok := sets["followingVisibility"].(string); ok {
		params.FollowingVisibilityGiven = true
		visibility := sqlc.UserProfileFollowingvisibilityEnum(value)
		params.FollowingVisibility = &visibility
	}
	if value, ok := sets["followersVisibility"].(string); ok {
		params.FollowersVisibilityGiven = true
		visibility := sqlc.UserProfileFollowersvisibilityEnum(value)
		params.FollowersVisibility = &visibility
	}
	if value, ok := sets["publicReactions"].(bool); ok {
		params.PublicReactionsGiven = true
		params.PublicReactions = value
	}
	if value, ok := sets["carefulBot"].(bool); ok {
		params.CarefulBotGiven = true
		params.CarefulBot = value
	}
	if value, ok := sets["autoAcceptFollowed"].(bool); ok {
		params.AutoAcceptFollowedGiven = true
		params.AutoAcceptFollowed = value
	}
	if value, ok := sets["noCrawle"].(bool); ok {
		params.NoCrawleGiven = true
		params.NoCrawle = value
	}
	if value, ok := sets["preventAiLearning"].(bool); ok {
		params.PreventAiLearningGiven = true
		params.PreventAiLearning = value
	}
	if value, ok := sets["injectFeaturedNote"].(bool); ok {
		params.InjectFeaturedNoteGiven = true
		params.InjectFeaturedNote = value
	}
	if value, ok := sets["receiveAnnouncementEmail"].(bool); ok {
		params.ReceiveAnnouncementEmailGiven = true
		params.ReceiveAnnouncementEmail = value
	}
	if value, ok := sets["autoSensitive"].(bool); ok {
		params.AutoSensitiveGiven = true
		params.AutoSensitive = value
	}
	if _, ok := sets["followApprovalLocalSeconds"]; ok {
		params.FollowApprovalLocalGiven = true
		params.FollowApprovalLocal = intValue(sets["followApprovalLocalSeconds"])
	}
	if _, ok := sets["followApprovalRemoteSeconds"]; ok {
		params.FollowApprovalRemoteGiven = true
		params.FollowApprovalRemote = intValue(sets["followApprovalRemoteSeconds"])
	}
	if value, ok := sets["alwaysMarkNsfw"].(bool); ok {
		params.AlwaysMarkNsfwGiven = true
		params.AlwaysMarkNsfw = value
	}
	if value, ok := sets["enableWordMute"].(bool); ok {
		params.EnableWordMuteGiven = true
		params.EnableWordMute = value
	}
	if value, ok := sets["mutedWords"].([]byte); ok {
		params.MutedWordsGiven = true
		params.MutedWords = value
	}
	if value, ok := sets["hardMutedWords"].([]byte); ok {
		params.HardMutedWordsGiven = true
		params.HardMutedWords = value
	}
	if value, ok := sets["hardMutedEmojis"].([]byte); ok {
		params.HardMutedEmojisGiven = true
		params.HardMutedEmojis = value
	}
	if value, ok := sets["mutedInstances"].([]byte); ok {
		params.MutedInstancesGiven = true
		params.MutedInstances = value
	}
	if value, ok := sets["notificationRecieveConfig"].([]byte); ok {
		params.NotificationRecieveConfigGiven = true
		params.NotificationRecieveConfig = value
	}
	if value, ok := sets["emailNotificationTypes"].([]byte); ok {
		params.EmailNotificationTypesGiven = true
		params.EmailNotificationTypes = value
	}
	if value, ok := sets["fields"].([]byte); ok {
		params.FieldsGiven = true
		params.Fields = value
	}
	if value, ok := sets["verifiedLinks"].([]string); ok {
		params.VerifiedLinks = value
	}
	return params
}

// textValue reads a nullable text out of a change.
func textValue(value any) *string {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	return &text
}

// intValue reads a nullable number out of a change.
func intValue(value any) *int32 {
	number, ok := value.(int32)
	if !ok {
		return nil
	}
	return &number
}

// decodeFields reads the fields of the profile of an account.
func decodeFields(raw []byte) []Field {
	if len(raw) == 0 {
		return nil
	}
	var fields []Field
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil
	}
	return fields
}

// uniqueStrings removes the duplicates of a list of strings.
func uniqueStrings(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// containsString reports whether the list holds the value.
func containsString(values []string, value string) bool {
	for _, other := range values {
		if other == value {
			return true
		}
	}
	return false
}

// policyInt reads a numeric policy.
func policyInt(policies map[string]any, name string) int64 {
	switch value := policies[name].(type) {
	case float64:
		return int64(value)
	case int:
		return int64(value)
	case int64:
		return value
	}
	return 0
}
