"""Read existing cross-library relationship views before and after a fixture share is revoked."""

import argparse
from contextlib import closing
import hashlib
import json
from pathlib import Path
import secrets
import sqlite3
import tempfile

from workbench_tag_regression import HTTP, core, doc_id, host, isolated_environment, register, request, workbench

LOCAL_RELATION = "zzz-tg06-local-relation"
LOCAL_HISTORY_RELATION = "zzz-tg06-local-history-relation"
CROSS_RELATION = "aaa-tg06-cross-relation"
CROSS_HISTORY_RELATION = "yyy-tg06-cross-history-relation"
PEER_OWNED_RELATION = "bbb-tg06-peer-owned-relation"
PAGES = 6
# The attachment child is a same-library relation row in every paginated list.
ATTACHMENT_ROW = "attachment:" + doc_id("tg06-attachment")
STAMP = "2026-12-04T10:00:00Z"
# name -> (owning library, native title). The target title is a peer marker.
DOCUMENTS = {
    "source": ("source", "TG06 synthetic source"),
    "target": ("target", "TG06 synthetic target private marker"),
    "local": ("source", "TG06 synthetic local neighbor"),
    "removed": ("source", "TG06 synthetic removed member"),
}


def native_file_hash(name):
    return hashlib.md5(f"tg06-{name}".encode()).hexdigest()


def seed_documents(database, tenant, source, target):
    """Seed native rows and lifecycle facts; version facts come from the real refresh."""
    documents = {}
    with closing(sqlite3.connect(database, timeout=10)) as db, db:
        db.execute("PRAGMA foreign_keys=ON")
        for name, (owner, title) in DOCUMENTS.items():
            kb = source if owner == "source" else target
            document = doc_id(f"tg06-{name}")
            event = doc_id(f"tg06-event-{document}")
            content = f"{title} body"
            db.execute("INSERT INTO knowledges(id,tenant_id,knowledge_base_id,type,title,source,parse_status,"
                       "enable_status,file_name,file_type,file_size,file_hash,metadata,custom_metadata,folder_path,"
                       "created_at,updated_at) VALUES (?,?,?,'file',?,'','completed','enabled',?,?,?,?,?,?,'',?,?)",
                       (document, int(tenant), kb, title, f"{name}.txt", "text/plain", len(content),
                        native_file_hash(name), "{}", "{}", STAMP, STAMP))
            db.execute("INSERT INTO chunks(id,tenant_id,knowledge_base_id,knowledge_id,content,chunk_index,start_at,"
                       "end_at,index_status,chunk_type,created_at,updated_at) "
                       "VALUES (?,?,?,?,?,0,0,?,'ready','text',?,?)",
                       (doc_id(f"tg06-chunk-{name}"), int(tenant), kb, document, content, len(content), STAMP, STAMP))
            db.execute("INSERT INTO ext_lifecycle_events(event_id,tenant_id,knowledge_base_id,document_id,from_state,"
                       "to_state,reason,occurred_at,stage,attempt,payload_json) "
                       "VALUES (?,?,?,?,'','active','fixture',?,'',0,'{}')",
                       (event, str(tenant), kb, document, STAMP))
            db.execute("INSERT INTO ext_lifecycle_current VALUES (?,?,?,'active',?)",
                       (str(tenant), kb, document, event))
            documents[name] = {"kb": kb, "id": document, "title": title, "event": event}
    return documents


def read_versions(database, tenant, documents):
    """Read the version head the bridge refresh wrote for every seeded document."""
    versions = {}
    with closing(sqlite3.connect(database, timeout=10)) as db:
        for name, item in documents.items():
            row = db.execute("SELECT current_version_node_id FROM ext_document_version_family "
                             "WHERE tenant_id=? AND knowledge_base_id=? AND document_id=?",
                             (str(tenant), item["kb"], item["id"])).fetchone()
            if not row:
                raise AssertionError(f"refresh produced no version head for {name}")
            versions[name] = row[0]
    return versions


def seed_attachment(database, tenant, source, parent, parent_hash):
    """Seed one native attachment child with a confirmed upload receipt."""
    attachment = doc_id("tg06-attachment")
    import_id = doc_id("tg06-attachment-import")
    sha256 = hashlib.sha256(b"tg06-attachment").hexdigest()
    file_hash = hashlib.md5(b"tg06-attachment").hexdigest()
    metadata = json.dumps({"is_attachment": "true", "parent_document_id": parent,
                           "attachment_import_id": import_id, "attachment_sha256": sha256})
    with closing(sqlite3.connect(database, timeout=10)) as db, db:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("INSERT INTO knowledges(id,tenant_id,knowledge_base_id,type,title,source,parse_status,"
                   "enable_status,file_name,file_type,file_size,file_hash,metadata,custom_metadata,folder_path,"
                   "created_at,updated_at) VALUES (?,?,?,'file',?,'','completed','enabled',?,?,?,?,?,?,'附件',?,?)",
                   (attachment, int(tenant), source, "TG06 synthetic attachment", "attachment.txt", "text/plain",
                    32, file_hash, metadata, "{}", STAMP, STAMP))
        db.execute("INSERT INTO ext_attachment_links(import_id,tenant_id,knowledge_base_id,parent_document_id,"
                   "parent_file_hash,attachment_sha256,attachment_file_hash,attachment_id,submitted,created_at,"
                   "evidence_kind) VALUES (?,?,?,?,?,?,?,?,1,?,'upload_receipt')",
                   (import_id, str(tenant), source, parent, parent_hash, sha256, file_hash, attachment, STAMP))
    return attachment


def seed_relationship(database, tenant, source, target, documents, versions):
    source_doc, target_doc = documents["source"]["id"], documents["target"]["id"]
    local_doc, removed_doc = documents["local"]["id"], documents["removed"]["id"]
    source_version, target_version, local_version = versions["source"], versions["target"], versions["local"]
    source_event, local_event, target_event = (documents[name]["event"] for name in ("source", "local", "target"))
    edge_id, history_edge_id, peer_edge_id = (doc_id(f"tg06-edge-{item}") for item in ("cross", "history", "peer"))
    family_id = doc_id("tg06-family")
    target_title = documents["target"]["title"]
    with closing(sqlite3.connect(database, timeout=10)) as db, db:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("INSERT INTO ext_lineage_edge_cross_kb VALUES (?,?,?,?,?,?,'amends','governance_critical',?)",
                   (edge_id, str(tenant), source, source_version, target, target_version, STAMP))
        db.execute("INSERT INTO ext_lineage_edge_cross_kb VALUES (?,?,?,?,?,?,'related_to','governance_critical',?)",
                   (history_edge_id, str(tenant), source, source_version, target, target_version, STAMP))
        db.execute("INSERT INTO ext_lineage_edge_cross_kb VALUES (?,?,?,?,?,?,'amends','governance_critical',?)",
                   (peer_edge_id, str(tenant), target, target_version, source, source_version, STAMP))
        db.execute("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,"
                   "target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,"
                   "status,confidence,revision,cross_edge_id) VALUES (?,?,?,?,?,?,?,?,'amends','active',1,1,?)",
                   (str(tenant), source, CROSS_RELATION, source_doc, target, target_doc, source_version,
                    target_version, edge_id))
        db.execute("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,"
                   "target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,"
                   "status,confidence,revision) VALUES (?,?,?,?,?,?,?,?,'amends','active',1,1)",
                   (str(tenant), source, LOCAL_RELATION, source_doc, source, local_doc, source_version,
                    local_version))
        # Revoked rows are not current, so they populate the history view instead.
        db.execute("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,"
                   "target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,"
                   "status,confidence,revision,cross_edge_id) VALUES (?,?,?,?,?,?,?,?,'related_to','revoked',1,1,?)",
                   (str(tenant), source, CROSS_HISTORY_RELATION, source_doc, target, target_doc, source_version,
                    target_version, history_edge_id))
        db.execute("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,"
                   "target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,"
                   "status,confidence,revision) VALUES (?,?,?,?,?,?,?,?,'amends','revoked',1,1)",
                   (str(tenant), source, LOCAL_HISTORY_RELATION, source_doc, source, local_doc, source_version,
                    local_version))
        # A row owned by the peer library that points back at the source library.
        db.execute("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,"
                   "target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,"
                   "status,confidence,revision,cross_edge_id) VALUES (?,?,?,?,?,?,?,?,'amends','active',1,1,?)",
                   (str(tenant), target, PEER_OWNED_RELATION, target_doc, source, source_doc, target_version,
                    source_version, peer_edge_id))
        # Relation audit rows make the document and family activity views return them.
        for relation in (CROSS_RELATION, LOCAL_RELATION, CROSS_HISTORY_RELATION, LOCAL_HISTORY_RELATION):
            operation = f"tg06-operation-{relation}"
            db.execute("INSERT INTO ext_business_receipts VALUES (?,?,?,?,?)",
                       (str(tenant), source, operation, "c" * 64, "{}"))
            db.execute("INSERT INTO ext_business_audit(tenant_id,knowledge_base_id,operation_id,actor_id,action,"
                       "aggregate_id,revision,status,occurred_at,payload_json) VALUES (?,?,?,?,?,?,?,?,?,?)",
                       (str(tenant), source, operation, f"{tenant}:owner", "relation_declare", relation, 1,
                        "applied", STAMP, json.dumps({"payload": {"relation_id": relation}})))
        # The business family owns the source, local and removed documents; its own
        # audit rows stay visible while cross-library relation rows must not.
        db.execute("INSERT INTO ext_business_document_families(tenant_id,knowledge_base_id,business_family_id,label,"
                   "revision,created_at,updated_at) VALUES (?,?,?,?,1,?,?)",
                   (str(tenant), source, family_id, "TG06 synthetic family", STAMP, STAMP))
        for document in (source_doc, local_doc):
            db.execute("INSERT INTO ext_business_family_member_history(tenant_id,knowledge_base_id,"
                       "business_family_id,document_id,status) VALUES (?,?,?,?,'active')",
                       (str(tenant), source, family_id, document))
        db.execute("INSERT INTO ext_business_family_member_history(tenant_id,knowledge_base_id,business_family_id,"
                   "document_id,status,removed_at,reason) VALUES (?,?,?,?,'removed',?,?)",
                   (str(tenant), source, family_id, removed_doc, STAMP, "fixture removal"))
        for action in ("family_create", "family_member_add"):
            operation = f"tg06-operation-{action}"
            db.execute("INSERT INTO ext_business_receipts VALUES (?,?,?,?,?)",
                       (str(tenant), source, operation, "c" * 64, "{}"))
            db.execute("INSERT INTO ext_business_audit(tenant_id,knowledge_base_id,operation_id,actor_id,action,"
                       "aggregate_id,revision,status,occurred_at,payload_json) VALUES (?,?,?,?,?,?,?,?,?,?)",
                       (str(tenant), source, operation, f"{tenant}:owner", action, family_id, 1, "applied",
                        STAMP, json.dumps({"payload": {"business_family_id": family_id}})))
        declaration = doc_id("tg06-declaration")
        db.execute("INSERT INTO ext_supplement_declarations(declaration_id,tenant_id,knowledge_base_id,document_id,"
                   "revision,child_version_node_id,child_event_id,actor_id,operation_id,payload_hash,status,created_at) "
                   "VALUES (?,?,?,?,1,?,?,?,?,?,'active',?)",
                   (declaration, str(tenant), source, source_doc, source_version, source_event, f"{tenant}:owner",
                    "tg06-supplement-op", "b" * 64, STAMP))
        db.execute("INSERT INTO ext_supplement_current(tenant_id,knowledge_base_id,document_id,revision,declaration_id) "
                   "VALUES (?,?,?,1,?)", (str(tenant), source, source_doc, declaration))
        db.execute("INSERT INTO ext_supplement_parents(declaration_id,tenant_id,knowledge_base_id,document_id,"
                   "parent_document_id,parent_version_node_id,parent_event_id) VALUES (?,?,?,?,?,?,?)",
                   (declaration, str(tenant), source, source_doc, local_doc, local_version, local_event))
        db.execute("INSERT INTO ext_supplement_cross_parents(declaration_id,tenant_id,knowledge_base_id,document_id,"
                   "parent_knowledge_base_id,parent_document_id,parent_version_node_id,parent_event_id) "
                   "VALUES (?,?,?,?,?,?,?,?)",
                   (declaration, str(tenant), source, source_doc, target, target_doc, target_version, target_event))
    return source_doc, {
        "target_kb_id": target, "target_document_id": target_doc, "target_version_id": target_version,
        "target_title": target_title, "relation_id": CROSS_RELATION, "cross_edge_id": edge_id,
        "cross_history_relation_id": CROSS_HISTORY_RELATION, "peer_owned_relation_id": PEER_OWNED_RELATION,
    }, family_id


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for option in ("core", "host", "resources", "web", "output"):
        parser.add_argument(f"--{option}", type=Path, required=True)
    parser.add_argument("--expect-root-only", action="store_true",
                        help="expect the fixed Host to restrict requests from an older Core to the root library")
    args = parser.parse_args()
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    profile = Path(tempfile.mkdtemp(prefix="tg06-shared-", dir=output))
    print(profile, flush=True)
    credentials = {key: secrets.token_hex(32) for key in (
        "JWT_SECRET", "SYSTEM_SIGNING_KEY", "SYSTEM_AES_KEY", "AGENTRAG_MANAGEMENT_KEY", "AGENTRAG_INGEST_EVENT_KEY",
    )}
    env = isolated_environment(profile, args.resources.resolve(), args.web.resolve(), credentials)
    result = {}
    with core(args.core.resolve(), env, profile) as owner:
        _, tenant = register(owner, "tg06-owner")
        if owner.api("GET", "/system/info")["data"]["edition"] != "lite":
            raise AssertionError("expected Lite Core")
        reader = HTTP(owner.base_url)
        _, reader_tenant = register(reader, "tg06-reader")
        assert tenant != reader_tenant
        source, target = [
            owner.api("POST", "/knowledge-bases", {"name": name, "type": "document"})["data"]["id"]
            for name in ("TG06 synthetic source KB", "TG06 synthetic target KB")
        ]
        key = owner.api("POST", f"/tenants/{tenant}/api-keys", {
            "name": "tg06-fixture", "full_access": False, "knowledge_base_ids": [source, target],
            "capabilities": ["retrieve", "ingest", "manage_kbs"],
        })["data"]["token"]
        fixture = {"tenant": tenant, "kb": f"{source},{target}", "key": key}
        with host(args.host.resolve(), env, profile, owner, fixture):
            database = profile / "weknora.db"
            documents = seed_documents(database, tenant, source, target)
            # Version facts must come from the real native snapshot, so refresh every
            # document through the bridge before declaring any relationship.
            result["refresh"] = {}
            for name, item in documents.items():
                status, body = request(owner, f"/knowledge-bases/{item['kb']}/lifecycle/business/related",
                                       {"document_id": item["id"]})
                result["refresh"][name] = status
                if status != 200:
                    raise AssertionError(f"refresh {name} failed: {status} {json.dumps(body)[:200]}")
            versions = read_versions(database, tenant, documents)
            source_doc, markers, family_id = seed_relationship(database, tenant, source, target, documents, versions)
            attachment = seed_attachment(database, tenant, source, source_doc, native_file_hash("source"))
            org = owner.api("POST", "/organizations", {"name": "TG06 synthetic share"})["data"]["id"]
            owner.api("POST", f"/organizations/{org}/invite", {"tenant_id": reader_tenant, "role": "viewer"})
            grants = {
                kb: owner.api("POST", f"/knowledge-bases/{kb}/shares",
                              {"organization_id": org, "permission": "viewer"})["data"]["id"]
                for kb in (source, target)
            }
            base = f"/knowledge-bases/{source}/lifecycle"
            target_path = f"/knowledge-bases/{target}/lifecycle"
            workspace = base + "/business/family_workspace"
            views = {
                "relation_list": (base + "/business/relation_list", {"id": markers["relation_id"]}),
                "workbench_relation_list": (base + "/business/related", {"document_id": source_doc, "state": "workbench-relations"}),
                "cross_graph": (base + "/business/lineage_graph", {"id": source_doc, "mode": "relations-cross"}),
                "supplements": (base + f"/documents/{source_doc}/supplements", {}),
                "document_detail": (base + f"/documents/{source_doc}", {}),
                "document_activity": (base + "/business/related", {"document_id": source_doc, "state": "workbench-activity"}),
                "attachment_list": (base + "/business/attachment_list", {"document_id": source_doc}),
                "family_relations": (workspace, {"state": "relations", "id": family_id, "page": 1, "page_size": 20}),
                "family_history": (workspace, {"state": "history", "id": family_id, "page": 1, "page_size": 20}),
                "family_activity": (workspace, {"state": "activity", "id": family_id, "page": 1, "page_size": 20}),
                "family_members": (workspace, {"state": "members", "id": family_id, "page": 1, "page_size": 20}),
                "family_removed": (workspace, {"state": "removed", "id": family_id, "page": 1, "page_size": 20}),
            }

            def observe(client):
                outcomes = {}
                for name, (path, params) in views.items():
                    status, body = request(client, path, params)
                    payload = json.dumps(body, sort_keys=True)
                    outcomes[name] = {"status": status, "returned_markers": [
                        field for field, value in markers.items() if value in payload
                    ]}
                return outcomes

            def relation_pages(client):
                pages = []
                for page in range(1, PAGES + 1):
                    status, body = request(client, base + "/business/relation_list", {"page": page, "page_size": 1})
                    pages.append({"status": status, "ids": [item["id"] for item in (body.get("data") or [])]})
                return pages

            def family_rows(client, state, key):
                status, body = request(client, workspace, {"state": state, "id": family_id, "page": 1, "page_size": 20})
                data = body.get("data") or {}
                return {"status": status, "ids": [item["id"] for item in (data.get(key) or [])]}

            def family_members(client, state):
                status, body = request(client, workspace, {"state": state, "id": family_id, "page": 1, "page_size": 20})
                data = body.get("data") or {}
                return {"status": status, "ids": [item["document_id"] for item in (data.get("members") or [])]}

            def attachment_items(client):
                status, body = request(client, base + "/business/attachment_list", {"document_id": source_doc})
                data = body.get("data") or {}
                return {"status": status, "ids": [item["id"] for item in (data.get("items") or [])]}

            def attachment_payload(client):
                """Record the inherited attachment item shape, so the evidence shows a managed attachment."""
                status, body = request(client, base + "/business/attachment_list", {"document_id": source_doc})
                data = body.get("data") or {}
                items = data.get("items") or []
                fields = ("id", "relation_type", "managed", "state", "mapping_status", "parse_status",
                          "file_name", "folder_path", "title", "native_title", "file_hash", "revision")
                return {"status": status,
                        "summary": {key: value for key, value in data.items() if key != "items"},
                        "item": {key: items[0].get(key) for key in fields} if items else None}

            token = reader.token
            result["before_revoke"] = observe(reader)
            result["pages_before"] = relation_pages(reader)
            result["family_relations_before"] = family_rows(reader, "relations", "relations")
            result["family_history_before"] = family_rows(reader, "history", "relations")
            result["family_members_before"] = family_members(reader, "members")
            result["family_removed_before"] = family_members(reader, "removed")
            result["attachment_before"] = attachment_items(reader)
            result["attachment_payload_before"] = attachment_payload(reader)
            result["same_jwt_target_before"] = request(reader, target_path, workbench())[0]
            owner.api("DELETE", f"/knowledge-bases/{target}/shares/{grants[target]}")
            result["same_jwt_source_direct"] = request(reader, base, workbench())[0]
            result["same_jwt_target_direct"] = request(reader, target_path, workbench())[0]
            result["after_revoke"] = observe(reader)
            result["pages_after"] = relation_pages(reader)
            result["family_relations_after"] = family_rows(reader, "relations", "relations")
            result["family_history_after"] = family_rows(reader, "history", "relations")
            result["family_members_after"] = family_members(reader, "members")
            result["family_removed_after"] = family_members(reader, "removed")
            result["attachment_after"] = attachment_items(reader)
            result["attachment_payload_after"] = attachment_payload(reader)
            result["owner_after_revoke"] = observe(owner)
            result["attachment_owner"] = attachment_items(owner)
            result["token_unchanged"] = reader.token == token
            status, body = request(reader, base + "/business/relation_list", {
                "id": CROSS_RELATION, "readable_knowledge_base_ids": target,
            })
            result["untrusted_scope_query"] = {"status": status, "data": body.get("data")}

    peer_markers = {
        "relation_list": "target_document_id",
        "workbench_relation_list": "target_document_id",
        "cross_graph": "target_document_id",
        "supplements": "target_document_id",
        "document_detail": "target_document_id",
        "document_activity": "relation_id",
        "family_relations": "target_document_id",
        "family_history": "target_document_id",
        "family_activity": "relation_id",
    }

    def cross_visible(views):
        if args.expect_root_only:
            return all(item == {"status": 200, "returned_markers": []} for item in views.values())
        return all(views[name]["status"] == 200 and marker in views[name]["returned_markers"]
                   for name, marker in peer_markers.items())

    def ids_of(entry):
        return set(entry["ids"])

    before_pages = [
        {"status": 200, "ids": [CROSS_RELATION]}, {"status": 200, "ids": [ATTACHMENT_ROW]},
        {"status": 200, "ids": [PEER_OWNED_RELATION]}, {"status": 200, "ids": [CROSS_HISTORY_RELATION]},
        {"status": 200, "ids": [LOCAL_HISTORY_RELATION]}, {"status": 200, "ids": [LOCAL_RELATION]},
    ]
    local_pages = [
        {"status": 200, "ids": [ATTACHMENT_ROW]}, {"status": 200, "ids": [LOCAL_HISTORY_RELATION]},
        {"status": 200, "ids": [LOCAL_RELATION]}, {"status": 200, "ids": []}, {"status": 200, "ids": []},
        {"status": 200, "ids": []},
    ]
    peer_relation_ids = {CROSS_RELATION, PEER_OWNED_RELATION, CROSS_HISTORY_RELATION}
    before_relations = ids_of(result["family_relations_before"])
    after_relations = ids_of(result["family_relations_after"])
    before_history = ids_of(result["family_history_before"])
    after_history = ids_of(result["family_history_after"])
    if args.expect_root_only:
        family_before = not (before_relations & peer_relation_ids) and not (before_history & peer_relation_ids)
    else:
        family_before = ({CROSS_RELATION, PEER_OWNED_RELATION} <= before_relations
                         and CROSS_HISTORY_RELATION in before_history)
    expected_attachment = {"status": 200, "ids": [attachment]}
    checks = {
        "revoked_peer_hidden": all(item == {"status": 200, "returned_markers": []}
                                   for item in result["after_revoke"].values()),
        "authorized_views": cross_visible(result["before_revoke"]) and cross_visible(result["owner_after_revoke"]),
        "direct_access": (result["same_jwt_target_before"], result["same_jwt_source_direct"],
                          result["same_jwt_target_direct"]) == (200, 200, 403),
        "stable_token": result["token_unchanged"],
        "pre_revoke_order": result["pages_before"] == (local_pages if args.expect_root_only else before_pages),
        "filter_before_pagination": result["pages_after"] == local_pages,
        "client_cannot_widen_authority": result["untrusted_scope_query"] in (
            {"status": 200, "data": []}, {"status": 200, "data": None},
        ),
        "family_relations_scoped": (
            family_before
            and LOCAL_RELATION in before_relations and LOCAL_HISTORY_RELATION in before_history
            and not (after_relations & peer_relation_ids) and not (after_history & peer_relation_ids)
            and LOCAL_RELATION in after_relations and LOCAL_HISTORY_RELATION in after_history
        ),
        "family_members_stable": (
            result["family_members_before"]["status"] == 200
            and result["family_members_after"]["status"] == 200
            and result["family_members_before"]["ids"] == result["family_members_after"]["ids"]
            and result["family_removed_before"]["status"] == 200
            and result["family_removed_after"]["status"] == 200
            and result["family_removed_before"]["ids"] == result["family_removed_after"]["ids"]
        ),
        "attachment_list_reachable": (
            result["attachment_before"] == expected_attachment
            and result["attachment_after"] == expected_attachment
            and result["attachment_owner"] == expected_attachment
        ),
    }
    result["checks"] = checks
    (profile / "report.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result, indent=2), flush=True)
    return int(not all(checks.values()))


if __name__ == "__main__":
    raise SystemExit(main())
