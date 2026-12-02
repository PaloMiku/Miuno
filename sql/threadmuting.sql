-- name: ThreadMutingCreate :exec
INSERT INTO note_thread_muting (id, "userId", "threadId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('thread_id'));

-- name: ThreadMutingDelete :exec
DELETE FROM note_thread_muting
WHERE "userId" = sqlc.arg('user_id') AND "threadId" = sqlc.arg('thread_id');

-- name: ThreadMutingThreadIDs :many
SELECT "threadId" FROM note_thread_muting
WHERE "userId" = sqlc.arg('user_id')
  AND "threadId" = ANY(sqlc.arg('thread_ids')::text[]);

-- name: ThreadMutingExists :one
SELECT EXISTS (
  SELECT 1 FROM note_thread_muting
  WHERE "userId" = sqlc.arg('user_id') AND "threadId" = sqlc.arg('thread_id')
);
