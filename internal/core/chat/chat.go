/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package chat keeps the conversations of the accounts and the rooms of the
// instance.
//
// The upstream implementation lives in packages/backend/src/core/ChatService.ts
// and packages/backend/src/core/entities/ChatEntityService.ts. The rules are
// the ones of those files: who may write to whom, what a room holds, and which
// account hears of a message.
//
// The upstream backend keeps the unread markers in Redis. The port keeps them
// beside the stream, in the process, and the markers start empty after a
// restart the way a client that reloads its page starts from the timelines.
package chat

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/blocking"
	"github.com/PaloMiku/miuno/internal/core/drive"
	"github.com/PaloMiku/miuno/internal/core/emoji"
	"github.com/PaloMiku/miuno/internal/core/following"
	"github.com/PaloMiku/miuno/internal/core/notification"
	"github.com/PaloMiku/miuno/internal/core/sw"
	"github.com/PaloMiku/miuno/internal/core/user"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/stream"
)

// The limits of the chat.
const (
	// MaxRoomMembers is the number of the memberships a room holds.
	//
	// The owner holds no membership row, so the owner is not counted.
	MaxRoomMembers = 50
	// MaxReactionsPerMessage is the number of the reactions a message keeps.
	MaxReactionsPerMessage = 100
)

// The errors a caller reacts to.
var (
	// ErrYourself is returned when the caller chats with itself.
	ErrYourself = errors.New("chat: the recipient is the caller")
	// ErrNoSuchMessage is returned when the message is not there.
	ErrNoSuchMessage = errors.New("chat: the message is not there")
	// ErrMessageAccess is returned when the caller may not see the message.
	ErrMessageAccess = errors.New("chat: the message belongs to other accounts")
	// ErrNoSuchRoom is returned when the room is not there.
	ErrNoSuchRoom = errors.New("chat: the room is not there")
	// ErrNoSuchInvitation is returned when the invitation is not there.
	ErrNoSuchInvitation = errors.New("chat: the invitation is not there")
	// ErrNotMember is returned when the caller is not a member of the room.
	ErrNotMember = errors.New("chat: the caller is not a member of the room")
	// ErrRoomFull is returned when the room holds as many members as it may.
	ErrRoomFull = errors.New("chat: the room is full")
	// ErrAlreadyMember is returned when the account already joined the room.
	ErrAlreadyMember = errors.New("chat: the account is already a member of the room")
	// ErrAlreadyInvited is returned when the account already holds an
	// invitation to the room.
	ErrAlreadyInvited = errors.New("chat: the account is already invited to the room")
	// ErrCannotChat is returned when the recipient does not accept the
	// message from the caller.
	ErrCannotChat = errors.New("chat: the recipient does not accept the message")
	// ErrBlocked is returned when the recipient blocked the caller.
	ErrBlocked = errors.New("chat: the recipient blocked the caller")
	// ErrInvalidEmoji is returned when a reaction is not an emoji.
	ErrInvalidEmoji = errors.New("chat: the reaction is not an emoji")
	// ErrNoSuchEmoji is returned when the reaction names no local emoji.
	ErrNoSuchEmoji = errors.New("chat: the custom emoji is not there")
	// ErrTooManyReactions is returned when the message holds as many
	// reactions as it may.
	ErrTooManyReactions = errors.New("chat: the message holds too many reactions")
	// ErrAvailability is returned when the policy of the account closes the
	// chat.
	ErrAvailability = errors.New("chat: the chat is closed for the account")
)

// customEmojiPattern is the name of a custom emoji of the instance.
//
// The rules are the ones of the upstream isCustomEmojiRegexp.
var customEmojiPattern = regexp.MustCompile(`^:([\w+\-]+)(?:@\.)?:$`)

// Service keeps the conversations and the rooms of the instance.
type Service struct {
	queries       *sqlc.Queries
	cfg           *config.Config
	users         *user.Service
	followings    *following.Service
	blockings     *blocking.Service
	drives        *drive.Service
	emojis        *emoji.Service
	notifications *notification.Service
	pushes        *sw.Service

	// mu makes the unread markers one change at a time.
	mu sync.Mutex
	// userUnread holds the newest unread message of a conversation, by the
	// reader and then by the other account.
	userUnread map[string]map[string]string
	// roomUnread holds the newest unread message of a room, by the reader and
	// then by the room.
	roomUnread map[string]map[string]string
	// unread holds the conversations and rooms an account has not read, by
	// the account and then by the key `user:<id>` or `room:<id>`.
	unread map[string]map[string]bool

	// now answers the moment of a change, so that a test may move it.
	now func() time.Time
	// after runs a change after a delay, so that a test may run it at once.
	after func(time.Duration, func())
}

// NewService returns a Service that works on the given queries.
func NewService(
	queries *sqlc.Queries,
	cfg *config.Config,
	users *user.Service,
	followings *following.Service,
	blockings *blocking.Service,
	drives *drive.Service,
	emojis *emoji.Service,
	notifications *notification.Service,
	pushes *sw.Service,
) *Service {
	return &Service{
		queries:       queries,
		cfg:           cfg,
		users:         users,
		followings:    followings,
		blockings:     blockings,
		drives:        drives,
		emojis:        emojis,
		notifications: notifications,
		pushes:        pushes,
		userUnread:    make(map[string]map[string]string),
		roomUnread:    make(map[string]map[string]string),
		unread:        make(map[string]map[string]bool),
		now:           time.Now,
		after: func(delay time.Duration, fn func()) {
			time.AfterFunc(delay, fn)
		},
	}
}

// Availability answers what the account may do with the chat.
//
// The rules are the ones of the upstream getChatAvailability.
func (s *Service) Availability(ctx context.Context, userID string) (read, write bool, err error) {
	policies, err := s.users.Policies(ctx, userID)
	if err != nil {
		return false, false, err
	}

	value, _ := policies["chatAvailability"].(string)
	switch value {
	case "available":
		return true, true, nil
	case "readonly":
		return true, false, nil
	case "unavailable":
		return false, false, nil
	default:
		return false, false, fmt.Errorf("chat: the policy names an unknown availability %q", value)
	}
}

// CheckAvailability refuses the account when the policy closes the action.
func (s *Service) CheckAvailability(ctx context.Context, userID, permission string) error {
	read, write, err := s.Availability(ctx, userID)
	if err != nil {
		return err
	}

	switch permission {
	case "read":
		if !read {
			return ErrAvailability
		}
	case "write":
		if !write {
			return ErrAvailability
		}
	default:
		return fmt.Errorf("chat: the permission %q is unknown", permission)
	}
	return nil
}

// ReadUserMessage marks the conversation of the other account as read.
func (s *Service) ReadUserMessage(readerID, otherID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.userUnread[readerID], otherID)
	s.removeUnread(readerID, "user:"+otherID)
}

// ReadRoomMessage marks the room as read.
func (s *Service) ReadRoomMessage(readerID, roomID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.roomUnread[readerID], roomID)
	s.removeUnread(readerID, "room:"+roomID)
}

// ReadAllMessages marks every conversation of the account as read.
//
// The rules are the ones of the upstream readAllChatMessages, which clears
// the set of the conversations and leaves the marker of each one.
func (s *Service) ReadAllMessages(readerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.unread, readerID)
}

// GetUserReadStateMap answers whether each conversation is read.
func (s *Service) GetUserReadStateMap(readerID string, otherIDs []string) map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make(map[string]bool, len(otherIDs))
	for _, otherID := range otherIDs {
		_, unread := s.userUnread[readerID][otherID]
		out[otherID] = !unread
	}
	return out
}

// GetRoomReadStateMap answers whether each room is read.
func (s *Service) GetRoomReadStateMap(readerID string, roomIDs []string) map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make(map[string]bool, len(roomIDs))
	for _, roomID := range roomIDs {
		_, unread := s.roomUnread[readerID][roomID]
		out[roomID] = !unread
	}
	return out
}

// HasUnreadMessages reports whether the account holds an unread conversation.
func (s *Service) HasUnreadMessages(readerID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.unread[readerID]) > 0
}

// markUserUnread keeps the newest unread message of a conversation.
func (s *Service) markUserUnread(readerID, otherID, messageID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.userUnread[readerID] == nil {
		s.userUnread[readerID] = make(map[string]string)
	}
	s.userUnread[readerID][otherID] = messageID
	s.addUnread(readerID, "user:"+otherID)
}

// markRoomUnread keeps the newest unread message of a room.
func (s *Service) markRoomUnread(readerID, roomID, messageID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.roomUnread[readerID] == nil {
		s.roomUnread[readerID] = make(map[string]string)
	}
	s.roomUnread[readerID][roomID] = messageID
	s.addUnread(readerID, "room:"+roomID)
}

// hasUserUnread reports whether the conversation still holds an unread
// message.
func (s *Service) hasUserUnread(readerID, otherID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.userUnread[readerID][otherID]
	return ok
}

// hasRoomUnread reports whether the room still holds an unread message.
func (s *Service) hasRoomUnread(readerID, roomID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.roomUnread[readerID][roomID]
	return ok
}

// addUnread names a conversation the account has not read.
func (s *Service) addUnread(readerID, key string) {
	if s.unread[readerID] == nil {
		s.unread[readerID] = make(map[string]bool)
	}
	s.unread[readerID][key] = true
}

// removeUnread takes a conversation out of the unread set.
func (s *Service) removeUnread(readerID, key string) {
	delete(s.unread[readerID], key)
	if len(s.unread[readerID]) == 0 {
		delete(s.unread, readerID)
	}
}

// publishUser sends an event of a one-to-one conversation.
func (s *Service) publishUser(userID, otherID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: string(stream.DeliveryChatUser),
		Body: stream.ChatUserStreamEvent{
			UserID:  userID,
			OtherID: otherID,
			Type:    eventType,
			Body:    body,
		},
	})
}

// publishRoom sends an event of a room.
func (s *Service) publishRoom(roomID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: string(stream.DeliveryChatRoom),
		Body: stream.ChatRoomStreamEvent{
			RoomID: roomID,
			Type:   eventType,
			Body:   body,
		},
	})
}

// publishMain sends an event of the main stream of an account.
func (s *Service) publishMain(userID, eventType string, body any) {
	stream.Default.Publish(stream.Event{
		Type: string(stream.DeliveryMain),
		Body: stream.MainStreamEvent{UserID: userID, Type: eventType, Body: body},
	})
}

// isLocalUser reports whether the account lives on this instance.
func (s *Service) isLocalUser(ctx context.Context, userID string) bool {
	account, err := s.users.FindByID(ctx, userID)
	if err != nil || account == nil {
		return false
	}
	return account.IsLocal()
}

// newID mints an identifier of a row of the chat.
func (s *Service) newID() string {
	return mid.AID(s.now())
}

// cleanText trims the text of a message and answers nil for an empty one.
func cleanText(text *string) *string {
	if text == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*text)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// fileID answers the identifier of the file of a message.
func fileID(file *sqlc.DriveFile) *string {
	if file == nil {
		return nil
	}
	return &file.ID
}

// textValue reads a text that may be absent.
func textValue(text *string) *string {
	if text == nil {
		return nil
	}
	value := *text
	return &value
}

// textOrEmpty reads a text that may be absent, for a column the update
// leaves as it is when the caller names nothing.
func textOrEmpty(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// escapeLike escapes the wildcards of a pattern of LIKE.
func escapeLike(text string) string {
	text = strings.ReplaceAll(text, `\`, `\\`)
	text = strings.ReplaceAll(text, `%`, `\%`)
	text = strings.ReplaceAll(text, `_`, `\_`)
	return text
}

// normalizeEmojiString removes the variation selector of an emoji.
//
// The rules are the ones of the upstream normalizeEmojiString: the emoji that
// holds a joiner keeps its selector, because the joiner needs it.
func normalizeEmojiString(text string) (string, bool) {
	if text == "" {
		return "", false
	}
	for _, r := range text {
		if !isEmojiRune(r) {
			return "", false
		}
	}
	if !strings.ContainsRune(text, '\u200d') {
		text = strings.ReplaceAll(text, "\ufe0f", "")
	}
	return text, true
}

// isEmojiRune reports whether the code point belongs to an emoji.
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r >= 0x1F1E6 && r <= 0x1F1FF:
		return true
	case r >= 0x1F3FB && r <= 0x1F3FF:
		return true
	case r == 0x00A9 || r == 0x00AE:
		return true
	case r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139:
		return true
	case r == 0x2194 || r == 0x2195 || r == 0x21A9 || r == 0x21AA:
		return true
	case r == 0x231A || r == 0x231B || r == 0x2328:
		return true
	case r == 0x23CF || (r >= 0x23E9 && r <= 0x23F3) || (r >= 0x23F8 && r <= 0x23FA):
		return true
	case r == 0x25AA || r == 0x25AB || r == 0x25B6 || r == 0x25C0:
		return true
	case r == 0x2934 || r == 0x2935:
		return true
	case r >= 0x3030 && r <= 0x303D || r == 0x3297 || r == 0x3299:
		return true
	case r == 0xFE0E || r == 0xFE0F || r == 0x200D || r == 0x20E3:
		return true
	case r >= 0xE0020 && r <= 0xE007F:
		return true
	case r == '#' || r == '*' || (r >= '0' && r <= '9'):
		return true
	case unicode.In(r, unicode.So):
		return true
	}
	return false
}
