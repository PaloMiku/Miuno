-- name: PromoNoteCreate :exec
INSERT INTO promo_note ("noteId", "expiresAt", "userId")
VALUES (sqlc.arg('note_id'), sqlc.arg('expires_at'), sqlc.arg('user_id'));

-- name: PromoNoteExists :one
SELECT EXISTS (
  SELECT 1 FROM promo_note WHERE "noteId" = sqlc.arg('note_id')
);
