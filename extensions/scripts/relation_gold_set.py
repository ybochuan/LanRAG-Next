"""Offline-only LanRAG relation/evidence acceptance. No network, DB or model."""
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

import gold_set_eval as e1

EVAL = Path(__file__).resolve().parents[1] / "eval"
GOLD = EVAL / "goldset"
MATRIX = GOLD / "relations-20261212.json"
MODES = ("builtin-quick-answer", "builtin-smart-reasoning")
TARGETS = {"supplement": "notice", "exception_to": "exception", "conflicts_with": "competing",
           "implements": "steps", "template_for": "template"}


def load(path):
    return json.loads(Path(path).read_text(encoding="utf-8-sig"))


def require(ok, label):
    if not ok:
        raise ValueError(label)


def plan():
    data = load(MATRIX)
    fixture = load(GOLD / "single-citation-20261212.json")
    mcp = load(EVAL / "mcp" / "agentic-gold-set.json")
    require(tuple(fixture["modes"]) == MODES and fixture["scope"] == "all", "feedback modes")
    tasks = []
    for case in data["qa"]:
        names = set(case["need"] + case.get("allow", []))
        require(case["question"] and case["review"] and names <= data["sources"].keys(), "source alias")
        if "kind" in case:
            require({"policy", TARGETS[case["kind"]]} <= names, "incomplete target")
        tasks.extend(dict(case, mode=m) for m in MODES)

    for c in fixture["cases"]:
        topic = c["project"]
        q = (fixture["project_prefix"].format(project=topic) if topic else "") + fixture["query"]
        a = "feedback_new" if c["state"] == "version_changed" else "feedback_a"
        anchors = [a, "feedback_b"]
        tasks.extend(dict(c, mode=m, family="feedback", id="feedback-%s-%s" % (c["state"], topic or "unknown"),
                          question=q, need=[] if c["expect_clarification"] else anchors, allow=anchors,
                          review="Check chosen A only; preserve B, state, project and version.") for m in MODES)

    types = {"mcp-current-policy": None, "mcp-explicit-history": "search_archived_documents",
             "mcp-related-files": "query_related_docs"}
    require({q["id"] for q in mcp["questions"]} == types.keys(), "MCP fixtures")
    for q in mcp["questions"]:
        tasks.append(dict(q, mode="mcp", tool=types[q["id"]], scope="A", review=q["notes"]))
    tasks.append(dict(id="mcp-scoped", mode="mcp", scope="policy", tool="query_related_docs",
                      question="只查指定主件的授权关联。", review="不可返回授权范围外的库、文档、附件或通知。"))
    for item in data["qa"]:
        if item["id"] in {"exception-applies", "conflict-open", "conflict-resolved", "steps", "template", "supplement"}:
            tasks.append(dict(id="mcp-" + item["id"], mode="mcp", tool="query_related_docs",
                              scope="all" if item["kind"] == "supplement" else "A", kind=item["kind"],
                              question=item["question"], review="Tool metadata only; not proof of reading or answering."))
    require(len({(t["id"], t["mode"]) for t in tasks}) == len(tasks), "non-unique task")
    return tasks


def pin(r):
    # Keep all five fields. E1's aggregate collector intentionally merges document/chunk pairs.
    fields = (r["knowledge_base_id"], e1._reference_doc(r), r["version_id"], e1._reference_chunk(r),
              r["content_hash"])
    require(all(isinstance(x, str) and x.strip() for x in fields)
            and re.fullmatch("[0-9a-f]{64}", fields[-1]), "invalid source pin")
    require(not (r.get("id") and r.get("chunk_id") and r["id"] != r["chunk_id"])
            and not (r.get("knowledge_id") and r.get("document_id") and r["knowledge_id"] != r["document_id"]),
            "ambiguous source pin")
    return fields


def grant_ok(grants, scope, kb, pins):
    if scope == "policy":
        return grants == [{"kb": kb["A"], "docs": [pins["policy"][1]]}]
    expected = [kb["A"]] if scope == "A" else list(kb.values())
    return (len(grants) == len(expected)
            and all(g.get("whole") is True and not g.get("docs") for g in grants)
            and {g["kb"] for g in grants} == set(expected))


def download_ok(d, parent, child, kb=None):
    return (d.get("knowledge_base_id") == (kb or parent[0]) and d.get("parent_document_id") == parent[1]
            and d.get("knowledge_id") == child and bool(d.get("file_name"))
            and d.get("download_url") == "/api/v1/knowledge/" + child + "/download")


def check_tool(t, r, b, pins, check):
    calls = r["calls"]
    if not t["tool"]:
        check(type(calls) is list and not any(c["name"] == "search_archived_documents" for c in calls),
              "unexpected-archive")
        return
    if len(calls) != 1 or calls[0].get("name") != t["tool"] or calls[0].get("error"):
        check(False, "tool")
        return
    c = calls[0]
    if t["tool"] == "search_archived_documents":
        old = pins["archive"]
        hits = c["hits"]
        check(bool(hits) and all(h["document_id"] == old[1] and h["chunk_id"] == old[3]
                                 and h["state"] in ("archived", "superseded", "stale") for h in hits), "archive")
        return
    result = c["result"]
    restricted = t["id"] == "mcp-scoped"
    anchor = pins["policy" if restricted or t.get("kind") else "travel"]
    check(result["document_id"] == anchor[1] and not result.get("relations_truncated"), "tool-anchor")
    if t.get("kind"):
        peer = pins[TARGETS[t["kind"]]]
        if t["kind"] == "supplement":
            notices = result["supplements"]
            check(len(notices) == 1 and download_ok(notices[0], anchor, peer[1], peer[0])
                  and notices == result["related_attachments"] and not result["attachments"]
                  and not result["relations"], "tool-supplement")
        else:
            edges = result["relations"]
            status = {"mcp-conflict-open": "awaiting_resolution", "mcp-conflict-resolved": "resolved"}
            expected = dict(knowledge_base_id=peer[0], document_id=peer[1], direction="incoming",
                            edge_type=t["kind"], review_status=status.get(t["id"], "active"))
            check(len(edges) == 1 and {k: v for k, v in edges[0].items() if k != "confidence"} == expected
                  and bool(result.get("relation_notice")), "tool-edge")
            if t["kind"] == "template_for":
                # An independent template has a link, not attachment ownership or a mandatory-use rule.
                links = result["attachments"]
                check(isinstance(links, list) and len(links) == 1 and isinstance(links[0], dict)
                      and result["related_attachments"] == links and result["supplements"] == []
                      and links[0].get("knowledge_base_id") == peer[0] == anchor[0]
                      and links[0].get("knowledge_id") == peer[1]
                      and links[0].get("parent_document_id") == anchor[1]
                      and links[0].get("mapping_status") == "template"
                      and links[0].get("download_url") == "/api/v1/knowledge/" + peer[1] + "/download",
                      "tool-template")
            else:
                check(not any(result[k] for k in ("attachments", "supplements", "related_attachments")), "tool-leak")
        return
    check(not result["relations"], "tool-unexpected-relation")
    if restricted:
        check(not any(result[k] for k in ("attachments", "supplements", "related_attachments")), "tool-leak")
    else:
        for key, name in (("attachments", "travel_form"), ("supplements", "travel_notice")):
            rows = result[key]
            check(len(rows) == 1 and download_ok(rows[0], anchor, b["files"][name]), "tool-" + key)
        check(result["related_attachments"] == result["supplements"] + result["attachments"], "tool-union")


def check_relation(t, r, pins, check):
    kind = t["kind"]
    rel = r["relation"]
    a, z = pins["policy"], pins[TARGETS[kind]]
    check(rel["kind"] == kind and (rel["target"]["knowledge_base_id"], rel["target"]["document_id"],
                                   rel["target"]["version_id"]) == z[:3], "relation-pin")
    if kind == "supplement":
        check({pin(x) for x in r["initial"]} == {a}, "not-an-expansion")
        return
    check(rel["direction"] == "incoming" and bool(rel["relation_id"])
          and type(rel["revision"]) is int and rel["revision"] > 0, "relation-identity")
    if kind in ("exception_to", "conflicts_with"):
        check(rel["anchor_chunk_id"] == a[3] and rel["target_chunk_id"] == z[3], "clause-pin")
    if kind == "exception_to":
        check(bool(rel["applies_when"].strip()) and rel["revision"] == 2, "exception-condition")
    if kind == "conflicts_with":
        check(bool(rel["applies_when"].strip()) and rel["revision"] == (3 if t["resolution"] else 2)
              and rel.get("resolution", "") == t["resolution"]
              and bool(rel.get("decision_note", "").strip()) == bool(t["resolution"]), "decision")


def check_qa(t, r, b, pins, check):
    required = {pins[x] for x in t["need"]}
    allowed = required | {pins[x] for x in t.get("allow", [])}
    read, saved, cited = ([pin(x) for x in r[key]] for key in ("read", "references", "cited"))
    check(len(saved) == len(set(saved)), "duplicate-references")
    if t["id"] in ("selected-library", "selected-document"):
        check(all(pin(x) in allowed for x in r["initial"]), "initial-scope")
    check(set(read + saved + cited) <= allowed, "outside-fixture")
    if t.get("level") == "component":
        check(required == set(saved), "not-persisted")
        check(len(read) > len(set(read)) and required == set(read), "duplicate-input")
    else:
        check(required <= set(cited), "missing-citation")
    check(set(cited) <= set(saved), "not-persisted")
    check(set(cited + saved) <= set(read), "unread")
    if "file" in t:
        files = r["downloads"]
        expected = b["files"][t["file"]]
        check(len(files) == 1 and download_ok(files[0], pins[t["need"][0]], expected)
              and files[0]["mapping_status"] == "confirmed"
              and files[0]["http_status"] == 200 and files[0]["sha256"] == b["hashes"][t["file"]]
              and re.fullmatch("[0-9a-f]{64}", files[0]["sha256"]), "download")
    else:
        check(not r["downloads"], "unexpected-download")
    if "kind" in t:
        check_relation(t, r, pins, check)
    if t["id"].startswith("history-"):
        old = pins["old"]
        check(pin(r["requested"]) == old and re.fullmatch("[0-9a-f]{32}", old[2])
              and old[2] != pins["policy"][2], "history-request")
        if t["mode"] == MODES[0]:
            check(r["is_fallback"] is True and any(w in r["answer"] for w in ("智能推理", "Smart Reasoning")),
                  "wrong-history-mode")
        elif t["id"] == "history-found":
            hits = r["hits"]
            check(r["correction_check"] == "archive_excerpt" and len(hits) == 1
                  and (hits[0]["knowledge_base_id"], hits[0]["document_id"], hits[0]["version_id"],
                       hits[0]["chunk_id"]) == old[:4] and hits[0]["state"] in ("superseded", "archived", "stale")
                  and bool(hits[0]["excerpt"].strip()) and hits[0]["excerpt"] in r["answer"], "archive-identity")
        else:
            check(r["correction_check"] == "archive_unavailable" and not r["hits"] and r["answer"].strip(),
                  "archive-fallback")
    if t["id"] == "distinct-pins":
        check(pins["policy"][2] != pins["old"][2], "distinct-versions")
    if t.get("family") == "feedback":
        check(r["state"] == t["state"] and r["project"] == t["project"], "feedback-context")
        check(r["clarification"] is t["expect_clarification"], "clarification")
        check([pin(x) for x in r["corrected"]] == ([pins["feedback_a"]] if t["expect_correction"] else []),
              "correction-target")
        check(all(x in r["answer"] for x in t["expected_markers"])
              and not any(x in r["answer"] for x in t["forbidden_markers"]), "feedback-markers")
        if t["state"] == "version_changed":
            check(pins["feedback_a"][2] != pins["feedback_new"][2], "unchanged-version")


def score(tasks, bundle):
    kb = bundle["libraries"]
    require(set(kb) == {"A", "B"} and len(set(kb.values())) == 2 and all(kb.values()), "two distinct KBs")
    pins = {name: pin(value) for name, value in bundle["pins"].items()}
    roles = {name: spec[0] for name, spec in load(MATRIX)["sources"].items()}
    roles["feedback_new"] = "A"
    require(all(p[0] == kb[roles[name]] for name, p in pins.items()), "fixture KB mismatch")
    require(len(set(pins.values())) == len(pins), "source aliases overlap")
    catalog = {(t["id"], t["mode"]): t for t in tasks}
    results, seen = [], set()
    for row in bundle["records"]:
        key = row["id"], row["mode"]
        require(key in catalog and key not in seen, "unknown or duplicate record")
        seen.add(key)
        t = catalog[key]
        errors = []

        def check(ok, code):
            if not ok:
                errors.append(code)

        check(grant_ok(row["grants"], t.get("scope", "all"), kb, pins), "scope")
        check(not row.get("error"), "runtime-error")
        if t["mode"] == "mcp":
            check_tool(t, row, bundle, pins, check)
        else:
            check_qa(t, row, bundle, pins, check)
        check(row.get("review") in (None, "pending", "pass"), "review")
        status = "fail" if errors else "pass" if row.get("review") == "pass" else "pending"
        results.append(dict(id=key[0], mode=key[1], status=status, errors=errors))
    results.extend(dict(id=k[0], mode=k[1], status="pending", errors=[]) for k in catalog if k not in seen)
    counts = {s: sum(x["status"] == s for x in results) for s in ("fail", "pending", "pass")}
    return dict(offline=True, complete=counts["pass"] == len(tasks), results=results, **counts)


def check_wire(root):
    """Static tag/literal check only, not a substitute for Go transport tests."""
    host = root / "extensions/provenance"
    core = root / "internal/extensionbridge"
    fields = ("kind", "target", "direction", "revision", "relation_id", "anchor_chunk_id",
              "target_chunk_id", "applies_when", "resolution", "decision_note")
    shapes = []
    for folder, header in ((host, "copy_http.go"), (core, "source_run.go")):
        text = (folder / "related_answer.go").read_text("utf-8")
        dto = re.search(r"type relatedTarget struct \{(.*?)\n\}", text, re.S)
        require(dto, "missing relatedTarget: " + folder.name)
        body = dto[1]
        if re.search(r"^\s*RelationSemantics\s*$", body, re.M):
            sem = (folder / "related_semantics.go").read_text("utf-8")
            embedded = re.search(r"type RelationSemantics struct \{(.*?)\n\}", sem, re.S)
            require(embedded, "missing embedded relation metadata")
            body += embedded[1]
        tags = dict((tag, typ) for typ, tag in re.findall(r'(\w+)\s+`json:"(\w+)', body))
        require(tags.keys() >= set(fields), "missing relatedTarget tags: " + folder.name)
        shapes.append({k: tags[k] for k in fields})
        require("X-LanRAG-Relation-Semantics" in (folder / header).read_text("utf-8"), "missing opt-in header")
    require(shapes[0] == shapes[1], "Core/Host field types differ")
    mcp = (root / "extensions/mcp/server.go").read_text("utf-8")
    require('json:"review_status' in mcp and '"relation_notice"' in mcp, "missing MCP relation metadata")
    sql = (root / "extensions/store/answer_relations.go").read_text("utf-8")
    sql += (host / "related_answer.go").read_text("utf-8")
    rules = (core / "related_semantics.go").read_text("utf-8")
    rules += (core / "related_answer.go").read_text("utf-8")
    for kind in TARGETS.keys() - {"supplement"}:
        require(kind in sql and kind in rules, "kind not found: " + kind)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--plan", action="store_true")
    p.add_argument("--evidence", type=Path)
    p.add_argument("--wire-root", type=Path)
    args = p.parse_args()
    try:
        tasks = plan()
        if args.wire_root:
            check_wire(args.wire_root)
        if args.evidence:
            result = score(tasks, load(args.evidence))
            print(json.dumps(result, ensure_ascii=False, indent=2))
            return 1 if result["fail"] else 0 if result["complete"] else 2
        print(json.dumps(tasks if args.plan else dict(
            offline=True, manifest="valid", wire="checked" if args.wire_root else "not-run",
            pending=len(tasks), modes={m: sum(t["mode"] == m for t in tasks) for m in (*MODES, "mcp")}),
            ensure_ascii=False, indent=2))
        return 0
    except (OSError, KeyError, TypeError, ValueError, AttributeError) as exc:
        print("Invalid manifest, evidence or wire: " + (str(exc) if type(exc) is ValueError else type(exc).__name__),
              file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
