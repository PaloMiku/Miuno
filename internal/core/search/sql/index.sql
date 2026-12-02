-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
CREATE INDEX CONCURRENTLY IF NOT EXISTS note_text_pgroonga
  ON note USING pgroonga (lower(text) pgroonga_text_full_text_search_ops_v2)
  WITH (tokenizer = 'TokenBigramSplitSymbolAlphaDigit');
