-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Remove the server-side AI feature: its provider and feature routing tables,
-- and the role policies that guarded it.
DROP TABLE IF EXISTS public.ai_feature_route;
DROP TABLE IF EXISTS public.ai_feature_setting;
DROP TABLE IF EXISTS public.ai_provider;

UPDATE public.meta
SET policies = policies - ARRAY['canUseAiTranslate', 'canUseAiSummary']::text[]
WHERE policies ?| ARRAY['canUseAiTranslate', 'canUseAiSummary']::text[];

UPDATE public.role
SET policies = policies - ARRAY['canUseAiTranslate', 'canUseAiSummary']::text[]
WHERE policies ?| ARRAY['canUseAiTranslate', 'canUseAiSummary']::text[];
