-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- OAuth 2.1 authorization for the MCP endpoint: dynamically registered
-- clients, short-lived authorization requests and codes, and the mapping
-- between an issued access token and its client and granted scope.

CREATE TABLE public.mcp_oauth_client (
    id varchar(64) NOT NULL,
    name varchar(128) NOT NULL,
    redirect_uris text[] NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT mcp_oauth_client_pkey PRIMARY KEY (id)
);

CREATE TABLE public.mcp_oauth_authorization (
    id varchar(128) NOT NULL,
    client_id varchar(64) NOT NULL,
    redirect_uri varchar(512) NOT NULL,
    scope text[] NOT NULL,
    state varchar(1024) NOT NULL DEFAULT '',
    code_challenge varchar(128) NOT NULL,
    resource varchar(512) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT mcp_oauth_authorization_pkey PRIMARY KEY (id),
    CONSTRAINT mcp_oauth_authorization_client_id_fkey FOREIGN KEY (client_id)
        REFERENCES public.mcp_oauth_client(id) ON DELETE CASCADE
);

CREATE INDEX mcp_oauth_authorization_expires_at_idx
    ON public.mcp_oauth_authorization (expires_at);

CREATE TABLE public.mcp_oauth_code (
    code_hash varchar(64) NOT NULL,
    client_id varchar(64) NOT NULL,
    user_id varchar(32) NOT NULL,
    redirect_uri varchar(512) NOT NULL,
    scope text[] NOT NULL,
    code_challenge varchar(128) NOT NULL,
    resource varchar(512) NOT NULL,
    access_token_id varchar(32) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT mcp_oauth_code_pkey PRIMARY KEY (code_hash),
    CONSTRAINT mcp_oauth_code_client_id_fkey FOREIGN KEY (client_id)
        REFERENCES public.mcp_oauth_client(id) ON DELETE CASCADE,
    CONSTRAINT mcp_oauth_code_user_id_fkey FOREIGN KEY (user_id)
        REFERENCES public."user"(id) ON DELETE CASCADE,
    CONSTRAINT mcp_oauth_code_access_token_id_fkey FOREIGN KEY (access_token_id)
        REFERENCES public.access_token(id) ON DELETE CASCADE
);

CREATE INDEX mcp_oauth_code_expires_at_idx
    ON public.mcp_oauth_code (expires_at);

CREATE TABLE public.mcp_oauth_token (
    access_token_id varchar(32) NOT NULL,
    client_id varchar(64) NOT NULL,
    scope text[] NOT NULL,
    resource varchar(512) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT mcp_oauth_token_pkey PRIMARY KEY (access_token_id),
    CONSTRAINT mcp_oauth_token_client_id_fkey FOREIGN KEY (client_id)
        REFERENCES public.mcp_oauth_client(id) ON DELETE CASCADE,
    CONSTRAINT mcp_oauth_token_access_token_id_fkey FOREIGN KEY (access_token_id)
        REFERENCES public.access_token(id) ON DELETE CASCADE
);

CREATE INDEX mcp_oauth_token_client_id_idx
    ON public.mcp_oauth_token (client_id);
