#!/usr/bin/env python3
# SPDX-FileCopyrightText: Miuno
# SPDX-License-Identifier: AGPL-3.0-only
"""Run bounded end-to-end checks against the marked loopback DevLab only."""
import base64
import concurrent.futures
import hashlib
import http.client
import json
import os
from pathlib import Path
import subprocess
import threading
import time
from urllib.parse import urlsplit
from urllib.request import Request, urlopen

REPO = Path(__file__).resolve().parents[1]
ROOT = REPO / ".local" / "devlab"
APP_PORT = int(os.environ.get("MIUNO_DEVLAB_APP_PORT", "14000"))
PROFILE_PORT = int(os.environ.get("MIUNO_DEVLAB_PPROF_PORT", "19464"))
BASE = f"http://127.0.0.1:{APP_PORT}"
PROFILE = f"http://127.0.0.1:{PROFILE_PORT}"
MARKER = ROOT / ".miuno-devlab"


def ensure_root():
    if ROOT.is_symlink() or not ROOT.is_dir() or ROOT.resolve() != REPO / ".local" / "devlab":
        raise RuntimeError("DevLab root is missing or resolves outside its fixed path")
    if MARKER.is_symlink() or not MARKER.is_file() or MARKER.read_text().strip() != f"miuno-devlab-v1:{ROOT}":
        raise RuntimeError("DevLab marker missing or mismatched")


def request_json(path, payload=None, token=None, timeout=5):
    headers = {"Accept": "application/json"}
    data = None
    if payload is not None:
        data = json.dumps(payload).encode()
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = f"Bearer {token}"
    request = Request(BASE + path, data=data, headers=headers, method="POST" if payload is not None else "GET")
    with urlopen(request, timeout=timeout) as response:
        raw = response.read()
    return json.loads(raw) if raw else None


def token_for(username, password):
    result = request_json("/api/signin-flow", {"username": username, "password": password})
    if not result or result.get("finished") is not True or not result.get("i"):
        raise RuntimeError("local password sign-in did not finish")
    return result["i"]


def percentile(values, p):
    values = sorted(values)
    return values[min(len(values) - 1, max(0, int((len(values) - 1) * p + 0.999999)))]


def process_usage():
    pid_path = ROOT / "state" / "miuno.pid"
    pid = int(pid_path.read_text().strip())
    cmdline = Path(f"/proc/{pid}/cmdline").read_bytes().replace(b"\0", b" ").decode(errors="replace")
    if str(ROOT / "config" / "miuno.yml") not in cmdline:
        raise RuntimeError("refusing to sample a process not owned by DevLab")
    fields = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
    cpu_ticks = int(fields[11]) + int(fields[12])
    status = Path(f"/proc/{pid}/status").read_text().splitlines()
    values = {line.split(":", 1)[0]: line.split(":", 1)[1].strip() for line in status if ":" in line}
    return {
        "pid": pid,
        "cpuTicks": cpu_ticks,
        "rssKiB": int(values["VmRSS"].split()[0]),
        "threads": int(values["Threads"]),
    }


def main():
    ensure_root()
    secrets_dir = ROOT / "secrets"
    logs_dir = ROOT / "logs"
    secrets_dir.mkdir(mode=0o700, exist_ok=True)
    logs_dir.mkdir(mode=0o700, exist_ok=True)
    credentials_path = secrets_dir / "smoke.json"
    if credentials_path.is_symlink():
        raise RuntimeError("refusing symlink credentials file")
    if credentials_path.exists():
        raise RuntimeError("smoke credentials already exist; reset DevLab before a fresh smoke run")
    else:
        stamp = str(time.time_ns())[-10:]
        credentials = {
            "adminUsername": "dadmin" + stamp,
            "adminPassword": base64.urlsafe_b64encode(os.urandom(24)).decode().rstrip("="),
            "userUsername": "duser" + stamp,
            "userPassword": base64.urlsafe_b64encode(os.urandom(24)).decode().rstrip("="),
        }
        credentials_path.write_text(json.dumps(credentials, indent=2) + "\n")
        credentials_path.chmod(0o600)

    admin_created = request_json("/api/admin/accounts/create", {
        "username": credentials["adminUsername"],
        "password": credentials["adminPassword"],
    })
    if not admin_created or not admin_created.get("token"):
        raise RuntimeError("loopback first-account bootstrap did not return a token")
    admin = token_for(credentials["adminUsername"], credentials["adminPassword"])
    user_created = request_json("/api/admin/accounts/create", {
        "username": credentials["userUsername"],
        "password": credentials["userPassword"],
    }, admin)
    if not user_created or not user_created.get("token"):
        raise RuntimeError("administrator account creation did not return a token")
    # The sign-in endpoint allows one attempt per address per second.
    time.sleep(1.05)
    user = token_for(credentials["userUsername"], credentials["userPassword"])
    text = "DevLab smoke note " + str(time.time_ns())
    created = request_json("/api/notes/create", {"text": text, "visibility": "public"}, user)
    note = (created or {}).get("createdNote")
    note_id = (note or {}).get("id")
    if not note_id:
        raise RuntimeError("note creation did not return createdNote.id")
    timeline = request_json("/api/notes/timeline", {"limit": 20}, user)
    if not isinstance(timeline, list) or not any(item.get("id") == note_id for item in timeline):
        raise RuntimeError("timeline did not contain the new note")
    request_json("/api/notes/reactions/create", {"noteId": note_id, "reaction": "👍"}, admin)

    image = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l1sAAAAASUVORK5CYII=")
    boundary = "----miuno-devlab-smoke-" + str(time.time_ns())
    body = (
        f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"devlab-smoke.png\"\r\n"
        "Content-Type: image/png\r\n\r\n"
    ).encode() + image + f"\r\n--{boundary}--\r\n".encode()
    request = Request(BASE + "/api/drive/files/create", data=body, headers={
        "Authorization": f"Bearer {user}",
        "Content-Type": f"multipart/form-data; boundary={boundary}",
    }, method="POST")
    with urlopen(request, timeout=15) as response:
        uploaded = json.loads(response.read())
    file_url = (uploaded or {}).get("url")
    parsed = urlsplit(file_url or "")
    if parsed.scheme not in ("http", "https") or parsed.hostname not in ("127.0.0.1", "localhost") or parsed.port not in (None, APP_PORT):
        raise RuntimeError("uploaded file URL did not point to the DevLab loopback instance")
    local_path = parsed.path + (("?" + parsed.query) if parsed.query else "")
    with urlopen(BASE + local_path, timeout=10) as response:
        downloaded = response.read()
    if downloaded != image:
        raise RuntimeError("local storage upload/read bytes did not match")

    websocket = http.client.HTTPConnection("127.0.0.1", APP_PORT, timeout=5)
    websocket.request("GET", "/streaming?i=" + user, headers={
        "Host": f"127.0.0.1:{APP_PORT}", "Origin": BASE, "Connection": "Upgrade",
        "Upgrade": "websocket", "Sec-WebSocket-Version": "13",
        "Sec-WebSocket-Key": base64.b64encode(os.urandom(16)).decode(),
    })
    ws_response = websocket.getresponse()
    ws_status = ws_response.status
    websocket.close()
    if ws_status != 101:
        raise RuntimeError(f"streaming WebSocket handshake returned HTTP {ws_status}")

    latencies = []
    errors = 0
    request_count = 12
    usage_samples = [process_usage()]
    stop_sampler = threading.Event()

    def sample_usage():
        while not stop_sampler.wait(0.05):
            try:
                usage_samples.append(process_usage())
            except (FileNotFoundError, ProcessLookupError):
                return

    sampler = threading.Thread(target=sample_usage, daemon=True)
    sampler.start()
    started = time.perf_counter()
    deadline = started + 3.0
    schedule = [started + index * (3.0 / request_count) for index in range(request_count)]

    def read_timeline(at):
        delay = at - time.perf_counter()
        if delay > 0:
            time.sleep(delay)
        began = time.perf_counter()
        try:
            result = request_json("/api/notes/timeline", {"limit": 20}, user, timeout=8)
            if not isinstance(result, list):
                return (time.perf_counter() - began, False)
            return (time.perf_counter() - began, True)
        except Exception:
            return (time.perf_counter() - began, False)

    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        futures = [pool.submit(read_timeline, at) for at in schedule]
        for future in concurrent.futures.as_completed(futures):
            latency, ok = future.result()
            latencies.append(latency)
            errors += not ok
    duration = time.perf_counter() - started
    stop_sampler.set()
    sampler.join()
    usage_samples.append(process_usage())
    if not latencies or errors:
        raise RuntimeError(f"short HTTP load had {errors} errors over {len(latencies)} requests")

    cpu_path = logs_dir / "smoke-cpu.pprof"
    heap_path = logs_dir / "smoke-heap.pprof"
    for path in (cpu_path, heap_path):
        if path.is_symlink():
            raise RuntimeError(f"refusing symlink profile target {path.name}")
    with urlopen(PROFILE + "/debug/pprof/profile?seconds=1", timeout=15) as response:
        cpu_path.write_bytes(response.read())
    with urlopen(PROFILE + "/debug/pprof/heap", timeout=10) as response:
        heap_path.write_bytes(response.read())
    cpu_path.chmod(0o600)
    heap_path.chmod(0o600)

    subprocess.run(["bash", str(REPO / "scripts/devlab.sh"), "down"], cwd=REPO, check=True)
    subprocess.run(["bash", str(REPO / "scripts/devlab.sh"), "up"], cwd=REPO, check=True)
    token_for(credentials["userUsername"], credentials["userPassword"])
    request_json("/api/notes/timeline", {"limit": 1}, user)

    summary = {
        "result": "PASS",
        "bootstrap": "PASS",
        "adminLogin": "PASS",
        "userLogin": "PASS",
        "noteCreate": "PASS",
        "timelineRead": "PASS",
        "reactionCreate": "PASS",
        "localStorageUploadRead": "PASS",
        "websocketHandshakeStatus": ws_status,
        "httpLoad": {
            "seconds": round(duration, 3), "requests": len(latencies),
            "errors": errors, "rps": round(len(latencies) / duration, 2),
            "p50Ms": round(percentile(latencies, .50) * 1000, 2),
            "p95Ms": round(percentile(latencies, .95) * 1000, 2),
            "p99Ms": round(percentile(latencies, .99) * 1000, 2),
            "concurrency": 2,
        },
        "profiles": {"cpuBytes": cpu_path.stat().st_size, "heapBytes": heap_path.stat().st_size},
        "processResources": {
            "samples": len(usage_samples),
            "cpuSeconds": round((usage_samples[-1]["cpuTicks"] - usage_samples[0]["cpuTicks"]) / os.sysconf("SC_CLK_TCK"), 3),
            "rssStartKiB": usage_samples[0]["rssKiB"],
            "rssPeakKiB": max(sample["rssKiB"] for sample in usage_samples),
            "rssEndKiB": usage_samples[-1]["rssKiB"],
            "threadsPeak": max(sample["threads"] for sample in usage_samples),
        },
        "restart": "PASS",
        "credentials": "stored mode 0600 under DevLab root; excluded from report",
        "fileSha256": hashlib.sha256(downloaded).hexdigest(),
    }
    summary_path = logs_dir / "smoke-summary.json"
    if summary_path.is_symlink():
        raise RuntimeError("refusing symlink summary target")
    summary_path.write_text(json.dumps(summary, indent=2) + "\n")
    summary_path.chmod(0o600)
    print(json.dumps(summary, indent=2))


if __name__ == "__main__":
    ensure_root()
    main()
