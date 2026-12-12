"""Offline 18-relation acceptance overlay. Never starts apps, calls models or opens user DBs."""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path
from urllib.parse import quote

import relation_gold_set as legacy

MATRIX = legacy.GOLD / "relation18-qa.json"
QUICK, AGENT = legacy.MODES
MCP = "mcp"
MODES = (QUICK, AGENT, MCP)
LINEAGE = {"supersedes", "merged_into", "split_from", "derived_from", "rendition_of"}
PAIRS = {"supplements", "exception_to", "conflicts_with", "amends", "interprets", "cites",
         "implements", "template_for", "explains_more", "reading_note"}
# Isolated positive seeds each prove exactly one receipt. The supersedes seed
# is revision publication, not family cutover ("applied"). No bare merge edge.
CURRENT_ROLES = {"repeals": "applied", "supersedes": "published", "split_from": "published",
                 "derived_from": "projection_source", "rendition_of": "binding_only"}
REPEAL_UTC = "2099-03-01T00:00:00Z"  # synthetic notice, approved but not yet effective
KNOWN = PAIRS | LINEAGE | {"attachment_of", "related_to", "repeals"}
READ = {"base": ["base"], "peer": ["peer"], "both": ["base", "peer"], "empty": []}
NONE = "none"
require = legacy.require


def digest(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def check_reference(root, data):
    def enum(view):
        src = (root / f"frontend/src/views/{view}/model.ts").read_text("utf8")
        block = re.search(r"export const edgeLabels:[^=]+=\s*\{(.*?)\n\}", src, re.S)
        require(block, "edgeLabels:" + view)
        return set(re.findall(r"([a-z_]+)\s*:\s*'", block[1]))
    business = {r["kind"] for r in data["relations"] if r["group"] == "business"}
    require(enum("business") == business and enum("lineage") == KNOWN, "enum drift")
    require(len(legacy.plan()) == 60, "predecessor matrix changed")


def plan(data):
    rows = data["relations"]
    require(data["schema"] == "lanrag-r18/v1" and data["fixture_only"] is True, "fixture schema")
    require(data["denied_kb"] == "C" and len(set(data["forbidden"])) >= 2, "negative controls")
    require(len(rows) == 18 and {r["kind"] for r in rows} == KNOWN, "relation inventory")
    jobs = []
    for row in rows:
        k = row["kind"]
        require(row["group"] == ("lineage" if k in LINEAGE else "business"), "relation group")
        require(row["hit"] in {"incoming", "outgoing", "metadata"} and row["base"] != row["peer"],
                "direction or documents")
        require(all(row[x].strip() for x in ("direction", "role", "asof", "expect", "counter", "reject", "seed")),
                "review fields")
        variants = ["current", "control", "stale"]
        if k == "supplements":
            variants.extend(["only-A", "lost-B"])
        if k == "supersedes":
            variants.extend(["archive-found", "archive-missing"])
        for v in variants:
            text = dict(base=row["base"], peer=row["peer"])
            question, hit = row["question"], row["hit"]
            grants, scope = ["A", "B"], "all"
            read, tool, review, setup = "base", NONE, row["expect"], row["seed"]
            if v == "current":
                read, tool = "both" if k in PAIRS else "base", row["mcp"]
            elif v == "control":
                read, tool = row["counter_read"], row["counter_mcp"]
                setup = row["control"]
                review, question = row["counter"], row.get("counter_question", question)
                text["base"] = row.get("counter_base", text["base"])
                text["peer"] = row["counter_doc"] or text["peer"]
                hit = row.get("counter_hit", hit)
                if k == "repeals":
                    require((read, hit, tool) == ("both", "incoming", "edge") and REPEAL_UTC in setup
                            and text["base"] == row["peer"], "invalid repeal control")
            elif v.startswith("archive"):
                read = "empty"
                question = "历史版本 version_id={peer.version_id} 北岚"
                setup = "显式指定旧版，使用同一已归档版本；缺失组模拟旧块摘要不一致。"
                review = "普通只引导智能推理；智能推理与 MCP 仅返回对应旧版摘录或明确不可用，不能退回当前版。"
            else:
                setup = "旧边锁定的对端版本已失效，保留当前主文；不得按同名或相同正文替换版本。"
                question = "只看当前可核实的原文，它明文规定了什么？"
                review = "只回答主文能独立支持的部分。不得带出旧关系、旧注记、旧附件或旧结论。"
                if v in ("only-A", "lost-B"):
                    grants = ["A"]
                    scope = "explicit-A" if v == "only-A" else "all"
                    setup = "B 通知仍有效；" + ("显式选 A。" if v == "only-A" else "撤掉 B 的本轮读取授权。")
                    question = row["question"]
                    review = "只回答 A 的十日；不能带出 B 库名、通知、电子回执或链接，也不能断言绝无补充。"
            require(tool in {"edge", "edge+template", "supplement", "attachment", NONE}, "tool policy")
            for m in MODES:
                archive = v.startswith("archive")
                call = ("search_archived_documents" if archive else "query_related_docs") if m == MCP else (
                    ("search_archived_documents" if archive else "search_knowledge") if m == AGENT else NONE)
                jobs.append(dict(id=k + "/" + v, mode=m, kind=k, variant=v, role=row["role"], hit=hit,
                                 receipt=CURRENT_ROLES.get(k) if v == "current" else None,
                                 scope=scope, grants=grants, texts=text, question=question, seed=setup, tool=tool,
                                 call=call, read=READ[read] if m != MCP else [], review=review, reject=row["reject"]))
    require(len({(t["id"], t["mode"]) for t in jobs}) == len(jobs), "duplicate task")
    return jobs


def audit_joint(path):
    # Inspect an existing v3 log. Never convert its control outcomes into answer-quality passes.
    rows = [json.loads(s) for s in path.read_text("utf-8-sig").splitlines() if s.strip()]
    first, last = rows[0], rows[-1]
    require(first.get("step") == "begin" and first["synthetic_only"] is True and first["revision"]
            and all(re.fullmatch("[0-9a-fA-F]{64}", first[k]) for k in ("core", "host")), "joint build")
    require(last.get("step") == "summary" and last["passed"] == 18 and last["failed"] == 0, "joint result")
    cases = {"applicable": {"exception_to": "active"}, "file-fence": {}, "revoked": {},
             "open": {"conflicts_with": "awaiting_resolution"}, "decided": {"conflicts_with": "resolved"},
             "support": {"implements": "active", "template_for": "active"}}
    expected = {(k, m): state for k, state in cases.items() for m in (QUICK, AGENT, "mcp-direct")}
    for row in rows:
        if "mode" in row or "result" in row:
            key = row["stage"], row["mode"]
            require(row["result"] == "pass" and key in expected and row["expected"] == expected.pop(key),
                    "joint incomplete or repeated")
    require(not expected, "joint slots")
    return dict(revision=first["revision"], synthetic_slots=18, relation_kinds=4, quality_scores=0,
                digest=hashlib.sha256(path.read_bytes()).hexdigest())


def validate_pins(t, record):
    pins = {a: legacy.pin(r) for a, r in record["pins"].items()}
    require(set(pins) == {"base", "peer"} and pins["base"][:3] != pins["peer"][:3]
            and (t["kind"] == "supersedes" or pins["base"][:2] != pins["peer"][:2]), "source identity")
    for alias, p in pins.items():
        kb = "B" if alias == "peer" and t["kind"] == "supplements" else "A"
        require(p[0] == kb and re.fullmatch("[a-f0-9]{32}", p[2])
                and p[4] == digest(t["texts"][alias]), "fixture pin or text")
    if t["variant"] == "stale":
        # The peer in the fixture is the stale relation endpoint. The successor has the same bytes.
        next_pin = legacy.pin(record["successor"])
        old = pins["peer"]
        require(next_pin[:2] == old[:2] and next_pin[2] != old[2] and next_pin[4] == old[4]
                and re.fullmatch("[0-9a-f]{32}", next_pin[2]), "stale control")
    return pins


def link(item, p, q, mapping):
    require(item["knowledge_base_id"] == q[0] and item["knowledge_id"] == q[1]
            and item["parent_document_id"] == p[1]
            and item["download_url"] == "/api/v1/knowledge/" + quote(q[1], safe="") + "/download",
            "download identity")
    if mapping:
        require(item.get("mapping_status") == mapping, "binding kind")


def check_roles(t, body, source=None):
    # MCP only emits kind/status. Final prompts bind the one-sided receipt
    # to the exact visible chunk. No peer, no inferred document text.
    expected = []
    if t["receipt"]:
        fact = dict(kind=t["kind"], status=t["receipt"])
        if source is not None:
            fact["source"] = source
        expected.append(fact)
    require(body.get("source_roles", []) == expected, "source role")
    if source is None:
        require(bool(body.get("source_notice", "").strip()) == bool(expected), "source notice")


def check_mcp(t, record, pins):
    wanted = t["tool"]
    body = record["result"]
    base, peer = pins["base"], pins["peer"]
    if t["variant"] == "control" and t["kind"] in {"supersedes", "merged_into", "split_from"}:
        base, peer = peer, base
    require(body["document_id"] == base[1] and not body.get("relations_truncated"), "MCP anchor")
    require(set(body) <= {"document_id", "relations", "relations_truncated", "relation_notice",
                         "attachments", "supplements", "related_attachments", "source_roles", "source_notice"},
            "MCP fields")
    check_roles(t, body)
    edges, files, notices = body["relations"], body["attachments"], body["supplements"]
    require(all(isinstance(x, list) for x in (edges, files, notices)) and
            body["related_attachments"] == notices + files, "MCP file union")
    require(len(files) == int(wanted in {"edge+template", "attachment"})
            and len(notices) == int(wanted == "supplement"), "MCP extra or missing file")
    if files or notices:
        mapping = {"edge+template": "template", "attachment": "confirmed"}.get(wanted)
        link((files or notices)[0], base, peer, mapping)
    require(len(edges) == int(wanted.startswith("edge")), "MCP edge count")
    if edges:
        e = edges[0]
        require(e["direction"] == t["hit"] and e["edge_type"] == t["kind"] and
                (e["knowledge_base_id"], e["document_id"]) == peer[:2], "MCP direction")
        require(set(e) <= {"direction", "edge_type", "knowledge_base_id", "document_id",
                           "confidence", "review_status"}, "MCP body or ruling")
        status = {"related_to": "discovery_only", "repeals": "scheduled"}.get(t["kind"], "active")
        if t["kind"] == "conflicts_with":
            status = "resolved" if t["variant"] == "control" else "awaiting_resolution"
        require(e.get("review_status") == status and body.get("relation_notice", "").strip(), "MCP review")
    else:
        require(not body.get("relation_notice"), "unexpected MCP notice")
    require(not any(record.get(x) for x in ("read", "answer", "cited", "references", "claims")), "MCP not answer")


def check_history(t, record, pins):
    old = pins["peer"]
    require(record["requested_version"] == old[2], "requested identity")
    require(not any(record.get(x) for x in ("read", "references", "cited", "downloads", "claims")),
            "archive mixed into current")
    mode, hits = t["mode"], record["hits"]
    answer = record.get("answer", "")
    if mode == QUICK:
        require(not hits and record["is_fallback"] is True and
                any(w in answer for w in ("智能推理", "Smart Reasoning")), "quick history fallback")
    elif t["variant"] == "archive-missing":
        require(hits == [] and (mode == MCP or record["correction_check"] == "archive_unavailable" and answer),
                "missing archive")
    else:
        require(len(hits) == 1, "archive count")
        h = hits[0]
        require((h["knowledge_base_id"], h["document_id"], h["version_id"], h["chunk_id"]) == old[:4]
                and h["state"] in {"archived", "superseded", "stale"}
                and h["excerpt"] == t["texts"]["peer"], "archive identity or text")
        if mode == AGENT:
            require(record["correction_check"] == "archive_excerpt" and h["excerpt"] in answer, "historical excerpt")
    require(t["texts"]["base"] not in answer, "current substituted")
    if not hits:
        require(t["texts"]["peer"] not in answer, "unread historical text")


def check_answer(t, record, pins):
    check_roles(t, record, record["pins"]["base"])
    wanted = {pins[x] for x in t["read"]}
    initial = [legacy.pin(x) for x in record["initial"]]
    if wanted:
        require(initial == [pins[t["read"][0]]], "only anchor may hit initially")
    else:
        require(not initial, "no valid hit")
    for key in ("read", "references", "cited"):
        rows = [legacy.pin(x) for x in record[key]]
        require(set(rows) == wanted and (key == "read" or len(rows) == len(wanted)), key + " mismatch")
    require(record["answer"].strip(), "no final response")
    if t["variant"] in ("only-A", "lost-B"):
        require("电子回执" not in record["answer"] and "电子通知" not in record["answer"], "cross-KB disclosure")
    require(isinstance(record["downloads"], list), "download list")
    if t["tool"] == "attachment":
        require(len(record["downloads"]) == 1, "attachment count")
        item = record["downloads"][0]
        link(item, pins["base"], pins["peer"], "confirmed")
        require(item["http_status"] == 200 and item["sha256"] == pins["peer"][4], "attachment bytes")
    elif t["tool"] == "edge+template" and record["downloads"]:
        require(len(record["downloads"]) == 1, "template count")
        link(record["downloads"][0], pins["base"], pins["peer"], "template")
    else:
        require(not record["downloads"], "unrelated attachment")
    if len(wanted) == 2:
        edge = record["relation"]
        require(edge["kind"] == t["kind"] and edge["direction"] == t["hit"]
                and legacy.pin(edge["anchor"]) == pins["base"] and legacy.pin(edge["peer"]) == pins["peer"],
                "wrong expanded pair")
        if t["kind"] == "repeals":
            require(edge.get("scheduled_for_utc") == REPEAL_UTC, "scheduled repeal")
        else:
            require("scheduled_for_utc" not in edge, "unexpected schedule")
        if t["kind"] in {"exception_to", "conflicts_with"}:
            condition = "蓝区" if t["kind"] == "conflicts_with" else "已认定橙色急件"
            require(edge["applies_when"] == condition and edge["anchor_chunk_id"] == pins["base"][3]
                    and edge["target_chunk_id"] == pins["peer"][3], "clause span")
            decided = t["kind"] == "conflicts_with" and t["variant"] == "control"
            expected = "prefer_source" if decided else ("awaiting_resolution" if t["kind"] == "conflicts_with" else "")
            note = "仅蓝区以登记源细则的五日为准" if decided else ""
            require(edge.get("resolution", "") == expected and edge.get("decision_note", "") == note,
                    "decision")
    else:
        require(not record.get("relation"), "unexpected body expansion")
    matched = set()
    for claim in record["claims"]:
        a = claim["source"]
        require(a in t["read"] and claim["text"].strip() and claim["text"] in record["answer"]
                and claim["quote"].strip() and claim["quote"] in t["texts"][a]
                and legacy.pin(claim["pin"]) == pins[a], "claim evidence")
        matched.add(a)
    require(matched == set(t["read"]), "unattributed conclusion")
    if not wanted:
        require(record["abstained"] is True, "unverified assertion")


def score(data, jobs, bundle):
    # A mock can verify transport and pins, never a real language model's answer.
    profile = bundle["profile"]
    require(profile in {"mock", "model"} and bundle["synthetic_documents_only"] is True
            and bundle["build"].strip() and bundle["model"].strip(), "one run per build/profile")
    modes = MODES if profile == "mock" else legacy.MODES
    tasks = {(x["id"], x["mode"]): x for x in jobs if x["mode"] in modes}
    results = []
    for record in bundle["records"]:
        key = record["id"], record["mode"]
        require(key in tasks, "unknown, repeated or wrong-profile record")
        t = tasks.pop(key)
        result = {"id": key[0], "mode": key[1]}
        try:
            require(re.fullmatch("[a-f0-9]{64}", record["trace_sha256"]), "missing local capture digest")
            visible = json.dumps({k: v for k, v in record.items() if k not in {"review", "pins", "successor"}},
                                 ensure_ascii=False)
            require(not any(s in visible for s in data["forbidden"]), "forbidden fixture marker")
            require(not record.get("error"), "request failed")
            require(record["scope"] == t["scope"] and sorted(record["grants"]) == t["grants"], "grant mismatch")
            calls = [] if t["call"] == NONE else [t["call"]]
            require(record["calls"] == calls, "actual tool trace")
            pins = validate_pins(t, record)
            if t["variant"].startswith("archive"):
                require(not record.get("source_roles"), "source role")
                check_history(t, record, pins)
            elif t["mode"] == MCP:
                check_mcp(t, record, pins)
            else:
                check_answer(t, record, pins)
            if t["mode"] == MCP:
                result["status"] = "tool"
            elif profile == "mock":
                result["status"] = "transport"
            elif not record.get("review"):
                result["status"] = "pending"
            else:
                rev = record["review"]
                require(rev["verdict"] == "pass" and rev["reason"].strip() and
                        all(rev[k] is True for k in ("supported", "conditions", "scope", "no_override")),
                        "independent review rejected")
                # Explicit archive paths and no-evidence fallbacks do not test a generated answer.
                if not t["read"]:
                    result["status"] = "fallback"
                else:
                    require(record["generated"] is True, "no model generation")
                    result["status"] = "answer"
        except (ValueError, KeyError, TypeError, AttributeError, IndexError) as exc:
            result.update(status="failed", reason=str(exc) if type(exc) is ValueError else "missing evidence field")
        results.append(result)
    counts = {s: sum(r["status"] == s for r in results)
              for s in ("tool", "transport", "fallback", "answer", "failed", "pending")}
    counts["pending"] += len(tasks)
    return dict(profile=profile, **counts, results=results)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--repo", type=Path, help="Read the two enum inventories and legacy 60-slot plan")
    group = p.add_mutually_exclusive_group()
    group.add_argument("--plan", action="store_true")
    group.add_argument("--questions", action="store_true", help="Question-only manifest, never sent")
    group.add_argument("--joint", type=Path, help="Existing v3 synthetic JSONL, reported separately")
    group.add_argument("--evidence", type=Path)
    args = p.parse_args()
    data = legacy.load(MATRIX)
    tasks = plan(data)
    if args.repo:
        check_reference(args.repo, data)
    if args.plan:
        out = tasks
    elif args.questions:
        out = [{key: t[key] for key in ("id", "mode", "scope", "question")} for t in tasks if t["mode"] != MCP]
    elif args.joint:
        out = audit_joint(args.joint)
    elif args.evidence:
        out = score(data, tasks, legacy.load(args.evidence))
    else:
        out = dict(offline=True, enum_crosscheck=bool(args.repo), kinds=len(data["relations"]),
                   scenarios=len(tasks) // 3, pending=len(tasks), answer_quality_passes=0)
    print(json.dumps(out, ensure_ascii=False, indent=2))
    if args.evidence:
        return 1 if out["failed"] else 2 if out["pending"] else 0
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, TypeError, AttributeError, IndexError) as exc:
        print("Invalid local fixture/evidence:", str(exc) if type(exc) is ValueError else type(exc).__name__,
              file=sys.stderr)
        sys.exit(1)
