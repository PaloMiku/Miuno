-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Durable metadata for application-level resumable uploads. Part bytes live
-- in bounded, private files under the configured Drive folder.

CREATE TABLE drive_upload_session (
    id varchar(32) PRIMARY KEY,
    user_id varchar(32) NOT NULL,
    directory text NOT NULL,
    name varchar(200) NOT NULL DEFAULT '',
    storage_purpose varchar(200) NOT NULL DEFAULT '',
    storage_instance_id varchar(64) NOT NULL DEFAULT '',
    expected_size bigint NOT NULL CHECK (expected_size BETWEEN 0 AND 2147483647),
    part_size integer NOT NULL CHECK (part_size > 0),
    total_parts integer NOT NULL CHECK (total_parts BETWEEN 1 AND 256),
    expected_sha256 varchar(64) NOT NULL DEFAULT ''
        CHECK (expected_sha256 = '' OR expected_sha256 ~ '^[0-9a-f]{64}$'),
    folder_id varchar(32),
    comment varchar(512),
    is_sensitive boolean NOT NULL DEFAULT false,
    state text NOT NULL DEFAULT 'uploading'
        CHECK (state IN ('uploading', 'completing', 'completed', 'canceled', 'expired')),
    completion_token varchar(64),
    file_id varchar(32),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX drive_upload_session_expiry_idx
    ON drive_upload_session (expires_at, id);
CREATE INDEX drive_upload_session_user_idx
    ON drive_upload_session (user_id, state, expires_at);
CREATE INDEX drive_upload_session_storage_instance_idx
    ON drive_upload_session (storage_instance_id, state, expires_at)
    WHERE storage_instance_id <> '';

CREATE TABLE drive_upload_part (
    session_id varchar(32) NOT NULL REFERENCES drive_upload_session(id) ON DELETE CASCADE,
    part_number integer NOT NULL CHECK (part_number >= 0),
    size bigint NOT NULL CHECK (size >= 0),
    sha256 varchar(64) NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    token varchar(64) NOT NULL,
    state text NOT NULL CHECK (state IN ('writing', 'ready')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, part_number)
);
