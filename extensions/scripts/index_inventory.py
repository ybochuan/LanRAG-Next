#!/usr/bin/env python3
"""E-02 read-only index identity inventory.

The tool reads a native WeKnora SQLite snapshot in read-only mode and emits a
machine-readable report covering embedding models, knowledge bases, chunks,
lite embeddings and parser configuration. It never writes to the database and
never includes credentials or raw tenant content in its output.

The report is deliberately conservative: unknown model identities, missing
declared dimensions, mixed embedding models and non-comparable vector spaces
are reported as risks. None of them triggers an automatic rebuild or repair.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sqlite3
import sys
from collections import Counter, defaultdict
from datetime import datetime, timezone
from pathlib import Path
from typing import Any
from urllib.parse import quote, urlsplit


SCHEMA_VERSION = "e2-index-inventory/v1"
REQUIRED_TABLES = (
    "models",
    "knowledge_bases",
    "knowledges",
    "chunks",
    "lite_embeddings",
    "vector_stores",
    "tenants",
    "schema_migrations",
)
REQUIRED_COLUMNS = {
    "models": ("id", "name", "type", "source", "status", "deleted_at", "parameters"),
    "knowledge_bases": (
        "id",
        "name",
        "embedding_model_id",
        "vector_store_id",
        "chunking_config",
        "deleted_at",
    ),
    "knowledges": (
        "id",
        "knowledge_base_id",
        "embedding_model_id",
        "parse_status",
        "file_type",
        "deleted_at",
    ),
    "chunks": ("id", "knowledge_base_id", "knowledge_id", "index_status", "chunk_type", "deleted_at"),
    "lite_embeddings": (
        "chunk_id",
        "knowledge_id",
        "knowledge_base_id",
        "dimension",
        "is_enabled",
    ),
    "vector_stores": ("id", "engine_type", "index_config", "deleted_at"),
    "tenants": ("id", "parser_engine_config"),
    "schema_migrations": ("version",),
}
RISK_ORDER = (
    "multiple_embedding_models",
    "unknown_embedding_model",
    "unknown_embedding_dimension",
    "embedding_dimension_mismatch",
    "same_dimension_different_vector_space",
    "same_id_model_replaced",
    "knowledge_base_embedding_model_changed",
    "chunks_missing_embeddings",
    "no_active_embeddings",
)


class InventoryError(RuntimeError):
    """Raised when the snapshot cannot be inventoried safely."""


def _json_object(raw: Any) -> dict[str, Any]:
    if raw is None:
        return {}
    if isinstance(raw, dict):
        return raw
    if isinstance(raw, bytes):
        raw = raw.decode("utf-8", errors="replace")
    try:
        parsed = json.loads(str(raw))
    except (TypeError, ValueError, json.JSONDecodeError):
        return {}
    return parsed if isinstance(parsed, dict) else {}


def _as_int(value: Any) -> int | None:
    if isinstance(value, bool):
        return None
    if isinstance(value, int):
        return value
    if isinstance(value, str) and value.strip().lstrip("-").isdigit():
        return int(value.strip())
    return None


def _fingerprint(value: Any) -> str:
    encoded = json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(encoded.encode("utf-8")).hexdigest()[:16]


def _mask(prefix: str, value: str) -> str:
    return prefix + "_" + hashlib.sha256(value.encode("utf-8")).hexdigest()[:12]


def _safe_host(raw: Any) -> str:
    if not raw:
        return ""
    try:
        parts = urlsplit(str(raw))
        port = f":{parts.port}" if parts.port else ""
    except ValueError:
        return ""
    host = parts.hostname or ""
    if not host:
        return ""
    scheme = f"{parts.scheme}://" if parts.scheme else ""
    return f"{scheme}{host}{port}"


def connect_readonly(path: Path) -> sqlite3.Connection:
    """Open one native SQLite file in read-only query-only mode."""
    resolved = path.resolve()
    if not resolved.is_file():
        raise InventoryError(f"database not found: {resolved}")
    uri = f"file:{quote(resolved.as_posix(), safe='/:')}?mode=ro"
    connection = sqlite3.connect(uri, uri=True, timeout=10)
    connection.row_factory = sqlite3.Row
    connection.execute("PRAGMA query_only=ON")
    return connection


def _table_names(connection: sqlite3.Connection) -> set[str]:
    rows = connection.execute(
        "SELECT name FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%'"
    )
    return {str(row[0]) for row in rows}


def _columns(connection: sqlite3.Connection, table: str) -> set[str]:
    rows = connection.execute(f'PRAGMA table_info("{table}")')
    return {str(row[1]) for row in rows}


def _require_schema(connection: sqlite3.Connection) -> None:
    tables = _table_names(connection)
    missing_tables = [table for table in REQUIRED_TABLES if table not in tables]
    if missing_tables:
        raise InventoryError("missing required tables: " + ", ".join(missing_tables))
    for table, required in REQUIRED_COLUMNS.items():
        actual = _columns(connection, table)
        missing = [column for column in required if column not in actual]
        if missing:
            raise InventoryError(f"table {table} missing columns: " + ", ".join(missing))


def _load_models(connection: sqlite3.Connection) -> list[dict[str, Any]]:
    models: list[dict[str, Any]] = []
    rows = connection.execute(
        "SELECT id, name, type, source, status, deleted_at, parameters FROM models ORDER BY id"
    )
    for row in rows:
        parameters = _json_object(row["parameters"])
        embedding_parameters = parameters.get("embedding_parameters")
        if not isinstance(embedding_parameters, dict):
            embedding_parameters = {}
        is_embedding = str(row["type"] or "").lower() == "embedding"
        dimension = _as_int(embedding_parameters.get("dimension")) if is_embedding else None
        dimension_source = "parameters.embedding_parameters.dimension" if dimension is not None else None
        if is_embedding and dimension is None:
            dimension = _as_int(embedding_parameters.get("dimensions"))
            if dimension is not None:
                dimension_source = "parameters.embedding_parameters.dimensions"
        if is_embedding and dimension is None:
            dimension = _as_int(parameters.get("dimension"))
            if dimension is not None:
                dimension_source = "parameters.dimension"
        provider = str(parameters.get("provider") or "")
        base_host = _safe_host(parameters.get("base_url"))
        models.append(
            {
                "id": str(row["id"]),
                "name": str(row["name"] or ""),
                "type": str(row["type"] or ""),
                "source": str(row["source"] or ""),
                "status": str(row["status"] or ""),
                "deleted": bool(row["deleted_at"]),
                "provider": provider,
                "base_host": base_host,
                "declared_dimension": dimension,
                "dimension_source": dimension_source,
                "config_fingerprint": _fingerprint(
                    {
                        "name": row["name"],
                        "type": row["type"],
                        "source": row["source"],
                        "provider": provider,
                        "base_host": base_host,
                        "declared_dimension": dimension,
                    }
                ),
            }
        )
    return models


def _load_vector_stores(connection: sqlite3.Connection) -> dict[str, dict[str, Any]]:
    stores: dict[str, dict[str, Any]] = {}
    rows = connection.execute(
        "SELECT id, engine_type, index_config, deleted_at FROM vector_stores ORDER BY id"
    )
    for row in rows:
        stores[str(row["id"])] = {
            "engine_type": str(row["engine_type"] or ""),
            "index_config_keys": sorted(_json_object(row["index_config"]).keys()),
            "deleted": bool(row["deleted_at"]),
        }
    return stores


def _load_knowledge_bases(
    connection: sqlite3.Connection, stores: dict[str, dict[str, Any]]
) -> list[dict[str, Any]]:
    knowledge_bases: list[dict[str, Any]] = []
    rows = connection.execute(
        "SELECT id, name, embedding_model_id, vector_store_id, chunking_config, deleted_at "
        "FROM knowledge_bases ORDER BY id"
    )
    for row in rows:
        chunking = _json_object(row["chunking_config"])
        rules = chunking.get("parser_engine_rules")
        parser_engines: list[dict[str, Any]] = []
        if isinstance(rules, list):
            for rule in rules:
                if not isinstance(rule, dict):
                    continue
                parser_engines.append(
                    {
                        "engine": str(rule.get("engine") or ""),
                        "file_types": sorted(str(item) for item in (rule.get("file_types") or [])),
                    }
                )
        store = stores.get(str(row["vector_store_id"] or ""))
        knowledge_bases.append(
            {
                "id": str(row["id"]),
                "name": str(row["name"] or ""),
                "embedding_model_id": str(row["embedding_model_id"] or ""),
                "vector_store_id": str(row["vector_store_id"] or ""),
                "vector_store_engine": store["engine_type"] if store else "",
                "chunking": {
                    "strategy": chunking.get("strategy"),
                    "chunk_size": chunking.get("chunk_size"),
                    "chunk_overlap": chunking.get("chunk_overlap"),
                    "enable_parent_child": chunking.get("enable_parent_child"),
                    "parent_chunk_size": chunking.get("parent_chunk_size"),
                    "child_chunk_size": chunking.get("child_chunk_size"),
                },
                "parser_engines": parser_engines,
                "deleted": bool(row["deleted_at"]),
            }
        )
    return knowledge_bases


def _load_knowledge_stats(connection: sqlite3.Connection) -> dict[str, dict[str, Any]]:
    stats: dict[str, dict[str, Any]] = defaultdict(
        lambda: {"documents": 0, "models": Counter(), "parse_statuses": Counter(), "file_types": Counter()}
    )
    rows = connection.execute(
        "SELECT knowledge_base_id, embedding_model_id, parse_status, file_type, COUNT(*) AS n "
        "FROM knowledges WHERE deleted_at IS NULL GROUP BY knowledge_base_id, embedding_model_id, parse_status, file_type"
    )
    for row in rows:
        item = stats[str(row["knowledge_base_id"] or "")]
        count = int(row["n"])
        item["documents"] += count
        item["models"][str(row["embedding_model_id"] or "")] += count
        item["parse_statuses"][str(row["parse_status"] or "")] += count
        item["file_types"][str(row["file_type"] or "")] += count
    return stats


def _load_chunk_stats(connection: sqlite3.Connection) -> dict[str, dict[str, Any]]:
    stats: dict[str, dict[str, Any]] = defaultdict(lambda: {"chunks": 0, "index_statuses": Counter()})
    rows = connection.execute(
        "SELECT knowledge_base_id, index_status, COUNT(*) AS n FROM chunks "
        "WHERE deleted_at IS NULL GROUP BY knowledge_base_id, index_status"
    )
    for row in rows:
        item = stats[str(row["knowledge_base_id"] or "")]
        item["chunks"] += int(row["n"])
        item["index_statuses"][str(row["index_status"] or "")] += int(row["n"])
    return stats


def _load_embedding_stats(connection: sqlite3.Connection) -> dict[str, list[dict[str, Any]]]:
    stats: dict[str, list[dict[str, Any]]] = defaultdict(list)
    rows = connection.execute(
        "SELECT le.knowledge_base_id AS kb_id, le.dimension AS dimension, "
        "COALESCE(k.embedding_model_id, '') AS model_id, "
        "COUNT(*) AS rows, COUNT(DISTINCT le.knowledge_id) AS documents "
        "FROM lite_embeddings le "
        "LEFT JOIN chunks ck ON ck.id = le.chunk_id "
        "LEFT JOIN knowledges k ON k.id = COALESCE(le.knowledge_id, ck.knowledge_id) "
        "WHERE le.is_enabled IS NULL OR le.is_enabled <> 0 "
        "GROUP BY le.knowledge_base_id, le.dimension, model_id"
    )
    for row in rows:
        stats[str(row["kb_id"] or "")].append(
            {
                "dimension": int(row["dimension"]) if row["dimension"] is not None else None,
                "model_id": str(row["model_id"] or ""),
                "rows": int(row["rows"]),
                "documents": int(row["documents"]),
            }
        )
    return stats


def _load_missing_embeddings(connection: sqlite3.Connection) -> dict[str, int]:
    missing: dict[str, int] = {}
    rows = connection.execute(
        "SELECT c.knowledge_base_id AS kb_id, COUNT(*) AS n FROM chunks c "
        "WHERE c.deleted_at IS NULL AND COALESCE(c.chunk_type, '') <> 'parent_text' "
        "AND NOT EXISTS (SELECT 1 FROM lite_embeddings le WHERE le.chunk_id = c.id "
        "AND (le.is_enabled IS NULL OR le.is_enabled <> 0)) "
        "GROUP BY c.knowledge_base_id"
    )
    for row in rows:
        missing[str(row["kb_id"] or "")] = int(row["n"])
    return missing


def _load_parser_artifacts(connection: sqlite3.Connection) -> list[dict[str, Any]]:
    if "ext_parser_artifacts" not in _table_names(connection):
        return []
    try:
        rows = connection.execute(
            "SELECT mineru_version, COUNT(*) AS n FROM ext_parser_artifacts "
            "GROUP BY mineru_version ORDER BY mineru_version"
        )
    except sqlite3.Error:
        return []
    return [{"mineru_version": str(row["mineru_version"] or ""), "count": int(row["n"])} for row in rows]


def _load_tenant_parser(connection: sqlite3.Connection) -> dict[str, Any]:
    configs: list[dict[str, Any]] = []
    rows = connection.execute("SELECT id, parser_engine_config FROM tenants ORDER BY id")
    for row in rows:
        raw = _json_object(row["parser_engine_config"])
        configs.append(
            {
                "tenant": len(configs),
                "mineru_tier": raw.get("mineru_tier"),
                "mineru_model": raw.get("mineru_model"),
                "mineru_parse_method": raw.get("mineru_parse_method"),
                "paddleocr_vl_cloud_model": raw.get("paddleocr_vl_cloud_model"),
                "parser_config_fingerprint": _fingerprint(
                    {
                        "mineru_tier": raw.get("mineru_tier"),
                        "mineru_model": raw.get("mineru_model"),
                        "mineru_parse_method": raw.get("mineru_parse_method"),
                        "paddleocr_vl_cloud_model": raw.get("paddleocr_vl_cloud_model"),
                    }
                ),
            }
        )
    return {"tenant_count": len(configs), "configs": configs}


def _model_reference(model_id: str, model_by_id: dict[str, dict[str, Any]], include_identifiers: bool) -> str | None:
    if not model_id:
        return None
    if include_identifiers:
        return model_id
    return _mask("model", model_id)


def _kb_reference(kb_id: str, include_identifiers: bool) -> str:
    return kb_id if include_identifiers else _mask("kb", kb_id)


def _previous_report(path: Path) -> dict[str, Any]:
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        raise InventoryError(f"cannot read previous report: {exc}") from exc
    if not isinstance(raw, dict):
        raise InventoryError("previous report must be a JSON object")
    return raw


def build_inventory(
    database: Path,
    *,
    previous_report: dict[str, Any] | None = None,
    include_identifiers: bool = False,
    generated_at: str | None = None,
) -> dict[str, Any]:
    """Build one read-only inventory report from a native SQLite snapshot."""
    connection = connect_readonly(database)
    try:
        _require_schema(connection)
        quick_check = str(connection.execute("PRAGMA quick_check").fetchone()[0])
        foreign_key_violations = sum(1 for _ in connection.execute("PRAGMA foreign_key_check"))
        migration_row = connection.execute("SELECT MAX(version) AS version FROM schema_migrations").fetchone()
        schema_version = int(migration_row["version"]) if migration_row and migration_row["version"] is not None else None
        models = _load_models(connection)
        stores = _load_vector_stores(connection)
        knowledge_bases = _load_knowledge_bases(connection, stores)
        knowledge_stats = _load_knowledge_stats(connection)
        chunk_stats = _load_chunk_stats(connection)
        embedding_stats = _load_embedding_stats(connection)
        missing_embeddings = _load_missing_embeddings(connection)
        parser_artifacts = _load_parser_artifacts(connection)
        tenant_parser = _load_tenant_parser(connection)
    finally:
        connection.close()

    model_by_id = {model["id"]: model for model in models}
    model_refs = {
        model_id: _model_reference(model_id, model_by_id, include_identifiers) for model_id in model_by_id
    }
    store_refs = {
        store_id: (store_id if include_identifiers else _mask("vs", store_id)) for store_id in stores
    }

    public_models: list[dict[str, Any]] = []
    for model in models:
        public_models.append(
            {
                "id": model_refs[model["id"]],
                "name": model["name"],
                "type": model["type"],
                "source": model["source"],
                "status": model["status"],
                "deleted": model["deleted"],
                "provider": model["provider"],
                "base_host": model["base_host"],
                "declared_dimension": model["declared_dimension"],
                "dimension_source": model["dimension_source"],
                "config_fingerprint": model["config_fingerprint"],
            }
        )

    risks: list[dict[str, Any]] = []
    risk_codes: set[str] = set()

    def add_risk(code: str, severity: str, detail: str, kb_id: str | None = None) -> None:
        risk_codes.add(code)
        item: dict[str, Any] = {"code": code, "severity": severity, "detail": detail}
        if kb_id:
            item["knowledge_base"] = _kb_reference(kb_id, include_identifiers)
        risks.append(item)

    public_kbs: list[dict[str, Any]] = []
    for kb in knowledge_bases:
        if kb["deleted"]:
            continue
        kb_id = kb["id"]
        model_id = kb["embedding_model_id"]
        model = model_by_id.get(model_id)
        model_ref = _model_reference(model_id, model_by_id, include_identifiers)
        if not model:
            model_status = "missing"
        elif model["deleted"]:
            model_status = "deleted"
        else:
            model_status = "active"
        stats = knowledge_stats.get(kb_id, {"documents": 0, "models": Counter(), "parse_statuses": Counter(), "file_types": Counter()})
        models_used = sorted(model_refs.get(reference, _model_reference(reference, model_by_id, include_identifiers) or reference) for reference in stats["models"] if reference)
        embedding_rows = sorted(embedding_stats.get(kb_id, []), key=lambda item: (str(item["dimension"]), str(item["model_id"])))
        dimensions = sorted({item["dimension"] for item in embedding_rows if item["dimension"] is not None})
        chunk_info = chunk_stats.get(kb_id, {"chunks": 0, "index_statuses": Counter()})
        public_kbs.append(
            {
                "id": _kb_reference(kb_id, include_identifiers),
                "name": kb["name"] if include_identifiers else None,
                "embedding_model_id": model_ref,
                "embedding_model_status": model_status,
                "vector_store_id": (
                    store_refs.get(kb["vector_store_id"], _mask("vs", kb["vector_store_id"]))
                    if kb["vector_store_id"]
                    else None
                ),
                "vector_store_engine": kb["vector_store_engine"],
                "documents": stats["documents"],
                "models_used": models_used,
                "embedding_dimensions": dimensions,
                "embedding_rows": sum(item["rows"] for item in embedding_rows),
                "chunks": chunk_info["chunks"],
                "chunks_missing_embeddings": missing_embeddings.get(kb_id, 0),
                "parse_statuses": dict(stats["parse_statuses"]),
                "file_types": dict(stats["file_types"]),
                "parser_engines": kb["parser_engines"],
                "chunking": kb["chunking"],
            }
        )

        if len(models_used) > 1:
            add_risk(
                "multiple_embedding_models",
                "high",
                "active documents reference more than one embedding model: " + ", ".join(models_used),
                kb_id,
            )
        if model_status != "active":
            add_risk(
                "unknown_embedding_model",
                "high",
                f"knowledge base references embedding model {model_ref or '(empty)'} with status {model_status}",
                kb_id,
            )
        if model and model["declared_dimension"] is None and stats["documents"] > 0:
            add_risk(
                "unknown_embedding_dimension",
                "high",
                f"active documents reference embedding model {model_ref or '(empty)'} with no declared dimension",
                kb_id,
            )
        if model and model["declared_dimension"] is not None:
            mismatched = [dimension for dimension in dimensions if dimension != model["declared_dimension"]]
            if mismatched:
                add_risk(
                    "embedding_dimension_mismatch",
                    "high",
                    f"stored dimensions {mismatched} differ from declared dimension {model['declared_dimension']}",
                    kb_id,
                )
        if missing_embeddings.get(kb_id, 0) > 0:
            add_risk(
                "chunks_missing_embeddings",
                "medium",
                f"{missing_embeddings[kb_id]} active non-parent chunks have no embedding row",
                kb_id,
            )

    referenced_model_ids = {
        kb["embedding_model_id"] for kb in knowledge_bases if not kb["deleted"] and kb["embedding_model_id"]
    }
    for stats in knowledge_stats.values():
        referenced_model_ids.update(reference for reference in stats["models"] if reference)

    models_by_dimension: dict[int, list[dict[str, Any]]] = defaultdict(list)
    for model in models:
        if model["deleted"] or model["type"].lower() != "embedding":
            continue
        if model["id"] not in referenced_model_ids:
            continue
        if model["declared_dimension"] is not None:
            models_by_dimension[model["declared_dimension"]].append(model)
    for dimension, dimension_models in sorted(models_by_dimension.items()):
        if len(dimension_models) < 2:
            continue
        identities = sorted({(model["id"], model["config_fingerprint"]) for model in dimension_models})
        if len(identities) > 1:
            add_risk(
                "same_dimension_different_vector_space",
                "high",
                f"dimension {dimension} is shared by models with different identities: "
                + ", ".join(model_refs[model["id"]] for model in dimension_models),
            )

    if previous_report:
        previous_models = {
            str(item.get("id")): item for item in previous_report.get("models", []) if isinstance(item, dict)
        }
        for model in public_models:
            old = previous_models.get(str(model["id"]))
            if old and old.get("config_fingerprint") != model["config_fingerprint"]:
                add_risk(
                    "same_id_model_replaced",
                    "high",
                    f"model {model['id']} changed configuration: declared dimension "
                    f"{old.get('declared_dimension')} -> {model['declared_dimension']}, "
                    f"name {old.get('name')} -> {model['name']}",
                )
        previous_kbs = {
            str(item.get("id")): item
            for item in previous_report.get("knowledge_bases", [])
            if isinstance(item, dict)
        }
        for kb in public_kbs:
            old = previous_kbs.get(str(kb["id"]))
            if old and old.get("embedding_model_id") != kb["embedding_model_id"]:
                add_risk(
                    "knowledge_base_embedding_model_changed",
                    "high",
                    f"knowledge base embedding model changed from {old.get('embedding_model_id')} "
                    f"to {kb['embedding_model_id']}",
                )

    if not any(item["embedding_rows"] for item in public_kbs):
        add_risk("no_active_embeddings", "medium", "no active lite_embeddings rows were found")

    ordered_risks = sorted(risks, key=lambda item: (RISK_ORDER.index(item["code"]) if item["code"] in RISK_ORDER else 999, item["code"]))
    blocking = {
        "multiple_embedding_models",
        "unknown_embedding_model",
        "unknown_embedding_dimension",
        "embedding_dimension_mismatch",
        "same_dimension_different_vector_space",
        "same_id_model_replaced",
        "knowledge_base_embedding_model_changed",
    }
    blocking_codes = sorted({item["code"] for item in ordered_risks if item["code"] in blocking})
    eligible = not blocking_codes
    parser_engine_files: dict[str, set[str]] = defaultdict(set)
    for kb in public_kbs:
        for engine in kb["parser_engines"]:
            parser_engine_files[engine["engine"]].update(engine["file_types"])
    parser_engine_summary = [
        {"engine": engine, "file_types": sorted(file_types)}
        for engine, file_types in sorted(parser_engine_files.items())
    ]
    report = {
        "schema_version": SCHEMA_VERSION,
        "generated_at": generated_at or datetime.now(timezone.utc).isoformat(),
        "database": {
            "file": database.name,
            "read_only": True,
            "schema_migration": schema_version,
            "quick_check": quick_check,
            "foreign_key_violations": foreign_key_violations,
        },
        "summary": {
            "models": len(models),
            "embedding_models": sum(1 for model in models if model["type"].lower() == "embedding" and not model["deleted"]),
            "knowledge_bases": len(public_kbs),
            "documents": sum(item["documents"] for item in public_kbs),
            "chunks": sum(item["chunks"] for item in public_kbs),
            "embeddings": sum(item["embedding_rows"] for item in public_kbs),
        },
        "models": public_models,
        "knowledge_bases": public_kbs,
        "parser": {
            "engines": parser_engine_summary,
            "tenant_configs": tenant_parser["configs"],
            "explicit_version": None,
            "version_note": (
                "native weknora.db has no parser version column; ext_parser_artifacts.mineru_version "
                "is an extension-owned table and may be empty"
            ),
            "extension_parser_versions": parser_artifacts,
        },
        "risks": ordered_risks,
        "native_rebuild": {
            "eligible": eligible,
            "blocking_risk_codes": blocking_codes,
            "guidance": (
                "reuse native rebuild only when a single known embedding model identity covers each "
                "knowledge base and stored dimensions match its declaration"
                if eligible
                else "do not trigger an automatic rebuild; resolve the listed identity or dimension risks first"
            ),
        },
        "unknowns": {
            "history": "single snapshot only; pass --previous to compare two saved reports",
            "model_identity": "model IDs and declared dimensions are reported; endpoint history is not persisted by the native schema",
            "parser_version": "no native parser version column was found",
        },
        "actions": [],
        "unknown_behavior": "report_only_no_automatic_action",
    }
    return report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="E-02 read-only native index inventory")
    parser.add_argument("database", type=Path, help="native weknora.db snapshot")
    parser.add_argument("--output", type=Path, help="write JSON report to this file instead of stdout")
    parser.add_argument("--previous", type=Path, help="previous JSON report for same-ID replacement checks")
    parser.add_argument("--include-identifiers", action="store_true", help="include raw model/KB/store IDs")
    parser.add_argument("--generated-at", help="override generated_at for reproducible reports")
    args = parser.parse_args(argv)
    try:
        previous = _previous_report(args.previous) if args.previous else None
        report = build_inventory(
            args.database,
            previous_report=previous,
            include_identifiers=args.include_identifiers,
            generated_at=args.generated_at,
        )
    except InventoryError as exc:
        print(f"index-inventory: {exc}", file=sys.stderr)
        return 2
    encoded = json.dumps(report, ensure_ascii=False, indent=2) + "\n"
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(encoded, encoding="utf-8")
    else:
        sys.stdout.write(encoded)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
