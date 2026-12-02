package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTagInventorySharedAndSeparateAreReadOnly(t *testing.T) {
	const native = `
CREATE TABLE schema_migrations(version INTEGER);
INSERT INTO schema_migrations VALUES(51);
CREATE TABLE knowledge_bases(id TEXT, tenant_id INTEGER, type TEXT, deleted_at TEXT);
INSERT INTO knowledge_bases VALUES('kb',7,'document',NULL);
CREATE TABLE knowledges(id TEXT,tenant_id INTEGER,knowledge_base_id TEXT);
INSERT INTO knowledges VALUES('doc',7,'kb');
CREATE TABLE knowledge_tags(id TEXT PRIMARY KEY, tenant_id INTEGER, knowledge_base_id TEXT, name TEXT, deleted_at TEXT);
CREATE UNIQUE INDEX tag_names ON knowledge_tags(tenant_id,knowledge_base_id,name);
INSERT INTO knowledge_tags VALUES('active',7,'kb','gov:state:active',NULL),('manual',7,'kb','active',NULL),
('case',7,'kb',' GOV:state:active ',NULL),('old',7,'kb','gov:state:legacy',NULL),('soft',7,'kb','gov:state:stale','yesterday'),
('foreign',8,'kb','gov:state:active',NULL);
CREATE TABLE knowledge_tag_relations(knowledge_id TEXT,tag_id TEXT,PRIMARY KEY(knowledge_id,tag_id));
INSERT INTO knowledge_tag_relations VALUES('doc','active'),('doc','manual');
CREATE TABLE chunks(tenant_id INTEGER,knowledge_base_id TEXT,chunk_type TEXT,tag_id TEXT,deleted_at TEXT);
INSERT INTO chunks VALUES(7,'kb','faq','manual',NULL);
CREATE TABLE sessions(id TEXT, tenant_id INTEGER,agent_config TEXT);
INSERT INTO sessions VALUES('session',7,'{"tag_ids":["active"]}'),('other',8,'{"tag_ids":["manual"]}');
CREATE TABLE messages(session_id TEXT,execution_context TEXT);
INSERT INTO messages VALUES('session','{"tag_scopes":[{"tag_ids":["manual"]}]}');
CREATE TABLE custom_agents(tenant_id INTEGER,config TEXT);
INSERT INTO custom_agents VALUES(7,'{"tag_ids":["foreign"]}');`
	const extension = `
CREATE TABLE ext_schema_migrations(version INTEGER);
INSERT INTO ext_schema_migrations VALUES(42);
CREATE TABLE ext_kb_tag_mapping(tenant_id TEXT,knowledge_base_id TEXT,canonical_name TEXT,tag_id TEXT,verified_at INTEGER,
PRIMARY KEY(tenant_id,knowledge_base_id,canonical_name));
INSERT INTO ext_kb_tag_mapping VALUES('7','kb','gov:state:active','active',1),('7','kb','gov:state:pending','active',0),
('7','kb','gov:state:stale','soft',1),('7','kb','gov:state:failed','foreign',1),('7','kb','gov:state:archived','missing',1);`
	for _, mode := range []string{"shared", "separate"} {
		t.Run(mode, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "folder #")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			writeDB := func(name, schema string) (string, []byte) {
				t.Helper()
				path := filepath.Join(dir, name)
				db, err := sql.Open("sqlite", path)
				if err != nil {
					t.Fatal(err)
				}
				_, err = db.Exec(schema)
				db.Close()
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return path, data
			}
			var n, e string
			var nativeBytes, extensionBytes []byte
			if mode == "shared" {
				n, nativeBytes = writeDB("shared.db", native+extension)
			} else {
				n, nativeBytes = writeDB("native.db", native)
				e, extensionBytes = writeDB("ext.db", extension)
			}
			r, err := readInventory(context.Background(), n, e, 7, "kb")
			if err != nil {
				t.Fatal(err)
			}
			if r.Mode != mode || r.KBType != "document" || r.NativeVersion != 51 || r.ExtVersion != 42 || len(r.Unavailable) != 0 || r.StateDirectory["active"] != 1 {
				t.Fatalf("unexpected report: %+v", r)
			}
			for name, expected := range map[string]int{"native_tags": 5, "legacy_state_codes": 1, "duplicate_normalized_codes": 1,
				"mapping_directory_mismatches": 4, "unverified_mappings": 1, "duplicate_mapping_ids": 1, "soft_deleted_tags": 1,
				"session_config_references": 1, "message_config_references": 1, "agent_config_references": 1, "faq_tag_references": 1} {
				if r.Counts[name] != expected {
					t.Errorf("%s=%d, want %d", name, r.Counts[name], expected)
				}
			}
			if !r.Unique["native_name_by_scope"] || !r.Unique["relation_pair"] || !r.Unique["mapping_name_by_scope"] || r.Unique["mapping_id_by_scope"] {
				t.Fatalf("unexpected constraints: %v", r.Unique)
			}
			for path, before := range map[string][]byte{n: nativeBytes, e: extensionBytes} {
				if path == "" {
					continue
				}
				after, err := os.ReadFile(path)
				if err != nil || !reflect.DeepEqual(before, after) {
					t.Fatalf("offline inventory changed database bytes: %v", err)
				}
			}
		})
	}
}
