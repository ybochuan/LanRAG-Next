package management

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func TestWorkbenchTagGroupsFilterBeforeCountAndPage(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "weknora.db")
	native, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := native.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	seed(`PRAGMA journal_mode=WAL;
CREATE TABLE schema_migrations(version INTEGER);
CREATE TABLE chunks(id TEXT);
CREATE TABLE knowledge_bases(id TEXT,tenant_id INTEGER,type TEXT,deleted_at TEXT);
CREATE TABLE knowledges(id TEXT,tenant_id INTEGER,knowledge_base_id TEXT,title TEXT,file_name TEXT,deleted_at TEXT);
CREATE TABLE knowledge_tags(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,name TEXT,deleted_at TEXT);
CREATE TABLE knowledge_tag_relations(knowledge_id TEXT,tag_id TEXT,PRIMARY KEY(knowledge_id,tag_id));
INSERT INTO knowledge_bases VALUES ('kb',7,'document',NULL);
INSERT INTO knowledges VALUES
('unknown',7,'kb','01 Unknown','',NULL),('stale',7,'kb','02 Stale','',NULL),
('purchase',7,'kb','03 Purchase','',NULL),('control',7,'kb','04 Control','',NULL),
('untagged',7,'kb','05 Untagged','',NULL),('foreign',8,'kb','00 Foreign','',NULL),
('other',7,'another','00 Other','',NULL),('deleted',7,'kb','00 Deleted','','gone');
INSERT INTO knowledge_tags VALUES
('tag-purchase',7,'kb','Purchase',NULL),('tag-control',7,'kb','Internal control',NULL),('tag-unused',7,'kb','Unused',NULL),
('tag-foreign',8,'kb','Foreign',NULL),('tag-other',7,'another','Other',NULL),('tag-deleted',7,'kb','Deleted','gone');
INSERT INTO knowledge_tag_relations VALUES
('unknown','tag-purchase'),('stale','tag-control'),('purchase','tag-purchase'),
('control','tag-control'),('unknown','tag-control'),('foreign','tag-purchase'),
('other','tag-purchase'),('deleted','tag-purchase');`)
	db, err := store.OpenSharedDurable(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	active := uuid.NewSHA1(uuid.NameSpaceOID, []byte("agentrag/native-tag/v1:7:kb:gov:state:active")).String()
	seed(`INSERT INTO knowledge_tags VALUES (?,7,'kb','gov:state:active',NULL), ('tag-deleted-state',7,'kb','gov:state:stale','gone')`, active)
	seed(`INSERT INTO ext_kb_tag_mapping VALUES ('7','kb','gov:state:active',?,1)`, active)
	seed(`INSERT INTO knowledge_tag_relations VALUES ('unknown',?),('stale',?)`, active, active)
	// A stale native association must not substitute for a verified lifecycle fact.
	for id, state := range map[string]lifecycle.State{"stale": lifecycle.Stale, "purchase": lifecycle.Active, "control": lifecycle.Active, "untagged": lifecycle.Active} {
		if _, err := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{
			EventID: id, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: id,
			ToState: state, Reason: "fixture", OccurredAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	s := New(db, "management-test-credential-32-bytes", []lifecycle.PolicyScope{{TenantID: 7, KnowledgeBaseID: "kb"}}).WithNativeSQLite(path, nil)
	const base = `{"action":"overview","tenant_id":7,"knowledge_base_id":"kb","list_mode":"main","page_size":2`
	check := func(extra string, status, total int, ids ...string) {
		t.Helper()
		w := call(s, base+extra+"}", s.key)
		if w.Code != status {
			t.Fatalf("status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
		if status != 200 {
			return
		}
		var response struct {
			Data struct {
				Total     int
				Counts    map[string]int
				Documents []document
				Applied   bool `json:"tag_filter_applied"`
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		var matched []string
		for _, item := range response.Data.Documents {
			matched = append(matched, item.DocumentID)
		}
		if response.Data.Total != total || !reflect.DeepEqual(ids, matched) {
			t.Fatalf("total=%d want=%d page=%v want=%v", response.Data.Total, total, matched, ids)
		}
		if response.Data.Applied != strings.Contains(extra, `"tag_filter"`) {
			t.Fatalf("unexpected filter acknowledgement: %s", w.Body.String())
		}
		if response.Data.Applied && total == 2 && (response.Data.Counts["active"] != 2 || response.Data.Counts["pending"] != 0) {
			t.Fatalf("counts must use filtered candidates: %v", response.Data.Counts)
		}
	}
	grouped := `,"tag_filter":{"version":2,"groups":{"ordinary":["tag-purchase","tag-control"],"state":["` + active + `"]}}`
	check("", 200, 5, "unknown", "stale")
	check(`,"page":2`, 200, 5, "purchase", "control")
	check(grouped, 200, 2, "purchase", "control")
	check(`,"tag_filter":{"version":2,"groups":{"ordinary":["tag-unused"]}}`, 200, 0)
	for _, extra := range []string{
		`,"tag_filter":null`,
		`,"tag_filter":{"version":2,"groups":{}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":[]}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":null}}`,
		`,"tag_filter":{"version":2,"groups":{"other":["tag-control"]}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":["` + active + `"]}}`,
		`,"tag_filter":{"version":2,"groups":{"state":["tag-control"]}}`,
		`,"tag_filter":{"version":2,"groups":{"state":["tag-deleted-state"]}}`,
		`,"tag_filter":{"version":2,"version":2,"groups":{"ordinary":["tag-control"]}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":["tag-control"],"ordinary":["tag-control"]}}`,
		grouped + `,"tag_ids":["tag-control"]`, grouped + `,"tag_scopes":[]`, grouped + grouped,
		`,"tag_filter":{"version":2,"groups":{"ordinary":["tag-foreign"]}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":["tag-other"]}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":["tag-deleted"]}}`,
		`,"tag_filter":{"version":2,"groups":{"ordinary":["tag-control","unknown-id"]}}`,
	} {
		check(extra, 400, 0)
	}
	seed(`UPDATE knowledge_tags SET deleted_at='gone' WHERE id=?`, active)
	check(grouped, 400, 0)
}
