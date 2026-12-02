-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Previous versions saved remote users without registering their instances.
-- Preserve existing moderation settings while rebuilding the user count.
INSERT INTO public.instance (id, "firstRetrievedAt", host, "usersCount")
SELECT left(min(u.id), 8) || left(md5(u.host), 24), now(), u.host, count(*)::integer
FROM public."user" AS u
WHERE u.host IS NOT NULL AND u.host <> ''
GROUP BY u.host
ON CONFLICT (host) DO UPDATE SET "usersCount" = EXCLUDED."usersCount";

UPDATE public.instance AS i
SET "followingCount" = (SELECT count(*) FROM public.following AS f WHERE f."followeeHost" IS NULL AND f."followerHost" = i.host),
    "followersCount" = (SELECT count(*) FROM public.following AS f WHERE f."followerHost" IS NULL AND f."followeeHost" = i.host);
