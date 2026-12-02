-- name: W1UnionCte :many
WITH a AS (SELECT id FROM drive_file), b AS (SELECT id FROM a UNION ALL SELECT id FROM registry_item) SELECT id FROM b;
-- name: W2Recursive :many
WITH RECURSIVE t(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM t WHERE n < 3) SELECT n FROM t;
-- name: W3CorrelatedUnion :many
SELECT n.id FROM registry_item n WHERE n.id IN (SELECT r.id FROM registry_item r UNION ALL SELECT r2.id FROM registry_item r2 WHERE r2.id = n.id);
