#!/usr/bin/env python3
# SPDX-FileCopyrightText: misskey-go contributors
# SPDX-License-Identifier: AGPL-3.0-only

"""Compare two already running Miuno builds on the disposable Final Gate cluster."""

import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import random
import subprocess
import time
from urllib.parse import urlsplit

HOST = "127.0.0.1"
PG_PORT = 55496
REDIS_PORT = 55696
S3_PORT = 55596
VARIANTS = {"baseline": (35596, 35796, 1), "candidate": (35597, 35797, 2)}
SIZES = (512 << 10, 4 << 20, 32 << 20)
MIB = 1 << 20


def sql(database, query):
    return subprocess.check_output(
        ["psql", "-wXAt", "-v", "ON_ERROR_STOP=1",
         f"postgresql://gate_isolated@{HOST}:{PG_PORT}/{database}?sslmode=disable", "-c", query],
        text=True,
    ).strip()


def read(port, path, body=None, headers=None, method=None):
    conn = http.client.HTTPConnection(HOST, port, timeout=45)
    try:
        conn.request(method or ("GET" if body is None else "POST"), path, body, headers or {})
        res = conn.getresponse()
        return res.status, res.read()
    finally:
        conn.close()


def api(port, token, endpoint, values):
    code, raw = read(port, "/api/" + endpoint, json.dumps({"i": token, **values}),
                     {"Content-Type": "application/json"})
    if code not in (200, 204):
        raise RuntimeError(f"{endpoint}: HTTP {code}")
    return json.loads(raw) if raw else {}


def check_environment(directory, name, pid):
    config = directory / f"{name}.yaml"
    argv = Path(f"/proc/{pid}/cmdline").read_bytes().rstrip(b"\0").split(b"\0")
    if argv[1:] != [b"--config", os.fsencode(config)]:
        raise RuntimeError(f"{name}: expected explicit isolated configuration")
    port, debug_port, redis_db = VARIANTS[name]
    expected_config = f"""url: http://{HOST}:{port}
listen: {HOST}
port: {port}
db:
  host: {HOST}
  port: {PG_PORT}
  db: miuno_gate_{name}
  user: gate_isolated
  extra:
    sslmode: disable
  maxConns: 12
  minConns: 2
drive:
  folder: {directory}/{name}-files
redis:
  host: {HOST}
  port: {REDIS_PORT}
  db: {redis_db}
profile:
  varsAddr: {HOST}:{debug_port}
"""
    if config.read_text() != expected_config:
        raise RuntimeError(f"{name}: configuration differs from the disposable fixture")
    expected = (f"miuno_gate_{name}|gate_isolated|miuno_final_gate|"
                f"{HOST}|{PG_PORT}")
    database = f"miuno_gate_{name}"
    actual = sql(database, "select current_database(), current_user, current_setting('cluster_name'),"
                           " host(inet_server_addr()), inet_server_port()")
    if actual != expected:
        raise RuntimeError(f"{name}: database identity guard failed")


def token_for(port, database):
    token = sql(database, 'select u.token from "user" u join meta m on m."rootUserId" = u.id')
    if token:
        return token
    token = api(port, "", "admin/accounts/create", {
        "username": "final_gate_bench", "password": "isolated-final-gate-test-only",
    })["token"]
    deadline = time.monotonic() + 10
    while time.monotonic() < deadline:
        code, _ = read(port, "/api/admin/meta", json.dumps({"i": token}), {"Content-Type": "application/json"})
        if code == 200:
            return token
        time.sleep(0.25)
    raise RuntimeError("the fixture administrator could not authenticate")


def use_backend(port, token, name, kind):
    bucket = "miuno-gate-" + name
    if kind == "s3":
        # The bucket is created once and every group asks again; an emulator
        # that reports the existing bucket as a conflict is not a failure.
        if read(S3_PORT, "/" + bucket, method="PUT")[0] not in (200, 409):
            raise RuntimeError("cannot create disposable bucket")
    api(port, token, "admin/update-meta", {
        "useObjectStorage": kind == "s3", "objectStorageBucket": bucket,
        "objectStorageEndpoint": f"{HOST}:{S3_PORT}", "objectStorageRegion": "us-east-1",
        "objectStorageAccessKey": "test", "objectStorageSecretKey": "test",
        "objectStorageUseSSL": False, "objectStorageS3ForcePathStyle": True,
        "objectStorageSetPublicRead": True,
    })


def measure_sample(conn, app_port, token, kind, payload, serial, cold=False, folder=None):
    contents = payload[:-8] + serial.to_bytes(8, "little")
    boundary = "miuno-gate-fixed-multipart-boundary"
    headers = {"Content-Type": f"multipart/form-data; boundary={boundary}"}
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="i"\r\n\r\n{token}\r\n'
            f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="sample.bin"\r\n'
            f'Content-Type: application/octet-stream\r\n\r\n').encode() + contents + f"\r\n--{boundary}--\r\n".encode()
    started = time.perf_counter_ns()
    conn.request("POST", "/api/drive/files/create", body, headers)
    res = conn.getresponse()
    raw = res.read()
    upload = time.perf_counter_ns() - started
    if res.status != 200:
        raise RuntimeError(f"upload HTTP {res.status}: {json.loads(raw).get('error', {}).get('code')}")
    file = json.loads(raw)
    url = urlsplit(file["url"])
    target_port = app_port if kind == "local" else S3_PORT
    if url.hostname != HOST or url.port != target_port or url.scheme != "http":
        raise RuntimeError("download escaped the disposable services")
    if cold and kind == "local":
        target = folder / Path(url.path).name
        descriptor = os.open(target, os.O_RDONLY)
        try:
            os.posix_fadvise(descriptor, 0, 0, os.POSIX_FADV_DONTNEED)
        finally:
            os.close(descriptor)
    download = conn if kind == "local" else http.client.HTTPConnection(HOST, S3_PORT, timeout=45)
    try:
        started = time.perf_counter_ns()
        download.request("GET", url.path)
        res = download.getresponse()
        first_byte = res.read(1)
        first_ns = time.perf_counter_ns() - started
        digest = hashlib.sha256(first_byte)
        received = len(first_byte)
        while chunk := res.read(256 << 10):
            received += len(chunk)
            digest.update(chunk)
        complete = time.perf_counter_ns() - started
        if res.status != 200 or received != len(contents) or digest.digest() != hashlib.sha256(contents).digest():
            raise RuntimeError(f"wrong download status or bytes, HTTP {res.status}")
        return {"upload": upload / 1e6, "first_byte": first_ns / 1e6, "download": complete / 1e6}
    finally:
        if download is not conn:
            download.close()


def resource_snapshot(pid, debug_port, database):
    stat = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
    cpu = (int(stat[11]) + int(stat[12])) / os.sysconf("SC_CLK_TCK")
    code, raw = read(debug_port, "/debug/vars")
    if code != 200:
        raise RuntimeError("expvar is unavailable")
    allocation = json.loads(raw)["memstats"]["TotalAlloc"]
    commands = int(sql(database, "select coalesce(sum(calls),0) from pg_stat_statements "
                                 "where dbid=(select oid from pg_database where datname=current_database()) "
                                 "and query not like '%pg_stat_statements%'"))
    return {"cpu_sec": cpu, "allocated_bytes": allocation, "sql_calls": commands}


def reset_rate_limit(redis_db):
    command = ["redis-cli", "-h", HOST, "-p", str(REDIS_PORT), "-n", str(redis_db)]
    keys = subprocess.check_output(command + ["--scan", "--pattern", "*drive/files/*"], text=True).splitlines()
    if keys:
        subprocess.run(command + ["DEL", *keys], stdout=subprocess.DEVNULL, check=True)


def measure_group(name, pid, kind, size, round_index, count, cold=False, directory=None):
    port, debug_port, redis_db = VARIANTS[name]
    database = f"miuno_gate_{name}"
    token = token_for(port, database)
    use_backend(port, token, name, kind)
    reset_rate_limit(redis_db)
    payload = random.Random(size + round_index).randbytes(size)
    serial = (round_index + int(kind == "s3") * 10) * 1000
    conn = http.client.HTTPConnection(HOST, port, timeout=45)
    samples = []
    failures = []
    try:
        folder = directory / f"{name}-files"
        for i in range(3):
            measure_sample(conn, port, token, kind, payload, serial + i, cold, folder)
        before = resource_snapshot(pid, debug_port, database)
        for i in range(count):
            try:
                samples.append(measure_sample(conn, port, token, kind, payload, serial + i + 3, cold, folder))
            except (RuntimeError, OSError, http.client.HTTPException) as exc:
                failures.append(str(exc))
                conn.close()
        after = resource_snapshot(pid, debug_port, database)
    finally:
        conn.close()
    return {"version": name, "kind": kind, "size_bytes": size, "round": round_index,
            "samples_ms": samples, "failures": failures, "cold": cold,
            "resources": {key: after[key] - before[key] for key in before}}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    parser.add_argument("baseline_pid", type=int)
    parser.add_argument("candidate_pid", type=int)
    parser.add_argument("--samples", type=int, default=20)
    parser.add_argument("--rounds", type=int, default=3)
    parser.add_argument("--kinds", default="local,s3")
    parser.add_argument("--cold", action="store_true")
    args = parser.parse_args()
    directory = args.directory.resolve()
    pids = dict(zip(VARIANTS, (args.baseline_pid, args.candidate_pid)))
    for name, pid in pids.items():
        check_environment(directory, name, pid)
        sql(f"miuno_gate_{name}", "CREATE EXTENSION IF NOT EXISTS pg_stat_statements")
    # The two Redis databases are owned by this measurement and must reside in
    # the same disposable instance as the application fixtures.
    redis_dir = subprocess.check_output(
        ["redis-cli", "-h", HOST, "-p", str(REDIS_PORT), "--raw", "CONFIG", "GET", "dir"], text=True,
    ).splitlines()
    if redis_dir != ["dir", str(directory)]:
        raise RuntimeError("Redis identity guard failed")
    order = 0
    for round_index in range(args.rounds):
        for kind in args.kinds.split(","):
            for size in SIZES:
                # The order alternates at every group, so a machine that warms
                # or cools over the run does not favour one variant.
                names = tuple(VARIANTS) if order % 2 == 0 else tuple(reversed(VARIANTS))
                order += 1
                for name in names:
                    row = measure_group(name, pids[name], kind, size, round_index,
                                        args.samples, args.cold, directory)
                    print(json.dumps(row), flush=True)


if __name__ == "__main__":
    main()
