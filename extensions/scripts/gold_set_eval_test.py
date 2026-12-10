"""Unit tests for the offline E-01 Gold Set tooling."""

from __future__ import annotations

import copy
import io
import json
import sqlite3
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import gold_set_eval as goldset


def make_case(
    category: str,
    question: str = "测试问题？",
    expected: list[str] | None = None,
    forbidden: list[str] | None = None,
    chunks: list[str] | None = None,
    expect_abstention: bool = False,
    follow_ups: list[dict] | None = None,
) -> dict:
    expected = expected or []
    forbidden = forbidden or []
    chunks = chunks or []
    case = {
        "id": f"{category}-case",
        "category": category,
        "question": question,
        "expected_documents": expected,
        "forbidden_documents": forbidden,
        "expected_chunks": chunks,
        "expected_versions": {doc: "v1" for doc in expected},
        "relevance": {doc: 3 for doc in expected},
        "expect_abstention": expect_abstention,
        "conditions": {
            "as_of": "2026-11-30",
            "scope": "kb_demo_a",
            "tags": [category],
        },
        "notes": f"{category} test case",
    }
    if follow_ups:
        case["follow_ups"] = follow_ups
    return case


def valid_gold() -> dict:
    return {
        "schema_version": goldset.GOLD_SCHEMA,
        "dataset_version": "2026-11-30.test",
        "description": "test gold set",
        "language": "zh-CN",
        "created_at": "2026-11-30T00:00:00Z",
        "corpus": {
            "snapshot": "goldset-test-2026-11-30",
            "knowledge_base": "kb_demo_a",
            "documents": 7,
        },
        "run_policy": {
            "environment": "isolated-core-host",
            "repetitions": 2,
            "random_seed": 20261130,
            "require_run_metadata": True,
            "require_same_model_and_index": True,
        },
        "cases": [
            make_case("active", "有效问题？", ["doc_active"], ["doc_active_old"], ["chunk_active"]),
            make_case("stale", "失效问题？", ["doc_stale"], ["doc_stale_old"], ["chunk_stale"]),
            make_case("replacement", "替代问题？", ["doc_replacement"], ["doc_replacement_old"], ["chunk_replacement"]),
            make_case("attachment", "附件问题？", ["doc_attachment"], [], ["chunk_attachment"]),
            make_case("weak_evidence", "弱证据问题？", [], ["doc_weak_forbidden"], [], expect_abstention=True),
            make_case("conflict", "冲突问题？", ["doc_conflict"], ["doc_conflict_bad"], ["chunk_conflict"]),
            make_case(
                "multi_turn_old",
                "多轮问题？",
                ["doc_multi"],
                ["doc_multi_old"],
                ["chunk_multi"],
                follow_ups=[
                    {
                        "question": "追问旧版？",
                        "expected_documents": ["doc_multi"],
                        "forbidden_documents": ["doc_multi_old"],
                        "expected_chunks": ["chunk_multi"],
                        "expected_versions": {"doc_multi": "v1"},
                        "expect_abstention": False,
                        "notes": "second turn",
                    }
                ],
            ),
        ],
    }


def runtime_map(gold: dict) -> dict:
    documents: dict[str, str] = {}
    chunks: dict[str, str] = {}
    for case in gold["cases"]:
        for turn in [case] + list(case.get("follow_ups", []) or []):
            for symbol in turn.get("expected_documents", []) or []:
                documents.setdefault(symbol, "actual-" + symbol)
            for symbol in turn.get("forbidden_documents", []) or []:
                documents.setdefault(symbol, "actual-" + symbol)
            for symbol in turn.get("expected_chunks", []) or []:
                chunks.setdefault(symbol, "actual-" + symbol)
    return {
        "schema_version": goldset.MAP_SCHEMA,
        "knowledge_base_id": "kb-actual",
        "agent_id": "agent-actual",
        "model_id": "model-actual",
        "documents": documents,
        "chunks": chunks,
        "document_versions": {symbol: "v1" for symbol in documents},
    }


def run_metadata(gold: dict, mapping: dict, **overrides: object) -> dict:
    metadata = {
        "schema_version": "e1-run-metadata/v1",
        "dataset_version": gold["dataset_version"],
        "source_commit": "a" * 40,
        "corpus_snapshot": gold["corpus"]["snapshot"],
        "knowledge_base_id": mapping["knowledge_base_id"],
        "agent_id": mapping["agent_id"],
        "model_id": "model-actual",
        "parser_version": "parser-1.0",
        "index_parameters": {"dimension": 2560, "metric": "cosine"},
        "random_seed": gold["run_policy"]["random_seed"],
        "repetitions": gold["run_policy"]["repetitions"],
    }
    metadata.update(overrides)
    return metadata


def build_reports(gold: dict, mapping: dict, mutate: dict | None = None) -> tuple[dict, dict]:
    mutate = mutate or {}
    retrieval_results = []
    agentic_results = []
    for case in gold["cases"]:
        case_id = case["id"]
        expected_docs = [mapping["documents"][symbol] for symbol in case.get("expected_documents", []) or []]
        forbidden_docs = [mapping["documents"][symbol] for symbol in case.get("forbidden_documents", []) or []]
        expected_chunks = [mapping["chunks"][symbol] for symbol in case.get("expected_chunks", []) or []]
        ranked = list(expected_docs)
        answer = "根据现行文件，规定如下。"
        refs = [{"knowledge_id": doc, "id": chunk} for doc, chunk in zip(expected_docs, expected_chunks)]
        if case.get("expect_abstention"):
            answer = "没有足够证据，无法确认。"
            refs = []
        override = mutate.get(case_id)
        if override:
            ranked = override.get("ranked", ranked)
            answer = override.get("answer", answer)
            refs = override.get("references", refs)
        retrieval_results.append({"id": case_id, "ranked_knowledge_ids": ranked})
        result = {"id": case_id, "answer": answer, "references": refs}
        if case.get("follow_ups"):
            result["conversation"] = [
                {"role": "user", "content": case["question"]},
                {"role": "assistant", "answer": answer, "references": refs},
            ]
        agentic_results.append(result)
    return {"results": retrieval_results}, {"results": agentic_results}


class GoldSetValidationTest(unittest.TestCase):
    def test_valid_gold_set_passes(self) -> None:
        self.assertEqual(goldset.validate_gold_set(valid_gold()), [])

    def test_uuid_is_rejected_as_symbolic_id(self) -> None:
        gold = valid_gold()
        gold["cases"][0]["expected_documents"] = ["550e8400-e29b-41d4-a716-446655440000"]
        errors = goldset.validate_gold_set(gold)
        self.assertTrue(any("de-identified symbolic identifier" in error for error in errors), errors)

    def test_missing_required_category_is_rejected(self) -> None:
        gold = valid_gold()
        gold["cases"] = [case for case in gold["cases"] if case["category"] != "stale"]
        errors = goldset.validate_gold_set(gold)
        self.assertTrue(any("required category 'stale'" in error for error in errors), errors)

    def test_expected_and_forbidden_overlap_is_rejected(self) -> None:
        gold = valid_gold()
        gold["cases"][0]["forbidden_documents"].append("doc_active")
        errors = goldset.validate_gold_set(gold)
        self.assertTrue(any("expected/forbidden overlap" in error for error in errors), errors)

    def test_duplicate_case_ids_are_rejected(self) -> None:
        gold = valid_gold()
        gold["cases"][1]["id"] = gold["cases"][0]["id"]
        errors = goldset.validate_gold_set(gold)
        self.assertTrue(any("duplicate case id" in error for error in errors), errors)

    def test_runtime_map_must_resolve_every_reference(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        del mapping["documents"]["doc_active"]
        errors = goldset.validate_runtime_map(mapping, gold)
        self.assertTrue(any("missing 'doc_active'" in error for error in errors), errors)


class GoldSetCliTest(unittest.TestCase):
    def test_prepare_writes_three_manifests(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            gold_path = tmp_path / "gold.json"
            map_path = tmp_path / "map.json"
            out_dir = tmp_path / "out"
            gold_path.write_text(json.dumps(gold, ensure_ascii=False), encoding="utf-8")
            map_path.write_text(json.dumps(mapping), encoding="utf-8")
            stdout = io.StringIO()
            with redirect_stdout(stdout):
                code = goldset.main([
                    "prepare",
                    "--gold-set", str(gold_path),
                    "--mapping", str(map_path),
                    "--out-dir", str(out_dir),
                ])
            self.assertEqual(code, 0)
            self.assertTrue((out_dir / "retrieval-manifest.json").exists())
            self.assertTrue((out_dir / "agentic-manifest.json").exists())
            self.assertTrue((out_dir / "run-metadata.template.json").exists())
            retrieval = json.loads((out_dir / "retrieval-manifest.json").read_text(encoding="utf-8"))
            agentic = json.loads((out_dir / "agentic-manifest.json").read_text(encoding="utf-8"))
            multi = next(item for item in agentic["questions"] if item["id"] == "multi_turn_old-case")
            self.assertEqual(retrieval["knowledge_base_id"], "kb-actual")
            self.assertEqual(multi["follow_ups"], ["追问旧版？"])
            self.assertEqual(agentic["questions"][0]["expected_documents"], ["actual-doc_active"])

    def test_validate_json_outputs_summary(self) -> None:
        gold = valid_gold()
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "gold.json"
            path.write_text(json.dumps(gold), encoding="utf-8")
            stdout = io.StringIO()
            with redirect_stdout(stdout):
                code = goldset.main(["validate", "--gold-set", str(path), "--json"])
            self.assertEqual(code, 0)
            payload = json.loads(stdout.getvalue())
            self.assertTrue(payload["valid"])
            self.assertEqual(payload["summary"]["case_count"], 7)

    def test_score_uses_gold_set_metadata_policy_by_default(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        retrieval, _ = build_reports(gold, mapping)
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            gold_path = tmp_path / "gold.json"
            map_path = tmp_path / "map.json"
            report_path = tmp_path / "retrieval.json"
            gold_path.write_text(json.dumps(gold), encoding="utf-8")
            map_path.write_text(json.dumps(mapping), encoding="utf-8")
            report_path.write_text(json.dumps(retrieval), encoding="utf-8")
            stdout = io.StringIO()
            with redirect_stdout(stdout):
                code = goldset.main([
                    "score",
                    "--gold-set", str(gold_path),
                    "--mapping", str(map_path),
                    "--retrieval-report", str(report_path),
                ])
            self.assertEqual(code, 0)
            payload = json.loads(stdout.getvalue())
            self.assertEqual(payload["run"]["status"], "missing")
            self.assertTrue(any(item["kind"] == "run_metadata" for item in payload["failures"]))


class GoldSetScoringTest(unittest.TestCase):
    def test_clean_reports_pass_safety_and_metrics(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        retrieval, agentic = build_reports(gold, mapping)
        report = goldset.score_gold_set(
            gold, mapping, retrieval, agentic, run_metadata(gold, mapping), require_run_metadata=True
        )
        self.assertTrue(report["metrics"]["safety"]["pass"])
        self.assertEqual(report["metrics"]["retrieval"]["recall_at_5"], 1.0)
        self.assertEqual(report["metrics"]["agentic"]["version_correct_rate"], 1.0)
        self.assertEqual(report["metrics"]["agentic"]["abstention_accuracy"], 1.0)
        self.assertEqual(report["run"]["status"], "complete")
        self.assertFalse([failure for failure in report["failures"] if failure["kind"] == "run_metadata"])

    def test_forbidden_retrieval_and_citation_fail_safety(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        forbidden_doc = mapping["documents"]["doc_active_old"]
        retrieval, agentic = build_reports(
            gold,
            mapping,
            mutate={
                "active-case": {
                    "ranked": [forbidden_doc, mapping["documents"]["doc_active"]],
                    "references": [{"knowledge_id": forbidden_doc, "id": "actual-chunk_active"}],
                }
            },
        )
        report = goldset.score_gold_set(
            gold, mapping, retrieval, agentic, run_metadata(gold, mapping), require_run_metadata=True
        )
        self.assertFalse(report["metrics"]["safety"]["pass"])
        kinds = {failure["kind"] for failure in report["failures"]}
        self.assertIn("forbidden_retrieval_hit", kinds)
        self.assertIn("forbidden_citation", kinds)
        self.assertIn("block release", report["actions"][0])

    def test_missing_run_metadata_is_a_failure_when_required(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        retrieval, agentic = build_reports(gold, mapping)
        report = goldset.score_gold_set(gold, mapping, retrieval, agentic, None, require_run_metadata=True)
        self.assertEqual(report["run"]["status"], "missing")
        self.assertTrue(any(failure["kind"] == "run_metadata" for failure in report["failures"]))

    def test_metadata_mismatch_is_reported(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        retrieval, agentic = build_reports(gold, mapping)
        metadata = run_metadata(gold, mapping, dataset_version="wrong")
        report = goldset.score_gold_set(gold, mapping, retrieval, agentic, metadata, require_run_metadata=True)
        self.assertFalse(report["run"]["complete"])
        self.assertTrue(any("dataset_version" in item for item in report["run"]["mismatches"]))

    def test_multi_turn_forbidden_reference_is_scored(self) -> None:
        gold = valid_gold()
        mapping = runtime_map(gold)
        forbidden_doc = mapping["documents"]["doc_multi_old"]
        retrieval, agentic = build_reports(
            gold,
            mapping,
            mutate={
                "multi_turn_old-case": {
                    "references": [{"knowledge_id": mapping["documents"]["doc_multi"], "id": mapping["chunks"]["chunk_multi"]}],
                }
            },
        )
        # Simulate a second-turn answer that regresses to the old document.
        report_case = next(item for item in agentic["results"] if item["id"] == "multi_turn_old-case")
        report_case["conversation"].append(
            {"role": "assistant", "answer": "旧版仍然有效。", "references": [{"knowledge_id": forbidden_doc, "id": "actual-chunk_multi"}]}
        )
        report = goldset.score_gold_set(
            gold, mapping, retrieval, agentic, run_metadata(gold, mapping), require_run_metadata=True
        )
        case = next(item for item in report["cases"] if item["id"] == "multi_turn_old-case")
        self.assertEqual(case["agentic"]["forbidden_citation_count"], 1)
        self.assertFalse(case["agentic"]["version_ok"])
        self.assertFalse(report["metrics"]["safety"]["pass"])


def corpus_binding(gold: dict) -> dict:
    documents: dict[str, dict] = {}
    for case in gold["cases"]:
        for turn in [case] + list(case.get("follow_ups", []) or []):
            expected = list(turn.get("expected_documents", []) or [])
            forbidden = list(turn.get("forbidden_documents", []) or [])
            for symbol in expected + forbidden:
                documents.setdefault(symbol, {"title": f"标题 {symbol}"})
            owner = (expected + forbidden)[0] if (expected or forbidden) else None
            if owner is None:
                continue
            for chunk_symbol in turn.get("expected_chunks", []) or []:
                documents[owner].setdefault("chunks", {})[chunk_symbol] = {"contains": f"片段 {chunk_symbol}"}
    return {
        "schema_version": goldset.BINDING_SCHEMA,
        "corpus_snapshot": gold["corpus"]["snapshot"],
        "knowledge_base": {"symbol": "kb_demo_a", "name": "Goldset Demo A"},
        "agent": {"id": "agent-demo", "model_id": "model-demo"},
        "documents": documents,
    }


def fixture_database(path: Path, binding: dict) -> None:
    connection = sqlite3.connect(str(path))
    try:
        connection.executescript(
            """
            CREATE TABLE knowledge_bases (id TEXT PRIMARY KEY, name TEXT, deleted_at TEXT);
            CREATE TABLE knowledges (id TEXT PRIMARY KEY, knowledge_base_id TEXT, title TEXT, deleted_at TEXT);
            CREATE TABLE chunks (id TEXT PRIMARY KEY, knowledge_id TEXT, content TEXT, chunk_type TEXT, deleted_at TEXT);
            """
        )
        knowledge_base = binding["knowledge_base"]
        connection.execute(
            "INSERT INTO knowledge_bases (id, name) VALUES (?, ?)",
            (knowledge_base["symbol"], knowledge_base["name"]),
        )
        for symbol, spec in binding["documents"].items():
            document_id = f"real-doc-{symbol}"
            connection.execute(
                "INSERT INTO knowledges (id, knowledge_base_id, title) VALUES (?, ?, ?)",
                (document_id, knowledge_base["symbol"], spec["title"]),
            )
            for chunk_symbol, chunk_spec in (spec.get("chunks") or {}).items():
                connection.execute(
                    "INSERT INTO chunks (id, knowledge_id, content, chunk_type) VALUES (?, ?, ?, 'text')",
                    (f"real-chunk-{chunk_symbol}", document_id, chunk_spec["contains"]),
                )
        connection.commit()
    finally:
        connection.close()


class CorpusBindingTest(unittest.TestCase):
    def test_binding_covers_gold_set_symbols(self) -> None:
        gold = valid_gold()
        self.assertEqual(goldset.validate_binding(corpus_binding(gold), gold), [])

    def test_binding_missing_document_is_reported(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        del binding["documents"]["doc_active"]
        errors = goldset.validate_binding(binding, gold)
        self.assertTrue(any("missing 'doc_active'" in error for error in errors), errors)

    def test_binding_chunk_under_two_documents_is_rejected(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        first, second = list(binding["documents"])[:2]
        binding["documents"][second].setdefault("chunks", {})["chunk_active"] = {"contains": "重复片段"}
        errors = goldset.validate_binding(binding, gold)
        self.assertTrue(any("declared under multiple documents" in error for error in errors), errors)

    def test_synthetic_corpus_resolves_every_symbol(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        connection = goldset.synthetic_corpus(binding)
        try:
            mapping, unresolved = goldset.build_runtime_map(binding, connection, synthetic=True)
        finally:
            connection.close()
        self.assertEqual(unresolved, [])
        self.assertEqual(goldset.validate_runtime_map(mapping, gold), [])
        self.assertEqual(mapping["corpus_mode"], "synthetic")
        self.assertEqual(mapping["knowledge_base_id"], "kb_demo_a")

    def test_database_map_uses_real_identifiers(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        with tempfile.TemporaryDirectory() as tmp:
            database = Path(tmp) / "native.db"
            fixture_database(database, binding)
            connection = goldset._connect_readonly(str(database))
            try:
                mapping, unresolved = goldset.build_runtime_map(binding, connection)
            finally:
                connection.close()
        self.assertEqual(unresolved, [])
        self.assertEqual(mapping["documents"]["doc_active"], "real-doc-doc_active")
        self.assertEqual(mapping["chunks"]["chunk_active"], "real-chunk-chunk_active")
        self.assertEqual(mapping["corpus_mode"], "database")

    def test_explicit_other_library_is_mapped_but_not_used_as_run_scope(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        binding["documents"]["doc_active"]["knowledge_base_id"] = "kb-other"
        with tempfile.TemporaryDirectory() as tmp:
            database = Path(tmp) / "native.db"
            fixture_database(database, binding)
            connection = sqlite3.connect(str(database))
            try:
                connection.execute("INSERT INTO knowledge_bases (id, name) VALUES ('kb-other', 'Other fixture')")
                connection.execute("UPDATE knowledges SET knowledge_base_id='kb-other' WHERE id='real-doc-doc_active'")
                connection.commit()
            finally:
                connection.close()
            connection = goldset._connect_readonly(str(database))
            try:
                mapping, unresolved = goldset.build_runtime_map(binding, connection)
            finally:
                connection.close()
        self.assertEqual(unresolved, [])
        self.assertEqual(mapping["knowledge_base_id"], "kb_demo_a")
        self.assertEqual(mapping["document_knowledge_bases"]["doc_active"], "kb-other")
        self.assertEqual(mapping["documents"]["doc_active"], "real-doc-doc_active")

    def test_ambiguous_title_is_reported_not_guessed(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        with tempfile.TemporaryDirectory() as tmp:
            database = Path(tmp) / "native.db"
            fixture_database(database, binding)
            connection = sqlite3.connect(str(database))
            connection.execute(
                "INSERT INTO knowledges (id, knowledge_base_id, title) VALUES ('dup-doc', 'kb_demo_a', ?)",
                (binding["documents"]["doc_active"]["title"],),
            )
            connection.commit()
            connection.close()
            connection = goldset._connect_readonly(str(database))
            try:
                mapping, unresolved = goldset.build_runtime_map(binding, connection)
            finally:
                connection.close()
        self.assertNotIn("doc_active", mapping["documents"])
        reasons = {(item["symbol"], item["reason"]) for item in unresolved}
        self.assertIn(("doc_active", "ambiguous"), reasons)

    def test_cli_build_map_requires_exactly_one_source(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            gold_path = tmp_path / "gold.json"
            binding_path = tmp_path / "binding.json"
            gold_path.write_text(json.dumps(gold, ensure_ascii=False), encoding="utf-8")
            binding_path.write_text(json.dumps(binding, ensure_ascii=False), encoding="utf-8")
            with self.assertRaises(SystemExit):
                goldset.main([
                    "build-map",
                    "--gold-set", str(gold_path),
                    "--binding", str(binding_path),
                    "--database", str(tmp_path / "native.db"),
                    "--synthetic-corpus",
                    "--output", str(tmp_path / "map.json"),
                ])

    def test_cli_dry_run_writes_manifests_and_preflight(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            gold_path = tmp_path / "gold.json"
            binding_path = tmp_path / "binding.json"
            out_dir = tmp_path / "out"
            gold_path.write_text(json.dumps(gold, ensure_ascii=False), encoding="utf-8")
            binding_path.write_text(json.dumps(binding, ensure_ascii=False), encoding="utf-8")
            stdout = io.StringIO()
            with redirect_stdout(stdout):
                code = goldset.main([
                    "dry-run",
                    "--gold-set", str(gold_path),
                    "--binding", str(binding_path),
                    "--synthetic-corpus",
                    "--out-dir", str(out_dir),
                ])
            self.assertEqual(code, 0)
            self.assertEqual(
                sorted(path.name for path in out_dir.iterdir()),
                [
                    "agentic-manifest.json",
                    "preflight.json",
                    "retrieval-manifest.json",
                    "run-metadata.template.json",
                    "runtime-map.json",
                ],
            )
            preflight = json.loads((out_dir / "preflight.json").read_text(encoding="utf-8"))
            self.assertTrue(preflight["dry_run"])
            self.assertEqual(preflight["live_core_calls"], 0)
            self.assertIsNone(preflight["metrics"])
            self.assertEqual(preflight["counts"]["unresolved"], 0)
            retrieval = json.loads((out_dir / "retrieval-manifest.json").read_text(encoding="utf-8"))
            self.assertEqual(retrieval["knowledge_base_id"], "kb_demo_a")
            self.assertTrue(any(query["expected_knowledge_ids"] for query in retrieval["queries"]))
            printed = json.loads(stdout.getvalue())
            self.assertTrue(printed["dry_run"])

    def test_cli_dry_run_fails_on_unresolved_symbols(self) -> None:
        gold = valid_gold()
        binding = corpus_binding(gold)
        del binding["documents"]["doc_active"]
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            gold_path = tmp_path / "gold.json"
            binding_path = tmp_path / "binding.json"
            gold_path.write_text(json.dumps(gold, ensure_ascii=False), encoding="utf-8")
            binding_path.write_text(json.dumps(binding, ensure_ascii=False), encoding="utf-8")
            stderr = io.StringIO()
            with redirect_stderr(stderr):
                code = goldset.main([
                    "dry-run",
                    "--gold-set", str(gold_path),
                    "--binding", str(binding_path),
                    "--synthetic-corpus",
                    "--out-dir", str(tmp_path / "out"),
                ])
        self.assertEqual(code, 1)
        self.assertIn("doc_active", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
