-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The chat of the instance: one-to-one messages, rooms, memberships,
-- invitations and the approvals two accounts give each other.
--
-- The upstream implementation lives in
-- packages/backend/src/core/ChatService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/chat.

-- name: ChatApprovalsOfPair :many
SELECT * FROM chat_approval
WHERE ("userId" = sqlc.arg('me') AND "otherId" = sqlc.arg('other')::text)
   OR ("userId" = sqlc.arg('other')::text AND "otherId" = sqlc.arg('me'));

-- name: ChatApprovalCreate :exec
INSERT INTO chat_approval (id, "userId", "otherId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('other_id'));

-- name: ChatMessageCreate :one
INSERT INTO chat_message (id, "fromUserId", "toUserId", "toRoomId", text, "fileId")
VALUES (sqlc.arg('id'), sqlc.arg('from_user_id'), sqlc.narg('to_user_id'),
  sqlc.narg('to_room_id'), sqlc.narg('text'), sqlc.narg('file_id'))
RETURNING *;

-- name: ChatMessageOfID :one
SELECT * FROM chat_message WHERE id = sqlc.arg('id');

-- name: ChatMessageOfIDAndSender :one
SELECT * FROM chat_message
WHERE id = sqlc.arg('id') AND "fromUserId" = sqlc.arg('from_user_id');

-- name: ChatMessageDelete :exec
DELETE FROM chat_message WHERE id = sqlc.arg('id');

-- name: ChatMessageAppendReaction :exec
UPDATE chat_message SET reactions = array_append(reactions, sqlc.arg('pair'))
WHERE id = sqlc.arg('id');

-- name: ChatMessageRemoveReaction :exec
UPDATE chat_message SET reactions = array_remove(reactions, sqlc.arg('pair'))
WHERE id = sqlc.arg('id');

-- name: ChatUserTimeline :many
SELECT * FROM chat_message
WHERE (("fromUserId" = sqlc.arg('me') AND "toUserId" = sqlc.arg('other')::text)
    OR ("fromUserId" = sqlc.arg('other')::text AND "toUserId" = sqlc.arg('me')))
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomTimeline :many
SELECT * FROM chat_message
WHERE "toRoomId" = sqlc.arg('room_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatUserHistory :many
SELECT DISTINCT ON (other) *
FROM (
  SELECT m.*,
    CASE WHEN m."fromUserId" = sqlc.arg('me') THEN m."toUserId"
      ELSE m."fromUserId" END AS other
  FROM chat_message m
  WHERE (m."fromUserId" = sqlc.arg('me') OR m."toUserId" = sqlc.arg('me'))
    AND m."toRoomId" IS NULL
    -- The history leaves out the accounts the caller mutes, as the upstream
    -- backend does through the muting relation.
    AND NOT EXISTS (
      SELECT 1 FROM muting mu
      WHERE mu."muterId" = sqlc.arg('me') AND mu."muteeId" = m."fromUserId"
    )
    AND NOT EXISTS (
      SELECT 1 FROM muting mu
      WHERE mu."muterId" = sqlc.arg('me') AND mu."muteeId" = m."toUserId"
    )
) AS conversations
ORDER BY other, id DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomHistory :many
SELECT DISTINCT ON (m."toRoomId") m.*
FROM chat_message m
JOIN chat_room r ON r.id = m."toRoomId"
WHERE r."ownerId" = sqlc.arg('me')
   OR EXISTS (
     SELECT 1 FROM chat_room_membership mm
     WHERE mm."roomId" = r.id AND mm."userId" = sqlc.arg('me')
   )
ORDER BY m."toRoomId", m.id DESC
LIMIT sqlc.arg('limit');

-- name: ChatMessagesSearch :many
SELECT m.* FROM chat_message m
WHERE (
    -- A named conversation holds the messages between the caller and the
    -- other account.
    (sqlc.narg('user_id')::text IS NOT NULL AND (
      (m."fromUserId" = sqlc.arg('me') AND m."toUserId" = sqlc.narg('user_id')::text)
      OR (m."fromUserId" = sqlc.narg('user_id')::text AND m."toUserId" = sqlc.arg('me'))
    ))
    -- A named room holds its messages; the caller has already been checked
    -- as a member of it by the endpoint.
    OR (sqlc.narg('room_id')::text IS NOT NULL AND m."toRoomId" = sqlc.narg('room_id')::text)
    -- Without a name the search reaches every conversation of the caller,
    -- as the upstream backend does.
    OR (sqlc.narg('user_id')::text IS NULL AND sqlc.narg('room_id')::text IS NULL AND (
      m."fromUserId" = sqlc.arg('me')
      OR m."toUserId" = sqlc.arg('me')
      OR m."toRoomId" IN (
        SELECT "roomId" FROM chat_room_membership WHERE "userId" = sqlc.arg('me')
      )
      OR m."toRoomId" IN (
        SELECT id FROM chat_room WHERE "ownerId" = sqlc.arg('me')
      )
    ))
  )
  AND m.text ILIKE '%' || sqlc.arg('q')::text || '%' ESCAPE '\'
ORDER BY m.id DESC
LIMIT sqlc.arg('limit');

-- name: ChatMessagesOfFile :many
SELECT * FROM chat_message
WHERE "fileId" = sqlc.arg('file_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomCreate :one
INSERT INTO chat_room (id, name, "ownerId", description)
VALUES (sqlc.arg('id'), sqlc.arg('name'), sqlc.arg('owner_id'), sqlc.arg('description'))
RETURNING *;

-- name: ChatRoomUpdate :one
UPDATE chat_room SET
  name = CASE WHEN sqlc.arg('name_given')::boolean
    THEN sqlc.arg('name') ELSE name END,
  description = CASE WHEN sqlc.arg('description_given')::boolean
    THEN sqlc.arg('description') ELSE description END
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: ChatRoomDelete :exec
DELETE FROM chat_room WHERE id = sqlc.arg('id');

-- name: ChatRoomOfID :one
SELECT * FROM chat_room WHERE id = sqlc.arg('id');

-- name: ChatRoomOfIDAndOwner :one
SELECT * FROM chat_room WHERE id = sqlc.arg('id') AND "ownerId" = sqlc.arg('owner_id');

-- name: ChatRoomsOfOwner :many
SELECT * FROM chat_room
WHERE "ownerId" = sqlc.arg('owner_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomMembershipOfUserRoom :one
SELECT * FROM chat_room_membership
WHERE "userId" = sqlc.arg('user_id') AND "roomId" = sqlc.arg('room_id')::text;

-- name: ChatRoomMembershipCreate :one
INSERT INTO chat_room_membership (id, "userId", "roomId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('room_id')::text)
RETURNING *;

-- name: ChatRoomMembershipDelete :exec
DELETE FROM chat_room_membership WHERE id = sqlc.arg('id');

-- name: ChatRoomMembershipSetMuted :exec
UPDATE chat_room_membership SET "isMuted" = sqlc.arg('mute') WHERE id = sqlc.arg('id');

-- name: ChatRoomMembershipCount :one
SELECT count(*) FROM chat_room_membership WHERE "roomId" = sqlc.arg('room_id')::text;

-- name: ChatRoomMembershipsOfRoom :many
SELECT * FROM chat_room_membership
WHERE "roomId" = sqlc.arg('room_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomMembershipsOfUser :many
SELECT * FROM chat_room_membership
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomMembershipsAllOfRoom :many
SELECT * FROM chat_room_membership WHERE "roomId" = sqlc.arg('room_id')::text;

-- name: ChatRoomInvitationOfRoomUser :one
SELECT * FROM chat_room_invitation
WHERE "roomId" = sqlc.arg('room_id')::text AND "userId" = sqlc.arg('user_id');

-- name: ChatRoomInvitationOfID :one
SELECT * FROM chat_room_invitation WHERE id = sqlc.arg('id');

-- name: ChatRoomInvitationCreate :one
INSERT INTO chat_room_invitation (id, "userId", "roomId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('room_id')::text)
RETURNING *;

-- name: ChatRoomInvitationDelete :exec
DELETE FROM chat_room_invitation WHERE id = sqlc.arg('id');

-- name: ChatRoomInvitationSetIgnored :exec
UPDATE chat_room_invitation SET ignored = sqlc.arg('ignored') WHERE id = sqlc.arg('id');

-- name: ChatRoomInvitationsOfRoom :many
SELECT * FROM chat_room_invitation
WHERE "roomId" = sqlc.arg('room_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ChatRoomInvitationsOfUser :many
SELECT * FROM chat_room_invitation
WHERE "userId" = sqlc.arg('user_id')
  -- An ignored invitation stays in the table for the room, but the inbox
  -- of the invited account leaves it out.
  AND NOT "ignored"
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');
