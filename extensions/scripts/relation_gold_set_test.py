"""Synthetic tests for the offline verifier. No app, model or user profile."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import relation_gold_set as gate


def local_pin(kb, name):
    return dict(knowledge_base_id=kb, knowledge_id=name, version_id="v1",
                id=name + "-chunk", content_hash="a" * 64)


def fixture():
    p, n = local_pin("a", "policy"), local_pin("b", "notice")
    return {"libraries": {"A": "a", "B": "b"}, "pins": {"policy": p, "notice": n},
            "records": [{"id": "global", "mode": "builtin-quick-answer",
                         "grants": [{"kb": "a", "whole": True}, {"kb": "b", "whole": True}],
                         "read": [p, n], "references": [p, n], "cited": [p, n], "downloads": [],
                         "review": "pass"}]}


class RelationGateTest(unittest.TestCase):
    def setUp(self):
        self.tasks = gate.plan()
        self.bundle = fixture()
        self.row = self.bundle["records"][0]

    def check_row(self):
        return gate.score(self.tasks, self.bundle)["results"][0]

    def fail_on(self, message):
        result = self.check_row()
        self.assertEqual(result["status"], "fail", result)
        self.assertIn(message, result["errors"])

    def test_combines_existing_manifests_without_counting_unmeasured_cases(self):
        self.assertEqual(sum(t.get("family") == "feedback" for t in self.tasks), 14)
        self.assertEqual(sum(t["mode"] == "mcp" for t in self.tasks), 10)
        self.assertEqual(self.check_row()["status"], "pass")
        result = gate.score(self.tasks, self.bundle)
        self.assertEqual(result["pending"], len(self.tasks) - 1)
        self.assertFalse(result["complete"])

    def test_review_cannot_be_inferred_from_tool_or_citations(self):
        del self.row["review"]
        self.assertEqual(self.check_row()["status"], "pending")

    def test_default_and_explicit_fences(self):
        self.row["grants"].pop()
        self.fail_on("scope")
        self.row["id"] = "selected-document"
        self.row["initial"] = self.row["read"][:1]
        self.fail_on("scope")
        self.row["grants"] = [{"kb": "a", "docs": ["policy"]}]
        self.fail_on("outside-fixture")
        for key in ("references", "read", "cited"):
            self.row[key] = self.row[key][:1]
        self.assertEqual(self.check_row()["status"], "pass")

    def test_reference_not_seen_in_prompt(self):
        self.row["read"].pop()
        self.fail_on("unread")

    def test_duplicate_different_score_not_hidden_by_e1(self):
        self.row["references"].append(dict(self.row["references"][0], score=0.15))
        self.fail_on("duplicate-references")

    def test_wrong_hash_or_pin_cannot_be_substituted(self):
        for override in (dict(content_hash="b" * 64), dict(version_id="v2")):
            self.row["cited"][0] = dict(self.bundle["pins"]["policy"], **override)
            self.fail_on("missing-citation")

    def test_different_pins_same_document_chunk_and_hash(self):
        self.row["id"] = "distinct-pins"
        old = dict(self.bundle["pins"]["policy"], version_id="v0")
        self.bundle["pins"]["old"] = old
        for key in ("references", "read", "cited"):
            self.row[key][1] = old
        self.row["read"].append(dict(self.row["read"][0], score=0.4))
        self.row["cited"] = []
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["references"].pop()
        self.fail_on("not-persisted")

    def test_missing_history_is_not_current_fallback(self):
        self.row["id"] = "history-missing"
        self.bundle["pins"]["old"] = self.row["requested"] = dict(local_pin("a", "old"), version_id="0" * 32)
        self.row.update(answer="请切换到智能推理", is_fallback=True)
        self.fail_on("outside-fixture")
        for key in ("references", "read", "cited"):
            self.row[key] = []
        self.assertEqual(self.check_row()["status"], "pass")

    def test_mcp_history_requires_tool_not_current_doc(self):
        self.row["id"], self.row["mode"] = "mcp-explicit-history", "mcp"
        self.row["grants"].pop()
        self.row["calls"] = []
        self.fail_on("tool")
        self.bundle["pins"]["archive"] = local_pin("a", "old")
        self.row["calls"] = [dict(name="search_archived_documents", hits=[
            dict(document_id="old", chunk_id="old-chunk", state="archived")])]
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["calls"][0]["hits"][0]["state"] = "active"
        self.fail_on("archive")

    def test_duplicate_artifact_is_not_an_extra_case(self):
        self.bundle["records"].append(self.row)
        with self.assertRaises(ValueError):
            gate.score(self.tasks, self.bundle)

    def set_pair(self, key, name, kb="a"):
        self.row["id"] = key
        p = self.bundle["pins"]["policy"]
        other = self.bundle["pins"][name] = local_pin(kb, name)
        for field in ("references", "read", "cited"):
            self.row[field] = [p, other]
        self.row["relation"] = dict(kind=next(k for k, v in gate.TARGETS.items() if v == name),
                                    direction="incoming", revision=2, relation_id="r1",
                                    target=dict(knowledge_base_id=kb, document_id=name, version_id="v1"),
                                    anchor_chunk_id=p["id"], target_chunk_id=other["id"])

    def test_cross_library_supplement_requires_expansion_after_initial_miss(self):
        self.set_pair("supplement", "notice", "b")
        self.row["initial"] = self.row["read"][:1]
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["initial"] = self.row["read"]
        self.fail_on("not-an-expansion")
        self.row["relation"]["target"]["knowledge_base_id"] = "a"
        self.fail_on("relation-pin")

    def test_implementing_rules_and_templates_need_bodies_not_handles(self):
        for s in ("steps", "template"):
            self.set_pair(s, s)
            self.assertEqual(self.check_row()["status"], "pass")
            self.row["read"].pop()
            self.fail_on("unread")

    def test_condition_and_resolution_not_interchangeable(self):
        self.set_pair("exception-applies", "exception")
        self.row["relation"]["applies_when"] = "orange"
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["relation"]["anchor_chunk_id"] = "wrong"
        self.fail_on("clause-pin")
        self.set_pair("conflict-open", "competing")
        self.row["relation"]["applies_when"] = "shared"
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["relation"].update(resolution="prefer_source", decision_note="approved", revision=3)
        self.fail_on("decision")
        self.row["id"] = "conflict-resolved"
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["relation"]["direction"] = "outgoing"
        self.fail_on("relation-identity")

    def test_download_and_required_clause_are_separate(self):
        self.row["id"] = "attachment-required"
        required = self.bundle["pins"]["required"] = local_pin("a", "policy-clause")
        self.bundle["files"] = {"form": "f"}
        self.bundle["hashes"] = {"form": "0" * 64}
        self.row["downloads"] = [dict(knowledge_id="f", knowledge_base_id="a", parent_document_id="policy-clause",
                                      download_url="/api/v1/knowledge/f/download", file_name="f.pdf",
                                      http_status=200, mapping_status="confirmed", sha256="0" * 64)]
        self.fail_on("missing-citation")
        for field in ("references", "read", "cited"):
            self.row[field] = [required]
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["downloads"][0]["mapping_status"] = "candidate"
        self.fail_on("download")

    def test_feedback_only_active_matching_single_anchor(self):
        a, b = local_pin("a", "a-doc"), local_pin("b", "b-doc")
        self.bundle["pins"].update(feedback_a=a, feedback_b=b)
        for field in ("references", "read", "cited"):
            self.row[field] = [a, b]
        self.row.update(id="feedback-active-Atlas", project="Atlas", state="active", clarification=False,
                        corrected=[a], answer="ORCHID, Signature")
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["corrected"].append(b)
        self.fail_on("correction-target")
        self.row.update(id="feedback-withdrawn-Atlas", state="withdrawn", corrected=[])
        self.fail_on("feedback-markers")

    def test_mcp_restricted_grant_has_no_reverse_disclosure(self):
        self.row.update(id="mcp-scoped", mode="mcp", grants=[{"kb": "a", "docs": ["policy"]}])
        result = dict(document_id="policy", attachments=[], supplements=[], related_attachments=[], relations=[])
        self.row["calls"] = [dict(name="query_related_docs", result=result)]
        self.assertEqual(self.check_row()["status"], "pass")
        result["related_attachments"].append({"knowledge_id": "wrong"})
        self.fail_on("tool-leak")

    def test_archived_tool_must_not_run_for_current_question(self):
        self.row.update(id="mcp-current-policy", mode="mcp", grants=[{"kb": "a", "whole": True}],
                        calls=[dict(name="search_archived_documents")])
        self.fail_on("unexpected-archive")

    def test_mcp_supplement_and_attachment_are_not_interchangeable(self):
        self.bundle["pins"]["travel"] = local_pin("a", "travel")
        self.bundle["files"] = dict(travel_form="file", travel_notice="supp")
        notice, file = [dict(knowledge_base_id="a", knowledge_id=name, parent_document_id="travel",
                             file_name=name + ".txt", download_url="/api/v1/knowledge/" + name + "/download")
                        for name in ("supp", "file")]
        result = dict(document_id="travel", attachments=[file], supplements=[notice], relations=[],
                      related_attachments=[notice, file])
        self.row.update(id="mcp-related-files", mode="mcp", grants=[{"kb": "a", "whole": True}],
                        calls=[dict(name="query_related_docs", result=result)])
        self.assertEqual(self.check_row()["status"], "pass")
        result.update(attachments=[notice], supplements=[file])
        self.fail_on("tool-attachments")

    def test_feedback_state_and_context_guard(self):
        a, b = local_pin("a", "a-doc"), local_pin("b", "b-doc")
        self.bundle["pins"].update(feedback_a=a, feedback_b=b)
        for t in self.tasks:
            if t.get("family") != "feedback" or t["mode"] != self.row["mode"]:
                continue
            with self.subTest(t["id"]):
                self.bundle["pins"]["feedback_new"] = dict(a, version_id="new")
                for field in ("references", "read", "cited"):
                    self.row[field] = [self.bundle["pins"][s] for s in t["need"]]
                self.row.update(id=t["id"], project=t["project"], state=t["state"],
                                clarification=t["expect_clarification"],
                                corrected=[a] if t["expect_correction"] else [], answer=" ".join(t["expected_markers"]))
                self.assertEqual(self.check_row()["status"], "pass")
                self.row["corrected"] = [b]
                self.fail_on("correction-target")

    def test_independent_template_has_one_matching_download_hint(self):
        self.bundle["pins"]["template"] = local_pin("a", "form")
        edge = dict(edge_type="template_for", knowledge_base_id="a", document_id="form",
                    direction="incoming", review_status="active")
        card = dict(knowledge_base_id="a", knowledge_id="form", parent_document_id="policy",
                    file_name="", download_url="/api/v1/knowledge/form/download", mapping_status="template")
        result = dict(document_id="policy", attachments=[card], supplements=[], related_attachments=[card],
                      relations=[edge], relation_notice="check sources")
        self.row.update(id="mcp-template", mode="mcp", grants=[{"kb": "a", "whole": True}],
                        calls=[dict(name="query_related_docs", result=result)])
        self.assertEqual(self.check_row()["status"], "pass")
        for field, value in (("knowledge_base_id", "b"), ("knowledge_id", "steps"),
                             ("parent_document_id", "other"), ("mapping_status", "manual"),
                             ("download_url", "https://example.invalid" + card["download_url"])):
            bad = {**card, field: value}
            result.update(attachments=[bad], related_attachments=[bad])
            self.fail_on("tool-template")
        for cards, links in (([], []), ([card], []), ([card, card], [card, card])):
            result.update(attachments=cards, related_attachments=links)
            self.fail_on("tool-template")
        result.update(attachments=[card], related_attachments=[card], supplements=[card])
        self.fail_on("tool-template")

    def test_mcp_reports_review_state_not_a_ruling_or_body(self):
        self.bundle["pins"]["competing"] = local_pin("a", "other")
        edge = dict(edge_type="conflicts_with", knowledge_base_id="a", document_id="other",
                    direction="incoming", review_status="awaiting_resolution")
        result = dict(document_id="policy", attachments=[], supplements=[], related_attachments=[],
                      relations=[edge], relation_notice="check sources")
        self.row.update(id="mcp-conflict-open", mode="mcp", grants=[{"kb": "a", "whole": True}],
                        calls=[dict(name="query_related_docs", result=result)])
        self.assertEqual(self.check_row()["status"], "pass")
        edge["review_status"] = "resolved"
        self.fail_on("tool-edge")
        self.row["id"] = "mcp-conflict-resolved"
        self.assertEqual(self.check_row()["status"], "pass")
        edge["decision_note"] = "should not be disclosed"
        self.fail_on("tool-edge")

    def test_mcp_authorized_cross_library_parent(self):
        notice = dict(knowledge_id="notice", knowledge_base_id="b", parent_document_id="policy",
                      file_name="supp.txt", download_url="/api/v1/knowledge/notice/download")
        result = dict(document_id="policy", attachments=[], supplements=[notice],
                      related_attachments=[notice], relations=[])
        self.row.update(id="mcp-supplement", mode="mcp", calls=[dict(name="query_related_docs", result=result)])
        self.assertEqual(self.check_row()["status"], "pass")
        notice["knowledge_base_id"] = "a"
        self.fail_on("tool-supplement")

    def test_agent_archive_is_not_a_current_citation(self):
        self.row.update(id="history-found", mode="builtin-smart-reasoning", read=[], cited=[], references=[],
                        correction_check="archive_excerpt", answer="旧蓝桥二十日")
        self.row["requested"] = self.bundle["pins"]["old"] = dict(local_pin("a", "old"), version_id="0" * 32)
        self.row["hits"] = [dict(knowledge_base_id="a", document_id="old", version_id="0" * 32,
                                 chunk_id="old-chunk", state="superseded", excerpt="二十日")]
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["hits"][0]["version_id"] = "1" * 32
        self.fail_on("archive-identity")
        self.row.update(id="history-missing", answer="无法核对", hits=[], correction_check="archive_unavailable")
        self.assertEqual(self.check_row()["status"], "pass")
        self.row["references"] = [self.bundle["pins"]["policy"]]
        self.fail_on("outside-fixture")
