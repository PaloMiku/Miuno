-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The instance can send its mails through a provider other than SMTP. The
-- settings name the provider and the credentials of each service, while the
-- SMTP settings stay as the default of an instance that never chose one.

ALTER TABLE public.meta
    ADD COLUMN "emailProvider" character varying(32) DEFAULT 'smtp'::character varying NOT NULL,
    ADD COLUMN "resendApiKey" character varying(1024),
    ADD COLUMN "sendgridApiKey" character varying(1024),
    ADD COLUMN "mailgunApiKey" character varying(1024),
    ADD COLUMN "mailgunDomain" character varying(1024),
    ADD COLUMN "mailgunRegion" character varying(32) DEFAULT 'us'::character varying NOT NULL,
    ADD COLUMN "sesAccessKeyId" character varying(1024),
    ADD COLUMN "sesSecretAccessKey" character varying(1024),
    ADD COLUMN "sesRegion" character varying(64) DEFAULT 'us-east-1'::character varying NOT NULL;
