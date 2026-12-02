/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package endpoints

import (
	"context"
	"errors"
	"net/http"

	"github.com/PaloMiku/miuno/internal/core/chat"
	"github.com/PaloMiku/miuno/internal/db/sqlc"
	"github.com/PaloMiku/miuno/internal/mid"
	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

// The identifiers of the errors of the chat endpoints.
const (
	errIDChatNoSuchRoomCreateMessage    = "8098520d-2da5-4e8f-8ee1-df78b55a4ec6"
	errIDChatNoSuchFileCreateMessage    = "b6accbd3-1d7b-4d9f-bdb7-eb185bac06db"
	errIDChatContentRequiredRoom        = "340517b7-6d04-42c0-bac1-37ee804e3594"
	errIDChatYourselfCreateUser         = "17e2ba79-e22a-4cbc-bf91-d327643f4a7e"
	errIDChatNoSuchUserCreateUser       = "11795c64-40ea-4198-b06e-3c873ed9039d"
	errIDChatNoSuchFileCreateUser       = "4372b8e2-185d-4146-8749-2f68864a3e5f"
	errIDChatContentRequiredUser        = "25587321-b0e6-449c-9239-f8925092942c"
	errIDChatBlocked                    = "c15a5199-7422-4968-941a-2a462c478f7d"
	errIDChatNoSuchMessageDelete        = "36b67f0e-66a6-414b-83df-992a55294f17"
	errIDChatNoSuchMessageReact         = "9b5839b9-0ba0-4351-8c35-37082093d200"
	errIDChatNoSuchMessageUnreact       = "c39ea42f-e3ca-428a-ad57-390e0a711595"
	errIDChatNoSuchRoomTimeline         = "c4d9f88c-9270-4632-b032-6ed8cee36f7f"
	errIDChatNoSuchRoomSearch           = "460b3669-81b0-4dc9-a997-44442141bf83"
	errIDChatNoSuchMessageShow          = "3710865b-1848-4da9-8d61-cfed15510b93"
	errIDChatNoSuchRoomDelete           = "d4e3753d-97bf-4a19-ab8e-21080fbc0f4b"
	errIDChatNoSuchRoomCreateInvitation = "916f9507-49ba-4e90-b57f-1fd4deaa47a5"
	errIDChatNoSuchRoomIgnoreInvitation = "5130557e-5a11-4cfb-9cc5-fe60cda5de0d"
	errIDChatNoSuchRoomOutbox           = "a3c6b309-9717-4316-ae94-a69b53437237"
	errIDChatNoSuchRoomJoin             = "84416476-5ce8-4a2c-b568-9569f1b10733"
	errIDChatNoSuchRoomLeave            = "cb7f3179-50e8-4389-8c30-dbe2650a67c9"
	errIDChatNoSuchRoomMembers          = "7b9fe84c-eafc-4d21-bf89-485458ed2c18"
	errIDChatNoSuchRoomMute             = "c2cde4eb-8d0f-42f1-8f2f-c4d6bfc8e5df"
	errIDChatNoSuchRoomShow             = "857ae02f-8759-4d20-9adb-6e95fffe4fd7"
	errIDChatNoSuchRoomUpdate           = "fcdb0f92-bda6-47f9-bd05-343e0e020932"
	errIDChatNoSuchFileAttachedMessages = "485ce26d-f5d2-4313-9783-e689d131eafb"
)

// chatClientError renders an error of the chat endpoints.
func chatClientError(message, code, id string) error {
	return &apierr.APIError{
		Message:        message,
		Code:           code,
		ID:             id,
		Kind:           apierr.KindClient,
		HTTPStatusCode: http.StatusBadRequest,
	}
}

// chatNoSuchRoom renders the no such room error of an endpoint.
func chatNoSuchRoom(id string) error {
	return chatClientError("No such room.", "NO_SUCH_ROOM", id)
}

// chatNoSuchMessage renders the no such message error of an endpoint.
func chatNoSuchMessage(id string) error {
	return chatClientError("No such message.", "NO_SUCH_MESSAGE", id)
}

// chatNoSuchFile renders the no such file error of an endpoint.
func chatNoSuchFile(id string) error {
	return chatClientError("No such file.", "NO_SUCH_FILE", id)
}

// chatNoSuchUser renders the no such user error of an endpoint.
func chatNoSuchUser(id string) error {
	return chatClientError("No such user.", "NO_SUCH_USER", id)
}

// chatContentRequired renders the missing content error.
func chatContentRequired(id string) error {
	return chatClientError("Content required. You need to set text or fileId.", "CONTENT_REQUIRED", id)
}

// chatAvailabilityError renders a policy that closes the chat.
func chatAvailabilityError(err error) error {
	if errors.Is(err, chat.ErrAvailability) {
		return apierr.NewRequiredPrivilege()
	}
	return err
}

// chatFileOf reads the file of a chat request.
func chatFileOf(ctx context.Context, req *api.Request, me *sqlc.User, fileID *string, errorID string) (*sqlc.DriveFile, error) {
	if fileID == nil {
		return nil, nil
	}
	file, err := req.Deps.Drives.FindFile(ctx, *fileID)
	if err != nil {
		return nil, err
	}
	if file == nil || file.UserID == nil || *file.UserID != me.ID {
		return nil, chatNoSuchFile(errorID)
	}
	return file, nil
}

// chatPageIDs reads the identifier and moment pagination of a chat endpoint.
func chatPageIDs(req *api.Request) (sinceID, untilID *string, err error) {
	sinceID, err = idParam(req.Params, "sinceId")
	if err != nil {
		return nil, nil, err
	}
	untilID, err = idParam(req.Params, "untilId")
	if err != nil {
		return nil, nil, err
	}
	if sinceID == nil {
		if sinceDate, err := dateParam(req.Params, "sinceDate"); err != nil {
			return nil, nil, err
		} else if sinceDate != nil {
			id := mid.AID(*sinceDate)
			sinceID = &id
		}
	}
	if untilID == nil {
		if untilDate, err := dateParam(req.Params, "untilDate"); err != nil {
			return nil, nil, err
		} else if untilDate != nil {
			id := mid.AID(*untilDate)
			untilID = &id
		}
	}
	return sinceID, untilID, nil
}

// chatOptionalText reads a text parameter that the client may leave out.
func chatOptionalText(req *api.Request, name string) (*string, error) {
	value, err := optionalText(req.Params, name)
	if err != nil {
		return nil, err
	}
	if !value.Set || value.Null {
		return nil, nil
	}
	text := value.Value
	return &text, nil
}
