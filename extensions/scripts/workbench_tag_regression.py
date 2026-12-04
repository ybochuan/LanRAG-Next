"""Run TG-05 regressions and paired timings against real Windows Lite Shared binaries."""

import argparse
from contextlib import contextmanager, closing
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import secrets
import socket
import sqlite3
import statistics
import subprocess
import tempfile
import time
from urllib.parse import urlencode
import uuid

from e2e_test import HTTP, free_port, new_password, wait_health
from native_tag_e2e import wait_for
from native_tag_windows_e2e import port_free


ROOT = Path(__file__).resolve().parents[2]
BASE = "1283639a"
CANDIDATE = "5475f8dd"
FILLER = 1200
TOTAL = FILLER + 5
HOST_PORT = 8090
RECONCILE = "1m"
OUTBOX_POLL = "1s"
LABELS = ("unknown", "stale", "purchase", "control", "ungrouped")


def doc_id(label):
    return str(uuid.uuid5(uuid.NAMESPACE_OID, "lanrag/tg05-regression/" + label))


def file_hash(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def login(http, account):
    response = http.api("POST", "/auth/login", account)
    http.token = response["token"]
    return response["active_tenant"]["id"]


def register(http, name):
    account = {"email": f"{name}-{uuid.uuid4().hex[:8]}@example.invalid", "password": new_password()}
    http.api("POST", "/auth/register", account | {"username": name})
    return account, login(http, account)


def seed_documents(db_path, tenant, kb, other, tags):
    purchase, control, _unused, deleted, foreign = tags
    states = [
        str(uuid.uuid5(uuid.NAMESPACE_OID, f"agentrag/native-tag/v1:{tenant}:{kb}:gov:state:{state}"))
        for state in ("active", "stale")
    ]
    active, stale = states
    titles = [(f"{number:04d} {label}", doc_id(label), kb) for number, label in enumerate(LABELS, 1)]
    titles.append(("0000 other", doc_id("other"), other))
    titles.extend((f"{number+10:04d} filler", doc_id(f"filler-{number}"), kb) for number in range(FILLER))
    with closing(sqlite3.connect(db_path, timeout=10)) as db, db:
        db.executemany(
            "INSERT INTO knowledges(id,tenant_id,knowledge_base_id,type,title,source,parse_status) "
            "VALUES (?,?,?,'file',?,'','pending')",
            [(id, tenant, scope, title) for title, id, scope in titles],
        )
        db.execute("UPDATE knowledge_tags SET deleted_at=CURRENT_TIMESTAMP WHERE id=?", (deleted,))
        native_tags = [(id, tenant, kb, f"gov:state:{state}") for id, state in zip(states, ("active", "stale"))]
        db.executemany("INSERT INTO knowledge_tags(id,tenant_id,knowledge_base_id,name) VALUES (?,?,?,?)", native_tags)
        db.executemany("INSERT INTO ext_kb_tag_mapping VALUES (?,?,?,?,1)",
                       [(str(owner), scope, name, id) for id, owner, scope, name in native_tags])
        memberships = [
            ("unknown", purchase), ("unknown", active), ("stale", control), ("stale", active),
            ("purchase", purchase), ("control", control), ("other", foreign),
        ]
        db.executemany("INSERT INTO knowledge_tag_relations(knowledge_id,tag_id) VALUES (?,?)",
                       [(doc_id(label), id) for label, id in memberships])
        for label, state in (("stale", "stale"), ("purchase", "active"), ("control", "active"), ("ungrouped", "active")):
            identity = (str(tenant), kb, doc_id(label))
            event = doc_id(f"event-{label}")
            db.execute(
                "INSERT INTO ext_lifecycle_events(event_id,tenant_id,knowledge_base_id,document_id,from_state,"
                "to_state,reason,occurred_at,stage,attempt,payload_json) "
                "VALUES (?,?,?,?,'',?,'fixture','2026-12-04T09:00:00Z','',0,'{}')",
                (event, *identity, state),
            )
            db.execute("INSERT INTO ext_lifecycle_current VALUES (?,?,?,?,?)", (*identity, state, event))
    return active, stale


def copy_snapshot(source, destination):
    with closing(sqlite3.connect(source.as_uri() + "?mode=ro", uri=True)) as original:
        with closing(sqlite3.connect(destination)) as copy:
            original.backup(copy)


def isolated_environment(profile, resources, web, credentials):
    inherited = {"SYSTEMROOT", "WINDIR", "PATH", "PATHEXT", "COMSPEC", "SYSTEMDRIVE"}
    env = {key: value for key, value in os.environ.items() if key.upper() in inherited}
    env_file = profile / "isolated.env"
    env_file.touch()
    return env | credentials | {
        "ENV_FILE": str(env_file), "DB_DRIVER": "sqlite", "DB_PATH": str(profile / "weknora.db"),
        "RETRIEVE_DRIVER": "sqlite", "LOCALAPPDATA": str(profile / "LocalAppData"),
        "APPDATA": str(profile / "AppData"), "XDG_CONFIG_HOME": str(profile / "preferences"),
        "USERPROFILE": str(profile), "TEMP": str(profile), "TMP": str(profile),
        "LOCAL_STORAGE_BASE_DIR": str(profile / "files"), "STORAGE_TYPE": "local",
        "STREAM_MANAGER_TYPE": "memory", "SERVER_HOST": "127.0.0.1", "WEKNORA_WEB_DIR": str(web),
        "JIEBA_DICT_DIR": str(resources / "jieba"), "NEO4J_ENABLE": "false", "ENABLE_GRAPH_RAG": "false",
        "WEKNORA_SANDBOX_MODE": "disabled", "DUCKDB_SKIP_EXTENSION_LOAD": "1",
        "SSRF_WHITELIST_EXTRA": "127.0.0.1", "LOG_PATH": "",
    }


@contextmanager
def owned_process(executable, env, profile, name, *arguments):
    with (profile / f"{name}.log").open("wb") as log:
        process = subprocess.Popen(
            [str(executable), *arguments], env=env, cwd=ROOT, stdout=log, stderr=log,
            stdin=subprocess.PIPE if arguments else subprocess.DEVNULL,
            creationflags=subprocess.CREATE_NO_WINDOW,
        )
        try:
            yield process
        finally:
            if process.stdin:
                process.stdin.close()
            elif process.poll() is None:
                process.terminate()
            try:
                process.wait(timeout=12)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)


@contextmanager
def core(executable, env, profile):
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    client = HTTP(f"http://127.0.0.1:{port}")
    with owned_process(executable, env | {"SERVER_PORT": str(port)}, profile, "core") as process:
        wait_health(client, process, client.base_url + "/health", 70)
        yield client


@contextmanager
def host(executable, env, profile, client, fixture):
    free_port(HOST_PORT)
    settings = {
        "AGENTRAG_MODE": "worker", "AGENTRAG_DB_MODE": "shared", "AGENTRAG_WEKNORA_URL": client.base_url,
        "AGENTRAG_WEKNORA_API_KEY": fixture["key"], "AGENTRAG_TENANT_ID": str(fixture["tenant"]),
        "AGENTRAG_KB_IDS": fixture["kb"], "AGENTRAG_CORRECTION_KB_IDS": "[]",
        "AGENTRAG_RECONCILE_INTERVAL": RECONCILE, "AGENTRAG_OUTBOX_POLL_INTERVAL": OUTBOX_POLL,
    }
    with owned_process(executable, env | settings, profile, "host", "-parent-stdin") as process:
        probe = HTTP(f"http://127.0.0.1:{HOST_PORT}")
        wait_health(probe, process, probe.base_url + "/readyz", 50)
        yield
    wait_for(lambda: port_free(HOST_PORT), timeout=20)


def seed_fixture(client, host_exe, env, profile):
    owner, tenant = register(client, "workbench-owner")
    kb = client.api("POST", "/knowledge-bases", {"name": "TG-05 synthetic", "type": "document"})["data"]["id"]
    other = client.api("POST", "/knowledge-bases", {"name": "Other synthetic KB", "type": "document"})["data"]["id"]
    tags = [
        client.api("POST", f"/knowledge-bases/{scope}/tags", {"name": label})["data"]["id"]
        for scope, label in ((kb, "Purchase"), (kb, "Control"), (kb, "Unused"), (kb, "Deleted"), (other, "Foreign"))
    ]
    key = client.api("POST", f"/tenants/{tenant}/api-keys", {
        "name": "workbench-fixture", "full_access": False, "knowledge_base_ids": [kb],
        "capabilities": ["retrieve", "ingest", "manage_kbs"],
    })["data"]["token"]
    fixture = {"owner": owner, "tenant": tenant, "kb": kb, "key": key}
    with host(host_exe, env, profile, client, fixture):
        active, stale = seed_documents(profile / "weknora.db", tenant, kb, other, tags)
    purchase, control, unused, deleted, foreign = tags
    return fixture | {
        "purchase": purchase, "control": control, "unused": unused, "deleted": deleted,
        "foreign": foreign, "active": active, "stale": stale,
    }


def workbench(page=1, size=2, **extra):
    return {"list_mode": "main", "page": page, "page_size": size, "sort_by": "title", "sort_order": "asc"} | extra


def filter_wire(**groups):
    return json.dumps({"version": 2, "groups": groups}, separators=(",", ":"))


def combined(fixture):
    return filter_wire(ordinary=[fixture["purchase"], fixture["control"]], state=[fixture["active"]])


def request(client, path, params):
    code, body = client.call("GET", client.base_url + "/api/v1" + path + "?" + urlencode(params), timeout=10)
    return code, json.loads(body)


def observed(status, body, native=False):
    if status != 200:
        # A rejection must not expose a payload or counts, including nested error details.
        forbidden = {"data", "total", "counts", "documents", "attachment_total", "orphan_total"}
        fields = set()
        pending = [body]
        while pending:
            value = pending.pop()
            if isinstance(value, dict):
                fields.update(forbidden.intersection(value))
                pending.extend(value.values())
            elif isinstance(value, list):
                pending.extend(value)
        return {"status": status, "exposed_fields": sorted(fields),
                "document_ids": [], "total": None}
    payload = body if native else body["data"]
    rows = payload["data"] if native else payload["documents"]
    return {"status": status, "document_ids": [row["id" if native else "document_id"] for row in rows],
            "total": payload["total"], "active": payload.get("counts", {}).get("active"),
            "applied": payload.get("tag_filter_applied", False),
            "version": [body.get("workbench_tag_filter_version"), payload.get("tag_filter_version")]}


def check_case(results, client, name, scope, path, params, labels, total, statuses=(200,), native=False, filtered=False):
    expected_ids = [doc_id(label) for label in labels]
    case = {"name": name, "scope": scope, "method": "GET", "path": path, "query": params,
            "expected": {"statuses": list(statuses), "document_ids": expected_ids, "total": total}}
    results.append(case)
    status, body = request(client, path, params)
    got = observed(status, body, native)
    case["actual"] = got
    ids = got["document_ids"]
    correct_ids = sorted(ids) == sorted(expected_ids) if native else ids == expected_ids
    correct = status in statuses and correct_ids and got["total"] == total
    if status != 200:
        correct = correct and not got["exposed_fields"] and not any(
            doc_id(label) in json.dumps(body) for label in LABELS + ("other",)
        )
    if status == 200 and not native:
        correct = correct and got["applied"] == filtered
        if filtered:
            correct = correct and got["version"] == [2, 2]
    if filtered and labels == ("purchase", "control"):
        correct = correct and got["active"] == 2
    case["passed"] = correct
    if not correct:
        raise AssertionError(f"{name}: expected {case['expected']}, got {got}")


def check_functional(results, client, fixture, candidate):
    kb = fixture["kb"]
    scope = {"account": "owner", "tenant": fixture["tenant"], "knowledge_base": kb}
    prefix = f"/knowledge-bases/{kb}"
    check_case(results, client, "v1-flat-or", scope, prefix + "/knowledge",
               {"tag_ids": f"{fixture['purchase']},{fixture['control']}", "page_size": 30},
               LABELS[:4], 4, native=True)
    path = prefix + "/lifecycle"
    check_case(results, client, "unfiltered-page-2", scope, path, workbench(2), LABELS[2:4], TOTAL)
    if not candidate:
        return
    check_case(results, client, "group-or-and-page-1", scope, path, workbench(tag_filter=combined(fixture)),
               LABELS[2:4], 2, filtered=True)
    check_case(results, client, "clear-after-filter", scope, path, workbench(), LABELS[:2], TOTAL)
    either_state = filter_wire(ordinary=[fixture["purchase"], fixture["control"]],
                               state=[fixture["active"], fixture["stale"]])
    check_case(results, client, "state-group-or", scope, path, workbench(size=3, tag_filter=either_state),
               LABELS[1:4], 3, filtered=True)
    check_case(results, client, "valid-zero-matches", scope, path,
               workbench(tag_filter=filter_wire(ordinary=[fixture["unused"]])), (), 0, filtered=True)
    for name, groups in (
        ("wrong-group-rejected", {"state": [fixture["purchase"]]}),
        ("soft-deleted-rejected", {"ordinary": [fixture["deleted"]]}),
        ("cross-library-rejected", {"ordinary": [fixture["foreign"]]}),
    ):
        check_case(results, client, name, scope, path, workbench(tag_filter=filter_wire(**groups)), (), None, (400,))


def check_share_revocation(results, owner, fixture):
    reader = HTTP(owner.base_url)
    _, tenant = register(reader, "workbench-reader")
    if tenant == fixture["tenant"]:
        raise AssertionError("Shared-access fixture requires a different tenant")
    kb = fixture["kb"]
    path = f"/knowledge-bases/{kb}/lifecycle"
    params = workbench(tag_filter=combined(fixture))
    scope = {"account": "reader", "tenant": tenant, "knowledge_base": kb, "owner_tenant": fixture["tenant"]}
    check_case(results, reader, "reader-before-grant", scope | {"grant": "none"}, path, params, (), None, (403, 404))
    org = owner.api("POST", "/organizations", {"name": "TG-05 Shared regression"})["data"]["id"]
    owner.api("POST", f"/organizations/{org}/invite", {"tenant_id": tenant, "role": "viewer"})
    shares = f"/knowledge-bases/{kb}/shares"
    grant = owner.api("POST", shares, {"organization_id": org, "permission": "viewer"})["data"]["id"]
    check_case(results, reader, "reader-with-share", scope | {"grant": "organization viewer"},
               path, params, LABELS[2:4], 2, filtered=True)
    owner.api("DELETE", f"{shares}/{grant}")
    # Reuse the reader's existing JWT. Only the KB share is removed.
    revoked = scope | {"grant": "revoked"}
    check_case(results, reader, "reader-after-revoke-filtered", revoked, path, params, (), None, (403, 404))
    check_case(results, reader, "reader-after-revoke-unfiltered", revoked, path, workbench(), (), None, (403, 404))
    reader.api("GET", f"/organizations/{org}")
    check_case(results, owner, "owner-after-revoke", scope | {"account": "owner", "tenant": fixture["tenant"]},
               path, params, LABELS[2:4], 2, filtered=True)


def measure(client, fixture, params, expected_ids, expected_total, warmup, samples):
    path = f"/knowledge-bases/{fixture['kb']}/lifecycle"
    times, errors, warmup_errors = [], [], []
    for number in range(warmup + samples):
        start = time.perf_counter_ns()
        try:
            status, body = request(client, path, params)
            elapsed = (time.perf_counter_ns() - start) / 1_000_000
            got = observed(status, body)
            filtered = "tag_filter" in params
            if (status != 200 or got["document_ids"] != expected_ids or got["total"] != expected_total
                    or got.get("applied") != filtered or (filtered and got.get("version") != [2, 2])):
                raise AssertionError(f"HTTP {status}, expected payload mismatch")
            if number >= warmup:
                times.append(elapsed)
        except (AssertionError, OSError, ValueError, KeyError, TypeError) as exc:
            error = {"attempt": number + 1, "kind": type(exc).__name__}
            (warmup_errors if number < warmup else errors).append(error)
    ordered = sorted(times)
    return {
        "attempts": samples, "samples": len(times), "warmup": warmup,
        "p50_ms": round(statistics.median(times), 2) if times else None,
        "p95_ms": round(ordered[math.ceil(len(times) * 0.95) - 1], 2) if times else None,
        "errors": len(errors), "warmup_errors": len(warmup_errors),
        "failure_details": errors, "warmup_failure_details": warmup_errors,
        "samples_ms": [round(item, 3) for item in times],
    }


def parse_arguments():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binaries", required=True, type=Path, help="directory with core/host-{1283639a,5475f8dd}.exe")
    parser.add_argument("--resources", required=True, type=Path, help="portable Lite resources containing jieba and web")
    parser.add_argument("--scratch", required=True, type=Path, help="parent directory for a new temporary test profile")
    parser.add_argument("--web", type=Path, help="existing Workbench Web build, for the optional browser fixture")
    parser.add_argument("--browser-script", type=Path, help="existing Playwright fixture reading the connection JSON on stdin")
    parser.add_argument("--warmup", type=int, default=10)
    parser.add_argument("--samples", type=int, default=40)
    args = parser.parse_args()
    if args.warmup < 1 or args.samples < 20:
        parser.error("use at least one warm-up and 20 samples per round")
    if os.name != "nt":
        parser.error("this regression uses Windows Lite executables")
    return args


def run(args):
    free_port(HOST_PORT)
    binaries, resources, scratch = (path.resolve() for path in (args.binaries, args.resources, args.scratch))
    executables = {rev: {role: binaries / f"{role}-{rev}.exe" for role in ("core", "host")}
                   for rev in (BASE, CANDIDATE)}
    web = args.web.resolve() if args.web else resources / "web"
    scratch.mkdir(parents=True, exist_ok=True)
    run_dir = Path(tempfile.mkdtemp(prefix="tg05-shared-", dir=scratch))
    credentials = {key: secrets.token_hex(32) for key in (
        "JWT_SECRET", "SYSTEM_SIGNING_KEY", "SYSTEM_AES_KEY", "AGENTRAG_MANAGEMENT_KEY", "AGENTRAG_INGEST_EVENT_KEY",
    )}
    report = {
        "profile": run_dir.name, "platform": platform.platform(), "processor": platform.processor(),
        "documents": TOTAL, "page_size": 20, "order": "title asc", "host_mode": "Shared",
        "reconcile": RECONCILE, "outbox_poll": OUTBOX_POLL, "percentile": "nearest-rank p95",
        "artifacts": {rev: {role: file_hash(path) for role, path in pair.items()} for rev, pair in executables.items()},
        "functional": {BASE: [], CANDIDATE: []}, "rounds": [],
    }
    report_path = run_dir / "report.json"
    print(f"report: {report_path}", flush=True)
    fixture_path = run_dir / "seed"
    fixture_path.mkdir()
    snapshot = fixture_path / "weknora.db"
    try:
        env = isolated_environment(fixture_path, resources, web, credentials)
        with core(executables[BASE]["core"], env, fixture_path) as client:
            fixture = seed_fixture(client, executables[BASE]["host"], env, fixture_path)

        @contextmanager
        def open_snapshot(rev, label):
            profile = run_dir / label
            profile.mkdir()
            copy_snapshot(snapshot, profile / "weknora.db")
            env = isolated_environment(profile, resources, web, credentials)
            with core(executables[rev]["core"], env, profile) as client:
                login(client, fixture["owner"])
                if client.api("GET", "/system/info")["data"]["edition"] != "lite":
                    raise AssertionError(f"{rev} is not Windows Lite")
                with host(executables[rev]["host"], env, profile, client, fixture):
                    yield client

        for rev in (BASE, CANDIDATE):
            with open_snapshot(rev, f"functional-{rev}") as client:
                check_functional(report["functional"][rev], client, fixture, rev == CANDIDATE)
                if rev == CANDIDATE:
                    check_share_revocation(report["functional"][rev], client, fixture)
                    if args.browser_script:
                        subprocess.run(
                            ["node", str(args.browser_script.resolve())], check=True, text=True, encoding="utf-8",
                            input=json.dumps({"origin": client.base_url, "token": client.token, "kb": fixture["kb"]}),
                            timeout=90,
                        )
            print(f"functional {rev} passed", flush=True)

        page_2 = [doc_id(f"filler-{number}") for number in range(15, 35)]
        matches = [doc_id("purchase"), doc_id("control")]
        for round_number in range(1, 4):
            # Alternate which revision runs first without competing for the fixed Host port.
            order = (CANDIDATE, BASE) if round_number % 2 == 0 else (BASE, CANDIDATE)
            for rev in order:
                with open_snapshot(rev, f"round-{round_number}-{rev}") as client:
                    result = {"revision": rev, "round": round_number, "unfiltered_page_2": measure(
                        client, fixture, workbench(2, 20), page_2, TOTAL, args.warmup, args.samples,
                    )}
                    if rev == CANDIDATE:
                        result["v2_page_1"] = measure(
                            client, fixture, workbench(1, 20, tag_filter=combined(fixture)),
                            matches, 2, args.warmup, args.samples,
                        )
                    report["rounds"].append(result)
                print(f"round {round_number} {rev} completed", flush=True)
    finally:
        report_path.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    return int(any(
        result["errors"] or result["warmup_errors"]
        for row in report["rounds"] for key, result in row.items() if key.endswith(("_page_1", "_page_2"))
    ))


if __name__ == "__main__":
    raise SystemExit(run(parse_arguments()))
