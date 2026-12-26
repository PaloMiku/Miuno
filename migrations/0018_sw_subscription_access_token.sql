-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

ALTER TABLE public.sw_subscription
    ADD COLUMN "accessTokenId" character varying(32);
CREATE INDEX "IDX_97efb48ec423a6c1ac4cd49f80" ON public.sw_subscription USING btree ("accessTokenId");
ALTER TABLE ONLY public.sw_subscription
    ADD CONSTRAINT "FK_97efb48ec423a6c1ac4cd49f801" FOREIGN KEY ("accessTokenId")
    REFERENCES public.access_token(id) ON DELETE CASCADE ON UPDATE NO ACTION;
