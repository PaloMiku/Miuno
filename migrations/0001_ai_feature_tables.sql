-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The settings of the AI provider and of its features live in tables of
-- their own, so that an administrator can configure them at runtime.

CREATE TABLE public.ai_provider (
    id character varying(32) NOT NULL,
    name character varying(128) NOT NULL,
    "baseUrl" character varying(1024) NOT NULL,
    "apiKey" character varying(1024) NOT NULL,
    "createdAt" timestamp with time zone DEFAULT now() NOT NULL,
    "updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ai_provider_base_url_check CHECK ((("baseUrl")::text ~ '^https?://'::text)),
    CONSTRAINT ai_provider_name_check CHECK (((name)::text <> ''::text)),
    CONSTRAINT ai_provider_pkey PRIMARY KEY (id),
    CONSTRAINT ai_provider_name_key UNIQUE (name)
);

CREATE TABLE public.ai_feature_route (
    feature character varying(64) NOT NULL,
    "position" integer NOT NULL,
    "providerId" character varying(32) NOT NULL,
    model character varying(256) NOT NULL,
    CONSTRAINT ai_feature_route_position_check CHECK (("position" >= 0)),
    CONSTRAINT ai_feature_route_pkey PRIMARY KEY (feature, "position"),
    CONSTRAINT ai_feature_route_provider_id_fkey FOREIGN KEY ("providerId") REFERENCES public.ai_provider(id) ON DELETE CASCADE
);

CREATE TABLE public.ai_feature_setting (
    feature character varying(64) NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    "limitPerHour" integer DEFAULT 10 NOT NULL,
    "maxInputChars" integer DEFAULT 6000 NOT NULL,
    "updatedAt" timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ai_feature_setting_limit_check CHECK (("limitPerHour" >= 0)),
    CONSTRAINT ai_feature_setting_max_input_check CHECK (("maxInputChars" > 0)),
    CONSTRAINT ai_feature_setting_pkey PRIMARY KEY (feature)
);
