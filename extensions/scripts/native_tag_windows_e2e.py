"""Run native tag rollout against a portable Windows Lite candidate and a new Shared profile."""

import argparse
from contextlib import closing
import ctypes
from ctypes import wintypes
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import socket
import sqlite3
import subprocess
import tempfile
import time
import uuid

from e2e_test import HTTP, ModelFixture
from native_tag_e2e import blocked_lifecycle_documents, lifecycle_queue, seed_unrelated_blocks, unrelated_blocks, wait_for


def close_desktop(process):
    if process.poll() is not None:
        return
    user32 = ctypes.windll.user32

    @ctypes.WINFUNCTYPE(wintypes.BOOL, wintypes.HWND, wintypes.LPARAM)
    def close_window(window, _):
        owner = wintypes.DWORD()
        user32.GetWindowThreadProcessId(window, ctypes.byref(owner))
        if owner.value == process.pid:
            user32.PostMessageW(window, 0x0010, 0, 0)  # WM_CLOSE, only for this fixture.
        return True

    user32.EnumWindows(close_window, 0)
    assert process.wait(timeout=25) == 0


def run(candidate, fixture_core, scratch, legacy_core=None):
    root = Path(tempfile.mkdtemp(prefix="windows-lite-shared-", dir=scratch))
    print(f"isolated profile={root.name}", flush=True)
    profile = root / "LocalAppData" / "LanRAG Lite"
    profile.mkdir(parents=True)
    (root / "AppData").mkdir()
    db_path = profile / "weknora.db"
    env_file = profile / ".env.lite"
    env_file.touch()
    account = {"email": "admin@weknora.local", "username": "windows-tag-fixture", "password": "Lr7!" + secrets.token_hex(12)}
    resources = candidate / "resources"
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith(("AGENTRAG_", "WEBVIEW2_", "WEKNORA_"))}
    env.update(LOCALAPPDATA=str(profile.parent), APPDATA=str(root / "AppData"), XDG_CONFIG_HOME=str(profile / "preferences"),
               SYSTEM_AES_KEY=secrets.token_hex(16), JWT_SECRET=secrets.token_hex(32), SSRF_WHITELIST_EXTRA="127.0.0.1",
               JIEBA_DICT_DIR=str(resources / "jieba"), DUCKDB_SKIP_EXTENSION_LOAD="1", AGENTRAG_RECONCILE_INTERVAL="1s",
               AGENTRAG_OUTBOX_POLL_INTERVAL="250ms")
    model = ModelFixture()
    model_url = model.start()
    desktop = None
    core = None

    def start(binary, cwd, overrides, name):
        with (root / name).open("wb") as log:
            return subprocess.Popen([str(binary)], cwd=cwd, env=env | overrides, stdout=log, stderr=log)

    def rows(query, args=()):
        with closing(sqlite3.connect(db_path.as_uri() + "?mode=ro", uri=True, timeout=5)) as db:
            return db.execute(query, args).fetchall()

    def login(http):
        http.token = http.api("POST", "/auth/login", {k: account[k] for k in ("email", "password")})["token"]
        return http

    def desktop_start(name, app=candidate):
        nonlocal desktop
        address = profile / "core.url"
        address.unlink(missing_ok=True)
        desktop = start(app / "LanRAG Desktop.exe", app, {"LANRAG_DISABLE_TRAY": "1"}, name)

        def connected():
            if desktop.poll() is not None:
                raise RuntimeError(f"Desktop exited during {name}: {desktop.returncode}")
            if not address.exists():
                return None
            http = HTTP(address.read_text().strip())
            status, _ = http.call("GET", http.base_url + "/health", timeout=3)
            return http if status == 200 else None

        http = login(wait_for(connected))
        ready = HTTP("http://127.0.0.1:8090")
        wait_for(lambda: ready.call("GET", ready.base_url + "/readyz", timeout=3)[0] == 200)
        return http

    def desktop_stop():
        nonlocal desktop
        close_desktop(desktop)
        desktop = None
        wait_for(lambda: port_free(8090), timeout=20)

    try:
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        http = HTTP(f"http://127.0.0.1:{port}")
        core = start(fixture_core, resources, {
            "DB_DRIVER": "sqlite", "DB_PATH": str(db_path), "RETRIEVE_DRIVER": "sqlite",
            "ENV_FILE": str(env_file), "SERVER_HOST": "127.0.0.1", "SERVER_PORT": str(port),
            "LOCAL_STORAGE_BASE_DIR": str(profile / "files"), "STORAGE_TYPE": "local", "STREAM_MANAGER_TYPE": "memory",
            "SYSTEM_SIGNING_KEY": secrets.token_hex(32), "WEKNORA_SANDBOX_MODE": "disabled",
        }, "core-seed.log")
        wait_for(lambda: http.call("GET", http.base_url + "/health", timeout=3)[0] == 200)
        http.api("POST", "/auth/register", account)
        login(http)
        models = {}
        for kind in ("Embedding", "KnowledgeQA"):
            models[kind] = http.api("POST", "/models", {
                "name": "windows-tags-" + kind, "type": kind, "source": "remote",
                "parameters": {"base_url": model_url, "api_key": "fixture-not-secret", "provider": "generic",
                               "interface_type": "openai", "embedding_parameters": {"dimension": 8}},
            })["data"]["id"]
        kb = http.api("POST", "/knowledge-bases", {"name": "authorized document KB", "type": "document",
                      "embedding_model_id": models["Embedding"], "summary_model_id": models["KnowledgeQA"],
                      "auto_tag_config": {"enabled": False}, "profile_config": {"enabled": False},
                      "indexing_strategy": {"vector_enabled": True, "keyword_enabled": True, "graph_enabled": False, "wiki_enabled": False}})["data"]
        kb_id, tenant = kb["id"], kb["tenant_id"]
        faq = http.api("POST", "/knowledge-bases", {"name": "FAQ outside governance", "type": "faq"})["data"]["id"]
        other = http.api("POST", "/knowledge-bases", {"name": "document outside governance", "type": "document"})["data"]["id"]
        tag_route = f"/knowledge-bases/{kb_id}/tags"
        ordinary = http.api("POST", tag_route, {"name": "Manual"})["data"]["id"]
        core.terminate()
        core.wait(timeout=15)
        doc, unknown = str(uuid.uuid4()), str(uuid.uuid4())
        with closing(sqlite3.connect(db_path)) as db, db:
            db.executemany("INSERT INTO knowledges(id,tenant_id,knowledge_base_id,type,title,source,parse_status,file_name,file_hash) "
                           "VALUES (?,?,?,'file','isolated tag fixture','',?,'fixture.txt',?)",
                           [(doc, tenant, kb_id, "completed", "a" * 64), (unknown, tenant, kb_id, "pending", "b" * 64)])
            db.execute("INSERT INTO knowledge_tag_relations(knowledge_id,tag_id) VALUES (?,?)", (doc, ordinary))
        http = desktop_start("desktop-legacy.log")
        wait_for(lambda: blocked_lifecycle_documents(db_path) == 1)
        desktop_stop()
        seed_unrelated_blocks(db_path, tenant, kb_id, doc, unknown)
        unrelated = unrelated_blocks(db_path)
        config = f"AGENTRAG_NATIVE_TAG_GOVERNANCE=1\nAGENTRAG_NATIVE_TAG_KB_IDS={kb_id},{faq}\n"
        env_file.write_text(config, encoding="ascii")
        http = desktop_start("desktop-paired.log")

        def names(id):
            return {tag["name"] for tag in http.api("GET", f"/knowledge/{id}/tags/ids")["data"]["tags"]}

        def state_ids():
            return dict(rows("SELECT name,id FROM knowledge_tags WHERE knowledge_base_id=? AND name LIKE 'gov:state:%' AND deleted_at IS NULL", (kb_id,)))

        wait_for(lambda: names(doc) == {"Manual", "gov:state:active"})
        initial = state_ids()
        assert len(initial) == 7 and not names(unknown)
        assert unrelated_blocks(db_path) == unrelated
        assert not rows("SELECT id FROM knowledge_tags WHERE knowledge_base_id IN (?,?) AND name LIKE 'gov:%'", (other, faq))
        with http.opener.open(http.base_url + "/", timeout=5) as response:
            assert hashlib.sha256(response.read()).digest() == hashlib.sha256((resources / "web" / "index.html").read_bytes()).digest()
        print("desktop: shared profile, candidate Web hash, automatic backfill and untouched scopes passed", flush=True)

        new_doc = http.api("POST", f"/knowledge-bases/{kb_id}/knowledge/manual", {
            "title": "New Windows document", "content": "A new document for the Windows tag test. " * 12, "status": "publish",
        })["data"]["id"]
        wait_for(lambda: http.api("GET", f"/knowledge/{new_doc}")["data"]["parse_status"] == "completed")
        wait_for(lambda: names(new_doc) == {"gov:state:active"})
        listed = http.api("GET", f"/knowledge-bases/{kb_id}/knowledge?page_size=50")["data"]
        assert any(item["id"] == doc and {tag["name"] for tag in item["tags"]} == {"Manual", "gov:state:active"} for item in listed)
        assert any(item["id"] == new_doc and {tag["name"] for tag in item["tags"]} == {"gov:state:active"} for item in listed)

        # Snapshot only the new test database. The backup preserves the real
        # native index and extension ledger, including stable directory IDs.
        backup = root / "backup.db"
        with closing(sqlite3.connect(db_path.as_uri() + "?mode=ro", uri=True)) as source, closing(sqlite3.connect(backup)) as destination:
            source.backup(destination)
        ledger = rows("SELECT version,checksum FROM ext_schema_migrations ORDER BY version")
        chunks = rows("SELECT count(*) FROM chunks WHERE knowledge_id=?", (new_doc,))
        assert chunks[0][0] > 0
        desktop_stop()
        with closing(sqlite3.connect(db_path)) as db, db:
            db.execute("""INSERT INTO ext_document_annotations(tenant_id,knowledge_base_id,document_id,effective_until,revision,labels_json)
                          VALUES(?,?,?,'2000-01-01T00:00:00Z',1,'[]')
                          ON CONFLICT(tenant_id,knowledge_base_id,document_id)
                          DO UPDATE SET effective_until=excluded.effective_until,revision=ext_document_annotations.revision+1""",
                       (str(tenant), kb_id, doc))
        env_file.write_text(config + "AGENTRAG_NATIVE_TAG_WRITES_PAUSED=1\n", encoding="ascii")
        http = desktop_start("desktop-paused.log")
        wait_for(lambda: rows("SELECT state FROM ext_lifecycle_current WHERE document_id=?", (doc,)) == [("stale",)])
        assert names(doc) == {"Manual", "gov:state:active"}
        assert rows("SELECT retry_count,status FROM ext_projection_outbox WHERE aggregate_id=? AND status='pending'", (doc,)) == [(0, "pending")]
        desktop_stop()
        env_file.write_text(config, encoding="ascii")
        http = desktop_start("desktop-resumed.log")
        wait_for(lambda: names(doc) == {"Manual", "gov:state:stale"})
        assert state_ids() == initial
        assert unrelated_blocks(db_path) == unrelated
        print("desktop: new ingest, list, stable IDs, pause and stale replacement passed", flush=True)

        desktop_stop()
        # Reopen the backup in a clean profile to preserve the pre-rollback
        # fixture and avoid carrying stale WAL/SHM files into the restore.
        original = profile
        profile = root / "RollbackLocalAppData" / "LanRAG Lite"
        profile.mkdir(parents=True)
        db_path = profile / db_path.name
        env["LOCALAPPDATA"] = str(profile.parent)
        env["XDG_CONFIG_HOME"] = str(profile / "preferences")
        shutil.copyfile(backup, db_path)
        for name in (".env.lite", "agentrag-desktop.json"):
            shutil.copyfile(original / name, profile / name)
        if (original / "files").is_dir():
            shutil.copytree(original / "files", profile / "files")
        http = desktop_start("desktop-restored.log")
        assert rows("SELECT version,checksum FROM ext_schema_migrations ORDER BY version") == ledger
        assert state_ids() == initial and names(doc) == {"Manual", "gov:state:active"}
        assert names(new_doc) == {"gov:state:active"} and not (profile / "agentrag_ext.db").exists()
        assert rows("SELECT count(*) FROM chunks WHERE knowledge_id=?", (new_doc,)) == chunks
        print("desktop: Shared backup restore and rollback passed", flush=True)
        desktop_stop()
        if legacy_core:
            mixed = root / "mixed-candidate"
            shutil.copytree(candidate, mixed, ignore=shutil.ignore_patterns("LanRAG Desktop.exe"))
            shutil.copyfile(legacy_core, mixed / "LanRAG Desktop.exe")
            # The older Desktop does not provision the new pairing, so give its
            # child Host a fixture credential to exercise its unsupported route.
            (profile / ".env.lite").write_text(
                config + f"AGENTRAG_NATIVE_TAG_WRITE_KEY={secrets.token_hex(32)}\n", encoding="ascii")
            stamp = int(time.time() * 1000)
            with closing(sqlite3.connect(db_path, timeout=8)) as db, db:
                db.execute("""INSERT INTO ext_projection_outbox(outbox_id,tenant_id,knowledge_base_id,projection_type,aggregate_type,
                              aggregate_id,causation_type,causation_id,payload_json,status,next_retry_at,created_at)
                              VALUES('old-core-writes',?,?,'tag_projection','document',?,'lifecycle_event',
                                     'old-core-writes','{}','pending',?,?)""", (tenant, kb_id, doc, stamp, stamp))
            previous_log = (profile / "extension-host.log").stat().st_size
            desktop_start("desktop-previous-core.log", mixed)

            def mismatched():
                with (profile / "extension-host.log").open("rb") as log:
                    log.seek(previous_log)
                    return b"native_tag_directory_blocked" in log.read()

            wait_for(mismatched)
            assert lifecycle_queue(db_path, kb_id, "old-core-writes") == [("pending", 0, "")]
            associations = rows("""SELECT t.name FROM knowledge_tag_relations r
                                   JOIN knowledge_tags t ON t.id=r.tag_id WHERE r.knowledge_id=?""", (doc,))
            assert set(associations) == {("Manual",), ("gov:state:active",)}
            print("desktop: previous Core with candidate Host and Web kept pending writes and existing tags", flush=True)
            desktop_stop()
    finally:
        if desktop is not None and desktop.poll() is None:
            try:
                close_desktop(desktop)
            finally:
                if desktop.poll() is None:
                    desktop.terminate()
                    desktop.wait(timeout=10)
        if core is not None and core.poll() is None:
            core.terminate()
            core.wait(timeout=10)
        model.close()


def port_free(port):
    with socket.socket() as probe:
        try:
            probe.bind(("127.0.0.1", port))
            return True
        except OSError:
            return False


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--candidate", type=Path, required=True)
    parser.add_argument("--fixture-core", type=Path, required=True)
    parser.add_argument("--scratch", type=Path, required=True)
    parser.add_argument("--legacy-core", type=Path, help="previous Lite Desktop Core for the mixed-candidate check")
    args = parser.parse_args()
    if os.name != "nt" or not port_free(8090):
        parser.error("requires Windows and unused loopback port 8090")
    args.scratch.mkdir(parents=True, exist_ok=True)
    if args.legacy_core and not args.legacy_core.is_file():
        parser.error("the previous Lite Desktop Core executable must exist")
    run(args.candidate.resolve(), args.fixture_core.resolve(), args.scratch.resolve(),
        args.legacy_core.resolve() if args.legacy_core else None)
