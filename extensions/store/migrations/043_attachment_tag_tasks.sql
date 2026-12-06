CREATE TABLE ext_attachment_tag_tasks (
  tenant_id TEXT NOT NULL,
  knowledge_base_id TEXT NOT NULL,
  document_id TEXT NOT NULL,
  parent_document_id TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('pending','applied','ignored')),
  last_error TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (tenant_id, knowledge_base_id, document_id)
);
CREATE INDEX idx_attachment_tag_tasks_pending ON ext_attachment_tag_tasks(status, tenant_id, knowledge_base_id, document_id);
