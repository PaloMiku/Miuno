-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
-- Desired application objects. The migrator owns its ledger separately.
SET search_path = '';
SET check_function_bodies = false;

CREATE TYPE public.antenna_src_enum AS ENUM (
    'home',
    'all',
    'users',
    'list',
    'users_blacklist'
);

CREATE TYPE public.instance_suspensionstate_enum AS ENUM (
    'none',
    'manuallySuspended',
    'goneSuspended',
    'autoSuspendedForNotResponding'
);

CREATE TYPE public.log_level_enum AS ENUM (
    'error',
    'warning',
    'info',
    'success',
    'debug'
);

CREATE TYPE public.meta_sensitivemediadetection_enum AS ENUM (
    'none',
    'all',
    'local',
    'remote'
);

CREATE TYPE public.meta_sensitivemediadetectionsensitivity_enum AS ENUM (
    'medium',
    'low',
    'high',
    'veryLow',
    'veryHigh'
);

CREATE TYPE public.muted_note_reason_enum AS ENUM (
    'word',
    'manual',
    'spam',
    'other'
);

CREATE TYPE public.note_draft_visibility_enum AS ENUM (
    'public',
    'home',
    'followers',
    'specified'
);

CREATE TYPE public.note_visibility_enum AS ENUM (
    'public',
    'home',
    'followers',
    'specified'
);

CREATE TYPE public.notification_type_enum AS ENUM (
    'follow',
    'mention',
    'reply',
    'renote',
    'quote',
    'reaction',
    'pollVote',
    'pollEnded',
    'receiveFollowRequest',
    'followRequestAccepted',
    'groupInvited',
    'achievementEarned',
    'app'
);

CREATE TYPE public.page_visibility_enum AS ENUM (
    'public',
    'followers',
    'specified'
);

CREATE TYPE public.poll_notevisibility_enum AS ENUM (
    'public',
    'home',
    'followers',
    'specified'
);

CREATE TYPE public.relay_status_enum AS ENUM (
    'requesting',
    'accepted',
    'rejected'
);

CREATE TYPE public.role_target_enum AS ENUM (
    'manual',
    'conditional'
);

CREATE TYPE public.user_profile_followersvisibility_enum AS ENUM (
    'public',
    'followers',
    'private'
);

CREATE TYPE public.user_profile_followingvisibility_enum AS ENUM (
    'public',
    'followers',
    'private'
);

CREATE TYPE public.user_profile_mutingnotificationtypes_enum AS ENUM (
    'note',
    'follow',
    'mention',
    'reply',
    'renote',
    'quote',
    'reaction',
    'pollEnded',
    'receiveFollowRequest',
    'followRequestAccepted',
    'achievementEarned',
    'app',
    'test',
    'pollVote',
    'groupInvited'
);

CREATE FUNCTION public.drive_reference_add(target_file_id text, reference_owner_kind text, reference_owner_id text) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM drive_reference_register_all(
        reference_owner_kind, reference_owner_id, ARRAY[target_file_id], NULL);
END;
$$;

CREATE FUNCTION public.drive_reference_add_url(target_url text, reference_owner_kind text, reference_owner_id text) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM drive_reference_register_all(
        reference_owner_kind, reference_owner_id, NULL, ARRAY[target_url]);
END;
$$;

CREATE FUNCTION public.drive_reference_lock(target_file_id text) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM drive_reference_require_read_committed();
    PERFORM pg_advisory_xact_lock(hashtextextended(target_file_id, 0));
END;
$$;

CREATE FUNCTION public.drive_reference_register(target_file_id text, reference_owner_kind text, reference_owner_id text) RETURNS void
    LANGUAGE plpgsql
    AS $$
DECLARE
    storage_state text;
    file_exists boolean := false;
BEGIN
    IF target_file_id IS NULL OR target_file_id = '' OR reference_owner_id IS NULL THEN
        RETURN;
    END IF;

    PERFORM 1
    FROM drive_file AS f
    WHERE f.id = target_file_id
    FOR UPDATE;
    file_exists := FOUND;

    SELECT s.state INTO storage_state
    FROM drive_storage AS s
    WHERE s.file_id = target_file_id
    FOR UPDATE;
    IF FOUND AND storage_state <> 'ready' THEN
        RAISE EXCEPTION 'drive file % is not available for new references', target_file_id
            USING ERRCODE = '55000';
    END IF;

    IF NOT file_exists THEN
        RETURN;
    END IF;

    INSERT INTO drive_file_reference (file_id, owner_kind, owner_id)
    VALUES (target_file_id, reference_owner_kind, reference_owner_id)
    ON CONFLICT DO NOTHING;
END;
$$;

CREATE FUNCTION public.drive_reference_register_all(reference_owner_kind text, reference_owner_id text, reference_ids text[], reference_urls text[]) RETURNS void
    LANGUAGE plpgsql
    AS $$
DECLARE
    candidates text[] := '{}';
    locked text[] := '{}';
    item text;
    resolved text;
BEGIN
    IF reference_owner_id IS NULL THEN
        RETURN;
    END IF;

    IF reference_ids IS NOT NULL THEN
        FOREACH item IN ARRAY reference_ids LOOP
            IF item IS NOT NULL AND item <> '' THEN
                candidates := candidates || item;
            END IF;
        END LOOP;
    END IF;

    IF reference_urls IS NOT NULL THEN
        FOREACH item IN ARRAY reference_urls LOOP
            FOREACH resolved IN ARRAY drive_reference_resolve_urls(item) LOOP
                candidates := candidates || resolved;
            END LOOP;
        END LOOP;
    END IF;

    IF cardinality(candidates) = 0 THEN
        RETURN;
    END IF;

    -- The state checks and the locked row reads need a fresh snapshot per
    -- statement. REPEATABLE READ would keep the snapshot of the statement
    -- that fired the trigger and could publish a reference to a retired row.
    PERFORM drive_reference_require_read_committed();

    FOR item IN
        SELECT DISTINCT candidate FROM unnest(candidates) AS candidate ORDER BY candidate
    LOOP
        PERFORM pg_advisory_xact_lock(hashtextextended(item, 0));
        locked := locked || item;
    END LOOP;

    IF reference_ids IS NOT NULL THEN
        FOREACH item IN ARRAY reference_ids LOOP
            PERFORM drive_reference_register(item, reference_owner_kind, reference_owner_id);
        END LOOP;
    END IF;

    -- The URL is resolved again after the locks. A mapping that changed in
    -- between is a serialization conflict, not a silent second target.
    IF reference_urls IS NOT NULL THEN
        FOREACH item IN ARRAY reference_urls LOOP
            FOREACH resolved IN ARRAY drive_reference_resolve_urls(item) LOOP
                IF NOT (resolved = ANY(locked)) THEN
                    RAISE EXCEPTION 'a Drive URL changed while its reference was written'
                        USING ERRCODE = '40001';
                END IF;
                PERFORM drive_reference_register(resolved, reference_owner_kind, reference_owner_id);
            END LOOP;
        END LOOP;
    END IF;
END;
$$;

CREATE FUNCTION public.drive_reference_require_read_committed() RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF current_setting('transaction_isolation') <> 'read committed' THEN
        RAISE EXCEPTION 'drive references require READ COMMITTED, the transaction is %',
            current_setting('transaction_isolation')
            USING ERRCODE = '0A000';
    END IF;
END;
$$;

CREATE FUNCTION public.drive_reference_resolve_urls(target_url text) RETURNS text[]
    LANGUAGE plpgsql STABLE
    AS $$
DECLARE
    resolved text[];
BEGIN
    IF target_url IS NULL OR target_url = '' THEN
        RETURN '{}';
    END IF;
    SELECT array_agg(DISTINCT f.id) INTO resolved
    FROM drive_file AS f
    WHERE f.url = target_url
       OR f."thumbnailUrl" = target_url
       OR f."webpublicUrl" = target_url;
    RETURN coalesce(resolved, '{}');
END;
$$;

CREATE FUNCTION public.drive_reference_sync() RETURNS trigger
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

CREATE FUNCTION public.get_birthday_date(birthday text) RETURNS smallint
    LANGUAGE plpgsql IMMUTABLE
    AS $$ BEGIN RETURN CAST((SUBSTR(birthday, 6, 2) || SUBSTR(birthday, 9, 2)) AS SMALLINT); END; $$;

CREATE FUNCTION public.meta_config_version_bump() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW."configVersion" := OLD."configVersion" + 1;
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.perfcache_note_touch() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM nextval('perfcache_note_revision_seq');
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.perfcache_relation_touch() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM nextval('perfcache_relation_revision_seq');
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TABLE public.__chart__active_users (
    id integer NOT NULL,
    date integer NOT NULL,
    "unique_temp___registeredWithinWeek" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart__active_users_unique_temp___registeredWithinWe_not_null" NOT NULL,
    "___registeredWithinWeek" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredWithinMonth" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart__active_users_unique_temp___registeredWithinMo_not_null" NOT NULL,
    "___registeredWithinMonth" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredWithinYear" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart__active_users_unique_temp___registeredWithinYe_not_null" NOT NULL,
    "___registeredWithinYear" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredOutsideWeek" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart__active_users_unique_temp___registeredOutsideW_not_null" NOT NULL,
    "___registeredOutsideWeek" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredOutsideMonth" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart__active_users_unique_temp___registeredOutsideM_not_null" NOT NULL,
    "___registeredOutsideMonth" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredOutsideYear" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart__active_users_unique_temp___registeredOutsideY_not_null" NOT NULL,
    "___registeredOutsideYear" integer DEFAULT '0'::smallint NOT NULL,
    "___readWrite" integer DEFAULT '0'::smallint NOT NULL,
    unique_temp___read character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___read integer DEFAULT '0'::smallint NOT NULL,
    unique_temp___write character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___write integer DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart__active_users_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__active_users_id_seq OWNED BY public.__chart__active_users.id;

CREATE TABLE public.__chart__ap_request (
    id integer NOT NULL,
    date integer NOT NULL,
    "___deliverFailed" integer DEFAULT 0 NOT NULL,
    "___deliverSucceeded" integer DEFAULT 0 NOT NULL,
    "___inboxReceived" integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.__chart__ap_request_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__ap_request_id_seq OWNED BY public.__chart__ap_request.id;

CREATE TABLE public.__chart__drive (
    id integer NOT NULL,
    date integer NOT NULL,
    "___local_incCount" integer DEFAULT '0'::bigint NOT NULL,
    "___local_incSize" integer DEFAULT '0'::bigint NOT NULL,
    "___local_decCount" integer DEFAULT '0'::bigint NOT NULL,
    "___local_decSize" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_incCount" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_incSize" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_decCount" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_decSize" integer DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart__drive_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__drive_id_seq OWNED BY public.__chart__drive.id;

CREATE TABLE public.__chart__federation (
    id integer NOT NULL,
    date integer NOT NULL,
    "unique_temp___deliveredInstances" character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    "___deliveredInstances" smallint DEFAULT '0'::smallint NOT NULL,
    "unique_temp___inboxInstances" character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    "___inboxInstances" smallint DEFAULT '0'::smallint NOT NULL,
    unique_temp___stalled character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___stalled smallint DEFAULT '0'::smallint NOT NULL,
    ___sub smallint DEFAULT '0'::smallint NOT NULL,
    ___pub smallint DEFAULT '0'::smallint NOT NULL,
    ___pubsub smallint DEFAULT '0'::smallint NOT NULL,
    "___subActive" smallint DEFAULT '0'::smallint NOT NULL,
    "___pubActive" smallint DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart__federation_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__federation_id_seq OWNED BY public.__chart__federation.id;

CREATE TABLE public.__chart__hashtag (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___local_users integer DEFAULT 0 NOT NULL,
    ___remote_users integer DEFAULT 0 NOT NULL,
    unique_temp___local_users character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    unique_temp___remote_users character varying[] DEFAULT '{}'::character varying[] NOT NULL
);

CREATE SEQUENCE public.__chart__hashtag_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__hashtag_id_seq OWNED BY public.__chart__hashtag.id;

CREATE TABLE public.__chart__instance (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___requests_failed smallint DEFAULT '0'::bigint NOT NULL,
    ___requests_succeeded smallint DEFAULT '0'::bigint NOT NULL,
    ___requests_received smallint DEFAULT '0'::bigint NOT NULL,
    ___notes_total integer DEFAULT '0'::bigint NOT NULL,
    ___notes_inc integer DEFAULT '0'::bigint NOT NULL,
    ___notes_dec integer DEFAULT '0'::bigint NOT NULL,
    ___notes_diffs_normal integer DEFAULT '0'::bigint NOT NULL,
    ___notes_diffs_reply integer DEFAULT '0'::bigint NOT NULL,
    ___notes_diffs_renote integer DEFAULT '0'::bigint NOT NULL,
    ___users_total integer DEFAULT '0'::bigint NOT NULL,
    ___users_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___users_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___following_total integer DEFAULT '0'::bigint NOT NULL,
    ___following_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___following_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___followers_total integer DEFAULT '0'::bigint NOT NULL,
    ___followers_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___followers_dec smallint DEFAULT '0'::bigint NOT NULL,
    "___drive_totalFiles" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_incFiles" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_incUsage" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_decFiles" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_decUsage" integer DEFAULT '0'::bigint NOT NULL,
    "___notes_diffs_withFile" integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.__chart__instance_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__instance_id_seq OWNED BY public.__chart__instance.id;

CREATE TABLE public.__chart__network (
    id integer NOT NULL,
    date integer NOT NULL,
    "___incomingRequests" integer DEFAULT '0'::bigint NOT NULL,
    "___outgoingRequests" integer DEFAULT '0'::bigint NOT NULL,
    "___totalTime" integer DEFAULT '0'::bigint NOT NULL,
    "___incomingBytes" integer DEFAULT '0'::bigint NOT NULL,
    "___outgoingBytes" integer DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart__network_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__network_id_seq OWNED BY public.__chart__network.id;

CREATE TABLE public.__chart__notes (
    id integer NOT NULL,
    date integer NOT NULL,
    ___local_total integer DEFAULT '0'::bigint NOT NULL,
    ___local_inc integer DEFAULT '0'::bigint NOT NULL,
    ___local_dec integer DEFAULT '0'::bigint NOT NULL,
    ___local_diffs_normal integer DEFAULT '0'::bigint NOT NULL,
    ___local_diffs_reply integer DEFAULT '0'::bigint NOT NULL,
    ___local_diffs_renote integer DEFAULT '0'::bigint NOT NULL,
    ___remote_total integer DEFAULT '0'::bigint NOT NULL,
    ___remote_inc integer DEFAULT '0'::bigint NOT NULL,
    ___remote_dec integer DEFAULT '0'::bigint NOT NULL,
    ___remote_diffs_normal integer DEFAULT '0'::bigint NOT NULL,
    ___remote_diffs_reply integer DEFAULT '0'::bigint NOT NULL,
    ___remote_diffs_renote integer DEFAULT '0'::bigint NOT NULL,
    "___local_diffs_withFile" integer DEFAULT 0 NOT NULL,
    "___remote_diffs_withFile" integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.__chart__notes_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__notes_id_seq OWNED BY public.__chart__notes.id;

CREATE TABLE public.__chart__per_user_drive (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    "___totalCount" integer DEFAULT '0'::bigint NOT NULL,
    "___totalSize" integer DEFAULT '0'::bigint NOT NULL,
    "___incCount" smallint DEFAULT '0'::bigint NOT NULL,
    "___incSize" integer DEFAULT '0'::bigint NOT NULL,
    "___decCount" smallint DEFAULT '0'::bigint NOT NULL,
    "___decSize" integer DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart__per_user_drive_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__per_user_drive_id_seq OWNED BY public.__chart__per_user_drive.id;

CREATE TABLE public.__chart__per_user_following (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___local_followings_total integer DEFAULT '0'::bigint NOT NULL,
    ___local_followings_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___local_followings_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___local_followers_total integer DEFAULT '0'::bigint NOT NULL,
    ___local_followers_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___local_followers_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_followings_total integer DEFAULT '0'::bigint NOT NULL,
    ___remote_followings_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_followings_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_followers_total integer DEFAULT '0'::bigint NOT NULL,
    ___remote_followers_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_followers_dec smallint DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart__per_user_following_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__per_user_following_id_seq OWNED BY public.__chart__per_user_following.id;

CREATE TABLE public.__chart__per_user_notes (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___total integer DEFAULT '0'::bigint NOT NULL,
    ___inc smallint DEFAULT '0'::bigint NOT NULL,
    ___dec smallint DEFAULT '0'::bigint NOT NULL,
    ___diffs_normal smallint DEFAULT '0'::bigint NOT NULL,
    ___diffs_reply smallint DEFAULT '0'::bigint NOT NULL,
    ___diffs_renote smallint DEFAULT '0'::bigint NOT NULL,
    "___diffs_withFile" smallint DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart__per_user_notes_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__per_user_notes_id_seq OWNED BY public.__chart__per_user_notes.id;

CREATE TABLE public.__chart__per_user_pv (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    unique_temp___upv_user character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___upv_user smallint DEFAULT '0'::smallint NOT NULL,
    ___pv_user smallint DEFAULT '0'::smallint NOT NULL,
    unique_temp___upv_visitor character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___upv_visitor smallint DEFAULT '0'::smallint NOT NULL,
    ___pv_visitor smallint DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart__per_user_pv_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__per_user_pv_id_seq OWNED BY public.__chart__per_user_pv.id;

CREATE TABLE public.__chart__per_user_reaction (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___local_count smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_count smallint DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart__per_user_reaction_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__per_user_reaction_id_seq OWNED BY public.__chart__per_user_reaction.id;

CREATE TABLE public.__chart__test (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128),
    ___foo_total bigint NOT NULL,
    ___foo_inc bigint NOT NULL,
    ___foo_dec bigint NOT NULL
);

CREATE TABLE public.__chart__test_grouped (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128),
    ___foo_total bigint NOT NULL,
    ___foo_inc bigint NOT NULL,
    ___foo_dec bigint NOT NULL
);

CREATE SEQUENCE public.__chart__test_grouped_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__test_grouped_id_seq OWNED BY public.__chart__test_grouped.id;

CREATE SEQUENCE public.__chart__test_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__test_id_seq OWNED BY public.__chart__test.id;

CREATE TABLE public.__chart__test_unique (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128),
    ___foo character varying[] DEFAULT '{}'::character varying[] NOT NULL
);

CREATE SEQUENCE public.__chart__test_unique_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__test_unique_id_seq OWNED BY public.__chart__test_unique.id;

CREATE TABLE public.__chart__users (
    id integer NOT NULL,
    date integer NOT NULL,
    ___local_total integer DEFAULT '0'::bigint NOT NULL,
    ___local_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___local_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_total integer DEFAULT '0'::bigint NOT NULL,
    ___remote_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_dec smallint DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart__users_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart__users_id_seq OWNED BY public.__chart__users.id;

CREATE TABLE public.__chart_day__active_users (
    id integer NOT NULL,
    date integer NOT NULL,
    "unique_temp___registeredWithinWeek" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__active_users_unique_temp___registeredWith_not_null" NOT NULL,
    "___registeredWithinWeek" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredWithinMonth" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__active_users_unique_temp___registeredWit_not_null1" NOT NULL,
    "___registeredWithinMonth" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredWithinYear" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__active_users_unique_temp___registeredWit_not_null2" NOT NULL,
    "___registeredWithinYear" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredOutsideWeek" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__active_users_unique_temp___registeredOuts_not_null" NOT NULL,
    "___registeredOutsideWeek" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredOutsideMonth" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__active_users_unique_temp___registeredOut_not_null1" NOT NULL,
    "___registeredOutsideMonth" integer DEFAULT '0'::smallint NOT NULL,
    "unique_temp___registeredOutsideYear" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__active_users_unique_temp___registeredOut_not_null2" NOT NULL,
    "___registeredOutsideYear" integer DEFAULT '0'::smallint NOT NULL,
    "___readWrite" integer DEFAULT '0'::smallint NOT NULL,
    unique_temp___read character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___read integer DEFAULT '0'::smallint NOT NULL,
    unique_temp___write character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___write integer DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart_day__active_users_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__active_users_id_seq OWNED BY public.__chart_day__active_users.id;

CREATE TABLE public.__chart_day__ap_request (
    id integer NOT NULL,
    date integer NOT NULL,
    "___deliverFailed" integer DEFAULT 0 NOT NULL,
    "___deliverSucceeded" integer DEFAULT 0 NOT NULL,
    "___inboxReceived" integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.__chart_day__ap_request_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__ap_request_id_seq OWNED BY public.__chart_day__ap_request.id;

CREATE TABLE public.__chart_day__drive (
    id integer NOT NULL,
    date integer NOT NULL,
    "___local_incCount" integer DEFAULT '0'::bigint NOT NULL,
    "___local_incSize" integer DEFAULT '0'::bigint NOT NULL,
    "___local_decCount" integer DEFAULT '0'::bigint NOT NULL,
    "___local_decSize" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_incCount" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_incSize" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_decCount" integer DEFAULT '0'::bigint NOT NULL,
    "___remote_decSize" integer DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart_day__drive_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__drive_id_seq OWNED BY public.__chart_day__drive.id;

CREATE TABLE public.__chart_day__federation (
    id integer NOT NULL,
    date integer NOT NULL,
    "unique_temp___deliveredInstances" character varying[] DEFAULT '{}'::character varying[] CONSTRAINT "__chart_day__federation_unique_temp___deliveredInstanc_not_null" NOT NULL,
    "___deliveredInstances" smallint DEFAULT '0'::smallint NOT NULL,
    "unique_temp___inboxInstances" character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    "___inboxInstances" smallint DEFAULT '0'::smallint NOT NULL,
    unique_temp___stalled character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___stalled smallint DEFAULT '0'::smallint NOT NULL,
    ___sub smallint DEFAULT '0'::smallint NOT NULL,
    ___pub smallint DEFAULT '0'::smallint NOT NULL,
    ___pubsub smallint DEFAULT '0'::smallint NOT NULL,
    "___subActive" smallint DEFAULT '0'::smallint NOT NULL,
    "___pubActive" smallint DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart_day__federation_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__federation_id_seq OWNED BY public.__chart_day__federation.id;

CREATE TABLE public.__chart_day__hashtag (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___local_users integer DEFAULT 0 NOT NULL,
    ___remote_users integer DEFAULT 0 NOT NULL,
    unique_temp___local_users character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    unique_temp___remote_users character varying[] DEFAULT '{}'::character varying[] NOT NULL
);

CREATE SEQUENCE public.__chart_day__hashtag_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__hashtag_id_seq OWNED BY public.__chart_day__hashtag.id;

CREATE TABLE public.__chart_day__instance (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___requests_failed smallint DEFAULT '0'::bigint NOT NULL,
    ___requests_succeeded smallint DEFAULT '0'::bigint NOT NULL,
    ___requests_received smallint DEFAULT '0'::bigint NOT NULL,
    ___notes_total integer DEFAULT '0'::bigint NOT NULL,
    ___notes_inc integer DEFAULT '0'::bigint NOT NULL,
    ___notes_dec integer DEFAULT '0'::bigint NOT NULL,
    ___notes_diffs_normal integer DEFAULT '0'::bigint NOT NULL,
    ___notes_diffs_reply integer DEFAULT '0'::bigint NOT NULL,
    ___notes_diffs_renote integer DEFAULT '0'::bigint NOT NULL,
    ___users_total integer DEFAULT '0'::bigint NOT NULL,
    ___users_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___users_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___following_total integer DEFAULT '0'::bigint NOT NULL,
    ___following_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___following_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___followers_total integer DEFAULT '0'::bigint NOT NULL,
    ___followers_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___followers_dec smallint DEFAULT '0'::bigint NOT NULL,
    "___drive_totalFiles" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_incFiles" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_incUsage" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_decFiles" integer DEFAULT '0'::bigint NOT NULL,
    "___drive_decUsage" integer DEFAULT '0'::bigint NOT NULL,
    "___notes_diffs_withFile" integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.__chart_day__instance_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__instance_id_seq OWNED BY public.__chart_day__instance.id;

CREATE TABLE public.__chart_day__network (
    id integer NOT NULL,
    date integer NOT NULL,
    "___incomingRequests" integer DEFAULT '0'::bigint NOT NULL,
    "___outgoingRequests" integer DEFAULT '0'::bigint NOT NULL,
    "___totalTime" integer DEFAULT '0'::bigint NOT NULL,
    "___incomingBytes" integer DEFAULT '0'::bigint NOT NULL,
    "___outgoingBytes" integer DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart_day__network_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__network_id_seq OWNED BY public.__chart_day__network.id;

CREATE TABLE public.__chart_day__notes (
    id integer NOT NULL,
    date integer NOT NULL,
    ___local_total integer DEFAULT '0'::bigint NOT NULL,
    ___local_inc integer DEFAULT '0'::bigint NOT NULL,
    ___local_dec integer DEFAULT '0'::bigint NOT NULL,
    ___local_diffs_normal integer DEFAULT '0'::bigint NOT NULL,
    ___local_diffs_reply integer DEFAULT '0'::bigint NOT NULL,
    ___local_diffs_renote integer DEFAULT '0'::bigint NOT NULL,
    ___remote_total integer DEFAULT '0'::bigint NOT NULL,
    ___remote_inc integer DEFAULT '0'::bigint NOT NULL,
    ___remote_dec integer DEFAULT '0'::bigint NOT NULL,
    ___remote_diffs_normal integer DEFAULT '0'::bigint NOT NULL,
    ___remote_diffs_reply integer DEFAULT '0'::bigint NOT NULL,
    ___remote_diffs_renote integer DEFAULT '0'::bigint NOT NULL,
    "___local_diffs_withFile" integer DEFAULT 0 NOT NULL,
    "___remote_diffs_withFile" integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.__chart_day__notes_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__notes_id_seq OWNED BY public.__chart_day__notes.id;

CREATE TABLE public.__chart_day__per_user_drive (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    "___totalCount" integer DEFAULT '0'::bigint NOT NULL,
    "___totalSize" integer DEFAULT '0'::bigint NOT NULL,
    "___incCount" smallint DEFAULT '0'::bigint NOT NULL,
    "___incSize" integer DEFAULT '0'::bigint NOT NULL,
    "___decCount" smallint DEFAULT '0'::bigint NOT NULL,
    "___decSize" integer DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart_day__per_user_drive_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__per_user_drive_id_seq OWNED BY public.__chart_day__per_user_drive.id;

CREATE TABLE public.__chart_day__per_user_following (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___local_followings_total integer DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_follow____local_followings_total_not_null NOT NULL,
    ___local_followings_inc smallint DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followin____local_followings_inc_not_null NOT NULL,
    ___local_followings_dec smallint DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followin____local_followings_dec_not_null NOT NULL,
    ___local_followers_total integer DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followi____local_followers_total_not_null NOT NULL,
    ___local_followers_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___local_followers_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_followings_total integer DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_follo____remote_followings_total_not_null NOT NULL,
    ___remote_followings_inc smallint DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followi____remote_followings_inc_not_null NOT NULL,
    ___remote_followings_dec smallint DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followi____remote_followings_dec_not_null NOT NULL,
    ___remote_followers_total integer DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_follow____remote_followers_total_not_null NOT NULL,
    ___remote_followers_inc smallint DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followin____remote_followers_inc_not_null NOT NULL,
    ___remote_followers_dec smallint DEFAULT '0'::bigint CONSTRAINT __chart_day__per_user_followin____remote_followers_dec_not_null NOT NULL
);

CREATE SEQUENCE public.__chart_day__per_user_following_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__per_user_following_id_seq OWNED BY public.__chart_day__per_user_following.id;

CREATE TABLE public.__chart_day__per_user_notes (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___total integer DEFAULT '0'::bigint NOT NULL,
    ___inc smallint DEFAULT '0'::bigint NOT NULL,
    ___dec smallint DEFAULT '0'::bigint NOT NULL,
    ___diffs_normal smallint DEFAULT '0'::bigint NOT NULL,
    ___diffs_reply smallint DEFAULT '0'::bigint NOT NULL,
    ___diffs_renote smallint DEFAULT '0'::bigint NOT NULL,
    "___diffs_withFile" smallint DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart_day__per_user_notes_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__per_user_notes_id_seq OWNED BY public.__chart_day__per_user_notes.id;

CREATE TABLE public.__chart_day__per_user_pv (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    unique_temp___upv_user character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___upv_user smallint DEFAULT '0'::smallint NOT NULL,
    ___pv_user smallint DEFAULT '0'::smallint NOT NULL,
    unique_temp___upv_visitor character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    ___upv_visitor smallint DEFAULT '0'::smallint NOT NULL,
    ___pv_visitor smallint DEFAULT '0'::smallint NOT NULL
);

CREATE SEQUENCE public.__chart_day__per_user_pv_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__per_user_pv_id_seq OWNED BY public.__chart_day__per_user_pv.id;

CREATE TABLE public.__chart_day__per_user_reaction (
    id integer NOT NULL,
    date integer NOT NULL,
    "group" character varying(128) NOT NULL,
    ___local_count smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_count smallint DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart_day__per_user_reaction_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__per_user_reaction_id_seq OWNED BY public.__chart_day__per_user_reaction.id;

CREATE TABLE public.__chart_day__users (
    id integer NOT NULL,
    date integer NOT NULL,
    ___local_total integer DEFAULT '0'::bigint NOT NULL,
    ___local_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___local_dec smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_total integer DEFAULT '0'::bigint NOT NULL,
    ___remote_inc smallint DEFAULT '0'::bigint NOT NULL,
    ___remote_dec smallint DEFAULT '0'::bigint NOT NULL
);

CREATE SEQUENCE public.__chart_day__users_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.__chart_day__users_id_seq OWNED BY public.__chart_day__users.id;

CREATE TABLE public.abuse_report_notification_recipient (
    id character varying(32) NOT NULL,
    "isActive" boolean DEFAULT true NOT NULL,
    "updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
    name character varying(255) NOT NULL,
    method character varying(64) NOT NULL,
    "userId" character varying(32),
    "systemWebhookId" character varying(32)
);

CREATE TABLE public.abuse_user_report (
    id character varying(32) NOT NULL,
    "targetUserId" character varying(32) CONSTRAINT "abuse_user_report_userId_not_null" NOT NULL,
    "reporterId" character varying(32) NOT NULL,
    "assigneeId" character varying(32),
    resolved boolean DEFAULT false NOT NULL,
    comment character varying(2048) NOT NULL,
    "targetUserHost" character varying(128),
    "reporterHost" character varying(128),
    forwarded boolean DEFAULT false NOT NULL,
    "moderationNote" character varying(8192) DEFAULT ''::character varying NOT NULL,
    "resolvedAs" character varying(128)
);

COMMENT ON COLUMN public.abuse_user_report."targetUserHost" IS '[Denormalized]';

COMMENT ON COLUMN public.abuse_user_report."reporterHost" IS '[Denormalized]';

CREATE TABLE public.access_token (
    id character varying(32) NOT NULL,
    token character varying(128) NOT NULL,
    hash character varying(128) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "appId" character varying(32),
    "lastUsedAt" timestamp with time zone,
    session character varying(128),
    name character varying(128),
    description character varying(512),
    "iconUrl" character varying(512),
    permission character varying(64)[] DEFAULT '{}'::character varying[] NOT NULL,
    fetched boolean DEFAULT false NOT NULL
);

CREATE TABLE public.ad (
    id character varying(32) NOT NULL,
    "expiresAt" timestamp with time zone NOT NULL,
    place character varying(32) NOT NULL,
    priority character varying(32) NOT NULL,
    url character varying(1024) NOT NULL,
    "imageUrl" character varying(1024) NOT NULL,
    memo character varying(8192) NOT NULL,
    ratio integer DEFAULT 1 NOT NULL,
    "startsAt" timestamp with time zone DEFAULT now() NOT NULL,
    "dayOfWeek" integer DEFAULT 0 NOT NULL,
    "isSensitive" boolean DEFAULT false NOT NULL
);

COMMENT ON COLUMN public.ad."expiresAt" IS 'The expired date of the Ad.';

COMMENT ON COLUMN public.ad."startsAt" IS 'The expired date of the Ad.';

CREATE TABLE public.announcement (
    id character varying(32) NOT NULL,
    text character varying(8192) NOT NULL,
    title character varying(256) NOT NULL,
    "imageUrl" character varying(1024),
    "updatedAt" timestamp with time zone,
    display character varying(256) DEFAULT 'normal'::character varying NOT NULL,
    "needConfirmationToRead" boolean DEFAULT false NOT NULL,
    "isActive" boolean DEFAULT true NOT NULL,
    "forExistingUsers" boolean DEFAULT false NOT NULL,
    "userId" character varying(32),
    icon character varying(256) DEFAULT 'info'::character varying NOT NULL,
    silence boolean DEFAULT false NOT NULL,
    "autoArchiveAt" timestamp with time zone
);

COMMENT ON COLUMN public.announcement."updatedAt" IS 'The updated date of the Announcement.';

COMMENT ON COLUMN public.announcement."autoArchiveAt" IS 'The date after which the Announcement is automatically archived.';

CREATE TABLE public.announcement_read (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "announcementId" character varying(32) NOT NULL
);

CREATE TABLE public.antenna (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    src public.antenna_src_enum NOT NULL,
    "userListId" character varying(32),
    keywords jsonb DEFAULT '[]'::jsonb NOT NULL,
    "withFile" boolean NOT NULL,
    expression character varying(2048),
    "caseSensitive" boolean DEFAULT false NOT NULL,
    "withReplies" boolean DEFAULT false NOT NULL,
    users character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "excludeKeywords" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "lastUsedAt" timestamp with time zone NOT NULL,
    "isActive" boolean DEFAULT true NOT NULL,
    "localOnly" boolean DEFAULT false NOT NULL,
    "excludeBots" boolean DEFAULT false NOT NULL,
    "excludeNotesInSensitiveChannel" boolean DEFAULT false CONSTRAINT "antenna_hideNotesInSensitiveChannel_not_null" NOT NULL
);

COMMENT ON COLUMN public.antenna."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.antenna.name IS 'The name of the Antenna.';

CREATE TABLE public.app (
    id character varying(32) NOT NULL,
    "userId" character varying(32),
    secret character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    description character varying(512) NOT NULL,
    permission character varying(64)[] NOT NULL,
    "callbackUrl" character varying(512)
);

COMMENT ON COLUMN public.app."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.app.secret IS 'The secret key of the App.';

COMMENT ON COLUMN public.app.name IS 'The name of the App.';

COMMENT ON COLUMN public.app.description IS 'The description of the App.';

COMMENT ON COLUMN public.app.permission IS 'The permission of the App.';

COMMENT ON COLUMN public.app."callbackUrl" IS 'The callbackUrl of the App.';

CREATE TABLE public.arcade_game (
    "userId" character varying(32) NOT NULL,
    game character varying(16) NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    board jsonb NOT NULL,
    best integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.auth_session (
    id character varying(32) NOT NULL,
    token character varying(128) NOT NULL,
    "userId" character varying(32),
    "appId" character varying(32) NOT NULL
);

CREATE TABLE public.avatar_decoration (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone,
    url character varying(1024) NOT NULL,
    name character varying(256) NOT NULL,
    description character varying(2048) NOT NULL,
    "roleIdsThatCanBeUsedThisDecoration" character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    category character varying(128)
);

CREATE TABLE public.blocking (
    id character varying(32) NOT NULL,
    "blockeeId" character varying(32) NOT NULL,
    "blockerId" character varying(32) NOT NULL
);

COMMENT ON COLUMN public.blocking."blockeeId" IS 'The blockee user ID.';

COMMENT ON COLUMN public.blocking."blockerId" IS 'The blocker user ID.';

CREATE TABLE public.bubble_game_record (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "seededAt" timestamp with time zone NOT NULL,
    seed character varying(1024) NOT NULL,
    "gameVersion" integer NOT NULL,
    "gameMode" character varying(128) NOT NULL,
    score integer NOT NULL,
    logs jsonb DEFAULT '[]'::jsonb NOT NULL,
    "isVerified" boolean DEFAULT false NOT NULL
);

CREATE TABLE public.channel (
    id character varying(32) NOT NULL,
    "lastNotedAt" timestamp with time zone,
    "userId" character varying(32),
    name character varying(128) NOT NULL,
    description character varying(2048),
    "bannerId" character varying(32),
    "notesCount" integer DEFAULT 0 NOT NULL,
    "usersCount" integer DEFAULT 0 NOT NULL,
    "pinnedNoteIds" character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    color character varying(16) DEFAULT '#86b300'::character varying NOT NULL,
    "isArchived" boolean DEFAULT false NOT NULL,
    "isSensitive" boolean DEFAULT false NOT NULL,
    "allowRenoteToExternal" boolean DEFAULT true NOT NULL,
    "postingPermission" character varying(16) DEFAULT 'everyone'::character varying NOT NULL,
    rules character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL
);

COMMENT ON COLUMN public.channel."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.channel.name IS 'The name of the Channel.';

COMMENT ON COLUMN public.channel.description IS 'The description of the Channel.';

COMMENT ON COLUMN public.channel."bannerId" IS 'The ID of banner Channel.';

COMMENT ON COLUMN public.channel."notesCount" IS 'The count of notes.';

COMMENT ON COLUMN public.channel."usersCount" IS 'The count of users.';

COMMENT ON COLUMN public.channel."postingPermission" IS 'Who may write to the channel.';

COMMENT ON COLUMN public.channel.rules IS 'The rules of the channel.';

CREATE TABLE public.channel_favorite (
    id character varying(32) NOT NULL,
    "channelId" character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL
);

CREATE TABLE public.channel_following (
    id character varying(32) NOT NULL,
    "followeeId" character varying(32) NOT NULL,
    "followerId" character varying(32) NOT NULL,
    role character varying(16) DEFAULT 'member'::character varying NOT NULL
);

COMMENT ON COLUMN public.channel_following."followeeId" IS 'The followee channel ID.';

COMMENT ON COLUMN public.channel_following."followerId" IS 'The follower user ID.';

COMMENT ON COLUMN public.channel_following.role IS 'The role of the member in the channel: member or moderator. The owner is channel."userId".';

CREATE TABLE public.channel_muting (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "channelId" character varying(32) NOT NULL,
    "expiresAt" timestamp with time zone
);

CREATE TABLE public.channel_read (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "channelId" character varying(32) NOT NULL,
    "lastReadAt" timestamp with time zone NOT NULL
);

COMMENT ON TABLE public.channel_read IS 'The moments an account last read a channel.';

CREATE TABLE public.chat_approval (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "otherId" character varying(32) NOT NULL
);

CREATE TABLE public.chat_message (
    id character varying(32) NOT NULL,
    "fromUserId" character varying(32) NOT NULL,
    "toUserId" character varying(32),
    "toRoomId" character varying(32),
    text character varying(4096),
    uri character varying(512),
    reads character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "fileId" character varying(32),
    reactions character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL
);

CREATE TABLE public.chat_room (
    id character varying(32) NOT NULL,
    name character varying(256) NOT NULL,
    "ownerId" character varying(32) NOT NULL,
    description character varying(2048) DEFAULT ''::character varying NOT NULL,
    "isArchived" boolean DEFAULT false NOT NULL
);

CREATE TABLE public.chat_room_invitation (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "roomId" character varying(32) NOT NULL,
    ignored boolean DEFAULT false NOT NULL
);

CREATE TABLE public.chat_room_membership (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "roomId" character varying(32) NOT NULL,
    "isMuted" boolean DEFAULT false NOT NULL
);

CREATE TABLE public.clip (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "isPublic" boolean DEFAULT false NOT NULL,
    description character varying(2048),
    "lastClippedAt" timestamp with time zone
);

COMMENT ON COLUMN public.clip."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.clip.name IS 'The name of the Clip.';

COMMENT ON COLUMN public.clip.description IS 'The description of the Clip.';

CREATE TABLE public.clip_favorite (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "clipId" character varying(32) NOT NULL
);

CREATE TABLE public.clip_note (
    id character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    "clipId" character varying(32) NOT NULL
);

COMMENT ON COLUMN public.clip_note."noteId" IS 'The note ID.';

COMMENT ON COLUMN public.clip_note."clipId" IS 'The clip ID.';

CREATE TABLE public.drive_file (
    id character varying(32) NOT NULL,
    "userId" character varying(32),
    md5 character varying(32) NOT NULL,
    name character varying(256) NOT NULL,
    type character varying(128) NOT NULL,
    size integer NOT NULL,
    comment character varying(512),
    properties jsonb DEFAULT '{}'::jsonb NOT NULL,
    "storedInternal" boolean NOT NULL,
    url character varying(1024) NOT NULL,
    "thumbnailUrl" character varying(512),
    "webpublicUrl" character varying(512),
    "accessKey" character varying(256),
    "thumbnailAccessKey" character varying(256),
    "webpublicAccessKey" character varying(256),
    "folderId" character varying(32),
    "isSensitive" boolean DEFAULT false NOT NULL,
    "isLink" boolean DEFAULT false NOT NULL,
    blurhash character varying(128),
    "webpublicType" character varying(128),
    "requestHeaders" jsonb DEFAULT '{}'::jsonb,
    "requestIp" character varying(128),
    "maybeSensitive" boolean DEFAULT false NOT NULL,
    "maybePorn" boolean DEFAULT false NOT NULL,
    "userHost" character varying(128),
    uri character varying(1024),
    src character varying(1024),
    sha256 character varying(64) DEFAULT ''::character varying NOT NULL
);

COMMENT ON COLUMN public.drive_file."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.drive_file.md5 IS 'The MD5 hash of the DriveFile.';

COMMENT ON COLUMN public.drive_file.name IS 'The file name of the DriveFile.';

COMMENT ON COLUMN public.drive_file.type IS 'The content type (MIME) of the DriveFile.';

COMMENT ON COLUMN public.drive_file.size IS 'The file size (bytes) of the DriveFile.';

COMMENT ON COLUMN public.drive_file.comment IS 'The comment of the DriveFile.';

COMMENT ON COLUMN public.drive_file.properties IS 'The any properties of the DriveFile. For example, it includes image width/height.';

COMMENT ON COLUMN public.drive_file.url IS 'The URL of the DriveFile.';

COMMENT ON COLUMN public.drive_file."thumbnailUrl" IS 'The URL of the thumbnail of the DriveFile.';

COMMENT ON COLUMN public.drive_file."webpublicUrl" IS 'The URL of the webpublic of the DriveFile.';

COMMENT ON COLUMN public.drive_file."folderId" IS 'The parent folder ID. If null, it means the DriveFile is located in root.';

COMMENT ON COLUMN public.drive_file."isSensitive" IS 'Whether the DriveFile is NSFW.';

COMMENT ON COLUMN public.drive_file."isLink" IS 'Whether the DriveFile is direct link to remote server.';

COMMENT ON COLUMN public.drive_file.blurhash IS 'The BlurHash string.';

COMMENT ON COLUMN public.drive_file."maybeSensitive" IS 'Whether the DriveFile is NSFW. (predict)';

COMMENT ON COLUMN public.drive_file."userHost" IS 'The host of owner. It will be null if the user in local.';

COMMENT ON COLUMN public.drive_file.uri IS 'The URI of the DriveFile. it will be null when the DriveFile is local.';

COMMENT ON COLUMN public.drive_file.sha256 IS 'The SHA-256 digest of the DriveFile contents, encoded as lowercase hexadecimal.';

CREATE TABLE public.drive_file_reference (
    file_id character varying(32) NOT NULL,
    owner_kind character varying(64) NOT NULL,
    owner_id character varying(32) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.drive_folder (
    id character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "userId" character varying(32),
    "parentId" character varying(32)
);

COMMENT ON COLUMN public.drive_folder.name IS 'The name of the DriveFolder.';

COMMENT ON COLUMN public.drive_folder."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.drive_folder."parentId" IS 'The parent folder ID. If null, it means the DriveFolder is located in root.';

CREATE TABLE public.drive_storage (
    file_id character varying(32) NOT NULL,
    backend_id text,
    backend_kind text,
    object_keys text[] NOT NULL,
    public_urls text[] NOT NULL,
    state text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt timestamp with time zone DEFAULT now() NOT NULL,
    last_error text,
    unpublished_compensation boolean DEFAULT false NOT NULL,
    CONSTRAINT drive_storage_attempts_check CHECK ((attempts >= 0)),
    CONSTRAINT drive_storage_backend_kind_check CHECK (((backend_kind IS NULL) OR (backend_kind = ANY (ARRAY['local'::text, 's3'::text, 'webdav'::text, 'sftp'::text, 'ftps'::text])))),
    CONSTRAINT drive_storage_check CHECK (((backend_id IS NULL) = (backend_kind IS NULL))),
    CONSTRAINT drive_storage_check1 CHECK (((state = 'retained'::text) OR (backend_id IS NOT NULL))),
    CONSTRAINT drive_storage_check2 CHECK (((cardinality(object_keys) >= 1) AND (cardinality(object_keys) <= 3) AND (cardinality(object_keys) = cardinality(public_urls)))),
    CONSTRAINT drive_storage_state_check CHECK ((state = ANY (ARRAY['writing'::text, 'ready'::text, 'pending'::text, 'quarantined'::text, 'deleted'::text, 'failed'::text, 'retained'::text])))
);

CREATE TABLE public.drive_upload_part (
    session_id character varying(32) NOT NULL,
    part_number integer NOT NULL,
    size bigint NOT NULL,
    sha256 character varying(64) NOT NULL,
    token character varying(64) NOT NULL,
    state text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT drive_upload_part_part_number_check CHECK ((part_number >= 0)),
    CONSTRAINT drive_upload_part_sha256_check CHECK (((sha256)::text ~ '^[0-9a-f]{64}$'::text)),
    CONSTRAINT drive_upload_part_size_check CHECK ((size >= 0)),
    CONSTRAINT drive_upload_part_state_check CHECK ((state = ANY (ARRAY['writing'::text, 'ready'::text])))
);

CREATE TABLE public.drive_upload_session (
    id character varying(32) NOT NULL,
    user_id character varying(32) NOT NULL,
    directory text NOT NULL,
    name character varying(200) DEFAULT ''::character varying NOT NULL,
    storage_purpose character varying(200) DEFAULT ''::character varying NOT NULL,
    storage_instance_id character varying(64) DEFAULT ''::character varying NOT NULL,
    expected_size bigint NOT NULL,
    part_size integer NOT NULL,
    total_parts integer NOT NULL,
    expected_sha256 character varying(64) DEFAULT ''::character varying NOT NULL,
    folder_id character varying(32),
    comment character varying(512),
    is_sensitive boolean DEFAULT false NOT NULL,
    state text DEFAULT 'uploading'::text NOT NULL,
    completion_token character varying(64),
    file_id character varying(32),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT drive_upload_session_expected_sha256_check CHECK ((((expected_sha256)::text = ''::text) OR ((expected_sha256)::text ~ '^[0-9a-f]{64}$'::text))),
    CONSTRAINT drive_upload_session_expected_size_check CHECK (((expected_size >= 0) AND (expected_size <= 2147483647))),
    CONSTRAINT drive_upload_session_part_size_check CHECK ((part_size > 0)),
    CONSTRAINT drive_upload_session_state_check CHECK ((state = ANY (ARRAY['uploading'::text, 'completing'::text, 'completed'::text, 'canceled'::text, 'expired'::text]))),
    CONSTRAINT drive_upload_session_total_parts_check CHECK (((total_parts >= 1) AND (total_parts <= 256)))
);

CREATE TABLE public.emoji (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone,
    name character varying(128) NOT NULL,
    "originalUrl" character varying(512) CONSTRAINT emoji_url_not_null NOT NULL,
    type character varying(64),
    aliases character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    category character varying(128),
    "publicUrl" character varying(512) DEFAULT ''::character varying NOT NULL,
    license character varying(1024),
    "localOnly" boolean DEFAULT false NOT NULL,
    "isSensitive" boolean DEFAULT false NOT NULL,
    "roleIdsThatCanBeUsedThisEmojiAsReaction" character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    host character varying(128),
    uri character varying(512)
);

CREATE TABLE public.flash (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    title character varying(256) NOT NULL,
    summary character varying(1024) NOT NULL,
    "userId" character varying(32) NOT NULL,
    script character varying(65536) NOT NULL,
    permissions character varying(256)[] DEFAULT '{}'::character varying[] NOT NULL,
    "likedCount" integer DEFAULT 0 NOT NULL,
    visibility character varying(512) DEFAULT 'public'::character varying NOT NULL
);

COMMENT ON COLUMN public.flash."updatedAt" IS 'The updated date of the Flash.';

COMMENT ON COLUMN public.flash."userId" IS 'The ID of author.';

CREATE TABLE public.flash_like (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "flashId" character varying(32) NOT NULL
);

CREATE TABLE public.follow_request (
    id character varying(32) NOT NULL,
    "followeeId" character varying(32) NOT NULL,
    "followerId" character varying(32) NOT NULL,
    "requestId" character varying(128),
    "withReplies" boolean DEFAULT false NOT NULL,
    "followerHost" character varying(128),
    "followerInbox" character varying(512),
    "followerSharedInbox" character varying(512),
    "followeeHost" character varying(128),
    "followeeInbox" character varying(512),
    "followeeSharedInbox" character varying(512)
);

COMMENT ON COLUMN public.follow_request."followeeId" IS 'The followee user ID.';

COMMENT ON COLUMN public.follow_request."followerId" IS 'The follower user ID.';

COMMENT ON COLUMN public.follow_request."requestId" IS 'id of Follow Activity.';

COMMENT ON COLUMN public.follow_request."followerHost" IS '[Denormalized]';

COMMENT ON COLUMN public.follow_request."followerInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.follow_request."followerSharedInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.follow_request."followeeHost" IS '[Denormalized]';

COMMENT ON COLUMN public.follow_request."followeeInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.follow_request."followeeSharedInbox" IS '[Denormalized]';

CREATE TABLE public.followed_tag (
    "userId" character varying(32) NOT NULL,
    name character varying(128) NOT NULL
);

CREATE TABLE public.following (
    id character varying(32) NOT NULL,
    "followeeId" character varying(32) NOT NULL,
    "followerId" character varying(32) NOT NULL,
    notify character varying(32),
    "withReplies" boolean DEFAULT false NOT NULL,
    "isFollowerHibernated" boolean DEFAULT false NOT NULL,
    "followerHost" character varying(128),
    "followerInbox" character varying(512),
    "followerSharedInbox" character varying(512),
    "followeeHost" character varying(128),
    "followeeInbox" character varying(512),
    "followeeSharedInbox" character varying(512),
    "requestId" character varying(512)
);

COMMENT ON COLUMN public.following."followeeId" IS 'The followee user ID.';

COMMENT ON COLUMN public.following."followerId" IS 'The follower user ID.';

COMMENT ON COLUMN public.following."followerHost" IS '[Denormalized]';

COMMENT ON COLUMN public.following."followerInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.following."followerSharedInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.following."followeeHost" IS '[Denormalized]';

COMMENT ON COLUMN public.following."followeeInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.following."followeeSharedInbox" IS '[Denormalized]';

COMMENT ON COLUMN public.following."requestId" IS 'id of Follow Activity.';

CREATE TABLE public.gallery_like (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "postId" character varying(32) NOT NULL
);

CREATE TABLE public.gallery_post (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    title character varying(256) NOT NULL,
    description character varying(2048),
    "userId" character varying(32) NOT NULL,
    "fileIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "isSensitive" boolean DEFAULT false NOT NULL,
    "likedCount" integer DEFAULT 0 NOT NULL,
    tags character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL
);

COMMENT ON COLUMN public.gallery_post."updatedAt" IS 'The updated date of the GalleryPost.';

COMMENT ON COLUMN public.gallery_post."userId" IS 'The ID of author.';

COMMENT ON COLUMN public.gallery_post."isSensitive" IS 'Whether the post is sensitive.';

CREATE TABLE public.hashtag (
    id character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "mentionedUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "mentionedUsersCount" integer DEFAULT 0 NOT NULL,
    "mentionedLocalUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "mentionedLocalUsersCount" integer DEFAULT 0 NOT NULL,
    "attachedUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "attachedUsersCount" integer DEFAULT 0 NOT NULL,
    "attachedLocalUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "attachedLocalUsersCount" integer DEFAULT 0 NOT NULL,
    "mentionedRemoteUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "mentionedRemoteUsersCount" integer DEFAULT 0 NOT NULL,
    "attachedRemoteUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "attachedRemoteUsersCount" integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.instance (
    id character varying(32) NOT NULL,
    "firstRetrievedAt" timestamp with time zone CONSTRAINT "instance_caughtAt_not_null" NOT NULL,
    host character varying(128) NOT NULL,
    "usersCount" integer DEFAULT 0 NOT NULL,
    "notesCount" integer DEFAULT 0 NOT NULL,
    "followingCount" integer DEFAULT 0 NOT NULL,
    "followersCount" integer DEFAULT 0 NOT NULL,
    "latestRequestReceivedAt" timestamp with time zone,
    "isNotResponding" boolean DEFAULT false NOT NULL,
    "isBubbled" boolean DEFAULT false NOT NULL,
    "softwareName" character varying(64),
    "softwareVersion" character varying(64),
    "openRegistrations" boolean,
    name character varying(256),
    description character varying(4096),
    "maintainerName" character varying(128),
    "maintainerEmail" character varying(256),
    "infoUpdatedAt" timestamp with time zone,
    "suspensionState" public.instance_suspensionstate_enum DEFAULT 'none'::public.instance_suspensionstate_enum CONSTRAINT "instance_isSuspended_not_null" NOT NULL,
    "iconUrl" character varying(4096),
    "themeColor" character varying(64),
    "faviconUrl" character varying(4096),
    "moderationNote" character varying(16384) DEFAULT ''::character varying NOT NULL,
    "notRespondingSince" timestamp with time zone
);

COMMENT ON COLUMN public.instance."firstRetrievedAt" IS 'The caught date of the Instance.';

COMMENT ON COLUMN public.instance.host IS 'The host of the Instance.';

COMMENT ON COLUMN public.instance."usersCount" IS 'The count of the users of the Instance.';

COMMENT ON COLUMN public.instance."notesCount" IS 'The count of the notes of the Instance.';

COMMENT ON COLUMN public.instance."softwareName" IS 'The software of the Instance.';

CREATE TABLE public.market_favorite (
    id character varying(32) NOT NULL,
    "itemId" character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.market_item (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    kind character varying(16) NOT NULL,
    slug character varying(128) NOT NULL,
    name character varying(256) NOT NULL,
    description character varying(1024),
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL,
    "updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
    state character varying(16) DEFAULT 'review'::character varying NOT NULL,
    downloads integer DEFAULT 0 NOT NULL,
    sha256 character varying(64) NOT NULL,
    size integer NOT NULL,
    body text NOT NULL,
    "installCount" integer DEFAULT 0 NOT NULL,
    css text,
    "likeCount" integer DEFAULT 0 NOT NULL,
    "favoriteCount" integer DEFAULT 0 NOT NULL,
    "sourceUrl" character varying(1024),
    "coverUrl" character varying(1024),
    images jsonb DEFAULT '[]'::jsonb NOT NULL,
    preview jsonb
);

CREATE TABLE public.market_like (
    id character varying(32) NOT NULL,
    "itemId" character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.mastodon_filter (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    phrase character varying(256) NOT NULL,
    context character varying(64) DEFAULT 'home'::character varying NOT NULL,
    "expiresAt" timestamp with time zone,
    "wholeWord" boolean DEFAULT false NOT NULL,
    "groupId" character varying(32) DEFAULT ''::character varying NOT NULL,
    title character varying(256) DEFAULT ''::character varying NOT NULL,
    "filterAction" character varying(16) DEFAULT 'warn'::character varying NOT NULL
);

COMMENT ON TABLE public.mastodon_filter IS 'The filters of the accounts of the instance.';

COMMENT ON COLUMN public.mastodon_filter."groupId" IS 'The group of the filter of the network that the row belongs to.';

COMMENT ON COLUMN public.mastodon_filter.title IS 'The name of the filter of the network that the row belongs to.';

COMMENT ON COLUMN public.mastodon_filter."filterAction" IS 'The rule the filter of the network applies: warn, hide or blur.';

CREATE TABLE public.mastodon_report (
    id character varying(32) NOT NULL,
    "reportId" character varying(32) NOT NULL,
    category character varying(32) NOT NULL,
    "statusIds" text[] DEFAULT '{}'::text[] NOT NULL,
    "ruleIds" integer[] DEFAULT '{}'::integer[] NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL
);

COMMENT ON TABLE public.mastodon_report IS 'The category and the subjects of a report of the network, kept beside the report of the port.';

CREATE TABLE public.mcp_oauth_authorization (
    id character varying(128) NOT NULL,
    client_id character varying(64) NOT NULL,
    redirect_uri character varying(512) NOT NULL,
    scope text[] NOT NULL,
    state character varying(1024) DEFAULT ''::character varying NOT NULL,
    code_challenge character varying(128) NOT NULL,
    resource character varying(512) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL
);

CREATE TABLE public.mcp_oauth_client (
    id character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    redirect_uris text[] NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.mcp_oauth_code (
    code_hash character varying(64) NOT NULL,
    client_id character varying(64) NOT NULL,
    user_id character varying(32) NOT NULL,
    redirect_uri character varying(512) NOT NULL,
    scope text[] NOT NULL,
    code_challenge character varying(128) NOT NULL,
    resource character varying(512) NOT NULL,
    access_token_id character varying(32) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL
);

CREATE TABLE public.mcp_oauth_token (
    access_token_id character varying(32) NOT NULL,
    client_id character varying(64) NOT NULL,
    scope text[] NOT NULL,
    resource character varying(512) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.meta (
    id character varying(32) NOT NULL,
    name character varying(1024),
    description character varying(1024),
    "maintainerName" character varying(1024),
    "maintainerEmail" character varying(1024),
    "disableRegistration" boolean DEFAULT true NOT NULL,
    langs character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "hiddenTags" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "bannerUrl" character varying(1024),
    "iconUrl" character varying(1024),
    "cacheRemoteFiles" boolean DEFAULT false NOT NULL,
    "enableRecaptcha" boolean DEFAULT false NOT NULL,
    "recaptchaSiteKey" character varying(1024),
    "recaptchaSecretKey" character varying(1024),
    "urlPreviewSummaryProxyUrl" character varying(1024),
    "enableEmail" boolean DEFAULT false NOT NULL,
    email character varying(1024),
    "smtpSecure" boolean DEFAULT false NOT NULL,
    "smtpHost" character varying(1024),
    "smtpPort" integer,
    "smtpUser" character varying(1024),
    "smtpPass" character varying(1024),
    "enableServiceWorker" boolean DEFAULT false NOT NULL,
    "swPublicKey" character varying(1024),
    "swPrivateKey" character varying(1024),
    "pinnedUsers" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "termsOfServiceUrl" character varying(1024),
    "repositoryUrl" character varying(1024) DEFAULT 'https://github.com/misskey-dev/misskey'::character varying,
    "feedbackUrl" character varying(1024) DEFAULT 'https://github.com/misskey-dev/misskey/issues/new'::character varying,
    "useObjectStorage" boolean DEFAULT false NOT NULL,
    "objectStorageBucket" character varying(1024),
    "objectStoragePrefix" character varying(1024),
    "objectStorageBaseUrl" character varying(1024),
    "objectStorageEndpoint" character varying(1024),
    "objectStorageRegion" character varying(1024),
    "objectStorageAccessKey" character varying(1024),
    "objectStorageSecretKey" character varying(1024),
    "objectStoragePort" integer,
    "objectStorageUseSSL" boolean DEFAULT true NOT NULL,
    "objectStorageUseProxy" boolean DEFAULT true NOT NULL,
    "enableHcaptcha" boolean DEFAULT false NOT NULL,
    "hcaptchaSiteKey" character varying(1024),
    "hcaptchaSecretKey" character varying(1024),
    "objectStorageSetPublicRead" boolean DEFAULT false NOT NULL,
    "backgroundImageUrl" character varying(1024),
    "logoImageUrl" character varying(1024),
    "objectStorageS3ForcePathStyle" boolean DEFAULT true NOT NULL,
    "deeplAuthKey" character varying(1024),
    "deeplIsPro" boolean DEFAULT false NOT NULL,
    "emailRequiredForSignup" boolean DEFAULT false NOT NULL,
    "themeColor" character varying(1024),
    "defaultLightTheme" character varying(8192),
    "defaultDarkTheme" character varying(8192),
    "sensitiveMediaDetection" public.meta_sensitivemediadetection_enum DEFAULT 'none'::public.meta_sensitivemediadetection_enum NOT NULL,
    "sensitiveMediaDetectionSensitivity" public.meta_sensitivemediadetectionsensitivity_enum DEFAULT 'medium'::public.meta_sensitivemediadetectionsensitivity_enum NOT NULL,
    "setSensitiveFlagAutomatically" boolean DEFAULT false NOT NULL,
    "enableIpLogging" boolean DEFAULT false NOT NULL,
    "enableSensitiveMediaDetectionForVideos" boolean DEFAULT false NOT NULL,
    "enableActiveEmailValidation" boolean DEFAULT true NOT NULL,
    "enableTurnstile" boolean DEFAULT false NOT NULL,
    "turnstileSiteKey" character varying(1024),
    "turnstileSecretKey" character varying(1024),
    policies jsonb DEFAULT '{}'::jsonb CONSTRAINT "meta_defaultRoleOverride_not_null" NOT NULL,
    "sensitiveWords" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "enableChartsForRemoteUser" boolean DEFAULT true NOT NULL,
    "serverRules" character varying(280)[] DEFAULT '{}'::character varying[] NOT NULL,
    "preservedUsernames" character varying(1024)[] DEFAULT '{admin,administrator,root,system,maintainer,host,mod,moderator,owner,superuser,staff,auth,i,me,everyone,all,mention,mentions,example,user,users,account,accounts,official,help,helps,support,supports,info,information,informations,announce,announces,announcement,announcements,notice,notification,notifications,dev,developer,developers,tech,misskey}'::character varying[] NOT NULL,
    "serverErrorImageUrl" character varying(1024),
    "notFoundImageUrl" character varying(1024),
    "infoImageUrl" character varying(1024),
    "enableServerMachineStats" boolean DEFAULT true NOT NULL,
    "enableIdenticonGeneration" boolean DEFAULT true NOT NULL,
    "cacheRemoteSensitiveFiles" boolean DEFAULT true NOT NULL,
    "app192IconUrl" character varying(1024),
    "app512IconUrl" character varying(1024),
    "manifestJsonOverride" character varying(8192) DEFAULT '{}'::character varying NOT NULL,
    "shortName" character varying(64),
    "impressumUrl" character varying(1024),
    "privacyPolicyUrl" character varying(1024),
    "perLocalUserUserTimelineCacheMax" integer DEFAULT 300 NOT NULL,
    "perRemoteUserUserTimelineCacheMax" integer DEFAULT 100 NOT NULL,
    "perUserHomeTimelineCacheMax" integer DEFAULT 300 NOT NULL,
    "perUserListTimelineCacheMax" integer DEFAULT 300 NOT NULL,
    "notesPerOneAd" integer DEFAULT 0 NOT NULL,
    "enableFanoutTimeline" boolean DEFAULT true NOT NULL,
    "enableFanoutTimelineDbFallback" boolean DEFAULT true NOT NULL,
    "verifymailAuthKey" character varying(1024),
    "enableVerifymailApi" boolean DEFAULT false NOT NULL,
    "bannedEmailDomains" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "truemailInstance" character varying(1024),
    "truemailAuthKey" character varying(1024),
    "enableTruemailApi" boolean DEFAULT false NOT NULL,
    "enableMcaptcha" boolean DEFAULT false NOT NULL,
    "mcaptchaSitekey" character varying(1024),
    "mcaptchaSecretKey" character varying(1024),
    "mcaptchaInstanceUrl" character varying(1024),
    "prohibitedWords" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "urlPreviewEnabled" boolean DEFAULT true NOT NULL,
    "urlPreviewTimeout" integer DEFAULT 10000 NOT NULL,
    "urlPreviewMaximumContentLength" bigint DEFAULT 10485760 NOT NULL,
    "urlPreviewRequireContentLength" boolean DEFAULT false NOT NULL,
    "urlPreviewUserAgent" character varying(1024),
    "inquiryUrl" character varying(1024),
    "enableReactionsBuffering" boolean DEFAULT false NOT NULL,
    "prohibitedWordsForNameOfUser" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "googleAnalyticsMeasurementId" character varying(64),
    "rootUserId" character varying(32),
    "deliverSuspendedSoftware" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "ugcVisibilityForVisitor" character varying(128) DEFAULT 'local'::character varying NOT NULL,
    "singleUserMode" boolean DEFAULT false NOT NULL,
    "proxyRemoteFiles" boolean DEFAULT true NOT NULL,
    "signToActivityPubGet" boolean DEFAULT true NOT NULL,
    "allowExternalApRedirect" boolean DEFAULT true NOT NULL,
    "urlPreviewAllowRedirect" boolean DEFAULT true NOT NULL,
    "enableRemoteNotesCleaning" boolean DEFAULT false NOT NULL,
    "remoteNotesCleaningMaxProcessingDurationInMinutes" integer DEFAULT 60 NOT NULL,
    "remoteNotesCleaningExpiryDaysForEachNotes" integer DEFAULT 90 NOT NULL,
    "clientOptions" jsonb DEFAULT '{}'::jsonb NOT NULL,
    "showRoleBadgesOfRemoteUsers" boolean DEFAULT false NOT NULL,
    "sensitiveMediaDetectionApiUrl" character varying(1024),
    "sensitiveMediaDetectionApiKey" character varying(1024),
    "sensitiveMediaDetectionTimeout" integer DEFAULT 60000 NOT NULL,
    "sensitiveMediaDetectionMaxImagesPerRequest" integer DEFAULT 4 NOT NULL,
    "urlPreviewSensitiveList" character varying(3072)[] DEFAULT '{}'::character varying[] NOT NULL,
    "blockedHosts" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "bubbleInstances" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "enableChartsForFederatedInstances" boolean DEFAULT true NOT NULL,
    "silencedHosts" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "mediaSilencedHosts" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "enableStatsForFederatedInstances" boolean DEFAULT true NOT NULL,
    federation character varying(128) DEFAULT 'none'::character varying NOT NULL,
    "federationHosts" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "microsoftClarityProjectId" character varying(64),
    "cloudflareAnalyticsToken" character varying(64),
    "githubClientId" character varying(191),
    "githubClientSecret" character varying(191),
    "googleClientId" character varying(191),
    "googleClientSecret" character varying(191),
    "twoFactorPolicy" character varying(16) DEFAULT 'off'::character varying NOT NULL,
    "approvalRequiredForRegistration" boolean DEFAULT false NOT NULL,
    "enableCap" boolean DEFAULT false NOT NULL,
    "capSitekey" character varying(1024),
    "capSecretKey" character varying(1024),
    "capInstanceUrl" character varying(1024),
    "defaultFollowApprovalLocalSeconds" integer DEFAULT 0 NOT NULL,
    "driveFolder" character varying(2048) DEFAULT './files/'::character varying NOT NULL,
    "driveBaseUrl" character varying(2048),
    "driveAllowNonDurableWrites" boolean DEFAULT false NOT NULL,
    "drivePreviousFolders" character varying(2048)[] DEFAULT '{}'::character varying[] NOT NULL,
    "drivePreviousS3" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "driveStorageBackend" character varying(64) DEFAULT ''::character varying NOT NULL,
    "driveStorageConfig" jsonb DEFAULT '{}'::jsonb NOT NULL,
    "drivePreviousStorage" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "configVersion" bigint DEFAULT 0 NOT NULL,
    "emailProvider" character varying(32) DEFAULT 'smtp'::character varying NOT NULL,
    "resendApiKey" character varying(1024),
    "sendgridApiKey" character varying(1024),
    "mailgunApiKey" character varying(1024),
    "mailgunDomain" character varying(1024),
    "mailgunRegion" character varying(32) DEFAULT 'us'::character varying NOT NULL,
    "sesAccessKeyId" character varying(1024),
    "sesSecretAccessKey" character varying(1024),
    "sesRegion" character varying(64) DEFAULT 'us-east-1'::character varying NOT NULL,
    "ipLoggingHeader" text,
    "enableCaptchaGate" boolean DEFAULT true NOT NULL,
    "captchaGateTtlSeconds" integer,
    "capDifficulty" integer,
    "maxNoteTextLength" integer DEFAULT 3000 NOT NULL
);

CREATE TABLE public.moderation_log (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    type character varying(128) NOT NULL,
    info jsonb NOT NULL
);

CREATE TABLE public.muting (
    id character varying(32) NOT NULL,
    "muteeId" character varying(32) NOT NULL,
    "muterId" character varying(32) NOT NULL,
    "expiresAt" timestamp with time zone
);

COMMENT ON COLUMN public.muting."muteeId" IS 'The mutee user ID.';

COMMENT ON COLUMN public.muting."muterId" IS 'The muter user ID.';

CREATE TABLE public.note (
    id character varying(32) NOT NULL,
    "replyId" character varying(32),
    "renoteId" character varying(32),
    text text,
    name character varying(256),
    cw character varying(512),
    "userId" character varying(32) NOT NULL,
    "localOnly" boolean DEFAULT false NOT NULL,
    "renoteCount" smallint DEFAULT 0 NOT NULL,
    "repliesCount" smallint DEFAULT 0 NOT NULL,
    reactions jsonb DEFAULT '{}'::jsonb NOT NULL,
    visibility public.note_visibility_enum NOT NULL,
    "fileIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "attachedFileTypes" character varying(256)[] DEFAULT '{}'::character varying[] NOT NULL,
    "visibleUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    mentions character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    emojis character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    tags character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    "hasPoll" boolean DEFAULT false NOT NULL,
    "replyUserId" character varying(32),
    "renoteUserId" character varying(32),
    "channelId" character varying(32),
    "threadId" character varying(256),
    "reactionAcceptance" character varying(64),
    "reactionAndUserPairCache" character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    "renoteChannelId" character varying(32),
    uri character varying(512),
    "mentionedRemoteUsers" text DEFAULT '[]'::text NOT NULL,
    "userHost" character varying(128),
    "replyUserHost" character varying(128),
    "renoteUserHost" character varying(128),
    url character varying(512),
    "updatedAt" timestamp with time zone,
    "isClosed" boolean DEFAULT false NOT NULL,
    "acceptedAnswerId" character varying(32),
    "clippedCount" smallint DEFAULT '0'::smallint NOT NULL,
    "pageCount" smallint DEFAULT '0'::smallint NOT NULL
);

COMMENT ON COLUMN public.note."replyId" IS 'The ID of reply target.';

COMMENT ON COLUMN public.note."renoteId" IS 'The ID of renote target.';

COMMENT ON COLUMN public.note."userId" IS 'The ID of author.';

COMMENT ON COLUMN public.note."replyUserId" IS '[Denormalized]';

COMMENT ON COLUMN public.note."renoteUserId" IS '[Denormalized]';

COMMENT ON COLUMN public.note."channelId" IS 'The ID of source channel.';

COMMENT ON COLUMN public.note."renoteChannelId" IS '[Denormalized]';

COMMENT ON COLUMN public.note.uri IS 'The URI of a note. it will be null when the note is local.';

COMMENT ON COLUMN public.note."userHost" IS '[Denormalized]';

COMMENT ON COLUMN public.note."replyUserHost" IS '[Denormalized]';

COMMENT ON COLUMN public.note."renoteUserHost" IS '[Denormalized]';

COMMENT ON COLUMN public.note.url IS 'The human readable url of a note. it will be null when the note is local.';

COMMENT ON COLUMN public.note."isClosed" IS 'Whether the thread takes no new reply.';

COMMENT ON COLUMN public.note."acceptedAnswerId" IS 'The reply the author of the question chose as the answer, for a channel thread.';

CREATE TABLE public.note_draft (
    id character varying(32) NOT NULL,
    "replyId" character varying(32),
    "renoteId" character varying(32),
    text text,
    cw character varying(512),
    "userId" character varying(32) NOT NULL,
    "localOnly" boolean DEFAULT false NOT NULL,
    "reactionAcceptance" character varying(64),
    visibility public.note_draft_visibility_enum NOT NULL,
    "fileIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "visibleUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    hashtag character varying(128),
    "channelId" character varying(32),
    "hasPoll" boolean DEFAULT false NOT NULL,
    "pollChoices" character varying(256)[] DEFAULT '{}'::character varying[] NOT NULL,
    "pollMultiple" boolean NOT NULL,
    "pollExpiresAt" timestamp with time zone,
    "pollExpiredAfter" bigint,
    "scheduledAt" timestamp with time zone,
    "isActuallyScheduled" boolean DEFAULT false NOT NULL
);

COMMENT ON COLUMN public.note_draft."replyId" IS 'The ID of reply target.';

COMMENT ON COLUMN public.note_draft."renoteId" IS 'The ID of renote target.';

COMMENT ON COLUMN public.note_draft."userId" IS 'The ID of author.';

COMMENT ON COLUMN public.note_draft."channelId" IS 'The ID of source channel.';

CREATE TABLE public.note_edit (
    id character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    text text,
    cw character varying(512),
    "fileIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL
);

CREATE TABLE public.note_favorite (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL
);

CREATE TABLE public.note_federation_event (
    id bigint NOT NULL,
    "noteId" character varying(32) NOT NULL,
    payload jsonb NOT NULL,
    "leaseToken" character varying(32),
    "leaseUntil" timestamp with time zone
);

CREATE SEQUENCE public.note_federation_event_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.note_federation_event_id_seq OWNED BY public.note_federation_event.id;

CREATE TABLE public.note_reaction (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    reaction character varying(260) NOT NULL
);

CREATE TABLE public.note_thread_muting (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "threadId" character varying(256) NOT NULL
);

CREATE TABLE public.notification_read_state (
    "userId" character varying(32) NOT NULL,
    "notificationId" character varying(32) NOT NULL
);

COMMENT ON TABLE public.notification_read_state IS 'The notification every account read last.';

CREATE TABLE public.notification_timeline (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    data jsonb NOT NULL
);

COMMENT ON TABLE public.notification_timeline IS 'The notifications of the accounts of the instance.';

CREATE TABLE public.oauth_state (
    id character varying(64) NOT NULL,
    provider character varying(16) NOT NULL,
    "userId" character varying(32),
    binding boolean DEFAULT false NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL,
    "codeVerifier" character varying(128) DEFAULT ''::character varying NOT NULL
);

CREATE TABLE public.page (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    title character varying(256) NOT NULL,
    name character varying(256) NOT NULL,
    summary character varying(256),
    "alignCenter" boolean NOT NULL,
    font character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "eyeCatchingImageId" character varying(32),
    content jsonb DEFAULT '[]'::jsonb NOT NULL,
    variables jsonb DEFAULT '[]'::jsonb NOT NULL,
    visibility public.page_visibility_enum NOT NULL,
    "visibleUserIds" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "likedCount" integer DEFAULT 0 NOT NULL,
    "hideTitleWhenPinned" boolean DEFAULT false NOT NULL,
    script character varying(16384) DEFAULT ''::character varying NOT NULL
);

COMMENT ON COLUMN public.page."updatedAt" IS 'The updated date of the Page.';

COMMENT ON COLUMN public.page."userId" IS 'The ID of author.';

CREATE TABLE public.page_like (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "pageId" character varying(32) NOT NULL
);

CREATE TABLE public.password_reset_request (
    id character varying(32) NOT NULL,
    token character varying(256) NOT NULL,
    "userId" character varying(32) NOT NULL
);

CREATE SEQUENCE public.perfcache_note_revision_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

CREATE SEQUENCE public.perfcache_relation_revision_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

CREATE TABLE public.poll (
    "noteId" character varying(32) NOT NULL,
    "expiresAt" timestamp with time zone,
    multiple boolean NOT NULL,
    choices character varying(256)[] DEFAULT '{}'::character varying[] NOT NULL,
    votes integer[] NOT NULL,
    "noteVisibility" public.poll_notevisibility_enum NOT NULL,
    "userId" character varying(32) NOT NULL,
    "channelId" character varying(32),
    "userHost" character varying(128)
);

COMMENT ON COLUMN public.poll."noteVisibility" IS '[Denormalized]';

COMMENT ON COLUMN public.poll."userId" IS '[Denormalized]';

COMMENT ON COLUMN public.poll."channelId" IS '[Denormalized]';

COMMENT ON COLUMN public.poll."userHost" IS '[Denormalized]';

CREATE TABLE public.poll_vote (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL,
    choice integer NOT NULL
);

CREATE TABLE public.promo_note (
    "noteId" character varying(32) NOT NULL,
    "expiresAt" timestamp with time zone NOT NULL,
    "userId" character varying(32) NOT NULL
);

COMMENT ON COLUMN public.promo_note."userId" IS '[Denormalized]';

CREATE TABLE public.promo_read (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL
);

CREATE TABLE public.reaction_outbox (
    id character varying(32) NOT NULL,
    note_id character varying(32) NOT NULL,
    user_id character varying(32) NOT NULL,
    reaction text NOT NULL,
    delta integer NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    available_at timestamp with time zone DEFAULT now() NOT NULL,
    claimed_until timestamp with time zone,
    applied_at timestamp with time zone,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT reaction_outbox_attempts_check CHECK ((attempts >= 0)),
    CONSTRAINT reaction_outbox_delta_check CHECK (((delta = 1) OR (delta = '-1'::integer)))
);

CREATE TABLE public.registration_ticket (
    id character varying(32) NOT NULL,
    code character varying(64) NOT NULL,
    "expiresAt" timestamp with time zone,
    "usedAt" timestamp with time zone,
    "pendingUserId" character varying(32),
    "createdById" character varying(32),
    "usedById" character varying(32)
);

CREATE TABLE public.registry_item (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    "userId" character varying(32) NOT NULL,
    key character varying(1024) NOT NULL,
    scope character varying(1024)[] DEFAULT '{}'::character varying[] NOT NULL,
    domain character varying(512),
    value jsonb DEFAULT '{}'::jsonb
);

COMMENT ON COLUMN public.registry_item."updatedAt" IS 'The updated date of the RegistryItem.';

COMMENT ON COLUMN public.registry_item."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.registry_item.key IS 'The key of the RegistryItem.';

COMMENT ON COLUMN public.registry_item.value IS 'The value of the RegistryItem.';

CREATE TABLE public.relay (
    id character varying(32) NOT NULL,
    inbox character varying(512) NOT NULL,
    status public.relay_status_enum NOT NULL
);

CREATE TABLE public.renote_muting (
    id character varying(32) NOT NULL,
    "muteeId" character varying(32) NOT NULL,
    "muterId" character varying(32) NOT NULL
);

COMMENT ON COLUMN public.renote_muting."muteeId" IS 'The mutee user ID.';

COMMENT ON COLUMN public.renote_muting."muterId" IS 'The muter user ID.';

CREATE TABLE public.retention_aggregation (
    id character varying(32) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    "userIds" character varying(32)[] NOT NULL,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    "usersCount" integer NOT NULL,
    "dateKey" character varying(512) NOT NULL
);

COMMENT ON COLUMN public.retention_aggregation."createdAt" IS 'The created date of the Note.';

CREATE TABLE public.reversi_game (
    id character varying(32) NOT NULL,
    "startedAt" timestamp with time zone,
    "user1Id" character varying(32) NOT NULL,
    "user2Id" character varying(32) NOT NULL,
    "user1Ready" boolean DEFAULT false CONSTRAINT "reversi_game_user1Accepted_not_null" NOT NULL,
    "user2Ready" boolean DEFAULT false CONSTRAINT "reversi_game_user2Accepted_not_null" NOT NULL,
    black integer,
    "isStarted" boolean DEFAULT false NOT NULL,
    "isEnded" boolean DEFAULT false NOT NULL,
    "winnerId" character varying(32),
    "surrenderedUserId" character varying(32),
    logs jsonb DEFAULT '[]'::jsonb NOT NULL,
    map character varying(64)[] NOT NULL,
    bw character varying(32) NOT NULL,
    "isLlotheo" boolean DEFAULT false NOT NULL,
    "canPutEverywhere" boolean DEFAULT false NOT NULL,
    "loopedBoard" boolean DEFAULT false NOT NULL,
    form1 jsonb,
    form2 jsonb,
    crc32 character varying(32),
    "timeoutUserId" character varying(32),
    "endedAt" timestamp with time zone,
    "timeLimitForEachTurn" smallint DEFAULT '90'::smallint NOT NULL,
    "noIrregularRules" boolean DEFAULT false NOT NULL
);

COMMENT ON COLUMN public.reversi_game."startedAt" IS 'The started date of the ReversiGame.';

COMMENT ON COLUMN public.reversi_game."endedAt" IS 'The ended date of the ReversiGame.';

CREATE TABLE public.reversi_matching (
    id character varying(32) NOT NULL,
    "parentId" character varying(32) NOT NULL,
    "childId" character varying(32) NOT NULL
);

CREATE TABLE public.role (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    name character varying(256) NOT NULL,
    description character varying(1024) NOT NULL,
    "isPublic" boolean DEFAULT false NOT NULL,
    "isModerator" boolean DEFAULT false NOT NULL,
    "isAdministrator" boolean DEFAULT false NOT NULL,
    policies jsonb DEFAULT '{}'::jsonb CONSTRAINT role_options_not_null NOT NULL,
    color character varying(256),
    "canEditMembersByModerator" boolean DEFAULT false NOT NULL,
    "lastUsedAt" timestamp with time zone NOT NULL,
    target public.role_target_enum DEFAULT 'manual'::public.role_target_enum NOT NULL,
    "condFormula" jsonb DEFAULT '{}'::jsonb NOT NULL,
    "iconUrl" character varying(512),
    "asBadge" boolean DEFAULT false NOT NULL,
    "displayOrder" integer DEFAULT 0 NOT NULL,
    "isExplorable" boolean DEFAULT false NOT NULL,
    "preserveAssignmentOnMoveAccount" boolean DEFAULT false NOT NULL
);

COMMENT ON COLUMN public.role."updatedAt" IS 'The updated date of the Role.';

COMMENT ON COLUMN public.role."lastUsedAt" IS 'The last used date of the Role.';

CREATE TABLE public.role_assignment (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "roleId" character varying(32) NOT NULL,
    "expiresAt" timestamp with time zone
);

COMMENT ON COLUMN public.role_assignment."userId" IS 'The user ID.';

COMMENT ON COLUMN public.role_assignment."roleId" IS 'The role ID.';

CREATE TABLE public.signin (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    ip character varying(128) NOT NULL,
    headers jsonb NOT NULL,
    success boolean NOT NULL
);

CREATE TABLE public.sw_subscription (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    endpoint character varying(512) NOT NULL,
    auth character varying(256) NOT NULL,
    publickey character varying(128) NOT NULL,
    "sendReadMessage" boolean DEFAULT false NOT NULL,
    "accessTokenId" character varying(32)
);

CREATE TABLE public.system_account (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    type character varying(256) NOT NULL
);

CREATE TABLE public.system_webhook (
    id character varying(32) NOT NULL,
    "isActive" boolean DEFAULT true NOT NULL,
    "updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
    "latestSentAt" timestamp with time zone,
    "latestStatus" integer,
    name character varying(255) NOT NULL,
    "on" character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    url character varying(1024) NOT NULL,
    secret character varying(1024) NOT NULL
);

CREATE TABLE public.used_username (
    username character varying(128) NOT NULL,
    "createdAt" timestamp with time zone NOT NULL
);

CREATE TABLE public."user" (
    id character varying(32) NOT NULL,
    "updatedAt" timestamp with time zone,
    username character varying(128) NOT NULL,
    "usernameLower" character varying(128) NOT NULL,
    name character varying(128),
    "followersCount" integer DEFAULT 0 NOT NULL,
    "followingCount" integer DEFAULT 0 NOT NULL,
    "notesCount" integer DEFAULT 0 NOT NULL,
    "avatarId" character varying(32),
    "bannerId" character varying(32),
    tags character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    "isSuspended" boolean DEFAULT false NOT NULL,
    "isLocked" boolean DEFAULT false NOT NULL,
    "isBot" boolean DEFAULT false NOT NULL,
    "isCat" boolean DEFAULT false NOT NULL,
    emojis character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    token character(16),
    "isExplorable" boolean DEFAULT true NOT NULL,
    "lastActiveDate" timestamp with time zone,
    "hideOnlineStatus" boolean DEFAULT false NOT NULL,
    "isDeleted" boolean DEFAULT false NOT NULL,
    "avatarUrl" character varying(1024),
    "bannerUrl" character varying(512),
    "avatarBlurhash" character varying(128),
    "bannerBlurhash" character varying(128),
    "movedToUri" character varying(512),
    "alsoKnownAs" text,
    "movedAt" timestamp with time zone,
    "isHibernated" boolean DEFAULT false NOT NULL,
    "avatarDecorations" jsonb DEFAULT '[]'::jsonb NOT NULL,
    score integer DEFAULT 0 NOT NULL,
    "requireSigninToViewContents" boolean DEFAULT false NOT NULL,
    "makeNotesFollowersOnlyBefore" integer,
    "makeNotesHiddenBefore" integer,
    "lastFetchedAt" timestamp with time zone,
    host character varying(128),
    inbox character varying(512),
    "sharedInbox" character varying(512),
    featured character varying(512),
    uri character varying(512),
    "followersUri" character varying(512),
    "chatScope" character varying(128) DEFAULT 'mutual'::character varying NOT NULL
);

COMMENT ON COLUMN public."user"."updatedAt" IS 'The updated date of the User.';

COMMENT ON COLUMN public."user".username IS 'The username of the User.';

COMMENT ON COLUMN public."user"."usernameLower" IS 'The username (lowercased) of the User.';

COMMENT ON COLUMN public."user".name IS 'The name of the User.';

COMMENT ON COLUMN public."user"."followersCount" IS 'The count of followers.';

COMMENT ON COLUMN public."user"."followingCount" IS 'The count of following.';

COMMENT ON COLUMN public."user"."notesCount" IS 'The count of notes.';

COMMENT ON COLUMN public."user"."avatarId" IS 'The ID of avatar DriveFile.';

COMMENT ON COLUMN public."user"."bannerId" IS 'The ID of banner DriveFile.';

COMMENT ON COLUMN public."user"."isSuspended" IS 'Whether the User is suspended.';

COMMENT ON COLUMN public."user"."isLocked" IS 'Whether the User is locked.';

COMMENT ON COLUMN public."user"."isBot" IS 'Whether the User is a bot.';

COMMENT ON COLUMN public."user"."isCat" IS 'Whether the User is a cat.';

COMMENT ON COLUMN public."user".token IS 'The native access token of the User. It will be null if the origin of the user is local.';

COMMENT ON COLUMN public."user"."isExplorable" IS 'Whether the User is explorable.';

COMMENT ON COLUMN public."user"."isDeleted" IS 'Whether the User is deleted.';

COMMENT ON COLUMN public."user"."movedToUri" IS 'The URI of the new account of the User';

COMMENT ON COLUMN public."user"."alsoKnownAs" IS 'URIs the user is known as too';

COMMENT ON COLUMN public."user"."movedAt" IS 'When the user moved to another account';

COMMENT ON COLUMN public."user".host IS 'The host of the User. It will be null if the origin of the user is local.';

COMMENT ON COLUMN public."user".inbox IS 'The inbox URL of the User. It will be null if the origin of the user is local.';

COMMENT ON COLUMN public."user"."sharedInbox" IS 'The sharedInbox URL of the User. It will be null if the origin of the user is local.';

COMMENT ON COLUMN public."user".featured IS 'The featured URL of the User. It will be null if the origin of the user is local.';

COMMENT ON COLUMN public."user".uri IS 'The URI of the User. It will be null if the origin of the user is local.';

COMMENT ON COLUMN public."user"."followersUri" IS 'The URI of the user Follower Collection. It will be null if the origin of the user is local.';

CREATE TABLE public.user_ip (
    id integer NOT NULL,
    "createdAt" timestamp with time zone NOT NULL,
    "userId" character varying(32) NOT NULL,
    ip character varying(128) NOT NULL
);

CREATE SEQUENCE public.user_ip_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.user_ip_id_seq OWNED BY public.user_ip.id;

CREATE TABLE public.user_keypair (
    "userId" character varying(32) NOT NULL,
    "publicKey" character varying(4096) NOT NULL,
    "privateKey" character varying(4096) NOT NULL
);

CREATE TABLE public.user_list (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "isPublic" boolean DEFAULT false NOT NULL
);

COMMENT ON COLUMN public.user_list."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.user_list.name IS 'The name of the UserList.';

CREATE TABLE public.user_list_favorite (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "userListId" character varying(32) NOT NULL
);

CREATE TABLE public.user_list_membership (
    id character varying(32) CONSTRAINT user_list_joining_id_not_null NOT NULL,
    "userId" character varying(32) CONSTRAINT "user_list_joining_userId_not_null" NOT NULL,
    "userListId" character varying(32) CONSTRAINT "user_list_joining_userListId_not_null" NOT NULL,
    "withReplies" boolean DEFAULT false CONSTRAINT "user_list_joining_withReplies_not_null" NOT NULL,
    "userListUserId" character varying(32) NOT NULL
);

COMMENT ON COLUMN public.user_list_membership."userId" IS 'The user ID.';

COMMENT ON COLUMN public.user_list_membership."userListId" IS 'The list ID.';

CREATE TABLE public.user_memo (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "targetUserId" character varying(32) NOT NULL,
    memo character varying(2048) NOT NULL
);

COMMENT ON COLUMN public.user_memo."userId" IS 'The ID of author.';

COMMENT ON COLUMN public.user_memo."targetUserId" IS 'The ID of target user.';

COMMENT ON COLUMN public.user_memo.memo IS 'Memo.';

CREATE TABLE public.user_note_pining (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    "noteId" character varying(32) NOT NULL
);

CREATE TABLE public.user_oauth (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    provider character varying(16) NOT NULL,
    "providerUserId" character varying(191) NOT NULL,
    "providerUsername" character varying(191),
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.user_pending (
    id character varying(32) NOT NULL,
    code character varying(128) NOT NULL,
    username character varying(128) NOT NULL,
    email character varying(128) NOT NULL,
    password character varying(128) NOT NULL
);

CREATE TABLE public.user_pending_approval (
    id character varying(32) NOT NULL,
    username character varying(128) NOT NULL,
    email character varying(128),
    password character varying(128) NOT NULL,
    reason character varying(2048)
);

CREATE TABLE public.user_profile (
    "userId" character varying(32) NOT NULL,
    location character varying(128),
    birthday character(10),
    description character varying(2048),
    fields jsonb DEFAULT '[]'::jsonb NOT NULL,
    email character varying(128),
    "emailVerifyCode" character varying(128),
    "emailVerified" boolean DEFAULT false NOT NULL,
    "twoFactorTempSecret" character varying(128),
    "twoFactorSecret" character varying(128),
    "twoFactorEnabled" boolean DEFAULT false NOT NULL,
    password character varying(128),
    "clientData" jsonb DEFAULT '{}'::jsonb NOT NULL,
    "autoAcceptFollowed" boolean DEFAULT false NOT NULL,
    "alwaysMarkNsfw" boolean DEFAULT false NOT NULL,
    "carefulBot" boolean DEFAULT false NOT NULL,
    "securityKeysAvailable" boolean DEFAULT false NOT NULL,
    "usePasswordLessLogin" boolean DEFAULT false NOT NULL,
    room jsonb DEFAULT '{}'::jsonb NOT NULL,
    "injectFeaturedNote" boolean DEFAULT true NOT NULL,
    "enableWordMute" boolean DEFAULT false NOT NULL,
    "mutedWords" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "noCrawle" boolean DEFAULT false NOT NULL,
    "receiveAnnouncementEmail" boolean DEFAULT true NOT NULL,
    "emailNotificationTypes" jsonb DEFAULT '["follow", "receiveFollowRequest"]'::jsonb NOT NULL,
    lang character varying(32),
    "publicReactions" boolean DEFAULT true NOT NULL,
    "autoSensitive" boolean DEFAULT false NOT NULL,
    "moderationNote" character varying(8192) DEFAULT ''::character varying NOT NULL,
    achievements jsonb DEFAULT '[]'::jsonb NOT NULL,
    "loggedInDates" character varying(32)[] DEFAULT '{}'::character varying[] NOT NULL,
    "preventAiLearning" boolean DEFAULT true CONSTRAINT "user_profile_preventAiLarning_not_null" NOT NULL,
    "twoFactorBackupSecret" character varying[],
    "verifiedLinks" character varying[] DEFAULT '{}'::character varying[] NOT NULL,
    "notificationRecieveConfig" jsonb DEFAULT '{}'::jsonb NOT NULL,
    "hardMutedWords" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "hardMutedEmojis" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "followingVisibility" public.user_profile_followingvisibility_enum DEFAULT 'public'::public.user_profile_followingvisibility_enum NOT NULL,
    "followersVisibility" public.user_profile_followersvisibility_enum DEFAULT 'public'::public.user_profile_followersvisibility_enum NOT NULL,
    "followedMessage" character varying(256),
    "followApprovalLocalSeconds" integer,
    "followApprovalRemoteSeconds" integer,
    url character varying(512),
    "userHost" character varying(128),
    "mutedInstances" jsonb DEFAULT '[]'::jsonb NOT NULL,
    "pinnedPageId" character varying(32)
);

COMMENT ON COLUMN public.user_profile.location IS 'The location of the User.';

COMMENT ON COLUMN public.user_profile.birthday IS 'The birthday (YYYY-MM-DD) of the User.';

COMMENT ON COLUMN public.user_profile.description IS 'The description (bio) of the User.';

COMMENT ON COLUMN public.user_profile.email IS 'The email address of the User.';

COMMENT ON COLUMN public.user_profile.password IS 'The password hash of the User. It will be null if the origin of the user is remote.';

COMMENT ON COLUMN public.user_profile."clientData" IS 'The client-specific data of the User.';

COMMENT ON COLUMN public.user_profile.room IS 'The room data of the User.';

COMMENT ON COLUMN public.user_profile."noCrawle" IS 'Whether reject index by crawler.';

COMMENT ON COLUMN public.user_profile.url IS 'Remote URL of the user.';

COMMENT ON COLUMN public.user_profile."userHost" IS '[Denormalized]';

COMMENT ON COLUMN public.user_profile."mutedInstances" IS 'List of instances muted by the user.';

CREATE TABLE public.user_publickey (
    "userId" character varying(32) NOT NULL,
    "keyId" character varying(256) NOT NULL,
    "keyPem" character varying(4096) NOT NULL
);

CREATE TABLE public.user_security_key (
    id character varying NOT NULL,
    "userId" character varying(32) NOT NULL,
    "publicKey" character varying NOT NULL,
    "lastUsed" timestamp with time zone DEFAULT now() NOT NULL,
    name character varying(30) NOT NULL,
    counter bigint DEFAULT '0'::bigint NOT NULL,
    "credentialDeviceType" character varying(32),
    "credentialBackedUp" boolean,
    transports character varying(32)[]
);

COMMENT ON COLUMN public.user_security_key.id IS 'Variable-length id given to navigator.credentials.get()';

COMMENT ON COLUMN public.user_security_key."publicKey" IS 'The public key of the UserSecurityKey, hex-encoded.';

COMMENT ON COLUMN public.user_security_key."lastUsed" IS 'Timestamp of the last time the UserSecurityKey was used.';

COMMENT ON COLUMN public.user_security_key.name IS 'User-defined name for this key';

COMMENT ON COLUMN public.user_security_key.counter IS 'The number of times the UserSecurityKey was validated.';

COMMENT ON COLUMN public.user_security_key."credentialDeviceType" IS 'The type of Backup Eligibility in authenticator data';

COMMENT ON COLUMN public.user_security_key."credentialBackedUp" IS 'Whether or not the credential has been backed up';

COMMENT ON COLUMN public.user_security_key.transports IS 'The type of the credential returned by the browser';

CREATE TABLE public.user_status (
    "userId" character varying(32) NOT NULL,
    emoji character varying(32),
    text character varying(64),
    "expiresAt" timestamp with time zone,
    presence character varying(16) DEFAULT 'online'::character varying NOT NULL,
    "updatedAt" timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.webhook (
    id character varying(32) NOT NULL,
    "userId" character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "on" character varying(128)[] DEFAULT '{}'::character varying[] NOT NULL,
    url character varying(1024) NOT NULL,
    secret character varying(1024) NOT NULL,
    active boolean DEFAULT true NOT NULL,
    "latestSentAt" timestamp with time zone,
    "latestStatus" integer
);

COMMENT ON COLUMN public.webhook."userId" IS 'The owner ID.';

COMMENT ON COLUMN public.webhook.name IS 'The name of the Antenna.';

ALTER TABLE ONLY public.__chart__active_users ALTER COLUMN id SET DEFAULT nextval('public.__chart__active_users_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__ap_request ALTER COLUMN id SET DEFAULT nextval('public.__chart__ap_request_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__drive ALTER COLUMN id SET DEFAULT nextval('public.__chart__drive_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__federation ALTER COLUMN id SET DEFAULT nextval('public.__chart__federation_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__hashtag ALTER COLUMN id SET DEFAULT nextval('public.__chart__hashtag_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__instance ALTER COLUMN id SET DEFAULT nextval('public.__chart__instance_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__network ALTER COLUMN id SET DEFAULT nextval('public.__chart__network_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__notes ALTER COLUMN id SET DEFAULT nextval('public.__chart__notes_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__per_user_drive ALTER COLUMN id SET DEFAULT nextval('public.__chart__per_user_drive_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__per_user_following ALTER COLUMN id SET DEFAULT nextval('public.__chart__per_user_following_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__per_user_notes ALTER COLUMN id SET DEFAULT nextval('public.__chart__per_user_notes_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__per_user_pv ALTER COLUMN id SET DEFAULT nextval('public.__chart__per_user_pv_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__per_user_reaction ALTER COLUMN id SET DEFAULT nextval('public.__chart__per_user_reaction_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__test ALTER COLUMN id SET DEFAULT nextval('public.__chart__test_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__test_grouped ALTER COLUMN id SET DEFAULT nextval('public.__chart__test_grouped_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__test_unique ALTER COLUMN id SET DEFAULT nextval('public.__chart__test_unique_id_seq'::regclass);

ALTER TABLE ONLY public.__chart__users ALTER COLUMN id SET DEFAULT nextval('public.__chart__users_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__active_users ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__active_users_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__ap_request ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__ap_request_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__drive ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__drive_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__federation ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__federation_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__hashtag ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__hashtag_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__instance ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__instance_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__network ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__network_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__notes ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__notes_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__per_user_drive ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__per_user_drive_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__per_user_following ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__per_user_following_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__per_user_notes ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__per_user_notes_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__per_user_pv ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__per_user_pv_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__per_user_reaction ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__per_user_reaction_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__users ALTER COLUMN id SET DEFAULT nextval('public.__chart_day__users_id_seq'::regclass);

ALTER TABLE ONLY public.note_federation_event ALTER COLUMN id SET DEFAULT nextval('public.note_federation_event_id_seq'::regclass);

ALTER TABLE ONLY public.user_ip ALTER COLUMN id SET DEFAULT nextval('public.user_ip_id_seq'::regclass);

ALTER TABLE ONLY public.__chart_day__per_user_pv
    ADD CONSTRAINT "PK_0085d7542f6772e99b9dcfb0a9c" PRIMARY KEY (id);

ALTER TABLE ONLY public.ad
    ADD CONSTRAINT "PK_0193d5ef09746e88e9ea92c634d" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__notes
    ADD CONSTRAINT "PK_0aec823fa85c7f901bdb3863b14" PRIMARY KEY (id);

ALTER TABLE ONLY public.flash
    ADD CONSTRAINT "PK_0c01a2c1c5f2266942dd1b3fdbc" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_publickey
    ADD CONSTRAINT "PK_10c146e4b39b443ede016f6736d" PRIMARY KEY ("userId");

ALTER TABLE ONLY public.user_list_membership
    ADD CONSTRAINT "PK_11abb3768da1c5f8de101c9df45" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__instance
    ADD CONSTRAINT "PK_1267c67c7c2d47b4903975f2c00" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__hashtag
    ADD CONSTRAINT "PK_13d5a3b089344e5557f8e0980b4" PRIMARY KEY (id);

ALTER TABLE ONLY public.auth_session
    ADD CONSTRAINT "PK_19354ed146424a728c1112a8cbf" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__per_user_drive
    ADD CONSTRAINT "PK_1ae135254c137011645da7f4045" PRIMARY KEY (id);

ALTER TABLE ONLY public.clip_favorite
    ADD CONSTRAINT "PK_1b539f43906f05ebcabe752a977" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__notes
    ADD CONSTRAINT "PK_1fa4139e1f338272b758d05e090" PRIMARY KEY (id);

ALTER TABLE ONLY public.retention_aggregation
    ADD CONSTRAINT "PK_22aad3e8640b15fb3b90ee02d18" PRIMARY KEY (id);

ALTER TABLE ONLY public.chat_room_membership
    ADD CONSTRAINT "PK_2bd59c741e571b283c048beb69a" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_ip
    ADD CONSTRAINT "PK_2c44ddfbf7c0464d028dcef325e" PRIMARY KEY (id);

ALTER TABLE ONLY public.muting
    ADD CONSTRAINT "PK_2e92d06c8b5c602eeb27ca9ba48" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__active_users
    ADD CONSTRAINT "PK_317237a9f733b970604a11e314f" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__per_user_notes
    ADD CONSTRAINT "PK_334acf6e915af2f29edc11b8e50" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__per_user_pv
    ADD CONSTRAINT "PK_3c938a24f0203b5bd13fab51059" PRIMARY KEY (id);

ALTER TABLE ONLY public.chat_message
    ADD CONSTRAINT "PK_3cc0d85193aade457d3077dd06b" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_security_key
    ADD CONSTRAINT "PK_3e508571121ab39c5f85d10c166" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__test_unique
    ADD CONSTRAINT "PK_409bac9c97cc612d8500012319d" PRIMARY KEY (id);

ALTER TABLE ONLY public.drive_file
    ADD CONSTRAINT "PK_43ddaaaf18c9e68029b7cbb032e" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__instance
    ADD CONSTRAINT "PK_479a8ff9d959274981087043023" PRIMARY KEY (id);

ALTER TABLE ONLY public.announcement_read
    ADD CONSTRAINT "PK_4b90ad1f42681d97b2683890c5e" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__users
    ADD CONSTRAINT "PK_4dfcf2c78d03524b9eb2c99d328" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_profile
    ADD CONSTRAINT "PK_51cb79b5555effaf7d69ba1cff9" PRIMARY KEY ("userId");

ALTER TABLE ONLY public.follow_request
    ADD CONSTRAINT "PK_53a9aa3725f7a3deb150b39dbfc" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__ap_request
    ADD CONSTRAINT "PK_56a25cd447c7ee08876b3baf8d8" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__per_user_notes
    ADD CONSTRAINT "PK_58bab6b6d3ad9310cbc7460fd28" PRIMARY KEY (id);

ALTER TABLE ONLY public.channel
    ADD CONSTRAINT "PK_590f33ee6ee7d76437acf362e39" PRIMARY KEY (id);

ALTER TABLE ONLY public.channel_favorite
    ADD CONSTRAINT "PK_59bddfd54d48689a298d41af00c" PRIMARY KEY (id);

ALTER TABLE ONLY public.promo_read
    ADD CONSTRAINT "PK_61917c1541002422b703318b7c9" PRIMARY KEY (id);

ALTER TABLE ONLY public.registry_item
    ADD CONSTRAINT "PK_64b3f7e6008b4d89b826cd3af95" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__per_user_following
    ADD CONSTRAINT "PK_68ce6b67da57166da66fc8fb27e" PRIMARY KEY (id);

ALTER TABLE ONLY public.page
    ADD CONSTRAINT "PK_742f4117e065c5b6ad21b37ba1f" PRIMARY KEY (id);

ALTER TABLE ONLY public.note_reaction
    ADD CONSTRAINT "PK_767ec729b108799b587a3fcc9cf" PRIMARY KEY (id);

ALTER TABLE ONLY public.reversi_game
    ADD CONSTRAINT "PK_76b30eeba71b1193ad7c5311c3f" PRIMARY KEY (id);

ALTER TABLE ONLY public.relay
    ADD CONSTRAINT "PK_78ebc9cfddf4292633b7ba57aee" PRIMARY KEY (id);

ALTER TABLE ONLY public.used_username
    ADD CONSTRAINT "PK_78fd79d2d24c6ac2f4cc9a31a5d" PRIMARY KEY (username);

ALTER TABLE ONLY public.drive_folder
    ADD CONSTRAINT "PK_7a0c089191f5ebdc214e0af808a" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__federation
    ADD CONSTRAINT "PK_7ca721c769f31698e0e1331e8e6" PRIMARY KEY (id);

ALTER TABLE ONLY public.role_assignment
    ADD CONSTRAINT "PK_7e79671a8a5db18936173148cb4" PRIMARY KEY (id);

ALTER TABLE ONLY public.page_like
    ADD CONSTRAINT "PK_813f034843af992d3ae0f43c64c" PRIMARY KEY (id);

ALTER TABLE ONLY public.gallery_like
    ADD CONSTRAINT "PK_853ab02be39b8de45cd720cc15f" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__per_user_following
    ADD CONSTRAINT "PK_85bb1b540363a29c2fec83bd907" PRIMARY KEY (id);

ALTER TABLE ONLY public.abuse_user_report
    ADD CONSTRAINT "PK_87873f5f5cc5c321a1306b2d18c" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_list
    ADD CONSTRAINT "PK_87bab75775fd9b1ff822b656402" PRIMARY KEY (id);

ALTER TABLE ONLY public.reversi_matching
    ADD CONSTRAINT "PK_880bd0afbab232f21c8b9d146cf" PRIMARY KEY (id);

ALTER TABLE ONLY public.chat_room
    ADD CONSTRAINT "PK_8aa3a52cf74c96469f0ef9fbe3e" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__per_user_reaction
    ADD CONSTRAINT "PK_8af24e2d51ff781a354fe595eda" PRIMARY KEY (id);

ALTER TABLE ONLY public.channel_following
    ADD CONSTRAINT "PK_8b104be7f7415113f2a02cd5bdd" PRIMARY KEY (id);

ALTER TABLE ONLY public.gallery_post
    ADD CONSTRAINT "PK_8e90d7b6015f2c4518881b14753" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__ap_request
    ADD CONSTRAINT "PK_9318b49daee320194e23f712e69" PRIMARY KEY (id);

ALTER TABLE ONLY public.app
    ADD CONSTRAINT "PK_9478629fc093d229df09e560aea" PRIMARY KEY (id);

ALTER TABLE ONLY public.note
    ADD CONSTRAINT "PK_96d0c172a4fba276b1bbed43058" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__per_user_reaction
    ADD CONSTRAINT "PK_984f54dae441e65b633e8d27a7f" PRIMARY KEY (id);

ALTER TABLE ONLY public.chat_room_invitation
    ADD CONSTRAINT "PK_9d489521a312dd28225672de2dc" PRIMARY KEY (id);

ALTER TABLE ONLY public.signin
    ADD CONSTRAINT "PK_9e96ddc025712616fc492b3b588" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_note_pining
    ADD CONSTRAINT "PK_a6a2dad4ae000abce2ea9d9b103" PRIMARY KEY (id);

ALTER TABLE ONLY public.bubble_game_record
    ADD CONSTRAINT "PK_a75395fe404b392e2893b50d7ea" PRIMARY KEY (id);

ALTER TABLE ONLY public.abuse_report_notification_recipient
    ADD CONSTRAINT "PK_abuse_report_notification_recipient_id" PRIMARY KEY (id);

ALTER TABLE ONLY public.channel_muting
    ADD CONSTRAINT "PK_aec842e98f332ebd8e12f85bad6" PRIMARY KEY (id);

ALTER TABLE ONLY public.note_favorite
    ADD CONSTRAINT "PK_af0da35a60b9fa4463a62082b36" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__active_users
    ADD CONSTRAINT "PK_b1790489b14f005ae8f404f5795" PRIMARY KEY (id);

ALTER TABLE ONLY public.role
    ADD CONSTRAINT "PK_b36bcfe02fc8de3c57a8b2391c2" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__federation
    ADD CONSTRAINT "PK_b39dcd31a0fe1a7757e348e85fd" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__test
    ADD CONSTRAINT "PK_b4bc31dffbd1b785276a3ecfc1e" PRIMARY KEY (id);

ALTER TABLE ONLY public.avatar_decoration
    ADD CONSTRAINT "PK_b6de9296f6097078e1dc53f7603" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__network
    ADD CONSTRAINT "PK_bc4290c2e27fad14ef0c1ca93f3" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_list_favorite
    ADD CONSTRAINT "PK_c0974b21e18502a4c8178e09fe6" PRIMARY KEY (id);

ALTER TABLE ONLY public.antenna
    ADD CONSTRAINT "PK_c170b99775e1dccca947c9f2d5f" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__hashtag
    ADD CONSTRAINT "PK_c32f1ea2b44a5d2f7881e37f8f9" PRIMARY KEY (id);

ALTER TABLE ONLY public.meta
    ADD CONSTRAINT "PK_c4c17a6c2bd7651338b60fc590b" PRIMARY KEY (id);

ALTER TABLE ONLY public.following
    ADD CONSTRAINT "PK_c76c6e044bdf76ecf8bfb82a645" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__network
    ADD CONSTRAINT "PK_cac499d6f471042dfed1e7e0132" PRIMARY KEY (id);

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT "PK_cace4a159ff9f2512dd42373760" PRIMARY KEY (id);

ALTER TABLE ONLY public.hashtag
    ADD CONSTRAINT "PK_cb36eb8af8412bfa978f1165d78" PRIMARY KEY (id);

ALTER TABLE ONLY public.channel_read
    ADD CONSTRAINT "PK_channel_read" PRIMARY KEY (id);

ALTER TABLE ONLY public.moderation_log
    ADD CONSTRAINT "PK_d0adca6ecfd068db83e4526cc26" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__per_user_drive
    ADD CONSTRAINT "PK_d0ef23d24d666e1a44a0cd3d208" PRIMARY KEY (id);

ALTER TABLE ONLY public.flash_like
    ADD CONSTRAINT "PK_d110109ee310588d63d6183b233" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_pending
    ADD CONSTRAINT "PK_d4c84e013c98ec02d19b8fbbafa" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__users
    ADD CONSTRAINT "PK_d7f7185abb9851f70c4726c54bd" PRIMARY KEY (id);

ALTER TABLE ONLY public.poll
    ADD CONSTRAINT "PK_da851e06d0dfe2ef397d8b1bf1b" PRIMARY KEY ("noteId");

ALTER TABLE ONLY public.emoji
    ADD CONSTRAINT "PK_df74ce05e24999ee01ea0bc50a3" PRIMARY KEY (id);

ALTER TABLE ONLY public.announcement
    ADD CONSTRAINT "PK_e0ef0550174fd1099a308fd18a0" PRIMARY KEY (id);

ALTER TABLE ONLY public.promo_note
    ADD CONSTRAINT "PK_e263909ca4fe5d57f8d4230dd5c" PRIMARY KEY ("noteId");

ALTER TABLE ONLY public.blocking
    ADD CONSTRAINT "PK_e5d9a541cc1965ee7e048ea09dd" PRIMARY KEY (id);

ALTER TABLE ONLY public.webhook
    ADD CONSTRAINT "PK_e6765510c2d078db49632b59020" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart_day__drive
    ADD CONSTRAINT "PK_e7ec0de057c77c40fc8d8b62151" PRIMARY KEY (id);

ALTER TABLE ONLY public.sw_subscription
    ADD CONSTRAINT "PK_e8f763631530051b95eb6279b91" PRIMARY KEY (id);

ALTER TABLE ONLY public.clip_note
    ADD CONSTRAINT "PK_e94cda2f40a99b57e032a1a738b" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_memo
    ADD CONSTRAINT "PK_e9aaa58f7d3699a84d79078f4d9" PRIMARY KEY (id);

ALTER TABLE ONLY public.instance
    ADD CONSTRAINT "PK_eaf60e4a0c399c9935413e06474" PRIMARY KEY (id);

ALTER TABLE ONLY public.note_thread_muting
    ADD CONSTRAINT "PK_ec5936d94d1a0369646d12a3a47" PRIMARY KEY (id);

ALTER TABLE ONLY public.system_account
    ADD CONSTRAINT "PK_edb56f4aaf9ddd50ee556da97ba" PRIMARY KEY (id);

ALTER TABLE ONLY public.clip
    ADD CONSTRAINT "PK_f0685dac8d4dd056d7255670b75" PRIMARY KEY (id);

ALTER TABLE ONLY public.registration_ticket
    ADD CONSTRAINT "PK_f11696b6fafcf3662d4292734f8" PRIMARY KEY (id);

ALTER TABLE ONLY public.access_token
    ADD CONSTRAINT "PK_f20f028607b2603deabd8182d12" PRIMARY KEY (id);

ALTER TABLE ONLY public.user_keypair
    ADD CONSTRAINT "PK_f4853eb41ab722fe05f81cedeb6" PRIMARY KEY ("userId");

ALTER TABLE ONLY public.__chart__test_grouped
    ADD CONSTRAINT "PK_f4a2b175d308695af30d4293272" PRIMARY KEY (id);

ALTER TABLE ONLY public.__chart__drive
    ADD CONSTRAINT "PK_f96bc548a765cd4b3b354221ce7" PRIMARY KEY (id);

ALTER TABLE ONLY public.chat_approval
    ADD CONSTRAINT "PK_fbbb95d60acf5c85388345b5f5d" PRIMARY KEY (id);

ALTER TABLE ONLY public.password_reset_request
    ADD CONSTRAINT "PK_fcf4b02eae1403a2edaf87fd074" PRIMARY KEY (id);

ALTER TABLE ONLY public.poll_vote
    ADD CONSTRAINT "PK_fd002d371201c472490ba89c6a0" PRIMARY KEY (id);

ALTER TABLE ONLY public.mastodon_filter
    ADD CONSTRAINT "PK_mastodon_filter" PRIMARY KEY (id);

ALTER TABLE ONLY public.notification_read_state
    ADD CONSTRAINT "PK_notification_read_state" PRIMARY KEY ("userId");

ALTER TABLE ONLY public.notification_timeline
    ADD CONSTRAINT "PK_notification_timeline" PRIMARY KEY (id);

ALTER TABLE ONLY public.renote_muting
    ADD CONSTRAINT "PK_renoteMuting_id" PRIMARY KEY (id);

ALTER TABLE ONLY public.system_webhook
    ADD CONSTRAINT "PK_system_webhook_id" PRIMARY KEY (id);

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT "REL_58f5c71eaab331645112cf8cfa" UNIQUE ("avatarId");

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT "REL_afc64b53f8db3707ceb34eb28e" UNIQUE ("bannerId");

ALTER TABLE ONLY public.__chart__active_users
    ADD CONSTRAINT "UQ_0ad37b7ef50f4ddc84363d7ccca" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__drive
    ADD CONSTRAINT "UQ_0b60ebb3aa0065f10b0616c1171" UNIQUE (date);

ALTER TABLE ONLY public.__chart__drive
    ADD CONSTRAINT "UQ_13565815f618a1ff53886c5b28a" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__notes
    ADD CONSTRAINT "UQ_1a527b423ad0858a1af5a056d43" UNIQUE (date);

ALTER TABLE ONLY public.__chart__per_user_reaction
    ADD CONSTRAINT "UQ_229a41ad465f9205f1f57032910" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__hashtag
    ADD CONSTRAINT "UQ_25a97c02003338124b2b75fdbc8" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__per_user_drive
    ADD CONSTRAINT "UQ_30bf67687f483ace115c5ca6429" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__federation
    ADD CONSTRAINT "UQ_36cb699c49580d4e6c2e6159f97" UNIQUE (date);

ALTER TABLE ONLY public.__chart__instance
    ADD CONSTRAINT "UQ_39ee857ab2f23493037c6b66311" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__notes
    ADD CONSTRAINT "UQ_42eb716a37d381cdf566192b2be" UNIQUE (date);

ALTER TABLE ONLY public.__chart__per_user_notes
    ADD CONSTRAINT "UQ_5048e9daccbbbc6d567bb142d34" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart_day__federation
    ADD CONSTRAINT "UQ_617a8fe225a6e701d89e02d2c74" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__per_user_drive
    ADD CONSTRAINT "UQ_62aa5047b5aec92524f24c701d7" UNIQUE (date, "group");

ALTER TABLE ONLY public.user_profile
    ADD CONSTRAINT "UQ_6dc44f1ceb65b1e72bacef2ca27" UNIQUE ("pinnedPageId");

ALTER TABLE ONLY public.__chart__users
    ADD CONSTRAINT "UQ_845254b3eaf708ae8a6cac30265" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__network
    ADD CONSTRAINT "UQ_8bfa548c2b31f9e07db113773ee" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__hashtag
    ADD CONSTRAINT "UQ_8f589cf056ff51f09d6096f6450" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__network
    ADD CONSTRAINT "UQ_a1efd3e0048a5f2793a47360dc6" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__ap_request
    ADD CONSTRAINT "UQ_a848f66d6cec11980a5dd595822" UNIQUE (date);

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT "UQ_a854e557b1b14814750c7c7b0c9" UNIQUE (token);

ALTER TABLE ONLY public.registration_ticket
    ADD CONSTRAINT "UQ_b6f93f2f30bdbb9a5ebdc7c7189" UNIQUE ("usedById");

ALTER TABLE ONLY public.__chart__per_user_following
    ADD CONSTRAINT "UQ_b77d4dd9562c3a899d9a286fcd7" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart_day__per_user_notes
    ADD CONSTRAINT "UQ_c5545d4b31cdc684034e33b81c3" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart_day__users
    ADD CONSTRAINT "UQ_cad6e07c20037f31cdba8a350c3" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__per_user_reaction
    ADD CONSTRAINT "UQ_d54b653660d808b118e36c184c0" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart_day__active_users
    ADD CONSTRAINT "UQ_d5954f3df5e5e3bdfc3c03f3906" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__per_user_following
    ADD CONSTRAINT "UQ_e4849a3231f38281280ea4c0eee" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__ap_request
    ADD CONSTRAINT "UQ_e56f4beac5746d44bc3e19c80d0" UNIQUE (date);

ALTER TABLE ONLY public.__chart_day__per_user_pv
    ADD CONSTRAINT "UQ_f221e45cfac5bea0ce0f3149fbb" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart__per_user_pv
    ADD CONSTRAINT "UQ_f2a56da57921ca8439f45c1d95f" UNIQUE (date, "group");

ALTER TABLE ONLY public.__chart_day__instance
    ADD CONSTRAINT "UQ_fea7c0278325a1a2492f2d6acbf" UNIQUE (date, "group");

ALTER TABLE ONLY public.arcade_game
    ADD CONSTRAINT arcade_game_pkey PRIMARY KEY ("userId", game);

ALTER TABLE ONLY public.drive_file_reference
    ADD CONSTRAINT drive_file_reference_pkey PRIMARY KEY (file_id, owner_kind, owner_id);

ALTER TABLE ONLY public.drive_storage
    ADD CONSTRAINT drive_storage_pkey PRIMARY KEY (file_id);

ALTER TABLE ONLY public.drive_upload_part
    ADD CONSTRAINT drive_upload_part_pkey PRIMARY KEY (session_id, part_number);

ALTER TABLE ONLY public.drive_upload_session
    ADD CONSTRAINT drive_upload_session_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.followed_tag
    ADD CONSTRAINT followed_tag_pkey PRIMARY KEY ("userId", name);

ALTER TABLE ONLY public.market_favorite
    ADD CONSTRAINT market_favorite_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.market_item
    ADD CONSTRAINT market_item_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.market_like
    ADD CONSTRAINT market_like_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.mastodon_report
    ADD CONSTRAINT mastodon_report_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.mcp_oauth_authorization
    ADD CONSTRAINT mcp_oauth_authorization_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.mcp_oauth_client
    ADD CONSTRAINT mcp_oauth_client_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.mcp_oauth_code
    ADD CONSTRAINT mcp_oauth_code_pkey PRIMARY KEY (code_hash);

ALTER TABLE ONLY public.mcp_oauth_token
    ADD CONSTRAINT mcp_oauth_token_pkey PRIMARY KEY (access_token_id);

ALTER TABLE ONLY public.note_draft
    ADD CONSTRAINT note_draft_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.note_edit
    ADD CONSTRAINT note_edit_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.note_federation_event
    ADD CONSTRAINT note_federation_event_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.oauth_state
    ADD CONSTRAINT oauth_state_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.reaction_outbox
    ADD CONSTRAINT reaction_outbox_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.user_oauth
    ADD CONSTRAINT user_oauth_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.user_pending_approval
    ADD CONSTRAINT user_pending_approval_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.user_status
    ADD CONSTRAINT user_status_pkey PRIMARY KEY ("userId");

CREATE INDEX "IDX_00ceffb0cdc238b3233294f08f" ON public.drive_folder USING btree ("parentId");

CREATE INDEX "IDX_016f613dc4feb807e03e3e7da9" ON public.user_list_favorite USING btree ("userId");

CREATE INDEX "IDX_021015e6683570ae9f6b0c62be" ON public.user_list_membership USING btree ("userId");

CREATE UNIQUE INDEX "IDX_044f2a7962b8ee5bbfaa02e8a3" ON public.chat_room_invitation USING btree ("userId", "roomId");

CREATE INDEX "IDX_04cc96756f89d0b7f9473e8cdf" ON public.abuse_user_report USING btree ("reporterId");

CREATE INDEX "IDX_05cca34b985d1b8edc1d1e28df" ON public.gallery_post USING btree (tags);

CREATE INDEX "IDX_0610ebcfcfb4a18441a9bcdab2" ON public.poll USING btree ("userId");

CREATE INDEX "IDX_0627125f1a8a42c9a1929edb55" ON public.blocking USING btree ("blockerId");

CREATE INDEX "IDX_084c2abb8948ef59a37dce6ac1" ON public.antenna USING btree ("lastUsedAt");

CREATE INDEX "IDX_094b86cd36bb805d1aa1e8cc9a" ON public.channel USING btree ("usersCount");

CREATE UNIQUE INDEX "IDX_0953deda7ce6e1448e935859e5" ON public.role_assignment USING btree ("userId", "roleId");

CREATE INDEX "IDX_09f4e5b9e4a2f268d3e284e4b3" ON public.retention_aggregation USING btree ("createdAt");

CREATE INDEX "IDX_0a72bdfcdb97c0eca11fe7ecad" ON public.registry_item USING btree (domain);

CREATE UNIQUE INDEX "IDX_0ad37b7ef50f4ddc84363d7ccc" ON public.__chart__active_users USING btree (date);

CREATE INDEX "IDX_0b03cbcd7e6a7ce068efa8ecc2" ON public.hashtag USING btree ("attachedRemoteUsersCount");

CREATE UNIQUE INDEX "IDX_0b575fa9a4cfe638a925949285" ON public.password_reset_request USING btree (token);

CREATE UNIQUE INDEX "IDX_0b60ebb3aa0065f10b0616c117" ON public.__chart_day__drive USING btree (date);

CREATE INDEX "IDX_0c44bf4f680964145f2a68a341" ON public.hashtag USING btree ("attachedLocalUsersCount");

CREATE INDEX "IDX_0d7718e562dcedd0aa5cf2c9f7" ON public.user_security_key USING btree ("publicKey");

CREATE UNIQUE INDEX "IDX_0d801c609cec4e9eb4b6b4490c" ON public.renote_muting USING btree ("muterId", "muteeId");

CREATE UNIQUE INDEX "IDX_0d9a1738f2cf7f3b1c3334dfab" ON public.relay USING btree (inbox);

CREATE INDEX "IDX_0e00498f180193423c992bc437" ON public.note_favorite USING btree ("noteId");

CREATE INDEX "IDX_0e206cec573f1edff4a3062923" ON public.hashtag USING btree ("mentionedLocalUsersCount");

CREATE INDEX "IDX_0e43068c3f92cab197c3d3cd86" ON public.channel_following USING btree ("followeeId");

CREATE INDEX "IDX_0e61efab7f88dbb79c9166dbb4" ON public.page_like USING btree ("userId");

CREATE UNIQUE INDEX "IDX_0f4fb9ad355f3effff221ef245" ON public.note_favorite USING btree ("userId", "noteId");

CREATE INDEX "IDX_0f58c11241e649d2a638a8de94" ON public.channel USING btree ("notesCount");

CREATE UNIQUE INDEX "IDX_0ff69e8dfa9fe31bb4a4660f59" ON public.registration_ticket USING btree (code);

CREATE INDEX "IDX_12c01c0d1a79f77d9f6c15fadd" ON public.follow_request USING btree ("followeeId");

CREATE UNIQUE INDEX "IDX_12c4768a2f706fc267f2078903" ON public.chat_approval USING btree ("userId", "otherId");

CREATE UNIQUE INDEX "IDX_13565815f618a1ff53886c5b28" ON public.__chart__drive USING btree (date);

CREATE INDEX "IDX_13761f64257f40c5636d0ff95e" ON public.note_reaction USING btree ("userId");

CREATE UNIQUE INDEX "IDX_153536c67d05e9adb24e99fc2b" ON public.note USING btree (uri);

CREATE UNIQUE INDEX "IDX_16effb2e888f6763673b579f80" ON public.__chart__test_unique USING btree (date) WHERE ("group" IS NULL);

CREATE UNIQUE INDEX "IDX_171e64971c780ebd23fae140bb" ON public.user_publickey USING btree ("keyId");

CREATE INDEX "IDX_17cb3553c700a4985dff5a30ff" ON public.note USING btree ("replyId");

CREATE UNIQUE INDEX "IDX_185b6b5afa707b5d36d1ce3144" ON public.chat_room_membership USING btree ("userId", "roomId");

CREATE INDEX "IDX_1a165c68a49d08f11caffbd206" ON public.gallery_post USING btree ("likedCount");

CREATE UNIQUE INDEX "IDX_1a527b423ad0858a1af5a056d4" ON public.__chart_day__notes USING btree (date);

CREATE UNIQUE INDEX "IDX_1eb9d9824a630321a29fd3b290" ON public.muting USING btree ("muterId", "muteeId");

CREATE UNIQUE INDEX "IDX_2133ef8317e4bdb839c0dcbf13" ON public.page USING btree ("userId", name);

CREATE UNIQUE INDEX "IDX_229a41ad465f9205f1f5703291" ON public.__chart__per_user_reaction USING btree (date, "group");

CREATE INDEX "IDX_22baca135bb8a3ea1a83d13df3" ON public.registry_item USING btree (scope);

CREATE INDEX "IDX_24e0042143a18157b234df186c" ON public.following USING btree ("followeeId");

CREATE INDEX "IDX_25a31662b0b0cc9af6549a9d71" ON public.clip_favorite USING btree ("userId");

CREATE UNIQUE INDEX "IDX_25a97c02003338124b2b75fdbc" ON public.__chart__hashtag USING btree (date, "group");

CREATE INDEX "IDX_25e097b51d7622c249452c6f75" ON public.chat_message USING btree ("toUserId");

CREATE INDEX "IDX_26d4ee490b5a487142d35466ee" ON public.bubble_game_record USING btree (score);

CREATE INDEX "IDX_2710a55f826ee236ea1a62698f" ON public.hashtag USING btree ("mentionedUsersCount");

CREATE UNIQUE INDEX "IDX_2882b8a1a07c7d281a98b6db16" ON public.promo_read USING btree ("userId", "noteId");

CREATE INDEX "IDX_29c11c7deb06615076f8c95b80" ON public.note_thread_muting USING btree ("userId");

CREATE INDEX "IDX_29ef80c6f13bcea998447fce43" ON public.channel USING btree ("lastNotedAt");

CREATE INDEX "IDX_2b15aaf4a0dc5be3499af7ab6a" ON public.abuse_user_report USING btree (resolved);

CREATE INDEX "IDX_2b5ec6c574d6802c94c80313fb" ON public.clip USING btree ("userId");

CREATE INDEX "IDX_2c308dbdc50d94dc625670055f" ON public.signin USING btree ("userId");

CREATE INDEX "IDX_2cd4a2743a99671308f5417759" ON public.blocking USING btree ("blockeeId");

CREATE INDEX "IDX_2da24ce20ad209f1d9dc032457" ON public.ad USING btree ("expiresAt");

CREATE UNIQUE INDEX "IDX_2e230dd45a10e671d781d99f3e" ON public.channel_following USING btree ("followerId", "followeeId");

CREATE UNIQUE INDEX "IDX_307be5f1d1252e0388662acb96" ON public.following USING btree ("followerId", "followeeId");

CREATE UNIQUE INDEX "IDX_30bf67687f483ace115c5ca642" ON public.__chart__per_user_drive USING btree (date, "group");

CREATE INDEX "IDX_315c779174fe8247ab324f036e" ON public.drive_file USING btree ("isLink");

CREATE INDEX "IDX_3252a5df8d5bbd16b281f7799e" ON public."user" USING btree (host);

CREATE INDEX "IDX_34415e3062ae7a94617496e81c" ON public.channel_muting USING btree ("userId");

CREATE UNIQUE INDEX "IDX_347fec870eafea7b26c8a73bac" ON public.hashtag USING btree (name);

CREATE UNIQUE INDEX "IDX_361b500e06721013c124b7b6c5" ON public.user_ip USING btree ("userId", ip);

CREATE UNIQUE INDEX "IDX_36cb699c49580d4e6c2e6159f9" ON public.__chart__federation USING btree (date);

CREATE INDEX "IDX_36ef5192a1ce55ed0e40aa4db5" ON public.antenna USING btree ("isActive");

CREATE INDEX "IDX_37bb9a1b4585f8a3beb24c62d6" ON public.drive_file USING btree (md5);

CREATE UNIQUE INDEX "IDX_39ee857ab2f23493037c6b6631" ON public.__chart__instance USING btree (date, "group");

CREATE INDEX "IDX_3aa8ea9a8f15214ad91638c0a7" ON public.flash USING btree ("updatedAt");

CREATE INDEX "IDX_3b25402709dd9882048c2bbade" ON public.reversi_matching USING btree ("parentId");

CREATE INDEX "IDX_3b33dff77bb64b23c88151d23e" ON public.drive_file USING btree ("maybeSensitive");

CREATE INDEX "IDX_3befe6f999c86aff06eb0257b4" ON public.user_profile USING btree ("enableWordMute");

CREATE INDEX "IDX_3ca50563facd913c425e7a89ee" ON public.gallery_post USING btree ("fileIds");

CREATE INDEX "IDX_3ede46f507c87ad698051d56a8" ON public.instance USING btree ("suspensionState");

CREATE INDEX "IDX_3f5b0899ef90527a3462d7c2cb" ON public.app USING btree ("userId");

CREATE INDEX "IDX_3fcc2c589eaefc205e0714b99c" ON public.ad USING btree ("startsAt");

CREATE UNIQUE INDEX "IDX_410cd649884b501c02d6e72738" ON public.user_note_pining USING btree ("userId", "noteId");

CREATE INDEX "IDX_41a3c87a37aea616ee459369e1" ON public.system_account USING btree ("userId");

CREATE UNIQUE INDEX "IDX_42eb716a37d381cdf566192b2b" ON public.__chart__notes USING btree (date);

CREATE INDEX "IDX_45145e4953780f3cd5656f0ea6" ON public.note_reaction USING btree ("noteId");

CREATE INDEX "IDX_47f4b1892f5d6ba8efb3057d81" ON public.note_favorite USING btree ("userId");

CREATE INDEX "IDX_48a00f08598662b9ca540521eb" ON public.user_list USING btree ("isPublic");

CREATE INDEX "IDX_4ae7053179014915d1432d3f40" ON public.bubble_game_record USING btree ("seededAt");

CREATE INDEX "IDX_4bb7fd4a34492ae0e6cc8d30ac" ON public.password_reset_request USING btree ("userId");

CREATE INDEX "IDX_4c02d38a976c3ae132228c6fce" ON public.hashtag USING btree ("mentionedRemoteUsersCount");

CREATE INDEX "IDX_4ccd2239268ebbd1b35e318754" ON public.following USING btree ("followerHost");

CREATE UNIQUE INDEX "IDX_4ce6fb9c70529b4c8ac46c9bfa" ON public.page_like USING btree ("userId", "pageId");

CREATE INDEX "IDX_4d534d7177fc59879d942e96d0" ON public.channel_muting USING btree ("channelId");

CREATE UNIQUE INDEX "IDX_4e5c4c99175638ec0761714ab0" ON public.user_pending USING btree (code);

CREATE INDEX "IDX_4ebbf7f93cdc10e8d1ef2fc6cd" ON public.abuse_user_report USING btree ("targetUserHost");

CREATE UNIQUE INDEX "IDX_4f4d35e1256c84ae3d1f0eab10" ON public.emoji USING btree (name, host);

CREATE UNIQUE INDEX "IDX_5048e9daccbbbc6d567bb142d3" ON public.__chart__per_user_notes USING btree (date, "group");

CREATE UNIQUE INDEX "IDX_50bd7164c5b78f1f4a42c4d21f" ON public.poll_vote USING btree ("userId", "noteId", choice);

CREATE INDEX "IDX_5108098457488634a4768e1d12" ON public.following USING btree (notify);

CREATE INDEX "IDX_52ccc804d7c69037d558bac4c9" ON public.note USING btree ("renoteId");

CREATE INDEX "IDX_530257863e1381a7f2f1d3282f" ON public.chat_approval USING btree ("userId");

CREATE INDEX "IDX_539b6c08c05067599743bb6389" ON public.role_assignment USING btree ("expiresAt");

CREATE INDEX "IDX_55720b33a61a7c806a8215b825" ON public.drive_file USING btree ("userId", "folderId", id);

CREATE INDEX "IDX_5900e907bb46516ddf2871327c" ON public.emoji USING btree (host);

CREATE INDEX "IDX_5a056076f76b2efe08216ba655" ON public.webhook USING btree (active);

CREATE UNIQUE INDEX "IDX_5deb01ae162d1d70b80d064c27" ON public."user" USING btree ("usernameLower", host);

CREATE INDEX "IDX_5f265075b215fc390a57523b12" ON public.chat_room_invitation USING btree ("roomId");

CREATE INDEX "IDX_603a7b1e7aa0533c6c88e9bfaf" ON public.announcement_read USING btree ("announcementId");

CREATE INDEX "IDX_60c4af1c19a7a75f1592f93b28" ON public.flash_like USING btree ("userId");

CREATE UNIQUE INDEX "IDX_617a8fe225a6e701d89e02d2c7" ON public.__chart_day__federation USING btree (date);

CREATE UNIQUE INDEX "IDX_62aa5047b5aec92524f24c701d" ON public.__chart_day__per_user_drive USING btree (date, "group");

CREATE INDEX "IDX_62cb09e1129f6ec024ef66e183" ON public.auth_session USING btree (token);

CREATE INDEX "IDX_6446c571a0e8d0f05f01c78909" ON public.antenna USING btree ("userId");

CREATE INDEX "IDX_64c327441248bae40f7d92f34f" ON public.access_token USING btree (hash);

CREATE INDEX "IDX_650b49c5639b5840ee6a2b8f83" ON public.user_memo USING btree ("userId");

CREATE INDEX "IDX_6516c5a6f3c015b4eed39978be" ON public.following USING btree ("followerId");

CREATE INDEX "IDX_66ac4a82894297fd09ba61f3d3" ON public.user_memo USING btree ("targetUserId");

CREATE INDEX "IDX_66d2bd2ee31d14bcc23069a89f" ON public.poll_vote USING btree ("userId");

CREATE INDEX "IDX_68881008f7c3588ad7ecae471c" ON public.user_note_pining USING btree ("noteId");

CREATE INDEX "IDX_6d8084ec9496e7334a4602707e" ON public.channel_following USING btree ("followerId");

CREATE INDEX "IDX_6dd314e96806b7df65ddadff72" ON public.channel_muting USING btree ("expiresAt");

CREATE UNIQUE INDEX "IDX_6fc0ec357d55a18646262fdfff" ON public.clip_note USING btree ("noteId", "clipId");

CREATE INDEX "IDX_70ba8f6af34bc924fc9e12adb8" ON public.access_token USING btree (token);

CREATE INDEX "IDX_7125a826ab192eb27e11d358a5" ON public.note USING btree ("userHost");

CREATE INDEX "IDX_75276757070d21fdfaf4c05290" ON public.bubble_game_record USING btree ("userId");

CREATE INDEX "IDX_79a26e7a4d9afa5e4fc05f134e" ON public.chat_message USING btree ("fromUserId");

CREATE INDEX "IDX_7aa72a5fe76019bfe8e5e0e8b7" ON public.renote_muting USING btree ("muterId");

CREATE INDEX "IDX_7b8d9225168e962f94ea517e00" ON public.announcement USING btree (silence);

CREATE INDEX "IDX_7eac97594bcac5ffcf2068089b" ON public.renote_muting USING btree ("muteeId");

CREATE INDEX "IDX_7f7f1c66f48e9a8e18a33bc515" ON public.user_ip USING btree ("userId");

CREATE INDEX "IDX_7fa20a12319c7f6dc3aed98c0a" ON public.poll USING btree ("userHost");

CREATE INDEX "IDX_8063a0586ed1dfbe86e982d961" ON public.webhook USING btree ("on");

CREATE INDEX "IDX_80ca6e6ef65fb9ef34ea8c90f4" ON public."user" USING btree ("updatedAt");

CREATE INDEX "IDX_823bae55bd81b3be6e05cff438" ON public.channel USING btree ("userId");

CREATE INDEX "IDX_8288151386172b8109f7239ab2" ON public.announcement_read USING btree ("userId");

CREATE INDEX "IDX_8302bd27226605ece14842fb25" ON public.channel_favorite USING btree ("userId");

CREATE INDEX "IDX_83f0862e9bae44af52ced7099e" ON public.promo_note USING btree ("userId");

CREATE UNIQUE INDEX "IDX_845254b3eaf708ae8a6cac3026" ON public.__chart__users USING btree (date);

CREATE INDEX "IDX_8552bb38e7ed038c5bdd398a38" ON public.chat_room_invitation USING btree ("userId");

CREATE INDEX "IDX_860fa6f6c7df5bb887249fba22" ON public.drive_file USING btree ("userId");

CREATE INDEX "IDX_8bdcd3dd2bddb78014999a16ce" ON public.drive_file USING btree ("maybePorn");

CREATE UNIQUE INDEX "IDX_8bfa548c2b31f9e07db113773e" ON public.__chart_day__network USING btree (date);

CREATE UNIQUE INDEX "IDX_8d5afc98982185799b160e10eb" ON public.instance USING btree (host);

CREATE UNIQUE INDEX "IDX_8f589cf056ff51f09d6096f645" ON public.__chart_day__hashtag USING btree (date, "group");

CREATE INDEX "IDX_8fd5215095473061855ceb948c" ON public.gallery_like USING btree ("userId");

CREATE INDEX "IDX_90148bbc2bf0854428786bfc15" ON public.page USING btree ("visibleUserIds");

CREATE UNIQUE INDEX "IDX_924fa71815cfa3941d003702a0" ON public.announcement_read USING btree ("userId", "announcementId");

CREATE INDEX "IDX_92779627994ac79277f070c91e" ON public.drive_file USING btree ("userHost");

CREATE INDEX "IDX_93060675b4a79a577f31d260c6" ON public.muting USING btree ("muterId");

CREATE INDEX "IDX_9657d55550c3d37bfafaf7d4b0" ON public.promo_read USING btree ("userId");

CREATE INDEX "IDX_97754ca6f2baff9b4abb7f853d" ON public.sw_subscription USING btree ("userId");

CREATE INDEX "IDX_97efb48ec423a6c1ac4cd49f80" ON public.sw_subscription USING btree ("accessTokenId");

CREATE INDEX "IDX_985b836dddd8615e432d7043dd" ON public.gallery_post USING btree ("userId");

CREATE UNIQUE INDEX "IDX_98a1bc5cb30dfd159de056549f" ON public.blocking USING btree ("blockerId", "blockeeId");

CREATE INDEX "IDX_9949557d0e1b2c19e5344c171e" ON public.access_token USING btree ("userId");

CREATE INDEX "IDX_9b88250fc2fd009b8f1b5623ed" ON public.flash USING btree ("userId");

CREATE INDEX "IDX_EMOJI_CATEGORY" ON public.emoji USING btree (category);

CREATE UNIQUE INDEX "IDX_EMOJI_LOCAL_NAME" ON public.emoji USING btree (name) WHERE (host IS NULL);

CREATE INDEX "IDX_EMOJI_ROLE_IDS" ON public.emoji USING gin ("roleIdsThatCanBeUsedThisEmojiAsReaction");

CREATE INDEX "IDX_NOTE_DRAFT_CHANNEL_ID" ON public.note_draft USING btree ("channelId");

CREATE INDEX "IDX_NOTE_DRAFT_FILE_IDS" ON public.note_draft USING gin ("fileIds");

CREATE INDEX "IDX_NOTE_DRAFT_RENOTE_ID" ON public.note_draft USING btree ("renoteId");

CREATE INDEX "IDX_NOTE_DRAFT_REPLY_ID" ON public.note_draft USING btree ("replyId");

CREATE INDEX "IDX_NOTE_DRAFT_USER_ID" ON public.note_draft USING btree ("userId");

CREATE INDEX "IDX_NOTE_DRAFT_VISIBLE_USER_IDS" ON public.note_draft USING gin ("visibleUserIds");

CREATE INDEX "IDX_NOTE_FILE_IDS" ON public.note USING gin ("fileIds");

CREATE INDEX "IDX_NOTE_MENTIONS" ON public.note USING gin (mentions);

CREATE INDEX "IDX_NOTE_TAGS" ON public.note USING gin (tags);

CREATE INDEX "IDX_NOTE_VISIBLE_USER_IDS" ON public.note USING gin ("visibleUserIds");

CREATE INDEX "IDX_USERPROFILE_BIRTHDAY_DATE" ON public.user_profile USING btree (public.get_birthday_date((birthday)::text));

CREATE INDEX "IDX_a012eaf5c87c65da1deb5fdbfa" ON public.clip_note USING btree ("noteId");

CREATE INDEX "IDX_a08ad074601d204e0f69da9a95" ON public.moderation_log USING btree ("userId");

CREATE UNIQUE INDEX "IDX_a0cd75442dd10d0643a17c4a49" ON public.__chart__test_unique USING btree (date, "group");

CREATE UNIQUE INDEX "IDX_a1efd3e0048a5f2793a47360dc" ON public.__chart__network USING btree (date);

CREATE INDEX "IDX_a27b942a0d6dcff90e3ee9b5e8" ON public."user" USING btree ("usernameLower");

CREATE UNIQUE INDEX "IDX_a319e5dbf47e8a17497623beae" ON public.__chart__test USING btree (date, "group");

CREATE INDEX "IDX_a3eac04ae2aa9e221e7596114a" ON public.clip USING btree ("lastClippedAt");

CREATE INDEX "IDX_a40b8df8c989d7db937ea27cf6" ON public.drive_file USING btree (type);

CREATE INDEX "IDX_a6f649630f55af3888e5a42919" ON public.note USING btree ("userId", id DESC);

CREATE INDEX "IDX_a7eba67f8b3fa27271e85d2e26" ON public.drive_file USING btree ("isSensitive");

CREATE INDEX "IDX_a7fd92dd6dc519e6fb435dd108" ON public.follow_request USING btree ("followerId");

CREATE UNIQUE INDEX "IDX_a848f66d6cec11980a5dd59582" ON public.__chart_day__ap_request USING btree (date);

CREATE UNIQUE INDEX "IDX_a854e557b1b14814750c7c7b0c" ON public."user" USING btree (token);

CREATE INDEX "IDX_a9021cc2e1feb5f72d3db6e9f5" ON public.abuse_user_report USING btree ("targetUserId");

CREATE INDEX "IDX_abuse_report_notification_recipient_isActive" ON public.abuse_report_notification_recipient USING btree ("isActive");

CREATE INDEX "IDX_abuse_report_notification_recipient_method" ON public.abuse_report_notification_recipient USING btree (method);

CREATE INDEX "IDX_abuse_report_notification_recipient_systemWebhookId" ON public.abuse_report_notification_recipient USING btree ("systemWebhookId");

CREATE INDEX "IDX_abuse_report_notification_recipient_userId" ON public.abuse_report_notification_recipient USING btree ("userId");

CREATE UNIQUE INDEX "IDX_ad0c221b25672daf2df320a817" ON public.note_reaction USING btree ("userId", "noteId");

CREATE INDEX "IDX_ae1d917992dd0c9d9bbdad06c4" ON public.page USING btree ("userId");

CREATE UNIQUE INDEX "IDX_ae7aab18a2641d3e5f25e0c4ea" ON public.note_thread_muting USING btree ("userId", "threadId");

CREATE INDEX "IDX_aecfbd5ef60374918e63ee95fa" ON public.poll_vote USING btree ("noteId");

CREATE INDEX "IDX_af639b066dfbca78b01a920f8a" ON public.page USING btree ("updatedAt");

CREATE UNIQUE INDEX "IDX_b14489029e4b3aaf4bba5fb524" ON public.__chart__test_grouped USING btree (date, "group");

CREATE UNIQUE INDEX "IDX_b1754a39d0b281e07ed7c078ec" ON public.clip_favorite USING btree ("userId", "clipId");

CREATE INDEX "IDX_b1d46037f23d170da5c05fdf75" ON public.chat_approval USING btree ("otherId");

CREATE INDEX "IDX_b37dafc86e9af007e3295c2781" ON public.emoji USING btree (name);

CREATE INDEX "IDX_b6f93f2f30bdbb9a5ebdc7c718" ON public.registration_ticket USING btree ("usedById");

CREATE UNIQUE INDEX "IDX_b77d4dd9562c3a899d9a286fcd" ON public.__chart__per_user_following USING btree (date, "group");

CREATE INDEX "IDX_b7fcefbdd1c18dce86687531f9" ON public.user_list USING btree ("userId");

CREATE INDEX "IDX_b82c19c08afb292de4600d99e4" ON public.page USING btree (name);

CREATE INDEX "IDX_b96870ed326ccc7fa243970965" ON public.channel_muting USING btree ("userId", "channelId");

CREATE INDEX "IDX_bb90d1956dafc4068c28aa7560" ON public.drive_file USING btree ("folderId");

CREATE INDEX "IDX_bc1afcc8ef7e9400cdc3c0a87e" ON public.announcement USING btree ("isActive");

CREATE INDEX "IDX_be623adaa4c566baf5d29ce0c8" ON public."user" USING btree (uri);

CREATE INDEX "IDX_beba993576db0261a15364ea96" ON public.registration_ticket USING btree ("createdById");

CREATE INDEX "IDX_bf3a053c07d9fb5d87317c56ee" ON public.access_token USING btree (session);

CREATE INDEX "IDX_bfbc6f79ba4007b4ce5097f08d" ON public.user_note_pining USING btree ("userId");

CREATE INDEX "IDX_c1240fcc9675946ea5d6c2860e" ON public.poll USING btree ("channelId");

CREATE INDEX "IDX_c1fd1c3dfb0627aa36c253fd14" ON public.muting USING btree ("expiresAt");

CREATE INDEX "IDX_c25143ebab714e930aeca1c0e8" ON public.chat_room_membership USING btree ("roomId");

CREATE UNIQUE INDEX "IDX_c362033aee0ea51011386a5a7e" ON public.system_account USING btree (type);

CREATE INDEX "IDX_c426394644267453e76f036926" ON public.note_thread_muting USING btree ("threadId");

CREATE UNIQUE INDEX "IDX_c5545d4b31cdc684034e33b81c" ON public.__chart_day__per_user_notes USING btree (date, "group");

CREATE UNIQUE INDEX "IDX_c55b2b7c284d9fef98026fc88e" ON public.drive_file USING btree ("webpublicAccessKey");

CREATE UNIQUE INDEX "IDX_c71faf11f0a28a5c0bb506203c" ON public.channel_favorite USING btree ("userId", "channelId");

CREATE INDEX "IDX_c8cc87bd0f2f4487d17c651fbf" ON public."user" USING btree ("lastActiveDate");

CREATE UNIQUE INDEX "IDX_cad6e07c20037f31cdba8a350c" ON public.__chart_day__users USING btree (date);

CREATE INDEX "IDX_cc7c72974f1b2f385a8921f094" ON public.channel USING btree ("isArchived");

CREATE INDEX "IDX_cddcaf418dc4d392ecfcca842a" ON public.user_list_membership USING btree ("userListId");

CREATE INDEX "IDX_ce62b50d882d4e9dee10ad0d2f" ON public.following USING btree ("followeeId", "followerHost", "isFollowerHibernated");

CREATE UNIQUE INDEX "IDX_cfbfeeccb0cbedcd660b17eb07" ON public.flash_like USING btree ("userId", "flashId");

CREATE UNIQUE INDEX "IDX_channel_read_user_channel" ON public.channel_read USING btree ("userId", "channelId");

CREATE INDEX "IDX_channel_read_user_last_read" ON public.channel_read USING btree ("userId", "lastReadAt");

CREATE INDEX "IDX_d3ca0db011b75ac2a940a2337d" ON public.channel_favorite USING btree ("channelId");

CREATE INDEX "IDX_d4ebdef929896d6dc4a3c5bb48" ON public.note USING btree ("threadId");

CREATE UNIQUE INDEX "IDX_d54a512b822fac7ed52800f6b4" ON public.follow_request USING btree ("followerId", "followeeId");

CREATE UNIQUE INDEX "IDX_d54b653660d808b118e36c184c" ON public.__chart_day__per_user_reaction USING btree (date, "group");

CREATE INDEX "IDX_d57f9030cd3af7f63ffb1c267c" ON public.hashtag USING btree ("attachedUsersCount");

CREATE UNIQUE INDEX "IDX_d5954f3df5e5e3bdfc3c03f390" ON public.__chart_day__active_users USING btree (date);

CREATE INDEX "IDX_d5a1b83c7cab66f167e6888188" ON public."user" USING btree ("isExplorable");

CREATE UNIQUE INDEX "IDX_d6765a8c2a4c17c33f9d7f948b" ON public.user_list_favorite USING btree ("userId", "userListId");

CREATE UNIQUE INDEX "IDX_d85a184c2540d2deba33daf642" ON public.drive_file USING btree ("accessKey");

CREATE INDEX "IDX_d99c5279460fb77ef58c596ce5" ON public.chat_room_membership USING btree ("userId");

CREATE UNIQUE INDEX "IDX_da522b4008a9f5d7743b87ad55" ON public.__chart__test_grouped USING btree (date) WHERE ("group" IS NULL);

CREATE INDEX "IDX_da795d3a83187e8832005ba19d" ON public.announcement USING btree ("forExistingUsers");

CREATE UNIQUE INDEX "IDX_dab383a36f3c9db4a0c9b02cf3" ON public.__chart__test USING btree (date) WHERE ("group" IS NULL);

CREATE INDEX "IDX_db5b72c16227c97ca88734d5c2" ON public.role_assignment USING btree ("userId");

CREATE INDEX "IDX_dce530b98e454793dac5ec2f5a" ON public.user_profile USING btree ("userHost");

CREATE UNIQUE INDEX "IDX_df1b5f4099e99fb0bc5eae53b6" ON public.gallery_like USING btree ("userId", "postId");

CREATE INDEX "IDX_e247b23a3c9b45f89ec1299d06" ON public.reversi_matching USING btree ("childId");

CREATE UNIQUE INDEX "IDX_e4849a3231f38281280ea4c0ee" ON public.__chart_day__per_user_following USING btree (date, "group");

CREATE UNIQUE INDEX "IDX_e4f3094c43f2d665e6030b0337" ON public.user_list_membership USING btree ("userId", "userListId");

CREATE UNIQUE INDEX "IDX_e56f4beac5746d44bc3e19c80d" ON public.__chart__ap_request USING btree (date);

CREATE INDEX "IDX_e5848eac4940934e23dbc17581" ON public.drive_file USING btree (uri);

CREATE UNIQUE INDEX "IDX_e74022ce9a074b3866f70e0d27" ON public.drive_file USING btree ("thumbnailAccessKey");

CREATE INDEX "IDX_ebe99317bbbe9968a0c6f579ad" ON public.clip_note USING btree ("clipId");

CREATE INDEX "IDX_ec96b4fed9dae517e0dbbe0675" ON public.muting USING btree ("muteeId");

CREATE INDEX "IDX_f006b8a76efd1abf9f221c175c" ON public.chat_message USING btree ("toRoomId");

CREATE INDEX "IDX_f0d8ad64243fa2ca2800da0dfd" ON public.chat_room USING btree ("ownerId");

CREATE INDEX "IDX_f0de67fd09cd3cd0aabca79994" ON public.role_assignment USING btree ("roleId");

CREATE INDEX "IDX_f22169eb10657bded6d875ac8f" ON public.note USING btree ("channelId");

CREATE UNIQUE INDEX "IDX_f221e45cfac5bea0ce0f3149fb" ON public.__chart_day__per_user_pv USING btree (date, "group");

CREATE INDEX "IDX_f272c8c8805969e6a6449c77b3" ON public.webhook USING btree ("userId");

CREATE UNIQUE INDEX "IDX_f2a56da57921ca8439f45c1d95" ON public.__chart__per_user_pv USING btree (date, "group");

CREATE INDEX "IDX_f2d744d9a14d0dfb8b96cb7fc5" ON public.gallery_post USING btree ("isSensitive");

CREATE INDEX "IDX_f49922d511d666848f250663c4" ON public.app USING btree (secret);

CREATE INDEX "IDX_f4fc06e49c0171c85f1c48060d" ON public.drive_folder USING btree ("userId");

CREATE INDEX "IDX_f631d37835adb04792e361807c" ON public.gallery_post USING btree ("updatedAt");

CREATE INDEX "IDX_f7b9d338207e40e768e4a5265a" ON public.instance USING btree ("firstRetrievedAt");

CREATE UNIQUE INDEX "IDX_f7c3576b37bd2eec966ae24477" ON public.retention_aggregation USING btree ("dateKey");

CREATE INDEX "IDX_f8d8b93740ad12c4ce8213a199" ON public.abuse_user_report USING btree ("reporterHost");

CREATE INDEX "IDX_fa99d777623947a5b05f394cae" ON public."user" USING btree (tags);

CREATE UNIQUE INDEX "IDX_faef300913c738265638ba3ebc" ON public.user_memo USING btree ("userId", "targetUserId");

CREATE INDEX "IDX_fb9d21ba0abb83223263df6bcb" ON public.registry_item USING btree ("userId");

CREATE INDEX "IDX_fcdafee716dfe9c3b5fde90f30" ON public.following USING btree ("followeeHost");

CREATE INDEX "IDX_fd25dfe3da37df1715f11ba6ec" ON public.announcement USING btree ("userId");

CREATE UNIQUE INDEX "IDX_fea7c0278325a1a2492f2d6acb" ON public.__chart_day__instance USING btree (date, "group");

CREATE INDEX "IDX_ff9ca3b5f3ee3d0681367a9b44" ON public.user_security_key USING btree ("userId");

CREATE UNIQUE INDEX "IDX_market_favorite_item_user" ON public.market_favorite USING btree ("itemId", "userId");

CREATE INDEX "IDX_market_favorite_user" ON public.market_favorite USING btree ("userId");

CREATE INDEX "IDX_market_item_kind_state" ON public.market_item USING btree (kind, state);

CREATE INDEX "IDX_market_item_kind_state_id" ON public.market_item USING btree (kind, state, id DESC);

CREATE INDEX "IDX_market_item_ranking" ON public.market_item USING btree (state, "likeCount", "favoriteCount", downloads);

CREATE UNIQUE INDEX "IDX_market_item_slug" ON public.market_item USING btree (slug);

CREATE INDEX "IDX_market_item_userId" ON public.market_item USING btree ("userId");

CREATE UNIQUE INDEX "IDX_market_like_item_user" ON public.market_like USING btree ("itemId", "userId");

CREATE INDEX "IDX_market_like_user" ON public.market_like USING btree ("userId");

CREATE INDEX "IDX_mastodon_filter_groupId" ON public.mastodon_filter USING btree ("userId", "groupId");

CREATE INDEX "IDX_mastodon_filter_userId" ON public.mastodon_filter USING btree ("userId", id);

CREATE INDEX "IDX_mastodon_report_reportId" ON public.mastodon_report USING btree ("reportId");

CREATE INDEX "IDX_note_edit_noteId_updatedAt" ON public.note_edit USING btree ("noteId", "updatedAt" DESC);

CREATE INDEX "IDX_notification_timeline_userId" ON public.notification_timeline USING btree ("userId", id);

CREATE INDEX "IDX_oauth_state_created_at" ON public.oauth_state USING btree ("createdAt");

CREATE UNIQUE INDEX "IDX_pending_approval_username" ON public.user_pending_approval USING btree (lower((username)::text));

CREATE INDEX "IDX_system_webhook_isActive" ON public.system_webhook USING btree ("isActive");

CREATE INDEX "IDX_system_webhook_on" ON public.system_webhook USING gin ("on");

CREATE UNIQUE INDEX "IDX_user_local_usernameLower" ON public."user" USING btree ("usernameLower") WHERE (host IS NULL);

CREATE UNIQUE INDEX "IDX_user_oauth_provider_user" ON public.user_oauth USING btree (provider, "providerUserId");

CREATE UNIQUE INDEX "IDX_user_oauth_user_provider" ON public.user_oauth USING btree ("userId", provider);

CREATE INDEX arcade_ranking ON public.arcade_game USING btree (game, best DESC, "userId") WHERE (best <> 0);

CREATE UNIQUE INDEX drive_file_md5_user_unique ON public.drive_file USING btree (md5, "userId") WHERE (("userId" IS NOT NULL) AND ((md5)::text <> ''::text));

CREATE INDEX drive_file_reference_file_idx ON public.drive_file_reference USING btree (file_id);

CREATE INDEX drive_file_reference_owner_idx ON public.drive_file_reference USING btree (owner_kind, owner_id);

CREATE UNIQUE INDEX drive_file_sha256_user_unique ON public.drive_file USING btree (sha256, "userId") WHERE (("userId" IS NOT NULL) AND ((sha256)::text <> ''::text) AND ("isLink" = false));

CREATE UNIQUE INDEX drive_file_uri_user_unique ON public.drive_file USING btree (uri, "userId") WHERE ((uri IS NOT NULL) AND ("userId" IS NOT NULL));

CREATE UNIQUE INDEX drive_storage_namespace_original_idx ON public.drive_storage USING btree (backend_id, (object_keys[1])) WHERE (backend_id IS NOT NULL);

CREATE INDEX drive_storage_pending_idx ON public.drive_storage USING btree (next_attempt, file_id) WHERE (state = 'pending'::text);

CREATE INDEX drive_storage_read_idx ON public.drive_storage USING btree (file_id) INCLUDE (backend_id, backend_kind, object_keys, state);

CREATE INDEX drive_storage_state_file_idx ON public.drive_storage USING btree (state, file_id);

CREATE INDEX drive_upload_session_expiry_idx ON public.drive_upload_session USING btree (expires_at, id);

CREATE INDEX drive_upload_session_storage_instance_idx ON public.drive_upload_session USING btree (storage_instance_id, state, expires_at) WHERE ((storage_instance_id)::text <> ''::text);

CREATE INDEX drive_upload_session_user_idx ON public.drive_upload_session USING btree (user_id, state, expires_at);

CREATE INDEX mcp_oauth_authorization_expires_at_idx ON public.mcp_oauth_authorization USING btree (expires_at);

CREATE INDEX mcp_oauth_code_expires_at_idx ON public.mcp_oauth_code USING btree (expires_at);

CREATE INDEX mcp_oauth_token_client_id_idx ON public.mcp_oauth_token USING btree (client_id);

CREATE INDEX note_federation_event_note_idx ON public.note_federation_event USING btree ("noteId", id);

CREATE INDEX note_local_timeline_idx ON public.note USING btree (id DESC) WHERE ((visibility = 'public'::public.note_visibility_enum) AND ("userHost" IS NULL) AND ("channelId" IS NULL));

CREATE INDEX reaction_outbox_applied_idx ON public.reaction_outbox USING btree (applied_at) WHERE (applied_at IS NOT NULL);

CREATE INDEX reaction_outbox_due_idx ON public.reaction_outbox USING btree (available_at, created_at, id) WHERE (applied_at IS NULL);

CREATE INDEX reaction_outbox_pending_note_idx ON public.reaction_outbox USING btree (note_id, id) WHERE (applied_at IS NULL);

CREATE INDEX user_suspended_id_idx ON public."user" USING btree (id) WHERE ("isSuspended" = TRUE);

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.access_token FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.ad FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.announcement FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.avatar_decoration FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.channel FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.chat_message FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.emoji FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.gallery_post FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.market_item FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.meta FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.note FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.note_draft FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.note_edit FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.page FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public.role FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER drive_file_reference_sync AFTER INSERT OR DELETE OR UPDATE ON public."user" FOR EACH ROW EXECUTE FUNCTION public.drive_reference_sync();

CREATE TRIGGER meta_config_version_bump BEFORE UPDATE ON public.meta FOR EACH ROW EXECUTE FUNCTION public.meta_config_version_bump();

CREATE TRIGGER perfcache_blocking_revision AFTER INSERT OR DELETE OR UPDATE ON public.blocking FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_channel_following_revision AFTER INSERT OR DELETE OR UPDATE ON public.channel_following FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_channel_muting_revision AFTER INSERT OR DELETE OR UPDATE ON public.channel_muting FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_following_revision AFTER INSERT OR DELETE OR UPDATE ON public.following FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_muting_revision AFTER INSERT OR DELETE OR UPDATE ON public.muting FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_note_delete_revision AFTER DELETE ON public.note FOR EACH ROW EXECUTE FUNCTION public.perfcache_note_touch();

CREATE TRIGGER perfcache_note_edit_revision AFTER UPDATE OF text, cw, visibility, "visibleUserIds", mentions, tags, "channelId", "userHost", "replyId", "replyUserId", "renoteId", "renoteUserId", "renoteChannelId", "fileIds", "hasPoll", "localOnly" ON public.note FOR EACH ROW EXECUTE FUNCTION public.perfcache_note_touch();

CREATE TRIGGER perfcache_renote_muting_revision AFTER INSERT OR DELETE OR UPDATE ON public.renote_muting FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_user_list_membership_revision AFTER INSERT OR DELETE OR UPDATE ON public.user_list_membership FOR EACH ROW EXECUTE FUNCTION public.perfcache_relation_touch();

CREATE TRIGGER perfcache_user_suspension_revision AFTER UPDATE OF "isSuspended" ON public."user" FOR EACH ROW WHEN ((old."isSuspended" IS DISTINCT FROM new."isSuspended")) EXECUTE FUNCTION public.perfcache_relation_touch();

ALTER TABLE ONLY public.drive_folder
    ADD CONSTRAINT "FK_00ceffb0cdc238b3233294f08f2" FOREIGN KEY ("parentId") REFERENCES public.drive_folder(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.user_list_favorite
    ADD CONSTRAINT "FK_016f613dc4feb807e03e3e7da92" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_list_membership
    ADD CONSTRAINT "FK_021015e6683570ae9f6b0c62bee" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.abuse_user_report
    ADD CONSTRAINT "FK_04cc96756f89d0b7f9473e8cdf3" FOREIGN KEY ("reporterId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.blocking
    ADD CONSTRAINT "FK_0627125f1a8a42c9a1929edb552" FOREIGN KEY ("blockerId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.abuse_user_report
    ADD CONSTRAINT "FK_08b883dd5fdd6f9c4c1572b36de" FOREIGN KEY ("assigneeId") REFERENCES public."user"(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.note_favorite
    ADD CONSTRAINT "FK_0e00498f180193423c992bc4370" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel_following
    ADD CONSTRAINT "FK_0e43068c3f92cab197c3d3cd86e" FOREIGN KEY ("followeeId") REFERENCES public.channel(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.page_like
    ADD CONSTRAINT "FK_0e61efab7f88dbb79c9166dbb48" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_publickey
    ADD CONSTRAINT "FK_10c146e4b39b443ede016f6736d" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.follow_request
    ADD CONSTRAINT "FK_12c01c0d1a79f77d9f6c15fadd2" FOREIGN KEY ("followeeId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note_reaction
    ADD CONSTRAINT "FK_13761f64257f40c5636d0ff95ee" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.following
    ADD CONSTRAINT "FK_24e0042143a18157b234df186c3" FOREIGN KEY ("followeeId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.clip_favorite
    ADD CONSTRAINT "FK_25a31662b0b0cc9af6549a9d711" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_message
    ADD CONSTRAINT "FK_25e097b51d7622c249452c6f757" FOREIGN KEY ("toUserId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note_thread_muting
    ADD CONSTRAINT "FK_29c11c7deb06615076f8c95b80a" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.clip
    ADD CONSTRAINT "FK_2b5ec6c574d6802c94c80313fb2" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.signin
    ADD CONSTRAINT "FK_2c308dbdc50d94dc625670055f7" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.blocking
    ADD CONSTRAINT "FK_2cd4a2743a99671308f5417759e" FOREIGN KEY ("blockeeId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel_muting
    ADD CONSTRAINT "FK_34415e3062ae7a94617496e81c5" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.reversi_matching
    ADD CONSTRAINT "FK_3b25402709dd9882048c2bbade0" FOREIGN KEY ("parentId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.app
    ADD CONSTRAINT "FK_3f5b0899ef90527a3462d7c2cb3" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.system_account
    ADD CONSTRAINT "FK_41a3c87a37aea616ee459369e12" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note_reaction
    ADD CONSTRAINT "FK_45145e4953780f3cd5656f0ea6a" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note_favorite
    ADD CONSTRAINT "FK_47f4b1892f5d6ba8efb3057d81a" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.password_reset_request
    ADD CONSTRAINT "FK_4bb7fd4a34492ae0e6cc8d30ac8" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_list_favorite
    ADD CONSTRAINT "FK_4d52b20bfe32c8552e7a61e80d2" FOREIGN KEY ("userListId") REFERENCES public.user_list(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel_muting
    ADD CONSTRAINT "FK_4d534d7177fc59879d942e96d03" FOREIGN KEY ("channelId") REFERENCES public.channel(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_profile
    ADD CONSTRAINT "FK_51cb79b5555effaf7d69ba1cff9" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_approval
    ADD CONSTRAINT "FK_530257863e1381a7f2f1d3282fe" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT "FK_58f5c71eaab331645112cf8cfa5" FOREIGN KEY ("avatarId") REFERENCES public.drive_file(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.note
    ADD CONSTRAINT "FK_5b87d9d19127bd5d92026017a7b" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_room_invitation
    ADD CONSTRAINT "FK_5f265075b215fc390a57523b12a" FOREIGN KEY ("roomId") REFERENCES public.chat_room(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.announcement_read
    ADD CONSTRAINT "FK_603a7b1e7aa0533c6c88e9bfafe" FOREIGN KEY ("announcementId") REFERENCES public.announcement(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.flash_like
    ADD CONSTRAINT "FK_60c4af1c19a7a75f1592f93b287" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.antenna
    ADD CONSTRAINT "FK_6446c571a0e8d0f05f01c789096" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_memo
    ADD CONSTRAINT "FK_650b49c5639b5840ee6a2b8f83e" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.following
    ADD CONSTRAINT "FK_6516c5a6f3c015b4eed39978be5" FOREIGN KEY ("followerId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.reversi_game
    ADD CONSTRAINT "FK_6649a4e8c5d5cf32fb03b5da9f6" FOREIGN KEY ("user2Id") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_memo
    ADD CONSTRAINT "FK_66ac4a82894297fd09ba61f3d35" FOREIGN KEY ("targetUserId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.poll_vote
    ADD CONSTRAINT "FK_66d2bd2ee31d14bcc23069a89f8" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_note_pining
    ADD CONSTRAINT "FK_68881008f7c3588ad7ecae471cf" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.flash_like
    ADD CONSTRAINT "FK_6c16fe0e93b7a1951eca624b76a" FOREIGN KEY ("flashId") REFERENCES public.flash(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel_following
    ADD CONSTRAINT "FK_6d8084ec9496e7334a4602707e1" FOREIGN KEY ("followerId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_profile
    ADD CONSTRAINT "FK_6dc44f1ceb65b1e72bacef2ca27" FOREIGN KEY ("pinnedPageId") REFERENCES public.page(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.antenna
    ADD CONSTRAINT "FK_709d7d32053d0dd7620f678eeb9" FOREIGN KEY ("userListId") REFERENCES public.user_list(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bubble_game_record
    ADD CONSTRAINT "FK_75276757070d21fdfaf4c052909" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_message
    ADD CONSTRAINT "FK_79a26e7a4d9afa5e4fc05f134ed" FOREIGN KEY ("fromUserId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.renote_muting
    ADD CONSTRAINT "FK_7aa72a5fe76019bfe8e5e0e8b7d" FOREIGN KEY ("muterId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.renote_muting
    ADD CONSTRAINT "FK_7eac97594bcac5ffcf2068089b6" FOREIGN KEY ("muteeId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel
    ADD CONSTRAINT "FK_823bae55bd81b3be6e05cff4383" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.announcement_read
    ADD CONSTRAINT "FK_8288151386172b8109f7239ab28" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel_favorite
    ADD CONSTRAINT "FK_8302bd27226605ece14842fb25a" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_room_invitation
    ADD CONSTRAINT "FK_8552bb38e7ed038c5bdd398a384" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.drive_file
    ADD CONSTRAINT "FK_860fa6f6c7df5bb887249fba22e" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.gallery_like
    ADD CONSTRAINT "FK_8fd5215095473061855ceb948cf" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.muting
    ADD CONSTRAINT "FK_93060675b4a79a577f31d260c67" FOREIGN KEY ("muterId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.promo_read
    ADD CONSTRAINT "FK_9657d55550c3d37bfafaf7d4b05" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sw_subscription
    ADD CONSTRAINT "FK_97754ca6f2baff9b4abb7f853dd" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sw_subscription
    ADD CONSTRAINT "FK_97efb48ec423a6c1ac4cd49f801" FOREIGN KEY ("accessTokenId") REFERENCES public.access_token(id) ON DELETE CASCADE ON UPDATE NO ACTION;

ALTER TABLE ONLY public.gallery_post
    ADD CONSTRAINT "FK_985b836dddd8615e432d7043ddb" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.access_token
    ADD CONSTRAINT "FK_9949557d0e1b2c19e5344c171e9" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel
    ADD CONSTRAINT "FK_999da2bcc7efadbfe0e92d3bc19" FOREIGN KEY ("bannerId") REFERENCES public.drive_file(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.flash
    ADD CONSTRAINT "FK_9b88250fc2fd009b8f1b5623ed5" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.clip_note
    ADD CONSTRAINT "FK_a012eaf5c87c65da1deb5fdbfa3" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.moderation_log
    ADD CONSTRAINT "FK_a08ad074601d204e0f69da9a954" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.access_token
    ADD CONSTRAINT "FK_a3ff16c90cc87a82a0b5959e560" FOREIGN KEY ("appId") REFERENCES public.app(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.promo_read
    ADD CONSTRAINT "FK_a46a1a603ecee695d7db26da5f4" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.follow_request
    ADD CONSTRAINT "FK_a7fd92dd6dc519e6fb435dd108f" FOREIGN KEY ("followerId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.abuse_user_report
    ADD CONSTRAINT "FK_a9021cc2e1feb5f72d3db6e9f5f" FOREIGN KEY ("targetUserId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.page
    ADD CONSTRAINT "FK_a9ca79ad939bf06066b81c9d3aa" FOREIGN KEY ("eyeCatchingImageId") REFERENCES public.drive_file(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.abuse_report_notification_recipient
    ADD CONSTRAINT "FK_abuse_report_notification_recipient_systemWebhookId" FOREIGN KEY ("systemWebhookId") REFERENCES public.system_webhook(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.abuse_report_notification_recipient
    ADD CONSTRAINT "FK_abuse_report_notification_recipient_userId1" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.abuse_report_notification_recipient
    ADD CONSTRAINT "FK_abuse_report_notification_recipient_userId2" FOREIGN KEY ("userId") REFERENCES public.user_profile("userId") ON DELETE CASCADE;

ALTER TABLE ONLY public.page
    ADD CONSTRAINT "FK_ae1d917992dd0c9d9bbdad06c4a" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.poll_vote
    ADD CONSTRAINT "FK_aecfbd5ef60374918e63ee95fa7" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT "FK_afc64b53f8db3707ceb34eb28e2" FOREIGN KEY ("bannerId") REFERENCES public.drive_file(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.gallery_like
    ADD CONSTRAINT "FK_b1cb568bfe569e47b7051699fc8" FOREIGN KEY ("postId") REFERENCES public.gallery_post(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_approval
    ADD CONSTRAINT "FK_b1d46037f23d170da5c05fdf755" FOREIGN KEY ("otherId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.registration_ticket
    ADD CONSTRAINT "FK_b6f93f2f30bdbb9a5ebdc7c7189" FOREIGN KEY ("usedById") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_list
    ADD CONSTRAINT "FK_b7fcefbdd1c18dce86687531f99" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.drive_file
    ADD CONSTRAINT "FK_bb90d1956dafc4068c28aa7560a" FOREIGN KEY ("folderId") REFERENCES public.drive_folder(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.registration_ticket
    ADD CONSTRAINT "FK_beba993576db0261a15364ea96e" FOREIGN KEY ("createdById") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_note_pining
    ADD CONSTRAINT "FK_bfbc6f79ba4007b4ce5097f08d6" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.auth_session
    ADD CONSTRAINT "FK_c072b729d71697f959bde66ade0" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_room_membership
    ADD CONSTRAINT "FK_c25143ebab714e930aeca1c0e8d" FOREIGN KEY ("roomId") REFERENCES public.chat_room(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.meta
    ADD CONSTRAINT "FK_c80e4079d632f95eac06a9d28cc" FOREIGN KEY ("rootUserId") REFERENCES public."user"(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.user_list_membership
    ADD CONSTRAINT "FK_cddcaf418dc4d392ecfcca842a7" FOREIGN KEY ("userListId") REFERENCES public.user_list(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.page_like
    ADD CONSTRAINT "FK_cf8782626dced3176038176a847" FOREIGN KEY ("pageId") REFERENCES public.page(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.channel_favorite
    ADD CONSTRAINT "FK_d3ca0db011b75ac2a940a2337d2" FOREIGN KEY ("channelId") REFERENCES public.channel(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_room_membership
    ADD CONSTRAINT "FK_d99c5279460fb77ef58c596ce51" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.poll
    ADD CONSTRAINT "FK_da851e06d0dfe2ef397d8b1bf1b" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.role_assignment
    ADD CONSTRAINT "FK_db5b72c16227c97ca88734d5c2b" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.auth_session
    ADD CONSTRAINT "FK_dbe037d4bddd17b03a1dc778dee" FOREIGN KEY ("appId") REFERENCES public.app(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.reversi_matching
    ADD CONSTRAINT "FK_e247b23a3c9b45f89ec1299d066" FOREIGN KEY ("childId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.promo_note
    ADD CONSTRAINT "FK_e263909ca4fe5d57f8d4230dd5c" FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note_draft
    ADD CONSTRAINT "FK_e4983f28b4b18b03491536052f5" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.clip_note
    ADD CONSTRAINT "FK_ebe99317bbbe9968a0c6f579adf" FOREIGN KEY ("clipId") REFERENCES public.clip(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.muting
    ADD CONSTRAINT "FK_ec96b4fed9dae517e0dbbe0675c" FOREIGN KEY ("muteeId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_message
    ADD CONSTRAINT "FK_f006b8a76efd1abf9f221c175ce" FOREIGN KEY ("toRoomId") REFERENCES public.chat_room(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_room
    ADD CONSTRAINT "FK_f0d8ad64243fa2ca2800da0dfd6" FOREIGN KEY ("ownerId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.role_assignment
    ADD CONSTRAINT "FK_f0de67fd09cd3cd0aabca79994d" FOREIGN KEY ("roleId") REFERENCES public.role(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note
    ADD CONSTRAINT "FK_f22169eb10657bded6d875ac8f9" FOREIGN KEY ("channelId") REFERENCES public.channel(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.webhook
    ADD CONSTRAINT "FK_f272c8c8805969e6a6449c77b3c" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_keypair
    ADD CONSTRAINT "FK_f4853eb41ab722fe05f81cedeb6" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.drive_folder
    ADD CONSTRAINT "FK_f4fc06e49c0171c85f1c48060d2" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.reversi_game
    ADD CONSTRAINT "FK_f7467510c60a45ce5aca6292743" FOREIGN KEY ("user1Id") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.registry_item
    ADD CONSTRAINT "FK_fb9d21ba0abb83223263df6bcb3" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.clip_favorite
    ADD CONSTRAINT "FK_fce61c7986cee54393e79f1d849" FOREIGN KEY ("clipId") REFERENCES public.clip(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.chat_message
    ADD CONSTRAINT "FK_fd0f9a4879430239715ad4f8e2a" FOREIGN KEY ("fileId") REFERENCES public.drive_file(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.announcement
    ADD CONSTRAINT "FK_fd25dfe3da37df1715f11ba6ec8" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_security_key
    ADD CONSTRAINT "FK_ff9ca3b5f3ee3d0681367a9b447" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.arcade_game
    ADD CONSTRAINT "arcade_game_userId_fkey" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.drive_upload_part
    ADD CONSTRAINT drive_upload_part_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.drive_upload_session(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.followed_tag
    ADD CONSTRAINT "followed_tag_userId_fkey" FOREIGN KEY ("userId") REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mastodon_report
    ADD CONSTRAINT "mastodon_report_reportId_fkey" FOREIGN KEY ("reportId") REFERENCES public.abuse_user_report(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mcp_oauth_authorization
    ADD CONSTRAINT mcp_oauth_authorization_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.mcp_oauth_client(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mcp_oauth_code
    ADD CONSTRAINT mcp_oauth_code_access_token_id_fkey FOREIGN KEY (access_token_id) REFERENCES public.access_token(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mcp_oauth_code
    ADD CONSTRAINT mcp_oauth_code_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.mcp_oauth_client(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mcp_oauth_code
    ADD CONSTRAINT mcp_oauth_code_user_id_fkey FOREIGN KEY (user_id) REFERENCES public."user"(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mcp_oauth_token
    ADD CONSTRAINT mcp_oauth_token_access_token_id_fkey FOREIGN KEY (access_token_id) REFERENCES public.access_token(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.mcp_oauth_token
    ADD CONSTRAINT mcp_oauth_token_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.mcp_oauth_client(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.note_edit
    ADD CONSTRAINT note_edit_note_fkey FOREIGN KEY ("noteId") REFERENCES public.note(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.reaction_outbox
    ADD CONSTRAINT reaction_outbox_note_id_fkey FOREIGN KEY (note_id) REFERENCES public.note(id) ON DELETE CASCADE;


-- Updater task summaries and append-only audit records (migration 0012).
CREATE TABLE public.updater_task (
    id character varying(32) NOT NULL,
    kind character varying(16) NOT NULL,
    state character varying(32) NOT NULL,
    "fromVersion" character varying(128) NOT NULL,
    "toVersion" character varying(128) NOT NULL,
    channel character varying(16) NOT NULL,
    "operatorId" character varying(32) NOT NULL,
    "manifestSha256" character varying(64) DEFAULT ''::character varying NOT NULL,
    "packageSha256" character varying(64) DEFAULT ''::character varying NOT NULL,
    "backupPath" text,
    "errorCode" character varying(128),
    "createdAt" timestamp with time zone NOT NULL,
    "updatedAt" timestamp with time zone NOT NULL,
    "startedAt" timestamp with time zone,
    "finishedAt" timestamp with time zone
);

CREATE TABLE public.updater_task_audit (
    id bigint NOT NULL,
    "taskId" character varying(32) NOT NULL,
    "actorUserId" character varying(32),
    action character varying(64) NOT NULL,
    "fromState" character varying(32) DEFAULT ''::character varying NOT NULL,
    "toState" character varying(32) NOT NULL,
    "errorCode" character varying(128),
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.updater_task_audit_id_seq
    AS bigint
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.updater_task_audit_id_seq OWNED BY public.updater_task_audit.id;

CREATE INDEX updater_task_created_at_idx ON public.updater_task USING btree ("createdAt" DESC, id DESC);

CREATE UNIQUE INDEX updater_task_one_active_idx ON public.updater_task USING btree ((1)) WHERE ((state)::text <> ALL ((ARRAY['succeeded'::character varying, 'failed'::character varying, 'rolled_back'::character varying])::text[]));

CREATE INDEX updater_task_audit_task_id_idx ON public.updater_task_audit USING btree ("taskId", "createdAt" DESC, id DESC);

CREATE FUNCTION public.updater_task_audit_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'updater_task_audit is append-only';
END;
$$;

CREATE TRIGGER updater_task_audit_no_update_delete BEFORE UPDATE OR DELETE ON public.updater_task_audit FOR EACH ROW EXECUTE FUNCTION public.updater_task_audit_append_only();

ALTER TABLE ONLY public.updater_task
    ADD CONSTRAINT updater_task_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.updater_task
    ADD CONSTRAINT updater_task_kind_check CHECK (((kind)::text = ANY ((ARRAY['upgrade'::character varying, 'rollback'::character varying])::text[])));

ALTER TABLE ONLY public.updater_task
    ADD CONSTRAINT updater_task_state_check CHECK (((state)::text = ANY ((ARRAY['pending'::character varying, 'preparing'::character varying, 'backing_up'::character varying, 'downloading'::character varying, 'verifying'::character varying, 'migrating'::character varying, 'switching'::character varying, 'verifying_health'::character varying, 'succeeded'::character varying, 'failed'::character varying, 'rolled_back'::character varying])::text[])));

ALTER TABLE ONLY public.updater_task_audit
    ADD CONSTRAINT updater_task_audit_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.updater_task_audit
    ADD CONSTRAINT updater_task_audit_task_id_fkey FOREIGN KEY ("taskId") REFERENCES public.updater_task(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.updater_task_audit ALTER COLUMN id SET DEFAULT nextval('public.updater_task_audit_id_seq'::regclass);


CREATE TABLE public.novel_book (
    id character varying(32) PRIMARY KEY,
    author_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    title character varying(150) NOT NULL,
    description character varying(2000) DEFAULT '' NOT NULL,
    cover_file_id character varying(32) REFERENCES public.drive_file(id) ON DELETE SET NULL,
    draft boolean DEFAULT false NOT NULL
);
CREATE INDEX novel_book_author_idx ON public.novel_book (author_id, id);

CREATE TABLE public.novel_volume (
    id character varying(32) PRIMARY KEY,
    author_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    title character varying(150) NOT NULL,
    position integer DEFAULT 1 NOT NULL
);
CREATE INDEX novel_volume_book_idx ON public.novel_volume (book_id, id);
CREATE INDEX novel_volume_author_idx ON public.novel_volume (author_id, id);
CREATE INDEX novel_volume_book_position_idx ON public.novel_volume (book_id, position, id);

CREATE TABLE public.novel (
    id character varying(32) PRIMARY KEY,
    author_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    volume_id character varying(32) REFERENCES public.novel_volume(id) ON DELETE SET NULL,
    title character varying(150) NOT NULL,
    series character varying(100) DEFAULT '' NOT NULL,
    body text NOT NULL,
    afterword text DEFAULT '' NOT NULL,
    draft boolean NOT NULL,
    position integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE INDEX novel_author_idx ON public.novel (author_id, id);
CREATE INDEX novel_public_idx ON public.novel (id) WHERE NOT draft;
CREATE INDEX novel_book_chapter_idx ON public.novel (book_id, id);
CREATE INDEX novel_book_position_idx ON public.novel (book_id, position, id);
CREATE INDEX novel_volume_chapter_idx ON public.novel (volume_id, id);

CREATE TABLE public.novel_bookshelf (
    id character varying(32) PRIMARY KEY,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX novel_bookshelf_user_book_idx ON public.novel_bookshelf (user_id, book_id);
CREATE INDEX novel_bookshelf_user_idx ON public.novel_bookshelf (user_id, id DESC);

CREATE TABLE public.novel_reading_progress (
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    chapter_id character varying(32) NOT NULL REFERENCES public.novel(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    position integer DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (user_id, chapter_id),
    CONSTRAINT novel_reading_progress_position_check CHECK (position >= 0 AND position <= 10000)
);
CREATE INDEX novel_reading_progress_book_idx
    ON public.novel_reading_progress (user_id, book_id, updated_at DESC);

CREATE TABLE public.novel_comment (
    id character varying(32) PRIMARY KEY,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    book_id character varying(32) NOT NULL REFERENCES public.novel_book(id) ON DELETE CASCADE,
    chapter_id character varying(32) REFERENCES public.novel(id) ON DELETE CASCADE,
    kind character varying(16) NOT NULL,
    paragraph_index integer,
    body text DEFAULT '' NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    reply_id character varying(32) REFERENCES public.novel_comment(id) ON DELETE SET NULL,
    CONSTRAINT novel_comment_body_check CHECK (char_length(body) <= 2000),
    CONSTRAINT novel_comment_paragraph_check CHECK (paragraph_index IS NULL OR paragraph_index >= 0),
    CONSTRAINT novel_comment_target_check CHECK (
        (kind = 'book' AND chapter_id IS NULL AND paragraph_index IS NULL)
        OR (kind = 'paragraph' AND chapter_id IS NOT NULL AND paragraph_index IS NOT NULL)
        OR (kind = 'chapter' AND chapter_id IS NOT NULL AND paragraph_index IS NULL)
    )
);
CREATE INDEX novel_comment_book_idx ON public.novel_comment (book_id, id DESC) WHERE kind = 'book';
CREATE INDEX novel_comment_paragraph_idx ON public.novel_comment (chapter_id, paragraph_index, id) WHERE kind = 'paragraph';
CREATE INDEX novel_comment_chapter_idx ON public.novel_comment (chapter_id, id DESC) WHERE kind = 'chapter';
CREATE INDEX novel_comment_user_idx ON public.novel_comment (user_id, id DESC);
CREATE INDEX novel_comment_reply_idx ON public.novel_comment (reply_id) WHERE reply_id IS NOT NULL;

CREATE TABLE public.novel_comment_like (
    comment_id character varying(32) NOT NULL REFERENCES public.novel_comment(id) ON DELETE CASCADE,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    PRIMARY KEY (comment_id, user_id)
);
CREATE INDEX novel_comment_like_user_idx ON public.novel_comment_like (user_id);

CREATE TABLE public.novel_afterword_reaction (
    novel_id character varying(32) NOT NULL REFERENCES public.novel(id) ON DELETE CASCADE,
    user_id character varying(32) NOT NULL REFERENCES public."user"(id) ON DELETE CASCADE,
    reaction character varying(128) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (novel_id, user_id)
);
CREATE INDEX novel_afterword_reaction_novel_idx ON public.novel_afterword_reaction (novel_id);
