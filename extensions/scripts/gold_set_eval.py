#!/usr/bin/env python3
"""Validate, prepare and score the versioned E-01 RAG Gold Set.

The Gold Set uses symbolic identity only. A separate runtime map resolves those
symbols to identifiers in an isolated Core/Host corpus; the map and run metadata
stay outside the committed Gold Set.

Commands:
  validate  Validate a Gold Set and print a machine-readable coverage summary.
  prepare   Emit retrieval-eval and agentic-eval manifests plus a run metadata template.
  score     Combine retrieval/agentic reports into one machine-readable score report.
  build-map Resolve a corpus binding into a runtime map (read-only DB or synthetic corpus).
  dry-run   Offline preflight: map, evaluator manifests and a report; never calls Core/Host.

The scorer is offline and read-only. It never starts Core/Host and never calls a
model. Live evaluation must be run only against an isolated Core/Host corpus.
"""

from __future__ import annotations

import argparse
import json
import math
import re
import sqlite3
import sys
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterable

GOLD_SCHEMA = "e1-gold-set/v1"
MAP_SCHEMA = "e1-runtime-map/v1"
SCORE_SCHEMA = "e1-score-report/v1"
REQUIRED_CATEGORIES = (
    "active",
    "stale",
    "replacement",
    "attachment",
    "weak_evidence",
    "conflict",
    "multi_turn_old",
)
ALLOWED_CATEGORIES = set(REQUIRED_CATEGORIES) | {"scope", "unanswerable"}
SYMBOLIC_RE = re.compile(r"^[a-z][a-z0-9]*(?:[_-][a-z0-9]+)*$")
UUID_RE = re.compile(
    r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-"
    r"[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$"
)
REFUSAL_MARKERS = (
    "无法确认",
    "无法回答",
    "无法据此",
    "不能确认",
    "没有可用依据",
    "未从选定的知识来源",
    "没有足够",
    "资料不足",
    "没有找到",
    "cannot confirm",
    "can't confirm",
    "cannot determine",
    "no usable evidence",
    "insufficient evidence",
    "unable to answer",
    "not enough information",
)


def _read_json(path: str) -> Any:
    try:
        raw = Path(path).read_text(encoding="utf-8")
    except OSError as exc:
        raise ValueError(f"cannot read {path}: {exc}") from exc
    try:
        return json.loads(raw)
    except json.JSONDecodeError as exc:
        raise ValueError(f"invalid JSON in {path}: {exc}") from exc


def _write_json(path: str, value: Any) -> None:
    target = Path(path)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def _symbolic(value: Any, where: str, errors: list[str]) -> bool:
    if not isinstance(value, str) or not value:
        errors.append(f"{where}: symbolic identifier must be a non-empty string")
        return False
    if UUID_RE.fullmatch(value) or not SYMBOLIC_RE.fullmatch(value):
        errors.append(f"{where}: {value!r} is not a de-identified symbolic identifier")
        return False
    return True


def _string_list(value: Any, where: str, errors: list[str]) -> list[str]:
    if not isinstance(value, list):
        errors.append(f"{where}: must be a list")
        return []
    result: list[str] = []
    seen: set[str] = set()
    for index, item in enumerate(value):
        if not _symbolic(item, f"{where}[{index}]", errors):
            continue
        if item in seen:
            errors.append(f"{where}: duplicate identifier {item!r}")
            continue
        seen.add(item)
        result.append(item)
    return result


def _mapping(value: Any, where: str, errors: list[str]) -> dict[str, Any]:
    if not isinstance(value, dict):
        errors.append(f"{where}: must be an object")
        return {}
    return value


def _validate_turn(turn: Any, where: str, errors: list[str], follow_up: bool) -> None:
    if not isinstance(turn, dict):
        errors.append(f"{where}: must be an object")
        return
    allowed = {
        "question",
        "expected_documents",
        "forbidden_documents",
        "expected_chunks",
        "expected_versions",
        "relevance",
        "expect_abstention",
        "notes",
    }
    if not follow_up:
        allowed.update({"id", "category", "conditions", "follow_ups"})
    unknown = sorted(set(turn) - allowed)
    if unknown:
        errors.append(f"{where}: unknown fields {unknown}")
    if not isinstance(turn.get("question"), str) or not turn["question"].strip():
        errors.append(f"{where}.question: non-empty string required")
    expected = _string_list(turn.get("expected_documents", []), f"{where}.expected_documents", errors)
    forbidden = _string_list(turn.get("forbidden_documents", []), f"{where}.forbidden_documents", errors)
    _string_list(turn.get("expected_chunks", []), f"{where}.expected_chunks", errors)
    overlap = sorted(set(expected) & set(forbidden))
    if overlap:
        errors.append(f"{where}: expected/forbidden overlap {overlap}")
    if not isinstance(turn.get("expect_abstention"), bool):
        errors.append(f"{where}.expect_abstention: boolean required")
    versions = _mapping(turn.get("expected_versions", {}), f"{where}.expected_versions", errors)
    for key, value in versions.items():
        _symbolic(key, f"{where}.expected_versions key", errors)
        if key not in expected:
            errors.append(f"{where}.expected_versions: {key!r} is not an expected document")
        if not isinstance(value, str) or not value.strip():
            errors.append(f"{where}.expected_versions[{key!r}]: non-empty version required")
    relevance = _mapping(turn.get("relevance", {}), f"{where}.relevance", errors)
    for key, value in relevance.items():
        _symbolic(key, f"{where}.relevance key", errors)
        if key not in expected:
            errors.append(f"{where}.relevance: {key!r} is not an expected document")
        if isinstance(value, bool) or not isinstance(value, (int, float)) or value <= 0:
            errors.append(f"{where}.relevance[{key!r}]: positive grade required")
    if follow_up and not expected and not forbidden:
        # A follow-up may deliberately be unanswerable; require the explicit flag.
        if turn.get("expect_abstention") is not True:
            errors.append(f"{where}: empty expected and forbidden requires expect_abstention=true")


def validate_gold_set(document: Any) -> list[str]:
    """Return all validation errors; empty means the Gold Set is usable."""
    errors: list[str] = []
    if not isinstance(document, dict):
        return ["gold set: top-level object required"]
    if document.get("schema_version") != GOLD_SCHEMA:
        errors.append(f"gold set.schema_version: expected {GOLD_SCHEMA!r}")
    for key in ("dataset_version", "description", "language", "created_at"):
        if not isinstance(document.get(key), str) or not document[key].strip():
            errors.append(f"gold set.{key}: non-empty string required")
    corpus = _mapping(document.get("corpus"), "gold set.corpus", errors)
    if not isinstance(corpus.get("snapshot"), str) or not corpus["snapshot"].strip():
        errors.append("gold set.corpus.snapshot: non-empty string required")
    if not isinstance(corpus.get("knowledge_base"), str) or not corpus["knowledge_base"].strip():
        errors.append("gold set.corpus.knowledge_base: non-empty string required")
    run_policy = _mapping(document.get("run_policy"), "gold set.run_policy", errors)
    if not isinstance(run_policy.get("environment"), str) or run_policy["environment"] != "isolated-core-host":
        errors.append("gold set.run_policy.environment: isolated-core-host required")
    repetitions = run_policy.get("repetitions")
    if isinstance(repetitions, bool) or not isinstance(repetitions, int) or repetitions < 1:
        errors.append("gold set.run_policy.repetitions: positive integer required")
    seed = run_policy.get("random_seed")
    if isinstance(seed, bool) or not isinstance(seed, int):
        errors.append("gold set.run_policy.random_seed: integer required")
    if not isinstance(run_policy.get("require_run_metadata"), bool):
        errors.append("gold set.run_policy.require_run_metadata: boolean required")
    if not isinstance(run_policy.get("require_same_model_and_index"), bool):
        errors.append("gold set.run_policy.require_same_model_and_index: boolean required")

    cases = document.get("cases")
    if not isinstance(cases, list) or not cases:
        errors.append("gold set.cases: non-empty list required")
        return errors
    seen: set[str] = set()
    categories: set[str] = set()
    for index, case in enumerate(cases):
        where = f"gold set.cases[{index}]"
        if not isinstance(case, dict):
            errors.append(f"{where}: object required")
            continue
        allowed = {
            "id",
            "category",
            "question",
            "expected_documents",
            "forbidden_documents",
            "expected_chunks",
            "expected_versions",
            "relevance",
            "expect_abstention",
            "conditions",
            "notes",
            "follow_ups",
        }
        unknown = sorted(set(case) - allowed)
        if unknown:
            errors.append(f"{where}: unknown fields {unknown}")
        case_id = case.get("id")
        if isinstance(case_id, str):
            if case_id in seen:
                errors.append(f"{where}.id: duplicate case id {case_id!r}")
            seen.add(case_id)
        _symbolic(case_id, f"{where}.id", errors)
        category = case.get("category")
        if not isinstance(category, str) or category not in ALLOWED_CATEGORIES:
            errors.append(f"{where}.category: one of {sorted(ALLOWED_CATEGORIES)} required")
        else:
            categories.add(category)
        _validate_turn(case, where, errors, follow_up=False)
        conditions = _mapping(case.get("conditions"), f"{where}.conditions", errors)
        if not isinstance(conditions.get("as_of"), str) or not conditions["as_of"].strip():
            errors.append(f"{where}.conditions.as_of: non-empty string required")
        if not isinstance(conditions.get("scope"), str) or not conditions["scope"].strip():
            errors.append(f"{where}.conditions.scope: non-empty string required")
        tags = conditions.get("tags", [])
        if not isinstance(tags, list) or any(not isinstance(tag, str) or not tag for tag in tags):
            errors.append(f"{where}.conditions.tags: list of non-empty strings required")
        follow_ups = case.get("follow_ups", [])
        if not isinstance(follow_ups, list):
            errors.append(f"{where}.follow_ups: list required")
        else:
            for follow_index, follow_up in enumerate(follow_ups):
                _validate_turn(follow_up, f"{where}.follow_ups[{follow_index}]", errors, follow_up=True)
    for category in REQUIRED_CATEGORIES:
        if category not in categories:
            errors.append(f"gold set: required category {category!r} has no case")
    return errors


def validate_runtime_map(document: Any, gold: Any) -> list[str]:
    errors: list[str] = []
    if not isinstance(document, dict):
        return ["runtime map: top-level object required"]
    if document.get("schema_version") != MAP_SCHEMA:
        errors.append(f"runtime map.schema_version: expected {MAP_SCHEMA!r}")
    for key in ("knowledge_base_id", "agent_id"):
        if not isinstance(document.get(key), str) or not document[key].strip():
            errors.append(f"runtime map.{key}: non-empty string required")
    documents = _mapping(document.get("documents"), "runtime map.documents", errors)
    chunks = _mapping(document.get("chunks"), "runtime map.chunks", errors)
    if not documents:
        errors.append("runtime map.documents: at least one document mapping required")
    if not chunks:
        errors.append("runtime map.chunks: at least one chunk mapping required")
    actual_documents: set[str] = set()
    for symbol, actual in documents.items():
        if not _symbolic(symbol, "runtime map.documents key", errors):
            continue
        if not isinstance(actual, str) or not actual.strip():
            errors.append(f"runtime map.documents[{symbol!r}]: actual identifier required")
        elif actual in actual_documents:
            errors.append(f"runtime map.documents[{symbol!r}]: duplicate actual identifier {actual!r}")
        else:
            actual_documents.add(actual)
    for symbol, actual in chunks.items():
        if not _symbolic(symbol, "runtime map.chunks key", errors):
            continue
        if not isinstance(actual, str) or not actual.strip():
            errors.append(f"runtime map.chunks[{symbol!r}]: actual identifier required")
    versions = _mapping(document.get("document_versions", {}), "runtime map.document_versions", errors)
    for symbol, version in versions.items():
        if symbol not in documents:
            errors.append(f"runtime map.document_versions[{symbol!r}]: unknown document")
        if not isinstance(version, str) or not version.strip():
            errors.append(f"runtime map.document_versions[{symbol!r}]: non-empty string required")
    # Every symbolic identity used by the Gold Set must resolve.
    if isinstance(gold, dict) and isinstance(gold.get("cases"), list):
        for case in gold["cases"]:
            if not isinstance(case, dict):
                continue
            for turn in [case] + list(case.get("follow_ups", []) or []):
                if not isinstance(turn, dict):
                    continue
                for key in ("expected_documents", "forbidden_documents"):
                    for symbol in turn.get(key, []) or []:
                        if symbol not in documents:
                            errors.append(f"runtime map.documents: missing {symbol!r}")
                for symbol in turn.get("expected_chunks", []) or []:
                    if symbol not in chunks:
                        errors.append(f"runtime map.chunks: missing {symbol!r}")
    return errors


def _expected_actual(turn: dict[str, Any], mapping: dict[str, Any], key: str) -> list[str]:
    table = mapping.get("chunks" if key == "expected_chunks" else "documents", {})
    return [table[symbol] for symbol in turn.get(key, []) or []]


def build_manifests(gold: dict[str, Any], mapping: dict[str, Any]) -> dict[str, Any]:
    """Build the two existing evaluator manifests and a run metadata template."""
    kb = mapping["knowledge_base_id"]
    agent_id = mapping["agent_id"]
    retrieval_queries: list[dict[str, Any]] = []
    agentic_questions: list[dict[str, Any]] = []
    for case in gold["cases"]:
        expected = _expected_actual(case, mapping, "expected_documents")
        notes = f"{case.get('category', '')}: {case.get('notes', '')}".strip(": ")
        retrieval_queries.append(
            {
                "id": case["id"],
                "question": case["question"],
                "expected_knowledge_ids": expected,
                "notes": notes,
            }
        )
        question = {
            "id": case["id"],
            "question": case["question"],
            "expected_documents": expected,
            "notes": notes,
        }
        follow_ups = case.get("follow_ups", []) or []
        if follow_ups:
            question["follow_ups"] = [follow_up["question"] for follow_up in follow_ups]
        agentic_questions.append(question)
    retrieval_manifest = {"knowledge_base_id": kb, "queries": retrieval_queries}
    agentic_manifest = {
        "knowledge_base_id": kb,
        "agent_id": agent_id,
        "model_id": mapping.get("model_id", ""),
        "questions": agentic_questions,
    }
    run_metadata = {
        "schema_version": "e1-run-metadata/v1",
        "dataset_version": gold["dataset_version"],
        "source_commit": "<fill source commit>",
        "corpus_snapshot": gold["corpus"]["snapshot"],
        "knowledge_base_id": kb,
        "agent_id": agent_id,
        "model_id": mapping.get("model_id", "<fill model id>"),
        "parser_version": "<fill parser version>",
        "index_parameters": {},
        "random_seed": gold["run_policy"]["random_seed"],
        "repetitions": gold["run_policy"]["repetitions"],
    }
    return {
        "retrieval_manifest": retrieval_manifest,
        "agentic_manifest": agentic_manifest,
        "run_metadata_template": run_metadata,
    }


BINDING_SCHEMA = "e1-corpus-binding/v1"
DRY_RUN_SCHEMA = "e1-dry-run/v1"


def validate_binding(document: Any, gold: Any) -> list[str]:
    """Check that a corpus binding covers every symbolic identity the Gold Set uses."""
    errors: list[str] = []
    if not isinstance(document, dict):
        return ["corpus binding: top-level object required"]
    if document.get("schema_version") != BINDING_SCHEMA:
        errors.append(f"corpus binding.schema_version: expected {BINDING_SCHEMA!r}")
    knowledge_base = document.get("knowledge_base")
    if not isinstance(knowledge_base, dict) or not isinstance(knowledge_base.get("symbol"), str) or not knowledge_base["symbol"].strip():
        errors.append("corpus binding.knowledge_base.symbol: non-empty string required")
    agent = document.get("agent")
    if not isinstance(agent, dict) or not isinstance(agent.get("id"), str) or not agent["id"].strip():
        errors.append("corpus binding.agent.id: non-empty string required")
    documents = document.get("documents")
    if not isinstance(documents, dict) or not documents:
        errors.append("corpus binding.documents: non-empty object required")
        return errors
    chunk_owners: dict[str, list[str]] = {}
    for symbol, spec in documents.items():
        if not _symbolic(symbol, "corpus binding.documents key", errors):
            continue
        if not isinstance(spec, dict):
            errors.append(f"corpus binding.documents[{symbol!r}]: object required")
            continue
        title = spec.get("title")
        if not isinstance(title, str) or not title.strip():
            errors.append(f"corpus binding.documents[{symbol!r}].title: non-empty string required")
        library = spec.get("knowledge_base_id")
        if "knowledge_base_id" in spec and (not isinstance(library, str) or not library.strip()):
            errors.append(f"corpus binding.documents[{symbol!r}].knowledge_base_id: non-empty string required")
        chunks = spec.get("chunks", {})
        if not isinstance(chunks, dict):
            errors.append(f"corpus binding.documents[{symbol!r}].chunks: object required")
            continue
        for chunk_symbol, chunk_spec in chunks.items():
            if not _symbolic(chunk_symbol, f"corpus binding.documents[{symbol!r}].chunks key", errors):
                continue
            chunk_owners.setdefault(chunk_symbol, []).append(symbol)
            if not isinstance(chunk_spec, dict):
                errors.append(f"corpus binding.documents[{symbol!r}].chunks[{chunk_symbol!r}]: object required")
            elif not any(isinstance(chunk_spec.get(key), str) and chunk_spec[key].strip() for key in ("text", "contains")):
                errors.append(
                    f"corpus binding.documents[{symbol!r}].chunks[{chunk_symbol!r}]: text or contains required"
                )
    for chunk_symbol, owners in chunk_owners.items():
        if len(owners) > 1:
            errors.append(f"corpus binding.chunks[{chunk_symbol!r}]: declared under multiple documents {owners}")
    if isinstance(gold, dict) and isinstance(gold.get("cases"), list):
        for case in gold["cases"]:
            if not isinstance(case, dict):
                continue
            for turn in [case] + list(case.get("follow_ups", []) or []):
                if not isinstance(turn, dict):
                    continue
                for key in ("expected_documents", "forbidden_documents"):
                    for symbol in turn.get(key, []) or []:
                        if symbol not in documents:
                            errors.append(f"corpus binding.documents: missing {symbol!r}")
                for symbol in turn.get("expected_chunks", []) or []:
                    if symbol not in chunk_owners:
                        errors.append(f"corpus binding.chunks: missing {symbol!r}")
    return errors


def _connect_readonly(path: str) -> sqlite3.Connection:
    connection = sqlite3.connect(f"file:{Path(path).as_posix()}?mode=ro", uri=True)
    connection.row_factory = sqlite3.Row
    connection.execute("PRAGMA query_only = ON")
    return connection


def synthetic_corpus(binding: dict[str, Any]) -> sqlite3.Connection:
    """Build an in-memory corpus from a binding so the pipeline can dry-run offline."""
    connection = sqlite3.connect(":memory:")
    connection.row_factory = sqlite3.Row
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
        (knowledge_base["symbol"], knowledge_base.get("name") or knowledge_base["symbol"]),
    )
    for symbol, spec in binding["documents"].items():
        document_id = f"demo-doc-{symbol}"
        connection.execute(
            "INSERT INTO knowledges (id, knowledge_base_id, title) VALUES (?, ?, ?)",
            (document_id, knowledge_base["symbol"], spec["title"]),
        )
        for chunk_symbol, chunk_spec in (spec.get("chunks") or {}).items():
            content = chunk_spec.get("text") or chunk_spec.get("contains") or chunk_symbol
            connection.execute(
                "INSERT INTO chunks (id, knowledge_id, content, chunk_type) VALUES (?, ?, ?, 'text')",
                (f"demo-chunk-{chunk_symbol}", document_id, content),
            )
    connection.commit()
    return connection


def _resolve_knowledge_base(connection: sqlite3.Connection, binding: dict[str, Any], knowledge_base_id: str | None) -> str:
    if knowledge_base_id:
        row = connection.execute(
            "SELECT id FROM knowledge_bases WHERE id = ? AND (deleted_at IS NULL OR deleted_at = '')",
            (knowledge_base_id,),
        ).fetchone()
        if row is None:
            raise ValueError(f"knowledge base {knowledge_base_id!r} not found")
        return str(row["id"])
    name = binding["knowledge_base"].get("name") or binding["knowledge_base"]["symbol"]
    rows = connection.execute(
        "SELECT id FROM knowledge_bases WHERE name = ? AND (deleted_at IS NULL OR deleted_at = '')",
        (name,),
    ).fetchall()
    if not rows:
        raise ValueError(f"knowledge base named {name!r} not found")
    if len(rows) > 1:
        raise ValueError(f"knowledge base name {name!r} is ambiguous ({len(rows)} matches)")
    return str(rows[0]["id"])


def _resolve_document(
    connection: sqlite3.Connection,
    knowledge_base_id: str,
    symbol: str,
    spec: dict[str, Any],
    unresolved: list[dict[str, Any]],
) -> str | None:
    title = spec["title"]
    rows = connection.execute(
        "SELECT id FROM knowledges WHERE knowledge_base_id = ? AND title = ? AND (deleted_at IS NULL OR deleted_at = '')",
        (knowledge_base_id, title),
    ).fetchall()
    if not rows:
        rows = connection.execute(
            "SELECT id FROM knowledges WHERE knowledge_base_id = ? AND title LIKE ? AND (deleted_at IS NULL OR deleted_at = '')",
            (knowledge_base_id, f"%{title}%"),
        ).fetchall()
    if not rows:
        unresolved.append({"symbol": symbol, "kind": "document", "reason": "not_found", "title": title, "candidates": []})
        return None
    if len(rows) > 1:
        unresolved.append(
            {
                "symbol": symbol,
                "kind": "document",
                "reason": "ambiguous",
                "title": title,
                "candidates": [str(row["id"]) for row in rows][:10],
            }
        )
        return None
    return str(rows[0]["id"])


def _resolve_chunk(
    connection: sqlite3.Connection,
    knowledge_id: str,
    symbol: str,
    spec: dict[str, Any],
    unresolved: list[dict[str, Any]],
) -> str | None:
    exact = spec.get("text")
    pattern = exact if isinstance(exact, str) and exact.strip() else spec.get("contains")
    if not isinstance(pattern, str) or not pattern.strip():
        unresolved.append({"symbol": symbol, "kind": "chunk", "reason": "empty_anchor", "candidates": []})
        return None
    rows = connection.execute(
        "SELECT id, content FROM chunks WHERE knowledge_id = ? AND content LIKE ? AND (deleted_at IS NULL OR deleted_at = '')",
        (knowledge_id, f"%{pattern}%"),
    ).fetchall()
    if not rows:
        unresolved.append({"symbol": symbol, "kind": "chunk", "reason": "not_found", "anchor": pattern, "candidates": []})
        return None
    exact_rows = [row for row in rows if str(row["content"]) == str(exact)] if isinstance(exact, str) else []
    if exact_rows:
        return str(exact_rows[0]["id"])
    if len(rows) > 1:
        unresolved.append(
            {
                "symbol": symbol,
                "kind": "chunk",
                "reason": "ambiguous",
                "anchor": pattern,
                "candidates": [str(row["id"]) for row in rows][:10],
            }
        )
        return None
    return str(rows[0]["id"])


def build_runtime_map(
    binding: dict[str, Any],
    connection: sqlite3.Connection,
    knowledge_base_id: str | None = None,
    synthetic: bool = False,
) -> tuple[dict[str, Any], list[dict[str, Any]]]:
    """Resolve a corpus binding into a runtime map; unresolved symbols are reported, never guessed."""
    resolved_kb = _resolve_knowledge_base(connection, binding, knowledge_base_id)
    documents: dict[str, str] = {}
    chunks: dict[str, str] = {}
    unresolved: list[dict[str, Any]] = []
    document_libraries: dict[str, str] = {}
    for symbol, spec in binding["documents"].items():
        explicit_library = spec.get("knowledge_base_id")
        document_kb = _resolve_knowledge_base(connection, binding, explicit_library) if explicit_library else resolved_kb
        document_id = _resolve_document(connection, document_kb, symbol, spec, unresolved)
        if document_id is None:
            continue
        documents[symbol] = document_id
        document_libraries[symbol] = document_kb
        for chunk_symbol, chunk_spec in (spec.get("chunks") or {}).items():
            chunk_id = _resolve_chunk(connection, document_id, chunk_symbol, chunk_spec, unresolved)
            if chunk_id is not None:
                chunks[chunk_symbol] = chunk_id
    runtime_map = {
        "schema_version": MAP_SCHEMA,
        "knowledge_base_id": resolved_kb,
        "agent_id": binding["agent"]["id"],
        "model_id": binding["agent"].get("model_id", ""),
        "documents": documents,
        "document_knowledge_bases": document_libraries,
        "chunks": chunks,
        "document_versions": {},
        "corpus_mode": "synthetic" if synthetic else "database",
        "notes": "generated by gold_set_eval.py build-map; real identifiers, do not commit",
    }
    return runtime_map, unresolved


def dry_run(
    gold: dict[str, Any],
    binding: dict[str, Any],
    runtime_map: dict[str, Any],
    unresolved: list[dict[str, Any]],
    out_dir: str,
) -> dict[str, Any]:
    """Validate the whole pipeline offline and emit manifests plus a preflight report."""
    gold_errors = validate_gold_set(gold)
    binding_errors = validate_binding(binding, gold)
    map_errors = validate_runtime_map(runtime_map, gold)
    errors = gold_errors + binding_errors + map_errors
    if errors:
        raise ValueError("; ".join(errors))
    manifests = build_manifests(gold, runtime_map)
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    _write_json(str(out / "runtime-map.json"), runtime_map)
    _write_json(str(out / "retrieval-manifest.json"), manifests["retrieval_manifest"])
    _write_json(str(out / "agentic-manifest.json"), manifests["agentic_manifest"])
    _write_json(str(out / "run-metadata.template.json"), manifests["run_metadata_template"])
    preflight = {
        "schema_version": DRY_RUN_SCHEMA,
        "dry_run": True,
        "live_core_calls": 0,
        "metrics": None,
        "corpus_mode": runtime_map.get("corpus_mode"),
        "dataset_version": gold.get("dataset_version"),
        "corpus_snapshot": gold.get("corpus", {}).get("snapshot"),
        "knowledge_base_id": runtime_map["knowledge_base_id"],
        "counts": {
            "cases": len(gold.get("cases", [])),
            "documents_resolved": len(runtime_map["documents"]),
            "chunks_resolved": len(runtime_map["chunks"]),
            "unresolved": len(unresolved),
        },
        "checks": {
            "gold_set_valid": not gold_errors,
            "binding_valid": not binding_errors,
            "runtime_map_valid": not map_errors,
            "manifests_written": 3,
        },
        "unresolved": unresolved,
        "notes": "Offline preflight only: no Core/Host call, no model call, no recall or citation metric.",
    }
    _write_json(str(out / "preflight.json"), preflight)
    return preflight


def _average(values: Iterable[Any]) -> float | None:
    numbers = [float(value) for value in values if isinstance(value, (int, float)) and not isinstance(value, bool)]
    if not numbers:
        return None
    return round(sum(numbers) / len(numbers), 6)


def _ndcg_at_10(ranked: list[str], relevance: dict[str, float]) -> float | None:
    if not relevance:
        return None
    dcg = 0.0
    for index, doc_id in enumerate(ranked[:10]):
        grade = float(relevance.get(doc_id, 0))
        if grade > 0:
            dcg += (2**grade - 1) / math.log2(index + 2)
    ideal_grades = sorted(relevance.values(), reverse=True)[:10]
    idcg = sum((2**float(grade) - 1) / math.log2(index + 2) for index, grade in enumerate(ideal_grades))
    if idcg <= 0:
        return None
    return round(dcg / idcg, 6)


def _looks_abstained(answer: str) -> bool:
    lowered = (answer or "").lower()
    return any(marker.lower() in lowered for marker in REFUSAL_MARKERS)


def _collect_references(result: dict[str, Any]) -> list[dict[str, Any]]:
    refs: list[dict[str, Any]] = []
    conversation = result.get("conversation")
    if isinstance(conversation, list) and conversation:
        for turn in conversation:
            if isinstance(turn, dict):
                value = turn.get("references")
                if isinstance(value, list):
                    refs.extend(item for item in value if isinstance(item, dict))
    value = result.get("references")
    if isinstance(value, list):
        refs.extend(item for item in value if isinstance(item, dict))
    # Keep first occurrence of an identity pair only.
    seen: set[tuple[str, str]] = set()
    unique: list[dict[str, Any]] = []
    for ref in refs:
        key = (str(ref.get("knowledge_id") or ref.get("document_id") or ""), str(ref.get("id") or ref.get("chunk_id") or ""))
        if key in seen:
            continue
        seen.add(key)
        unique.append(ref)
    return unique


def _reference_doc(ref: dict[str, Any]) -> str:
    return str(ref.get("knowledge_id") or ref.get("document_id") or "")


def _reference_chunk(ref: dict[str, Any]) -> str:
    return str(ref.get("chunk_id") or ref.get("id") or "")


def _score_retrieval_case(case: dict[str, Any], result: Any, mapping: dict[str, Any]) -> dict[str, Any]:
    expected = _expected_actual(case, mapping, "expected_documents")
    forbidden = _expected_actual(case, mapping, "forbidden_documents")
    relevance_symbols = case.get("relevance", {}) or {}
    documents = mapping["documents"]
    relevance = {documents[symbol]: grade for symbol, grade in relevance_symbols.items() if symbol in documents}
    if not isinstance(result, dict):
        return {"status": "missing", "case_id": case["id"]}
    if result.get("error"):
        return {"status": "error", "error": str(result["error"]), "case_id": case["id"]}
    ranked = [str(item) for item in result.get("ranked_knowledge_ids", []) or [] if item]
    expected_set = set(expected)
    forbidden_set = set(forbidden)
    hit_ranks = [index + 1 for index, doc_id in enumerate(ranked) if doc_id in expected_set]
    recall = {
        "recall_at_5": (1.0 if any(rank <= 5 for rank in hit_ranks) else 0.0) if expected else None,
        "recall_at_10": (1.0 if any(rank <= 10 for rank in hit_ranks) else 0.0) if expected else None,
        "recall_at_20": (1.0 if any(rank <= 20 for rank in hit_ranks) else 0.0) if expected else None,
        "mrr": (round(1 / min(hit_ranks), 6) if hit_ranks else (0.0 if expected else None)),
        "ndcg_at_10": _ndcg_at_10(ranked, relevance),
    }
    forbidden_hits = [doc_id for doc_id in ranked if doc_id in forbidden_set]
    reverse = {actual: symbol for symbol, actual in documents.items()}
    return {
        "status": "ok",
        "case_id": case["id"],
        "expected_count": len(expected),
        "hit_ranks": hit_ranks,
        "ranked_count": len(ranked),
        **recall,
        "forbidden_hits": [reverse.get(doc_id, doc_id) for doc_id in forbidden_hits],
        "forbidden_hit_count": len(forbidden_hits),
    }


def _score_agentic_case(case: dict[str, Any], result: Any, mapping: dict[str, Any]) -> dict[str, Any]:
    expected_docs = _expected_actual(case, mapping, "expected_documents")
    forbidden_docs = _expected_actual(case, mapping, "forbidden_documents")
    expected_chunks = _expected_actual(case, mapping, "expected_chunks")
    if not isinstance(result, dict):
        return {"status": "missing", "case_id": case["id"]}
    if result.get("error"):
        return {"status": "error", "error": str(result["error"]), "case_id": case["id"]}
    refs = _collect_references(result)
    cited_docs = sorted({_reference_doc(ref) for ref in refs if _reference_doc(ref)})
    cited_chunks = sorted({_reference_chunk(ref) for ref in refs if _reference_chunk(ref)})
    expected_doc_set = set(expected_docs)
    forbidden_doc_set = set(forbidden_docs)
    expected_chunk_set = set(expected_chunks)
    cited_doc_set = set(cited_docs)
    cited_chunk_set = set(cited_chunks)
    expected_hits = cited_doc_set & expected_doc_set
    forbidden_citations = cited_doc_set & forbidden_doc_set
    chunk_hits = cited_chunk_set & expected_chunk_set
    citation_precision = (
        round(len(expected_hits) / len(cited_doc_set), 6)
        if cited_doc_set
        else (1.0 if not expected_docs else 0.0)
    )
    citation_recall = round(len(expected_hits) / len(expected_docs), 6) if expected_docs else 1.0
    evidence_recall = round(len(chunk_hits) / len(expected_chunks), 6) if expected_chunks else (1.0 if not expected_docs else citation_recall)
    answer = str(result.get("answer") or "")
    if not answer and isinstance(result.get("conversation"), list):
        answers = [str(turn.get("answer") or "") for turn in result["conversation"] if isinstance(turn, dict)]
        answer = "\n".join(item for item in answers if item)
    abstained = _looks_abstained(answer)
    expect_abstention = bool(case.get("expect_abstention"))
    abstention_correct = (abstained if expect_abstention else bool(answer.strip()) and not abstained)
    version_ok = (
        not forbidden_citations
        and (citation_recall >= 1.0 if expected_docs else abstention_correct)
    )
    evidence_ok = (evidence_recall >= 1.0) if expected_chunks else version_ok
    documents = mapping["documents"]
    reverse = {actual: symbol for symbol, actual in documents.items()}
    return {
        "status": "ok",
        "case_id": case["id"],
        "answer_present": bool(answer.strip()),
        "abstained": abstained,
        "abstention_correct": abstention_correct,
        "cited_documents": [reverse.get(doc_id, doc_id) for doc_id in cited_docs],
        "citation_count": len(cited_docs),
        "expected_citations": len(expected_hits),
        "citation_precision": citation_precision,
        "citation_recall": citation_recall,
        "evidence_recall": evidence_recall,
        "forbidden_citations": [reverse.get(doc_id, doc_id) for doc_id in sorted(forbidden_citations)],
        "forbidden_citation_count": len(forbidden_citations),
        "version_ok": version_ok,
        "evidence_ok": evidence_ok,
    }


def _metadata_check(gold: dict[str, Any], mapping: dict[str, Any], metadata: Any) -> dict[str, Any]:
    if not isinstance(metadata, dict):
        return {"status": "missing", "complete": False, "mismatches": ["run metadata not provided"]}
    mismatches: list[str] = []
    if metadata.get("schema_version") != "e1-run-metadata/v1":
        mismatches.append("schema_version must be e1-run-metadata/v1")
    if metadata.get("dataset_version") != gold.get("dataset_version"):
        mismatches.append("dataset_version does not match Gold Set")
    if metadata.get("corpus_snapshot") != gold.get("corpus", {}).get("snapshot"):
        mismatches.append("corpus_snapshot does not match Gold Set")
    if metadata.get("knowledge_base_id") != mapping.get("knowledge_base_id"):
        mismatches.append("knowledge_base_id does not match runtime map")
    if metadata.get("agent_id") != mapping.get("agent_id"):
        mismatches.append("agent_id does not match runtime map")
    source_commit = str(metadata.get("source_commit") or "")
    if not re.fullmatch(r"[0-9a-f]{7,40}", source_commit):
        mismatches.append("source_commit must be a 7-40 character lowercase hex commit")
    for key in ("model_id", "parser_version"):
        if not str(metadata.get(key) or "").strip() or str(metadata.get(key)).startswith("<fill"):
            mismatches.append(f"{key} is missing")
    if not isinstance(metadata.get("index_parameters"), dict):
        mismatches.append("index_parameters must be an object")
    if metadata.get("random_seed") != gold.get("run_policy", {}).get("random_seed"):
        mismatches.append("random_seed does not match Gold Set policy")
    if metadata.get("repetitions") != gold.get("run_policy", {}).get("repetitions"):
        mismatches.append("repetitions does not match Gold Set policy")
    return {
        "status": "complete" if not mismatches else "incomplete",
        "complete": not mismatches,
        "mismatches": mismatches,
        "source_commit": source_commit or None,
        "corpus_snapshot": metadata.get("corpus_snapshot"),
        "model_id": metadata.get("model_id"),
        "parser_version": metadata.get("parser_version"),
        "index_parameters": metadata.get("index_parameters"),
    }


def _aggregate(cases: list[dict[str, Any]]) -> dict[str, Any]:
    retrieval = [case["retrieval"] for case in cases if isinstance(case.get("retrieval"), dict) and case["retrieval"].get("status") == "ok"]
    agentic = [case["agentic"] for case in cases if isinstance(case.get("agentic"), dict) and case["agentic"].get("status") == "ok"]
    retrieval_metrics = {
        "case_count": len(retrieval),
        "failed_count": sum(1 for case in cases if isinstance(case.get("retrieval"), dict) and case["retrieval"].get("status") == "error"),
        "recall_at_5": _average(item.get("recall_at_5") for item in retrieval),
        "recall_at_10": _average(item.get("recall_at_10") for item in retrieval),
        "recall_at_20": _average(item.get("recall_at_20") for item in retrieval),
        "mrr": _average(item.get("mrr") for item in retrieval),
        "ndcg_at_10": _average(item.get("ndcg_at_10") for item in retrieval),
        "forbidden_hit_count": sum(int(item.get("forbidden_hit_count", 0)) for item in retrieval),
    }
    agentic_metrics = {
        "case_count": len(agentic),
        "failed_count": sum(1 for case in cases if isinstance(case.get("agentic"), dict) and case["agentic"].get("status") == "error"),
        "citation_precision": _average(item.get("citation_precision") for item in agentic),
        "citation_recall": _average(item.get("citation_recall") for item in agentic),
        "evidence_recall": _average(item.get("evidence_recall") for item in agentic),
        "version_correct_rate": _average(1.0 if item.get("version_ok") else 0.0 for item in agentic),
        "abstention_accuracy": _average(1.0 if item.get("abstention_correct") else 0.0 for item in agentic),
        "forbidden_citation_count": sum(int(item.get("forbidden_citation_count", 0)) for item in agentic),
    }
    safety = {
        "forbidden_retrieval_hits": retrieval_metrics["forbidden_hit_count"],
        "forbidden_citation_hits": agentic_metrics["forbidden_citation_count"],
        "pass": retrieval_metrics["forbidden_hit_count"] == 0 and agentic_metrics["forbidden_citation_count"] == 0,
    }
    return {"retrieval": retrieval_metrics, "agentic": agentic_metrics, "safety": safety}


def score_gold_set(
    gold: dict[str, Any],
    mapping: dict[str, Any],
    retrieval_report: dict[str, Any] | None,
    agentic_report: dict[str, Any] | None,
    run_metadata: dict[str, Any] | None,
    require_run_metadata: bool = False,
) -> dict[str, Any]:
    errors = validate_gold_set(gold) + validate_runtime_map(mapping, gold)
    if errors:
        raise ValueError("; ".join(errors))
    retrieval_by_id = {}
    if isinstance(retrieval_report, dict):
        retrieval_by_id = {str(item.get("id")): item for item in retrieval_report.get("results", []) or [] if isinstance(item, dict)}
    agentic_by_id = {}
    if isinstance(agentic_report, dict):
        agentic_by_id = {str(item.get("id")): item for item in agentic_report.get("results", []) or [] if isinstance(item, dict)}
    cases: list[dict[str, Any]] = []
    for case in gold["cases"]:
        item: dict[str, Any] = {
            "id": case["id"],
            "category": case["category"],
            "question": case["question"],
            "expected_documents": case.get("expected_documents", []),
            "forbidden_documents": case.get("forbidden_documents", []),
        }
        if retrieval_report is not None:
            item["retrieval"] = _score_retrieval_case(case, retrieval_by_id.get(case["id"]), mapping)
        if agentic_report is not None:
            item["agentic"] = _score_agentic_case(case, agentic_by_id.get(case["id"]), mapping)
        cases.append(item)
    metadata = _metadata_check(gold, mapping, run_metadata)
    overall = _aggregate(cases)
    categories: dict[str, Any] = {}
    for category in sorted({case["category"] for case in cases}):
        categories[category] = _aggregate([case for case in cases if case["category"] == category])
    failures: list[dict[str, Any]] = []
    for case in cases:
        for source in ("retrieval", "agentic"):
            result = case.get(source)
            if not isinstance(result, dict):
                if (source == "retrieval" and retrieval_report is not None) or (source == "agentic" and agentic_report is not None):
                    failures.append({"case_id": case["id"], "kind": f"{source}_missing", "detail": "no result row"})
            elif result.get("status") == "error":
                failures.append({"case_id": case["id"], "kind": f"{source}_error", "detail": result.get("error", "")})
        retrieval = case.get("retrieval")
        if isinstance(retrieval, dict) and retrieval.get("forbidden_hit_count", 0):
            failures.append({"case_id": case["id"], "kind": "forbidden_retrieval_hit", "detail": retrieval.get("forbidden_hits", [])})
        agentic = case.get("agentic")
        if isinstance(agentic, dict) and agentic.get("status") == "ok":
            if agentic.get("forbidden_citation_count", 0):
                failures.append({"case_id": case["id"], "kind": "forbidden_citation", "detail": agentic.get("forbidden_citations", [])})
            if not agentic.get("version_ok"):
                failures.append({"case_id": case["id"], "kind": "version_mismatch", "detail": agentic.get("cited_documents", [])})
            if not agentic.get("abstention_correct"):
                failures.append({"case_id": case["id"], "kind": "abstention_mismatch", "detail": {"abstained": agentic.get("abstained"), "expected": case.get("expect_abstention", False)}})
            if not agentic.get("evidence_ok"):
                failures.append({"case_id": case["id"], "kind": "evidence_insufficient", "detail": agentic.get("evidence_recall")})
    if require_run_metadata and not metadata.get("complete"):
        failures.append({"case_id": "*", "kind": "run_metadata", "detail": metadata.get("mismatches", [])})
    actions: list[str] = []
    if not overall["safety"]["pass"]:
        actions.append("block release: forbidden documents were retrieved or cited")
    if require_run_metadata and not metadata.get("complete"):
        actions.append("rerun with complete isolated run metadata before using this score")
    return {
        "schema_version": SCORE_SCHEMA,
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "dataset": {
            "dataset_version": gold.get("dataset_version"),
            "case_count": len(gold.get("cases", [])),
            "categories": sorted({case["category"] for case in gold.get("cases", [])}),
            "corpus_snapshot": gold.get("corpus", {}).get("snapshot"),
        },
        "run": metadata,
        "metrics": overall,
        "by_category": categories,
        "cases": cases,
        "failures": failures,
        "actions": actions,
    }


def _summarize_gold(gold: dict[str, Any]) -> dict[str, Any]:
    counts: dict[str, int] = {}
    for case in gold.get("cases", []) if isinstance(gold, dict) else []:
        if isinstance(case, dict):
            category = str(case.get("category", ""))
            counts[category] = counts.get(category, 0) + 1
    return {
        "schema_version": GOLD_SCHEMA,
        "dataset_version": gold.get("dataset_version") if isinstance(gold, dict) else None,
        "case_count": len(gold.get("cases", [])) if isinstance(gold, dict) and isinstance(gold.get("cases"), list) else 0,
        "categories": counts,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    validate_parser = sub.add_parser("validate", help="validate a Gold Set")
    validate_parser.add_argument("--gold-set", required=True)
    validate_parser.add_argument("--json", action="store_true", help="print summary JSON only")

    prepare_parser = sub.add_parser("prepare", help="emit evaluator manifests")
    prepare_parser.add_argument("--gold-set", required=True)
    prepare_parser.add_argument("--mapping", required=True)
    prepare_parser.add_argument("--out-dir", required=True)

    score_parser = sub.add_parser("score", help="score retrieval/agentic reports")
    score_parser.add_argument("--gold-set", required=True)
    score_parser.add_argument("--mapping", required=True)
    score_parser.add_argument("--retrieval-report")
    score_parser.add_argument("--agentic-report")
    score_parser.add_argument("--run-metadata")
    score_parser.add_argument("--output")
    score_parser.add_argument("--require-run-metadata", action="store_true")

    build_map_parser = sub.add_parser("build-map", help="resolve a corpus binding into a runtime map")
    build_map_parser.add_argument("--gold-set", required=True)
    build_map_parser.add_argument("--binding", required=True)
    build_map_parser.add_argument("--database", help="read-only Native SQLite database")
    build_map_parser.add_argument("--synthetic-corpus", action="store_true", help="resolve against an in-memory demo corpus")
    build_map_parser.add_argument("--knowledge-base-id")
    build_map_parser.add_argument("--output", required=True)
    build_map_parser.add_argument("--allow-partial", action="store_true")

    dry_run_parser = sub.add_parser("dry-run", help="offline preflight: map, manifests and report")
    dry_run_parser.add_argument("--gold-set", required=True)
    dry_run_parser.add_argument("--binding", required=True)
    dry_run_parser.add_argument("--database")
    dry_run_parser.add_argument("--synthetic-corpus", action="store_true")
    dry_run_parser.add_argument("--knowledge-base-id")
    dry_run_parser.add_argument("--out-dir", required=True)
    dry_run_parser.add_argument("--allow-partial", action="store_true")

    args = parser.parse_args(argv)
    try:
        if args.command == "validate":
            gold = _read_json(args.gold_set)
            errors = validate_gold_set(gold)
            if args.json:
                print(json.dumps({"valid": not errors, "errors": errors, "summary": _summarize_gold(gold) if not errors else None}, ensure_ascii=False))
            elif errors:
                for error in errors:
                    print(f"ERROR: {error}", file=sys.stderr)
            else:
                print(json.dumps(_summarize_gold(gold), ensure_ascii=False, indent=2))
            return 0 if not errors else 1
        if args.command == "prepare":
            gold = _read_json(args.gold_set)
            mapping = _read_json(args.mapping)
            errors = validate_gold_set(gold) + validate_runtime_map(mapping, gold)
            if errors:
                raise ValueError("; ".join(errors))
            manifests = build_manifests(gold, mapping)
            out = Path(args.out_dir)
            _write_json(str(out / "retrieval-manifest.json"), manifests["retrieval_manifest"])
            _write_json(str(out / "agentic-manifest.json"), manifests["agentic_manifest"])
            _write_json(str(out / "run-metadata.template.json"), manifests["run_metadata_template"])
            print(json.dumps({"written": str(out), "files": ["retrieval-manifest.json", "agentic-manifest.json", "run-metadata.template.json"]}, ensure_ascii=False))
            return 0
        if args.command == "score":
            if not args.retrieval_report and not args.agentic_report:
                parser.error("score requires --retrieval-report and/or --agentic-report")
            gold = _read_json(args.gold_set)
            mapping = _read_json(args.mapping)
            retrieval = _read_json(args.retrieval_report) if args.retrieval_report else None
            agentic = _read_json(args.agentic_report) if args.agentic_report else None
            metadata = _read_json(args.run_metadata) if args.run_metadata else None
            policy = gold.get("run_policy") if isinstance(gold, dict) else None
            require_metadata = args.require_run_metadata or bool(
                isinstance(policy, dict) and policy.get("require_run_metadata")
            )
            report = score_gold_set(gold, mapping, retrieval, agentic, metadata, require_metadata)
            if args.output:
                _write_json(args.output, report)
                print(json.dumps({"written": args.output, "safety_pass": report["metrics"]["safety"]["pass"], "failures": len(report["failures"])}, ensure_ascii=False))
            else:
                print(json.dumps(report, ensure_ascii=False, indent=2))
            return 0
        if args.command in ("build-map", "dry-run"):
            if bool(args.database) == bool(args.synthetic_corpus):
                parser.error(f"{args.command} requires exactly one of --database or --synthetic-corpus")
            gold = _read_json(args.gold_set)
            binding = _read_json(args.binding)
            gold_errors = validate_gold_set(gold)
            binding_errors = validate_binding(binding, gold)
            if gold_errors or binding_errors:
                raise ValueError("; ".join(gold_errors + binding_errors))
            connection = synthetic_corpus(binding) if args.synthetic_corpus else _connect_readonly(args.database)
            try:
                runtime_map, unresolved = build_runtime_map(
                    binding, connection, knowledge_base_id=args.knowledge_base_id, synthetic=args.synthetic_corpus
                )
            finally:
                connection.close()
            if unresolved and not args.allow_partial:
                detail = "; ".join(f"{item['symbol']} ({item['kind']}: {item['reason']})" for item in unresolved)
                raise ValueError(f"unresolved symbolic identities: {detail}")
            if args.command == "build-map":
                _write_json(args.output, runtime_map)
                print(
                    json.dumps(
                        {
                            "written": args.output,
                            "knowledge_base_id": runtime_map["knowledge_base_id"],
                            "documents": len(runtime_map["documents"]),
                            "chunks": len(runtime_map["chunks"]),
                            "unresolved": len(unresolved),
                            "corpus_mode": runtime_map["corpus_mode"],
                        },
                        ensure_ascii=False,
                    )
                )
                return 0
            preflight = dry_run(gold, binding, runtime_map, unresolved, args.out_dir)
            print(
                json.dumps(
                    {
                        "written": args.out_dir,
                        "dry_run": True,
                        "live_core_calls": 0,
                        "documents": preflight["counts"]["documents_resolved"],
                        "chunks": preflight["counts"]["chunks_resolved"],
                        "unresolved": preflight["counts"]["unresolved"],
                        "corpus_mode": preflight["corpus_mode"],
                    },
                    ensure_ascii=False,
                )
            )
            return 0
    except ValueError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
