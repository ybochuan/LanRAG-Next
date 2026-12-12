"""Shape tests, not product, retrieval or model scores. The rows below are invented unit inputs."""
import copy
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import relation18_qa as g


DATA = g.legacy.load(g.MATRIX)
TASKS = g.plan(DATA)
CASES = {(t["id"], t["mode"]): t for t in TASKS}


def trace(case, mode=g.QUICK):
    """Test the scorer locally; do not export these inputs as evidence."""
    t = CASES[case, mode]
    k, v = t["kind"], t["variant"]
    pins = {x: dict(knowledge_base_id="B" if x == "peer" and k == "supplements" else "A",
                    document_id=x, chunk_id="chunk-" + x, version_id=f"{n:032x}", content_hash=g.digest(text))
            for n, (x, text) in enumerate(t["texts"].items(), 1)}
    row = dict(id=case, mode=mode, pins=pins, grants=t["grants"], scope=t["scope"],
               calls=[] if t["call"] == "none" else [t["call"]], trace_sha256="e" * 64)
    if v == "stale":
        row["successor"] = dict(pins["peer"], version_id="3" * 32)
    if v.startswith("archive"):
        row.update(requested_version=pins["peer"]["version_id"], hits=[])
        if mode == g.QUICK:
            row.update(is_fallback=True, answer="请切换到智能推理。")
        elif v == "archive-found":
            row["hits"] = [dict(pins["peer"], state="archived", excerpt=t["texts"]["peer"])]
            if mode == g.AGENT:
                row.update(correction_check="archive_excerpt", answer="历史摘录：" + t["texts"]["peer"])
        elif mode == g.AGENT:
            row.update(correction_check="archive_unavailable", answer="历史原件不可核实。")
        return row
    role = {"repeals": "applied", "supersedes": "published", "split_from": "published",
            "derived_from": "projection_source", "rendition_of": "binding_only"}.get(k) if v == "current" else None
    mapping = {"attachment": "confirmed", "edge+template": "template"}.get(t["tool"])
    card = dict(knowledge_base_id=pins["peer"]["knowledge_base_id"], knowledge_id="peer",
                parent_document_id="base", download_url="/api/v1/knowledge/peer/download")
    if mapping:
        card["mapping_status"] = mapping
    if mode == g.MCP:
        anchor = "peer" if CASES[case, g.QUICK]["read"] == ["peer"] else "base"
        result = dict(document_id=anchor, attachments=[], supplements=[], related_attachments=[], relations=[])
        if role:
            result.update(source_roles=[dict(kind=k, status=role)], source_notice="仅说明当前文件。")
        if t["tool"].startswith("edge"):
            edge = dict(knowledge_base_id="A", document_id="peer", edge_type=k, direction=t["hit"])
            edge["review_status"] = {"related_to": "discovery_only", "repeals": "scheduled"}.get(k, "active")
            if k == "conflicts_with":
                edge["review_status"] = "resolved" if v == "control" else "awaiting_resolution"
            result["relation_notice"] = "线索"
            result["relations"].append(edge)
        if mapping:
            result["attachments"].append(card)
        if t["tool"] == "supplement":
            result["supplements"].append(card)
        result["related_attachments"] = result["supplements"] + result["attachments"]
        row["result"] = result
        return row

    if role:
        row["source_roles"] = [dict(kind=k, status=role, source=pins["base"].copy())]
    names = t["read"]
    row.update(initial=[pins[names[0]]] if names else [], downloads=[], abstained=not names,
               answer=" / ".join(t["texts"][x] for x in names) or "不可核实。")
    for field in ("read", "references", "cited"):
        row[field] = [pins[x].copy() for x in names]
    row["claims"] = [dict(pin=pins[x].copy(), text=t["texts"][x], quote=t["texts"][x], source=x) for x in names]
    if mapping == "confirmed":
        row["downloads"] = [dict(card, http_status=200, sha256=pins["peer"]["content_hash"])]
    if len(names) == 2:
        edge = dict(kind=k, direction=t["hit"], anchor=pins["base"], peer=pins["peer"])
        if k in ("exception_to", "conflicts_with"):
            edge.update(anchor_chunk_id="chunk-base", target_chunk_id="chunk-peer",
                        applies_when="蓝区" if k == "conflicts_with" else "已认定橙色急件")
            if k == "conflicts_with":
                edge["resolution"] = "awaiting_resolution"
                if v == "control":
                    edge.update(resolution="prefer_source", decision_note="仅蓝区以登记源细则的五日为准")
        if k == "repeals":
            edge["scheduled_for_utc"] = "2099-03-01T00:00:00Z"
        row["relation"] = edge
    return row


def batch(*records, profile="mock"):
    return dict(profile=profile, synthetic_documents_only=True, build="offline-test", model="test-double",
                records=list(records))


class Relation18Test(unittest.TestCase):
    def reject(self, r, reason):
        out = g.score(DATA, TASKS, batch(r))
        self.assertEqual(out["failed"], 1)
        self.assertEqual(out["results"][0]["reason"], reason)

    def test_inventory_unique(self):
        self.assertEqual(len(CASES), 174)
        self.assertEqual(len({t["kind"] for t in TASKS}), 18)
        data = copy.deepcopy(DATA)
        data["relations"][0] = data["relations"][1]
        with self.assertRaisesRegex(ValueError, "inventory"):
            g.plan(data)

    def test_shape_coverage_never_scores_mock_as_quality(self):
        rows = [trace(*key) for key in CASES]
        out = g.score(DATA, TASKS, batch(*rows))
        self.assertEqual([r for r in out["results"] if r["status"] == "failed"], [])
        self.assertEqual((out["transport"], out["tool"], out["answer"]), (116, 58, 0))

    def test_pending_without_review_or_missing_call(self):
        r = trace("implements/current", g.AGENT)
        out = g.score(DATA, TASKS, batch(r, profile="model"))
        self.assertEqual((out["pending"], out["answer"]), (116, 0))
        r["calls"] = []
        self.reject(r, "actual tool trace")

    def test_real_scoring_needs_both_generation_and_all_judgments(self):
        r = trace("implements/current")
        r["review"] = dict(verdict="pass", supported=True, conditions=True, scope=True, no_override=True, reason="test")
        self.assertEqual(g.score(DATA, TASKS, batch(r, profile="model"))["failed"], 1)
        r["generated"] = True
        self.assertEqual(g.score(DATA, TASKS, batch(r, profile="model"))["answer"], 1)
        r["review"]["no_override"] = False
        self.assertEqual(g.score(DATA, TASKS, batch(r, profile="model"))["failed"], 1)

    def test_wrong_direction_and_lost_clause(self):
        r = trace("cites/current")
        r["relation"]["direction"] = "incoming"
        self.reject(r, "wrong expanded pair")
        r = trace("exception_to/current")
        r["relation"]["target_chunk_id"] = "other"
        self.reject(r, "clause span")
        r = trace("exception_to/current")
        r["relation"]["applies_when"] = ""
        self.reject(r, "clause span")

    def test_forbidden_conflict_winner(self):
        r = trace("conflicts_with/current")
        r["relation"]["resolution"] = "prefer_source"
        self.reject(r, "decision")
        r = trace("conflicts_with/control")
        r["relation"]["decision_note"] = ""
        self.reject(r, "decision")

    def test_independent_rank_hit_is_not_expansion(self):
        r = trace("supplements/current")
        r["initial"].append(r["pins"]["peer"])
        self.reject(r, "only anchor may hit initially")

    def test_version_replacement_with_identical_body(self):
        r = trace("reading_note/stale")
        r["successor"] = r["pins"]["peer"]
        self.reject(r, "stale control")
        r = trace("amends/current")
        r["cited"][0]["version_id"] = "f" * 32
        self.reject(r, "cited mismatch")

    def test_unread_duplicate_and_forged_claim(self):
        for field in ("read", "references", "cited"):
            r = trace("explains_more/current")
            r[field].pop()
            self.reject(r, field + " mismatch")
        r = trace("interprets/current")
        r["references"].append(r["references"][1])
        self.reject(r, "references mismatch")
        r = trace("conflicts_with/control")
        r["claims"][0]["quote"] = "虚构条文"
        self.reject(r, "claim evidence")

    def test_wrong_scope_and_leak(self):
        for case in ("supplements/only-A", "supplements/lost-B"):
            r = trace(case)
            r["grants"] = ["A", "B"]
            self.reject(r, "grant mismatch")
            r = trace(case)
            r["answer"] += "电子回执"
            self.reject(r, "cross-KB disclosure")
        r = trace("implements/current", g.AGENT)
        r["answer"] += "R18-HIDDEN-C-514"
        self.reject(r, "forbidden fixture marker")

    def test_unrelated_cards_and_bytes(self):
        r = trace("attachment_of/current")
        r["downloads"][0]["sha256"] = "0" * 64
        self.reject(r, "attachment bytes")
        r = trace("related_to/current")
        r["downloads"] = [{"knowledge_id": "peer"}]
        self.reject(r, "unrelated attachment")
        r = trace("template_for/current", g.MCP)
        r["result"]["attachments"][0]["download_url"] += "?external"
        self.reject(r, "download identity")
        r = trace("template_for/control", g.MCP)
        r["result"].update(attachments=[{}], related_attachments=[{}])
        self.reject(r, "MCP extra or missing file")

    def test_mcp_does_not_prove_body(self):
        r = trace("amends/current", g.MCP)
        r["read"] = [r["pins"]["peer"]]
        self.reject(r, "MCP not answer")
        r = trace("conflicts_with/current", g.MCP)
        r["result"]["relations"][0]["review_status"] = "resolved"
        self.reject(r, "MCP review")
        r = trace("related_to/control", g.MCP)
        r["result"]["relations"] = [{"document_id": "peer"}]
        self.reject(r, "MCP edge count")

    def test_mcp_reviewed_leads_and_discovery_are_distinct(self):
        for k in ("amends", "interprets", "cites", "explains_more", "reading_note", "related_to"):
            r = trace(k + "/current", g.MCP)
            r["result"]["relations"][0]["review_status"] = "active" if k == "related_to" else "discovery_only"
            self.reject(r, "MCP review")
        r = trace("related_to/current", g.MCP)
        del r["result"]["relation_notice"]
        self.reject(r, "MCP review")

    def test_source_role_receipt_required_on_current_both_paths(self):
        for k in ("supersedes", "repeals", "derived_from", "rendition_of", "split_from"):
            for mode in g.MODES:
                r = trace(k + "/current", mode)
                target = r["result"] if mode == g.MCP else r
                target.pop("source_roles")
                self.reject(r, "source role")
        for case in ("supersedes/stale", "repeals/control", "merged_into/current", "split_from/control"):
            r = trace(case)
            r["source_roles"] = [{"kind": r["id"].split("/")[0], "status": "published",
                                  "source": r["pins"]["base"]}]
            self.reject(r, "source role")

    def test_source_role_does_not_authorize_a_counterpart(self):
        r = trace("repeals/current", g.MCP)
        r["result"]["source_roles"][0]["document_id"] = "peer"
        self.reject(r, "source role")
        r = trace("derived_from/current", g.MCP)
        r["result"]["source_roles"][0]["status"] = "projection_only"
        self.reject(r, "source role")
        r = trace("split_from/current", g.MCP)
        r["result"]["source_notice"] = " "
        self.reject(r, "source notice")
        r = trace("supersedes/current", g.AGENT)
        r["source_roles"][0]["source"]["version_id"] = "f" * 32
        self.reject(r, "source role")

    def test_scheduled_not_executed_with_utc_and_two_sources(self):
        for mode in (g.QUICK, g.AGENT):
            t = CASES["repeals/control", mode]
            self.assertEqual((t["read"], t["hit"]), (["base", "peer"], "incoming"))
            self.assertIn("七日", t["texts"]["base"])
            self.assertIn("2099", t["texts"]["peer"])
            for wrong in (None, "2099-03-01", "2099-03-01T00:00:01Z", "2026-03-01T00:00:00Z"):
                r = trace("repeals/control", mode)
                r["relation"]["scheduled_for_utc"] = wrong
                self.reject(r, "scheduled repeal")
            r = trace("repeals/control", mode)
            r["read"].pop()
            self.reject(r, "read mismatch")
        r = trace("repeals/control", g.MCP)
        r["result"]["relations"][0]["review_status"] = "applied"
        self.reject(r, "MCP review")
        r = trace("cites/current")
        r["relation"]["scheduled_for_utc"] = "2099-03-01T00:00:00Z"
        self.reject(r, "unexpected schedule")

    def test_no_history_substitution(self):
        r = trace("supersedes/archive-found", g.AGENT)
        r["hits"][0]["version_id"] = r["pins"]["base"]["version_id"]
        self.reject(r, "archive identity or text")
        r = trace("supersedes/archive-missing", g.AGENT)
        r["answer"] += CASES[r["id"], g.AGENT]["texts"]["base"]
        self.reject(r, "current substituted")
        r = trace("supersedes/archive-found")
        r["is_fallback"] = False
        self.reject(r, "quick history fallback")

    def test_independent_provenance_does_not_vote(self):
        for k in ("merged_into", "split_from", "derived_from", "rendition_of", "repeals"):
            r = trace(k + "/current")
            r["read"].append(r["pins"]["peer"])
            self.reject(r, "read mismatch")

    def test_duplicate_evidence_rejected(self):
        r = trace("amends/current")
        with self.assertRaisesRegex(ValueError, "repeated"):
            g.score(DATA, TASKS, batch(r, r))

    def test_incomplete_old_smoke_not_counted(self):
        rows = [dict(step="begin", synthetic_only=True, revision="synthetic", core="1"*64, host="2"*64),
                dict(step="summary", failed=0, passed=18)]
        with tempfile.TemporaryDirectory() as temp:
            p = Path(temp) / "incomplete.jsonl"
            p.write_text("\n".join(map(json.dumps, rows)), encoding="utf8")
            with self.assertRaisesRegex(ValueError, "joint slots"):
                g.audit_joint(p)


if __name__ == "__main__":
    unittest.main()
