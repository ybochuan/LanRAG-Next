CREATE TABLE ext_ingest_events (
    tenant_id TEXT NOT NULL,
    knowledge_base_id TEXT NOT NULL,
    document_id TEXT NOT NULL,
    source_event_id TEXT NOT NULL,
    stage TEXT NOT NULL CHECK(stage='terminal'),
    attempt INTEGER NOT NULL CHECK(attempt >= 0),
    parse_status TEXT NOT NULL CHECK(parse_status IN ('completed','failed')),
    source_updated_at TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    disposition TEXT NOT NULL CHECK(disposition IN ('accepted','stale')),
    PRIMARY KEY(tenant_id,knowledge_base_id,document_id,source_event_id,stage,attempt)
);

CREATE INDEX ext_ingest_events_latest
    ON ext_ingest_events(tenant_id,knowledge_base_id,document_id,source_updated_at DESC)
    WHERE disposition='accepted';
