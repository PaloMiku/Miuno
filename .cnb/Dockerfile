# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only

FROM golang:1.26.11-bookworm

ARG VALKEY_VERSION=9.1.4

RUN set -eux; \
    apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        build-essential ca-certificates curl gnupg passwd xz-utils; \
    install -d /usr/share/postgresql-common/pgdg; \
    curl -fsSL https://www.postgresql.org/media/keys/ACCC4CF8.asc \
        -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc; \
    printf '%s\n' \
        'deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt bookworm-pgdg main' \
        > /etc/apt/sources.list.d/pgdg.list; \
    apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        postgresql-18 postgresql-client-18; \
    curl -fsSL "https://github.com/valkey-io/valkey/archive/refs/tags/${VALKEY_VERSION}.tar.gz" \
        -o /tmp/valkey.tar.gz; \
    mkdir /tmp/valkey-src; \
    tar -xzf /tmp/valkey.tar.gz --strip-components=1 -C /tmp/valkey-src; \
    make -C /tmp/valkey-src -j"$(nproc)" BUILD_TLS=no MALLOC=libc; \
    install -m 0755 /tmp/valkey-src/src/valkey-server /usr/local/bin/valkey-server; \
    install -m 0755 /tmp/valkey-src/src/valkey-cli /usr/local/bin/valkey-cli; \
    useradd --system --create-home --home-dir /var/lib/valkey \
        --shell /usr/sbin/nologin valkey; \
    rm -rf /tmp/valkey-src /tmp/valkey.tar.gz /var/lib/apt/lists/*

ENV PATH="/usr/lib/postgresql/18/bin:${PATH}"
