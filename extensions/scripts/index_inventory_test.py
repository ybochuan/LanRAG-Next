"""Tests for the E-02 read-only native index inventory."""

from __future__ import annotations

import importlib.util
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path


SCRIPT_PATH = Path(__file__).with_name("index_inventory.py")
SPEC = importlib.util.spec_from_file_location("index_inventory", SCRIPT_PATH)
inventory = importlib.util.module_from_spec(SPEC)
assert SPEC.loader is not None
SPEC.loader.exec_module(inventory)


BASE_SCHEMA = """
CREATE TABLE models (
    id TEXT PRIMARY KEY, name TEXT, type TEXT, source TEXT, status TEXT,
    deleted_at TEXT, parameters TEXT
);
CREATE TABLE knowledge_bases (
    id TEXT PRIMARY KEY, name TEXT, embedding_model_id TEXT, vector_store_id TEXT,
    chunking_config TEXT, deleted_at TEXT
);
CREATE TABLE knowledges (
    id TEXT PRIMARY KEY, knowledge_base_id TEXT, embedding_model_id TEXT,
    parse_status TEXT, file_type TEXT, deleted_at TEXT
);
CREATE TABLE chunks (
    id TEXT PRIMARY KEY, knowledge_base_id TEXT, knowledge_id TEXT,
    index_status TEXT, chunk_type TEXT, deleted_at TEXT
);
CREATE TABLE lite_embeddings (
    chunk_id TEXT, knowledge_id TEXT, knowledge_base_id TEXT,
    dimension INTEGER, is_enabled INTEGER
);
CREATE TABLE vector_stores (
    id TEXT PRIMARY KEY, engine_type TEXT, index_config TEXT, deleted_at TEXT
);
CREATE TABLE tenants (
    id TEXT PRIMARY KEY, parser_engine_config TEXT
);
CREATE TABLE schema_migrations (version INTEGER);
"""


def _json(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def _model(model_id="model-embed", *, name="Embedding model", model_type="Embedding", parameters=None):
    if parameters is None:
        parameters = {
            "provider": "local",
            "base_url": "http://user:pass@127.0.0.1:11434/v1?token=secret",
            "embedding_parameters": {"dimension": 2560},
            "api_key": "super-secret",
        }
    return (model_id, name, model_type, "local", "active", None, _json(parameters))


def _kb(kb_id="kb-1", *, name="Sensitive KB", model_id="model-embed", store_id="store-1"):
    chunking = {
        "strategy": "fixed",
        "chunk_size": 512,
        "chunk_overlap": 64,
        "parser_engine_rules": [
            {"engine": "mineru", "file_types": ["pdf", "docx"]},
            {"engine": "builtin", "file_types": ["xlsx"]},
        ],
    }
    return (kb_id, name, model_id, store_id, _json(chunking), None)


def _knowledge(doc_id="doc-1", *, kb_id="kb-1", model_id="model-embed", file_type="pdf"):
    return (doc_id, kb_id, model_id, "completed", file_type, None)


def _chunk(chunk_id, *, kb_id="kb-1", doc_id="doc-1", chunk_type="text", index_status="indexed"):
    return (chunk_id, kb_id, doc_id, index_status, chunk_type, None)


def _embedding(chunk_id, *, kb_id="kb-1", doc_id="doc-1", dimension=2560, enabled=1):
    return (chunk_id, doc_id, kb_id, dimension, enabled)


def _database(
    directory,
    *,
    models=None,
    knowledge_bases=None,
    knowledges=None,
    chunks=None,
    embeddings=None,
    vector_stores=None,
    tenants=None,
    migrations=(14,),
):
    path = Path(directory) / "weknora.db"
    connection = sqlite3.connect(path)
    connection.executescript(BASE_SCHEMA)
    connection.executemany(
        "INSERT INTO models (id, name, type, source, status, deleted_at, parameters) VALUES (?, ?, ?, ?, ?, ?, ?)",
        models if models is not None else [_model()],
    )
    connection.executemany(
        "INSERT INTO knowledge_bases (id, name, embedding_model_id, vector_store_id, chunking_config, deleted_at) VALUES (?, ?, ?, ?, ?, ?)",
        knowledge_bases if knowledge_bases is not None else [_kb()],
    )
    connection.executemany(
        "INSERT INTO knowledges (id, knowledge_base_id, embedding_model_id, parse_status, file_type, deleted_at) VALUES (?, ?, ?, ?, ?, ?)",
        knowledges if knowledges is not None else [_knowledge()],
    )
    connection.executemany(
        "INSERT INTO chunks (id, knowledge_base_id, knowledge_id, index_status, chunk_type, deleted_at) VALUES (?, ?, ?, ?, ?, ?)",
        chunks if chunks is not None else [
            _chunk("chunk-text"),
            _chunk("chunk-parent", chunk_type="parent_text"),
            _chunk("chunk-summary", chunk_type="summary"),
        ],
    )
    connection.executemany(
        "INSERT INTO lite_embeddings (chunk_id, knowledge_id, knowledge_base_id, dimension, is_enabled) VALUES (?, ?, ?, ?, ?)",
        embeddings if embeddings is not None else [
            _embedding("chunk-text"),
            _embedding("chunk-summary"),
        ],
    )
    connection.executemany(
        "INSERT INTO vector_stores (id, engine_type, index_config, deleted_at) VALUES (?, ?, ?, ?)",
        vector_stores if vector_stores is not None else [("store-1", "lite", "{}", None)],
    )
    connection.executemany(
        "INSERT INTO tenants (id, parser_engine_config) VALUES (?, ?)",
        tenants if tenants is not None else [
            ("tenant-1", _json({"mineru_tier": "standard", "mineru_model": "pipeline"}))
        ],
    )
    connection.executemany("INSERT INTO schema_migrations (version) VALUES (?)", [(value,) for value in migrations])
    connection.commit()
    connection.close()
    return path


def _codes(report):
    return {item["code"] for item in report["risks"]}


class InventoryTests(unittest.TestCase):
    def test_coherent_snapshot_is_redacted_and_rebuild_eligible(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(directory)
            report = inventory.build_inventory(database, generated_at="2026-11-30T00:00:00+00:00")

        self.assertEqual(report["schema_version"], "e2-index-inventory/v1")
        self.assertEqual(report["summary"]["knowledge_bases"], 1)
        self.assertEqual(report["summary"]["documents"], 1)
        self.assertEqual(report["summary"]["chunks"], 3)
        self.assertEqual(report["summary"]["embeddings"], 2)
        self.assertEqual(report["risks"], [])
        self.assertTrue(report["native_rebuild"]["eligible"])
        self.assertEqual(report["models"][0]["declared_dimension"], 2560)
        self.assertEqual(report["models"][0]["base_host"], "http://127.0.0.1:11434")
        self.assertIsNone(report["knowledge_bases"][0]["name"])
        self.assertEqual(
            report["parser"]["engines"],
            [
                {"engine": "builtin", "file_types": ["xlsx"]},
                {"engine": "mineru", "file_types": ["docx", "pdf"]},
            ],
        )
        serialized = json.dumps(report, ensure_ascii=False)
        for secret in ("super-secret", "user:pass", "Sensitive KB", "model-embed", "kb-1", "store-1"):
            self.assertNotIn(secret, serialized)

    def test_include_identifiers_exposes_names_and_ids(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(directory)
            report = inventory.build_inventory(database, include_identifiers=True)

        self.assertEqual(report["knowledge_bases"][0]["id"], "kb-1")
        self.assertEqual(report["knowledge_bases"][0]["name"], "Sensitive KB")
        self.assertEqual(report["models"][0]["id"], "model-embed")
        self.assertEqual(report["knowledge_bases"][0]["vector_store_id"], "store-1")

    def test_multiple_models_and_same_dimension_vector_space_are_risks(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(
                directory,
                models=[_model("m-a"), _model("m-b", name="Other embedding")],
                knowledge_bases=[_kb(model_id="m-a")],
                knowledges=[_knowledge("doc-a", model_id="m-a"), _knowledge("doc-b", model_id="m-b")],
                chunks=[_chunk("chunk-a"), _chunk("chunk-b", doc_id="doc-b")],
                embeddings=[_embedding("chunk-a"), _embedding("chunk-b", doc_id="doc-b")],
            )
            report = inventory.build_inventory(database)

        codes = _codes(report)
        self.assertIn("multiple_embedding_models", codes)
        self.assertIn("same_dimension_different_vector_space", codes)
        self.assertFalse(report["native_rebuild"]["eligible"])

    def test_unknown_model_reference_is_reported(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(
                directory,
                models=[],
                knowledge_bases=[_kb(model_id="model-ghost")],
                knowledges=[_knowledge(model_id="model-ghost")],
                chunks=[_chunk("chunk-ghost")],
                embeddings=[],
            )
            report = inventory.build_inventory(database)

        codes = _codes(report)
        self.assertIn("unknown_embedding_model", codes)
        self.assertIn("no_active_embeddings", codes)
        self.assertFalse(report["native_rebuild"]["eligible"])

    def test_unknown_dimension_is_reported(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(
                directory,
                models=[_model("m-a", parameters={"provider": "local"})],
                knowledge_bases=[_kb(model_id="m-a")],
                knowledges=[_knowledge(model_id="m-a")],
                chunks=[_chunk("chunk-a")],
                embeddings=[_embedding("chunk-a")],
            )
            report = inventory.build_inventory(database)

        codes = _codes(report)
        self.assertIn("unknown_embedding_dimension", codes)
        self.assertFalse(report["native_rebuild"]["eligible"])

    def test_dimension_mismatch_is_reported(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(
                directory,
                chunks=[_chunk("chunk-a")],
                embeddings=[_embedding("chunk-a", dimension=1024)],
            )
            report = inventory.build_inventory(database)

        codes = _codes(report)
        self.assertIn("embedding_dimension_mismatch", codes)
        self.assertEqual(report["knowledge_bases"][0]["embedding_dimensions"], [1024])
        self.assertFalse(report["native_rebuild"]["eligible"])

    def test_previous_report_detects_replacement_and_kb_model_change(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(directory)
            first = inventory.build_inventory(database)
            connection = sqlite3.connect(database)
            connection.execute("UPDATE models SET name = ? WHERE id = ?", ("Embedding model v2", "model-embed"))
            connection.execute(
                "INSERT INTO models (id, name, type, source, status, deleted_at, parameters) VALUES (?, ?, ?, ?, ?, ?, ?)",
                _model("model-2", name="Second embedding"),
            )
            connection.execute("UPDATE knowledge_bases SET embedding_model_id = ? WHERE id = ?", ("model-2", "kb-1"))
            connection.commit()
            connection.close()
            report = inventory.build_inventory(database, previous_report=first)

        codes = _codes(report)
        self.assertIn("same_id_model_replaced", codes)
        self.assertIn("knowledge_base_embedding_model_changed", codes)
        self.assertFalse(report["native_rebuild"]["eligible"])

    def test_missing_required_table_raises(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(directory)
            connection = sqlite3.connect(database)
            connection.execute("DROP TABLE vector_stores")
            connection.commit()
            connection.close()
            with self.assertRaises(inventory.InventoryError) as raised:
                inventory.build_inventory(database)
        self.assertIn("missing required tables", str(raised.exception))

    def test_optional_parser_artifact_table_without_version_is_ignored(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(directory)
            connection = sqlite3.connect(database)
            connection.execute("CREATE TABLE ext_parser_artifacts (other TEXT)")
            connection.commit()
            connection.close()
            report = inventory.build_inventory(database)
        self.assertEqual(report["parser"]["extension_parser_versions"], [])

    def test_cli_writes_report_file(self):
        with tempfile.TemporaryDirectory() as directory:
            database = _database(directory)
            output = Path(directory) / "report.json"
            exit_code = inventory.main(
                [str(database), "--output", str(output), "--generated-at", "2026-11-30T00:00:00+00:00"]
            )
            self.assertEqual(exit_code, 0)
            report = json.loads(output.read_text(encoding="utf-8"))
        self.assertEqual(report["schema_version"], "e2-index-inventory/v1")


if __name__ == "__main__":
    unittest.main()
