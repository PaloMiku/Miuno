-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

-- fixture: volume-cannot-claim-another-author
INSERT INTO studio_collection (id, project_id, owner_id, title, position) VALUES ('wrong', 'project-a', 'other', '', 9);

-- fixture: entry-must-use-the-volume-project
UPDATE studio_collection_entry SET project_id = 'project-b' WHERE content_id = 'chapter-a';

-- fixture: entry-must-use-the-volume-author
UPDATE studio_collection_entry SET owner_id = 'other', content_id = 'chapter-other' WHERE content_id = 'chapter-a';

-- fixture: chapter-must-have-the-same-author
UPDATE studio_collection_entry SET content_id = 'chapter-other' WHERE content_id = 'chapter-a';

-- fixture: chapter-must-exist
UPDATE studio_collection_entry SET content_id = 'missing' WHERE content_id = 'chapter-a';

-- fixture: chapter-cannot-be-attached-twice-in-another-volume
INSERT INTO studio_collection_entry (content_id, collection_id, project_id, owner_id, position) VALUES ('chapter-a', 'volume-b', 'project-a', 'author', 9);

-- fixture: chapter-positions-are-unique-within-a-volume
UPDATE studio_collection_entry SET position = 1048576 WHERE content_id = 'chapter-b';

-- fixture: volume-positions-are-unique-within-a-project
UPDATE studio_collection SET position = 1048576 WHERE id = 'volume-b';

-- fixture: nonempty-volume-cannot-be-deleted
DELETE FROM studio_collection WHERE id = 'volume-a';

-- fixture: project-kind
UPDATE studio_project SET kind = 'column' WHERE id = 'project-a';

-- fixture: project-status
UPDATE studio_project SET status = 'private' WHERE id = 'project-a';

-- fixture: serial-state
UPDATE studio_project SET serial_state = 'unknown' WHERE id = 'project-a';

-- fixture: organization-version
UPDATE studio_project SET organization_version = 0 WHERE id = 'project-a';

-- fixture: public-index-version
UPDATE studio_project SET public_index_version = -1 WHERE id = 'project-a';

-- fixture: volume-kind
UPDATE studio_collection SET kind = 'book' WHERE id = 'volume-a';

-- fixture: volume-position
UPDATE studio_collection SET position = 0 WHERE id = 'volume-a';

-- fixture: chapter-position
UPDATE studio_collection_entry SET position = -1 WHERE content_id = 'chapter-a';

-- fixture: organization-request-key
INSERT INTO studio_organization_request (owner_id, operation, request_id, request_hash) SELECT owner_id, operation, request_id, request_hash FROM studio_organization_request;

-- fixture: organization-request-id
UPDATE studio_organization_request SET request_id = 'has space';

-- fixture: organization-request-digest-length
UPDATE studio_organization_request SET request_hash = decode('abcd', 'hex');

-- fixture: volume-conflict
UPDATE studio_collection SET position = 2097152 WHERE id = 'volume-a';

-- fixture: volume-swap
UPDATE studio_collection SET position = 1048576 WHERE id = 'volume-b';

-- fixture: first-volume
SELECT id FROM studio_collection WHERE project_id = 'project-a' ORDER BY position LIMIT 1;

-- fixture: chapter-conflict
UPDATE studio_collection_entry SET position = 2097152 WHERE content_id = 'chapter-a';

-- fixture: chapter-swap
UPDATE studio_collection_entry SET position = 1048576 WHERE content_id = 'chapter-b';

-- fixture: first-chapter
SELECT content_id FROM studio_collection_entry WHERE collection_id = 'volume-a' ORDER BY position LIMIT 1;

-- fixture: after-delete-content
SELECT (SELECT count(*) FROM studio_content WHERE id = 'chapter-b'),
       (SELECT count(*) FROM studio_collection_entry WHERE collection_id = 'volume-a');

-- fixture: after-account-purge
SELECT (SELECT count(*) FROM studio_project WHERE owner_id = 'author')
     + (SELECT count(*) FROM studio_collection WHERE owner_id = 'author')
     + (SELECT count(*) FROM studio_collection_entry WHERE owner_id = 'author')
     + (SELECT count(*) FROM studio_organization_request WHERE owner_id = 'author')
     + (SELECT count(*) FROM studio_content WHERE owner_id = 'author'),
       (SELECT count(*) FROM studio_content WHERE id = 'chapter-other');

-- fixture: seed
INSERT INTO studio_project (id, owner_id, title) VALUES
	('project-a', 'author', 'Novel A'), ('project-b', 'author', 'Novel B');
INSERT INTO studio_collection (id, project_id, owner_id, title, position) VALUES
	('volume-a', 'project-a', 'author', 'Volume A', 1048576),
	('volume-b', 'project-a', 'author', 'Volume B', 2097152),
	('volume-c', 'project-b', 'author', 'Volume C', 1048576);
INSERT INTO studio_content (id, owner_id, draft_revision_id) VALUES
	('chapter-a', 'author', 'draft-a'), ('chapter-b', 'author', 'draft-b'),
	('chapter-other', 'other', 'draft-other');
INSERT INTO studio_revision (id, content_id, revision_no, title, summary) VALUES
	('draft-a', 'chapter-a', 1, '', ''), ('draft-b', 'chapter-b', 1, '', ''),
	('draft-other', 'chapter-other', 1, '', '');
INSERT INTO studio_document (revision_id, body) VALUES
	('draft-a', ''), ('draft-b', ''), ('draft-other', '');
INSERT INTO studio_collection_entry (content_id, collection_id, project_id, owner_id, position) VALUES
	('chapter-a', 'volume-a', 'project-a', 'author', 1048576),
	('chapter-b', 'volume-a', 'project-a', 'author', 2097152);
INSERT INTO studio_organization_request (owner_id, operation, request_id, request_hash, response) VALUES
	('author', 'create-project', 'create:1', decode(repeat('ab', 32), 'hex'), '{"projectId":"project-a"}');

-- fixture: defer-ordering
SET CONSTRAINTS ALL DEFERRED;

-- fixture: delete-empty-volume
DELETE FROM studio_collection WHERE id = 'volume-b';

-- fixture: delete-content
DELETE FROM studio_content WHERE id = 'chapter-b';

-- fixture: soft-delete-project
UPDATE studio_project SET deleted_at = now() WHERE id = 'project-a';

-- fixture: gate-project-state
UPDATE studio_project SET
    status = CASE WHEN $1::text = 'deleted' THEN 'public' ELSE $1 END,
    deleted_at = CASE WHEN $1 = 'deleted' THEN now() ELSE NULL END
WHERE id = 'gate-project';

-- fixture: gate-author-state
UPDATE "user" SET "isSuspended" = $1, "isDeleted" = $2 WHERE id = 'author';

-- fixture: gate-guest-policy
UPDATE meta SET "ugcVisibilityForVisitor" = $1;

-- fixture: organization-create-rollback
ALTER TABLE studio_organization_request ADD CONSTRAINT test_organization_no_receipt
CHECK (request_id <> 'rollback' OR response IS NULL);

-- fixture: organization-create-rollback-cleanup
ALTER TABLE studio_organization_request DROP CONSTRAINT test_organization_no_receipt;

-- fixture: organization-create-counts
SELECT (SELECT count(*) FROM studio_content),
       (SELECT count(*) FROM studio_revision),
       (SELECT count(*) FROM studio_document),
       (SELECT count(*) FROM studio_collection_entry),
       (SELECT count(*) FROM studio_organization_request WHERE operation = 'create-chapter');

-- fixture: organization-retry-function
CREATE SEQUENCE organization_retry_attempt;
CREATE FUNCTION organization_fail_once() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF nextval('organization_retry_attempt') = 1 THEN
        RAISE EXCEPTION 'test first organization attempt' USING ERRCODE = TG_ARGV[0];
    END IF;
    RETURN NEW;
END;
$$;

-- fixture: organization-retry-serialization
CREATE TRIGGER organization_fail_once BEFORE UPDATE ON studio_organization_request
FOR EACH ROW WHEN (NEW.request_id = 'retry') EXECUTE FUNCTION organization_fail_once('40001');

-- fixture: organization-retry-deadlock
CREATE TRIGGER organization_fail_once BEFORE UPDATE ON studio_organization_request
FOR EACH ROW WHEN (NEW.request_id = 'retry') EXECUTE FUNCTION organization_fail_once('40P01');

-- fixture: organization-retry-attempts
SELECT last_value FROM organization_retry_attempt;

-- fixture: organization-retry-cleanup
DROP TRIGGER IF EXISTS organization_fail_once ON studio_organization_request;
DROP FUNCTION organization_fail_once();
DROP SEQUENCE organization_retry_attempt;

-- fixture: organization-install-pause
CREATE FUNCTION organization_pause_entry() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(707012);
    RETURN NEW;
END;
$$;
CREATE TRIGGER organization_pause_entry BEFORE INSERT ON studio_collection_entry
FOR EACH ROW EXECUTE FUNCTION organization_pause_entry();

-- fixture: organization-drop-pause
DROP TRIGGER organization_pause_entry ON studio_collection_entry;
DROP FUNCTION organization_pause_entry();

-- fixture: organization-hold-pause
SELECT pg_advisory_xact_lock(707012);

-- fixture: organization-waiting-query
SELECT EXISTS (
    SELECT 1 FROM pg_stat_activity
    WHERE datname = current_database() AND pid <> pg_backend_pid() AND wait_event_type = 'Lock'
      AND strpos(query, $1::text) > 0
);

-- fixture: organization-project-count
SELECT count(*) FROM studio_project WHERE owner_id = $1;

-- fixture: organization-set-chapter-position
UPDATE studio_collection_entry SET position = $2 WHERE content_id = $1;

-- fixture: organization-set-collection-position
UPDATE studio_collection SET position = $2 WHERE id = $1;

-- fixture: organization-seed-scale
WITH items AS MATERIALIZED (
    SELECT i, lpad(i::text, 9, '0') AS suffix,
           (i = 1 OR i % 257 = 0) AS public
    FROM generate_series(1, $4::integer) AS i
), contents AS (
    INSERT INTO studio_content (id, owner_id, draft_revision_id, active_publication_id)
    SELECT 's' || suffix, $3, 'r' || suffix, CASE WHEN public THEN 'p' || suffix END
    FROM items RETURNING id, draft_revision_id, active_publication_id
), revisions AS (
    INSERT INTO studio_revision (id, content_id, revision_no, title, summary)
    SELECT draft_revision_id, id, 1, 'Chapter', '' FROM contents RETURNING id, content_id
), documents AS (
    INSERT INTO studio_document (revision_id, body)
    SELECT id, 'text' FROM revisions
), publications AS (
    INSERT INTO studio_publication (id, content_id, revision_id)
    SELECT c.active_publication_id, c.id, r.id
    FROM contents c JOIN revisions r ON r.content_id = c.id
    WHERE c.active_publication_id IS NOT NULL
)
INSERT INTO studio_collection_entry (collection_id, project_id, owner_id, content_id, position)
SELECT $1, $2, $3, 's' || suffix,
       CASE WHEN i = $4 / 2 + 1 THEN ($4 / 2)::bigint * 1048576 + 1 ELSE i::bigint * 1048576 END
FROM items;

-- fixture: organization-analyze-scale
ANALYZE studio_collection_entry;
ANALYZE studio_content;
ANALYZE studio_project;

-- fixture: organization-plan-neighbor
EXPLAIN (ANALYZE, BUFFERS)
SELECT content_id, position FROM studio_collection_entry
WHERE collection_id = $1 AND content_id <> $2
  AND position <= COALESCE($3::bigint - 1, 9223372036854775807)
ORDER BY position DESC LIMIT 1;

-- fixture: organization-plan-sparse-public
EXPLAIN (ANALYZE, BUFFERS)
SELECT e.content_id FROM studio_collection_entry e
JOIN studio_content c ON c.id = e.content_id
WHERE e.collection_id = $1 AND e.position > 0 AND c.deleted_at IS NULL AND c.active_publication_id IS NOT NULL
ORDER BY e.position LIMIT 20;

-- fixture: organization-scale-rank-writes
SELECT count(*) FROM studio_collection_entry
WHERE collection_id = $1 AND content_id <> $2
  AND position <> CASE
      WHEN substring(content_id, 2)::bigint = $3::integer / 2 + 1 THEN ($3 / 2)::bigint * 1048576 + 1
      ELSE substring(content_id, 2)::bigint * 1048576
  END;

-- fixture: organization-lock-project
SELECT id FROM studio_project WHERE id = $1 FOR UPDATE;

-- fixture: organization-soft-delete-content
UPDATE studio_content SET deleted_at = now() WHERE id = $1;
