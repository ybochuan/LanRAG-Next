"""Exercise classified native tags with isolated Core and Extension Host processes."""

import argparse
from contextlib import closing
import json
import os
from pathlib import Path
import secrets
import socket
import sqlite3
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[2]


def wait_for(predicate, timeout=45):
    until = time.monotonic() + timeout
    while time.monotonic() < until:
        try:
            if result := predicate():
                return result
        except (OSError, sqlite3.Error):
            pass
        time.sleep(0.25)
    raise RuntimeError("timed out waiting for isolated fixture")


def run(mode, core_binary, host_binary, scratch, shadow_binary=None):
    profile = Path(tempfile.mkdtemp(prefix=f"tag-{mode}-", dir=scratch))
    native = profile / "core.db"
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    base = f"http://127.0.0.1:{port}"
    envfile = profile / "test.env"
    envfile.touch()
    env = {k: v for k, v in os.environ.items() if not k.startswith("AGENTRAG_")}
    env.update(ENV_FILE=str(envfile), DB_DRIVER="sqlite", DB_PATH=str(native), RETRIEVE_DRIVER="sqlite",
               STORAGE_TYPE="local", LOCAL_STORAGE_BASE_DIR=str(profile / "files"), STREAM_MANAGER_TYPE="memory",
               SERVER_HOST="127.0.0.1", SERVER_PORT=str(port), WEKNORA_WEB_DIR=str(ROOT / "web"), NEO4J_ENABLE="false",
               ENABLE_GRAPH_RAG="false", WEKNORA_SANDBOX_MODE="disabled", LOG_PATH="", JWT_SECRET=secrets.token_hex(32),
               SYSTEM_SIGNING_KEY=secrets.token_hex(32), AGENTRAG_MANAGEMENT_KEY=secrets.token_hex(32))
    processes = []
    token = ""

    def request(method, path, data=None, headers=None, expected=200, origin=base):
        final = {"Accept": "application/json"}
        if data is not None:
            final["Content-Type"] = "application/json"
        if token and headers is None:
            final["Authorization"] = "Bearer " + token
        final.update(headers or {})
        payload = None if data is None else json.dumps(data).encode()
        req = urllib.request.Request(origin + path, data=payload, headers=final, method=method)
        try:
            with urllib.request.urlopen(req, timeout=4) as response:
                status, body = response.status, response.read()
        except urllib.error.HTTPError as ex:
            status, body = ex.code, ex.read()
        if status not in ([expected] if isinstance(expected, int) else expected):
            raise RuntimeError(f"{method} {path}: expected {expected}, got {status}; fixture response {body[:240]!r}")
        return json.loads(body) if body else {}

    def api(method, path, data=None, **kwargs):
        return request(method, "/api/v1" + path, data, **kwargs)

    def start(binary, overrides, logfile):
        with (profile / logfile).open("wb") as log:
            p = subprocess.Popen([str(binary)], cwd=ROOT, env=env | overrides, stdout=log, stderr=log,
                                 creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        processes.append(p)
        return p

    try:
        core = start(core_binary, {}, "core-bootstrap.log")
        wait_for(lambda: request("GET", "/health", headers={}).get("status") == "ok")
        email = f"tag-{uuid.uuid4().hex[:8]}@example.invalid"
        account = {"username": "tag-smoke", "email": email, "password": "Lr7!" + secrets.token_hex(8)}
        api("POST", "/auth/register", account, expected=(200, 201))
        token = api("POST", "/auth/login", {k: account[k] for k in ("email", "password")})["token"]
        kb = api("POST", "/knowledge-bases", {"name": "tag-smoke", "type": "document"}, expected=(200, 201))["data"]
        tenant, kb_id = kb["tenant_id"], kb["id"]
        api_path = "/knowledge-bases/" + kb_id + "/tags"
        key = api("POST", f"/tenants/{tenant}/api-keys", {"name": "tag-smoke-worker", "full_access": False,
                  "knowledge_base_ids": [kb_id], "capabilities": ["retrieve", "ingest", "manage_kbs"]}, expected=(200, 201))["data"]
        ordinary = api("POST", api_path, {"name": "Risk"}, expected=(200, 201))["data"]["id"]
        core.terminate()
        core.wait(timeout=10)
        doc, target = str(uuid.uuid4()), str(uuid.uuid4())
        with sqlite3.connect(native) as db:
            db.executemany("INSERT INTO knowledges(id,tenant_id,knowledge_base_id,type,title,source,parse_status,file_name,file_hash) "
                           "VALUES (?,?,?,'file','isolated tag fixture','','completed','fixture.txt',?)",
                           [(doc, tenant, kb_id, "a" * 64), (target, tenant, kb_id, "b" * 64)])
            db.execute("INSERT INTO knowledge_tag_relations(knowledge_id,tag_id) VALUES (?,?)", (doc, ordinary))
        scope = {"AGENTRAG_NATIVE_TAG_GOVERNANCE": "1", "AGENTRAG_NATIVE_TAG_WRITE_KEY": secrets.token_hex(32),
                 "AGENTRAG_NATIVE_TAG_WRITER_KEY_ID": str(key["id"]), "AGENTRAG_TENANT_ID": str(tenant), "AGENTRAG_KB_IDS": kb_id}
        start(core_binary, scope, "core-protected.log")
        wait_for(lambda: request("GET", "/health", headers={}).get("status") == "ok")
        machine = {"X-API-Key": key["token"], "X-Tenant-ID": str(tenant), "X-AgentRAG-Bridge-Version": "1"}
        paired = machine | {"X-AgentRAG-Native-Tag-Key": scope["AGENTRAG_NATIVE_TAG_WRITE_KEY"]}
        ensure_route = api_path + "/governance/ensure"
        ensure_req = {"name": "gov:state:archived", "operation_id": "test-catalog-archived"}
        api("POST", ensure_route, ensure_req, headers=machine, expected=403)
        system_tag = api("POST", ensure_route, ensure_req, headers=paired)["data"]["id"]
        assert api("POST", ensure_route, ensure_req, headers=paired)["data"]["id"] == system_tag
        api("DELETE", f"{api_path}/{system_tag}?force=true&content_only=true", expected=409)
        api("POST", api_path, {"name": " Gov:state:pending "}, expected=409)
        update = {"kb_id": kb_id, "updates": {doc: [ordinary]}}
        api("PUT", "/knowledge/tags", update, headers=machine, expected=409)
        def directory(document=doc):
            return api("GET", f"/knowledge/{document}/tags/ids")["data"]["tags"]

        def names(document=doc):
            return {tag["name"] for tag in directory(document)}

        assert {tag["id"] for tag in directory()} == {ordinary}
        host = scope | {"AGENTRAG_MODE": "worker", "AGENTRAG_DB_MODE": mode, "AGENTRAG_WEKNORA_URL": base,
                       "AGENTRAG_WEKNORA_API_KEY": key["token"], "AGENTRAG_RECONCILE_INTERVAL": "1s", "AGENTRAG_OUTBOX_POLL_INTERVAL": "500ms"}
        extension = native if mode == "shared" else profile / "ext.db"
        if mode == "separate":
            host["AGENTRAG_EXT_DB"] = str(extension)
        def state_ids():
            with sqlite3.connect(native) as db:
                rows = db.execute("SELECT name,id FROM knowledge_tags WHERE tenant_id=? AND knowledge_base_id=? AND name LIKE 'gov:state:%'", (tenant, kb_id)).fetchall()
            return dict(rows) if len(rows) == 7 else None

        legacy_host = {k: v for k, v in host.items() if not k.startswith("AGENTRAG_NATIVE_TAG_")}
        legacy_worker = start(host_binary, legacy_host, "host-legacy.log")
        wait_for(lambda: blocked_lifecycle_documents(extension) == 2)
        legacy_worker.terminate()
        legacy_worker.wait(timeout=10)
        worker = start(host_binary, host, "host.log")
        wait_for(lambda: request("GET", "/readyz", headers={}, origin="http://127.0.0.1:8090").get("status") in ("ok", "ready"))
        initial = wait_for(state_ids)
        health_route = f"/knowledge-bases/{kb_id}/lifecycle/governance-health"
        def tags_ready():
            return api("GET", health_route)["data"]["tags"]["ready"]

        wait_for(tags_ready)
        archived = initial["gov:state:archived"]
        with sqlite3.connect(native, timeout=8) as db:
            db.execute("UPDATE knowledge_tags SET deleted_at='2026-12-02 00:00:00' WHERE id=?", (archived,))
        try:
            assert not tags_ready()
        finally:
            with sqlite3.connect(native, timeout=8) as db:
                db.execute("UPDATE knowledge_tags SET deleted_at=NULL WHERE id=?", (archived,))
        assert tags_ready()
        retried = api("PUT", health_route + "/retry", {"expected_revision": 0})
        assert retried["data"]["retried"] >= 2
        wait_for(lambda: any(tag["name"] == "gov:state:active" for tag in directory()))
        wait_for(lambda: "gov:state:active" in names(target))
        before = {tag["name"] for tag in directory()}
        assert before == {"Risk", "gov:state:active"}, before
        api("PUT", "/knowledge/tags", {"kb_id": kb_id, "updates": {doc: []}})
        assert {tag["name"] for tag in directory()} == {"gov:state:active"}
        worker.terminate()
        worker.wait(timeout=10)
        api("DELETE", f"{api_path}/{system_tag}?force=true&content_only=true", expected=409)
        api("PUT", "/knowledge/tags", update)
        seed_business_facts(extension, tenant, kb_id, doc, target)
        # With valid Core read credentials and the wrong dedicated write key,
        # claims fail against the real Core and leave retry evidence.
        bad_host = host | {"AGENTRAG_NATIVE_TAG_WRITE_KEY": secrets.token_hex(32)}
        worker = start(host_binary, bad_host, "host-write-failure.log")
        wait_for(lambda: failed_projections(extension) == 3)
        assert names() == {"Risk", "gov:state:active"}
        assert names(target) == {"gov:state:active"}
        worker.terminate()
        worker.wait(timeout=10)
        start(host_binary, host, "host-restart.log")
        wait_for(lambda: request("GET", "/readyz", headers={}, origin="http://127.0.0.1:8090").get("status") in ("ok", "ready"))
        assert initial == wait_for(state_ids)
        wait_for(lambda: completed_projections(extension, "initial") == 3)
        assert names() == {"Risk", "gov:state:active", "gov:family:fixture-family", "gov:relation:cites"}
        assert names(target) == {"gov:state:active", "gov:relation:cites"}
        if shadow_binary:
            assert_reconciled(shadow_binary, profile, native, extension, tenant, kb_id, doc, target)
        revoke_business_facts(extension, tenant, kb_id, doc, target)
        wait_for(lambda: completed_projections(extension, "revoked") == 3)
        assert names() == {"Risk", "gov:state:active"}
        assert names(target) == {"gov:state:active"}
        if shadow_binary:
            assert_reconciled(shadow_binary, profile, native, extension, tenant, kb_id, doc, target)
        print(f"{mode}: directory=7, protection, blocked queue retry, classified projections and revocation passed", flush=True)
    finally:
        for process in reversed(processes):
            if process.poll() is None:
                process.terminate()
                process.wait(timeout=15)
        print(f"{mode}: scratch={profile.name}", flush=True)


def outbox_items(db, tenant, kb, doc, target, phase):
    stamp = int(time.time() * 1000)
    for kind, causation, document in (("family_tag", "business_operation", doc), ("relation_tag", "relation_event", doc),
                                     ("relation_tag", "relation_event", target)):
        event = f"fixture-{phase}-{kind}-{document}"
        db.execute("INSERT INTO ext_projection_outbox(outbox_id,tenant_id,knowledge_base_id,projection_type,aggregate_type,"
                   "aggregate_id,causation_type,causation_id,payload_json,status,next_retry_at,created_at) "
                   "VALUES(?,?,?,?,'document',?,?,?,'{}','pending',?,?)",
                   (event, tenant, kb, kind, document, causation, event, stamp, stamp))


def seed_business_facts(path, tenant, kb, doc, target):
    # Seed only the existing business facts and outbox contract. The Host
    # performs the projection through real Core HTTP and independent SQLite.
    with sqlite3.connect(path, timeout=8) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("BEGIN IMMEDIATE")
        db.executemany("INSERT INTO ext_lineage_node VALUES(?,?,?,'document_version',?,'fixture')",
                       [("fixture-source", tenant, kb, doc), ("fixture-target", tenant, kb, target)])
        db.execute("INSERT INTO ext_document_version_family VALUES('fixture-chain',?,?,?,'','fixture-source','fixture-source',1,'fixture','fixture')",
                   (tenant, kb, doc))
        db.execute("INSERT INTO ext_business_document_families VALUES(?,?,'fixture-family','Fixture family',1,'fixture','fixture')", (tenant, kb))
        db.execute("INSERT INTO ext_business_document_family_members VALUES(?,?,?,'fixture-family')", (tenant, kb, doc))
        db.execute("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,target_knowledge_base_id,"
                   "target_document_id,source_version_id,target_version_id,edge_type,status,confidence,revision) "
                   "VALUES(?,?,'fixture-relation',?,?,?,'fixture-source','fixture-target','cites','active',1,1)", (tenant, kb, doc, kb, target))
        outbox_items(db, tenant, kb, doc, target, "initial")


def revoke_business_facts(path, tenant, kb, doc, target):
    with sqlite3.connect(path, timeout=8) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("BEGIN IMMEDIATE")
        db.execute("DELETE FROM ext_business_document_family_members WHERE tenant_id=? AND knowledge_base_id=? AND document_id=?",
                   (tenant, kb, doc))
        db.execute("INSERT INTO ext_business_family_member_history VALUES(?,?,'fixture-family',?,'removed','fixture','explicit removal')",
                   (tenant, kb, doc))
        db.execute("UPDATE ext_document_relations SET status='revoked',revision=2 WHERE tenant_id=? AND knowledge_base_id=? AND relation_id='fixture-relation'",
                   (tenant, kb))
        outbox_items(db, tenant, kb, doc, target, "revoked")


def failed_projections(path):
    with sqlite3.connect(path) as db:
        return db.execute("SELECT count(DISTINCT outbox_id) FROM ext_tag_sync_failures WHERE outbox_id LIKE 'fixture-initial-%'").fetchone()[0]


def blocked_lifecycle_documents(path):
    with sqlite3.connect(path) as db:
        return db.execute("SELECT count(DISTINCT aggregate_id) FROM ext_projection_outbox "
                          "WHERE projection_type='tag_projection' AND status='dead' AND last_error LIKE 'blocked:%'").fetchone()[0]


def completed_projections(path, phase):
    with sqlite3.connect(path) as db:
        return db.execute("SELECT count(*) FROM ext_projection_outbox WHERE status='done' AND outbox_id LIKE ?", (f"fixture-{phase}-%",)).fetchone()[0]


def assert_reconciled(binary, profile, native, extension, tenant, kb, doc, target):
    checkpoint = Path(tempfile.mkdtemp(prefix="checkpoint-", dir=profile))
    snapshots = {}
    for database in dict.fromkeys((native, extension)):
        snapshot = snapshots[database] = checkpoint / database.name
        with closing(sqlite3.connect(database)) as source, closing(sqlite3.connect(snapshot)) as output:
            source.backup(output)
    scope = checkpoint / "scope.json"
    scope.write_text(json.dumps({"tenant_id": tenant, "knowledge_base_id": kb, "authorized_document_ids": [doc, target]}), encoding="utf-8")
    args = [str(binary), "-reconcile", "-native", str(snapshots[native]), "-scope", str(scope)]
    if native != extension:
        args.extend(("-extension", str(snapshots[extension])))
    before = {p: p.read_bytes() for p in snapshots.values()}
    report = json.loads(subprocess.check_output(args))
    assert all(p.read_bytes() == contents for p, contents in before.items())
    assert report["omitted_count"] == 0 and not report["directory_issues"], report
    assert [[c["status"] for c in d["categories"]] for d in report["documents"]] == [
        ["matched", "matched", "matched"], ["matched", "unknown", "matched"]], report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--core", type=Path, required=True, help="patched Lite Core executable")
    parser.add_argument("--host", type=Path, required=True, help="patched Extension Host executable")
    parser.add_argument("--shadow", type=Path, help="tag-shadow executable for checkpoint comparison")
    parser.add_argument("--scratch", type=Path, required=True, help="directory for isolated fixture databases and logs")
    args = parser.parse_args()
    args.scratch.mkdir(parents=True, exist_ok=True)
    if not args.core.is_file() or not args.host.is_file():
        parser.error("both executables must exist")
    if args.shadow and not args.shadow.is_file():
        parser.error("the tag-shadow executable must exist")
    with socket.socket() as hold:
        try:
            hold.bind(("127.0.0.1", 8090))
        except OSError:
            parser.error("the isolated test requires loopback port 8090 to be unused")
    for layout in ("shared", "separate"):
        run(layout, args.core.resolve(), args.host.resolve(), args.scratch.resolve(), args.shadow.resolve() if args.shadow else None)
