-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- Studio is retired. The workspace, its snapshots and the organization rows
-- reference each other, so they go in one statement: a table that another
-- table of the same statement references is dropped together with it.
DROP TABLE IF EXISTS
    studio_collection_entry,
    studio_collection,
    studio_project,
    studio_organization_request,
    studio_publication,
    studio_document,
    studio_revision,
    studio_content,
    studio_write_request;

DROP FUNCTION IF EXISTS studio_reject_snapshot_update();
