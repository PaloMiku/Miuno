-- The queries of the market of the instance.
--
-- The market keeps the plugins and the themes that the accounts of the
-- instance publish. The text of a resource is read apart from the card of it,
-- so that a list of the market does not carry the text of every resource in
-- it.

-- name: MarketItemCreate :exec
INSERT INTO market_item (
  id, "userId", kind, slug, name, description, "createdAt", "updatedAt",
  state, sha256, size, body, css, "sourceUrl", "coverUrl", images, preview
)
VALUES (
  sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('kind'), sqlc.arg('slug'),
  sqlc.arg('name'), sqlc.narg('description'), sqlc.arg('now'), sqlc.arg('now'),
  sqlc.arg('state'), sqlc.arg('sha256'), sqlc.arg('size'), sqlc.arg('body'),
  sqlc.narg('css'), sqlc.narg('source_url'), sqlc.narg('cover_url'),
  sqlc.arg('images'), sqlc.narg('preview')
);

-- name: MarketItemOfID :one
--
-- The card of a resource of the identifier, without the text of it.
SELECT
  id, "userId", kind, slug, name, COALESCE(description, '') AS description,
  "createdAt", "updatedAt", state, downloads, sha256, size,
  COALESCE(css, '') AS css, "likeCount", "favoriteCount",
  COALESCE("sourceUrl", '') AS "sourceUrl",
  COALESCE("coverUrl", '') AS "coverUrl", images, preview
FROM market_item
WHERE id = sqlc.arg('id');

-- name: MarketItems :many
--
-- The page of the market. A filter that the caller does not name is null and
-- keeps every resource, and a sort that the caller does not name lists the
-- newest resource first.
SELECT
  id, "userId", kind, slug, name, COALESCE(description, '') AS description,
  "createdAt", "updatedAt", state, downloads, sha256, size,
  COALESCE(css, '') AS css, "likeCount", "favoriteCount",
  COALESCE("sourceUrl", '') AS "sourceUrl",
  COALESCE("coverUrl", '') AS "coverUrl", images, preview
FROM market_item
WHERE (sqlc.narg('state')::text IS NULL OR state = sqlc.narg('state')::text)
  AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
  AND (
    sqlc.narg('query')::text IS NULL
    OR name ILIKE sqlc.narg('query')::text
    OR slug ILIKE sqlc.narg('query')::text
    OR description ILIKE sqlc.narg('query')::text
  )
  AND (sqlc.narg('mine')::text IS NULL OR "userId" = sqlc.narg('mine')::text)
  AND (
    NOT sqlc.arg('favorited')::boolean
    OR EXISTS (
      SELECT 1 FROM market_favorite f
      WHERE f."itemId" = market_item.id
        AND f."userId" = sqlc.narg('viewer_id')::text
    )
  )
ORDER BY
  CASE WHEN sqlc.arg('sort')::text = 'hot'
    THEN ("likeCount" * 3 + "favoriteCount" * 5 + downloads) END DESC,
  CASE WHEN sqlc.arg('sort')::text = 'downloads' THEN downloads END DESC,
  id DESC
LIMIT sqlc.arg('list_limit')::bigint
OFFSET sqlc.arg('list_offset')::bigint;

-- name: MarketItemCount :one
--
-- The number of the resources that the filters of the list hold.
SELECT COUNT(*) FROM market_item
WHERE (sqlc.narg('state')::text IS NULL OR state = sqlc.narg('state')::text)
  AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
  AND (
    sqlc.narg('query')::text IS NULL
    OR name ILIKE sqlc.narg('query')::text
    OR slug ILIKE sqlc.narg('query')::text
    OR description ILIKE sqlc.narg('query')::text
  )
  AND (sqlc.narg('mine')::text IS NULL OR "userId" = sqlc.narg('mine')::text)
  AND (
    NOT sqlc.arg('favorited')::boolean
    OR EXISTS (
      SELECT 1 FROM market_favorite f
      WHERE f."itemId" = market_item.id
        AND f."userId" = sqlc.narg('viewer_id')::text
    )
  );

-- name: MarketItemBody :one
--
-- The text of a resource that the market serves.
SELECT body, COALESCE(css, '') AS css, sha256
FROM market_item
WHERE id = sqlc.arg('id') AND state = sqlc.arg('served_state');

-- name: MarketItemBodyUnchecked :one
--
-- The text of a resource in any state, for the moderation of the instance.
SELECT body, COALESCE(css, '') AS css, sha256
FROM market_item
WHERE id = sqlc.arg('id');

-- name: MarketItemSetState :exec
UPDATE market_item
SET state = sqlc.arg('state'), "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: MarketItemDelete :exec
DELETE FROM market_item WHERE id = sqlc.arg('id');

-- name: MarketItemCountDownload :exec
UPDATE market_item
SET downloads = downloads + 1
WHERE id = sqlc.arg('id');

-- name: MarketItemServed :one
SELECT EXISTS (
  SELECT 1 FROM market_item
  WHERE id = sqlc.arg('id') AND state = sqlc.arg('served_state')
);

-- name: MarketLikeCreate :exec
INSERT INTO market_like (id, "itemId", "userId", "createdAt")
VALUES (sqlc.arg('id'), sqlc.arg('item_id'), sqlc.arg('user_id'), now())
ON CONFLICT ("itemId", "userId") DO NOTHING;

-- name: MarketLikeDelete :exec
DELETE FROM market_like
WHERE "itemId" = sqlc.arg('item_id') AND "userId" = sqlc.arg('user_id');

-- name: MarketFavoriteCreate :exec
INSERT INTO market_favorite (id, "itemId", "userId", "createdAt")
VALUES (sqlc.arg('id'), sqlc.arg('item_id'), sqlc.arg('user_id'), now())
ON CONFLICT ("itemId", "userId") DO NOTHING;

-- name: MarketFavoriteDelete :exec
DELETE FROM market_favorite
WHERE "itemId" = sqlc.arg('item_id') AND "userId" = sqlc.arg('user_id');

-- name: MarketItemRecountLikes :one
--
-- The count of the likes is read out of the rows of them, so that a like that
-- is put twice and taken away once leaves the count where the rows say.
UPDATE market_item
SET "likeCount" = (SELECT count(*) FROM market_like WHERE "itemId" = sqlc.arg('item_id'))
WHERE id = sqlc.arg('item_id')
RETURNING "likeCount";

-- name: MarketItemRecountFavorites :one
UPDATE market_item
SET "favoriteCount" = (SELECT count(*) FROM market_favorite WHERE "itemId" = sqlc.arg('item_id'))
WHERE id = sqlc.arg('item_id')
RETURNING "favoriteCount";

-- name: MarketLikeItemIDs :many
SELECT "itemId" FROM market_like
WHERE "userId" = sqlc.arg('user_id') AND "itemId" = ANY(sqlc.arg('item_ids')::text[]);

-- name: MarketFavoriteItemIDs :many
SELECT "itemId" FROM market_favorite
WHERE "userId" = sqlc.arg('user_id') AND "itemId" = ANY(sqlc.arg('item_ids')::text[]);
