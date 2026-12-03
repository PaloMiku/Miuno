-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Allow every built-in provider to own persisted Drive object locations.

ALTER TABLE public.drive_storage
    DROP CONSTRAINT IF EXISTS drive_storage_backend_kind_check;

ALTER TABLE public.drive_storage
    ADD CONSTRAINT drive_storage_backend_kind_check
    CHECK (backend_kind IS NULL OR backend_kind IN ('local', 's3', 'webdav', 'sftp', 'ftps'));
