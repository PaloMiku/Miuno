-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Remove the native note lottery feature.
DROP TABLE IF EXISTS public.note_lottery_winner;
DROP TABLE IF EXISTS public.note_lottery_snapshot_entry;
DROP TABLE IF EXISTS public.note_lottery_participant;
DROP TABLE IF EXISTS public.note_lottery_notification_outbox;
DROP TABLE IF EXISTS public.note_lottery_audit;
DROP TABLE IF EXISTS public.note_lottery;
DROP FUNCTION IF EXISTS public.note_lottery_immutable_row();

UPDATE public.meta
SET policies = policies - 'enableNoteLottery'
WHERE policies ? 'enableNoteLottery';

UPDATE public.role
SET policies = policies - ARRAY['canCreateNoteLottery', 'noteLotteryLimit', 'noteLotteryMaxDuration', 'noteLotteryMaxWinners', 'noteLotteryMinAccountAge']::text[]
WHERE policies ?| ARRAY['canCreateNoteLottery', 'noteLotteryLimit', 'noteLotteryMaxDuration', 'noteLotteryMaxWinners', 'noteLotteryMinAccountAge']::text[];
