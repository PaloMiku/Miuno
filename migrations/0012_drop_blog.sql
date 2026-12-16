-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

-- Blog is retired. Its articles, publication events and remote deletion
-- records go together, and the drive references of the covers are dropped
-- with the table that held them.
DELETE FROM drive_file_reference WHERE owner_kind = 'blog_post';

DROP TABLE IF EXISTS
    blog_federation_event,
    blog_remote_tombstone,
    blog_post;

CREATE OR REPLACE FUNCTION drive_reference_sync() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    reference_owner_kind text := TG_TABLE_NAME;
    reference_owner_id text;
    ids text[];
    urls text[];
    item text;
BEGIN
    IF TG_OP = 'DELETE' THEN
        DELETE FROM drive_file_reference
        WHERE owner_kind = reference_owner_kind AND owner_id = OLD.id;
        RETURN OLD;
    END IF;

    reference_owner_id := NEW.id;

    IF TG_OP = 'UPDATE' THEN
        DELETE FROM drive_file_reference
        WHERE owner_kind = reference_owner_kind AND owner_id = reference_owner_id;
    END IF;

    IF reference_owner_kind = 'note' THEN
        ids := NEW."fileIds";
    ELSIF reference_owner_kind = 'note_draft' THEN
        ids := NEW."fileIds";
    ELSIF reference_owner_kind = 'gallery_post' THEN
        ids := NEW."fileIds";
    ELSIF reference_owner_kind = 'note_edit' THEN
        ids := NEW."fileIds";
    ELSIF reference_owner_kind = 'chat_message' THEN
        ids := ARRAY[NEW."fileId"];
    ELSIF reference_owner_kind = 'page' THEN
        ids := ARRAY[NEW."eyeCatchingImageId"];
    ELSIF reference_owner_kind = 'channel' THEN
        ids := ARRAY[NEW."bannerId"];
    ELSIF reference_owner_kind = 'ticket_drive_file' THEN
        ids := ARRAY[NEW."fileId"];
    ELSIF reference_owner_kind = 'user' THEN
        ids := ARRAY[NEW."avatarId", NEW."bannerId"];
        urls := ARRAY[NEW."avatarUrl", NEW."bannerUrl"];
    ELSIF reference_owner_kind = 'emoji' THEN
        urls := ARRAY[NEW."originalUrl", NEW."publicUrl"];
    ELSIF reference_owner_kind = 'avatar_decoration' THEN
        urls := ARRAY[NEW.url];
    ELSIF reference_owner_kind = 'ad' THEN
        urls := ARRAY[NEW."imageUrl"];
    ELSIF reference_owner_kind = 'announcement' THEN
        urls := ARRAY[NEW."imageUrl"];
    ELSIF reference_owner_kind = 'role' THEN
        urls := ARRAY[NEW."iconUrl"];
    ELSIF reference_owner_kind = 'access_token' THEN
        urls := ARRAY[NEW."iconUrl"];
    ELSIF reference_owner_kind = 'market_item' THEN
        urls := ARRAY[NEW."coverUrl"];
        IF jsonb_typeof(NEW.images) = 'array' THEN
            FOR item IN SELECT jsonb_array_elements_text(NEW.images) LOOP
                urls := urls || item;
            END LOOP;
        END IF;
    ELSIF reference_owner_kind = 'meta' THEN
        urls := ARRAY[
            NEW."bannerUrl", NEW."backgroundImageUrl", NEW."iconUrl",
            NEW."logoImageUrl", NEW."serverErrorImageUrl", NEW."notFoundImageUrl",
            NEW."infoImageUrl", NEW."app192IconUrl", NEW."app512IconUrl"];
    END IF;

    PERFORM drive_reference_register_all(
        reference_owner_kind, reference_owner_id, ids, urls);
    RETURN NEW;
END;
$$;
