package taggov

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
)

func TestProjectionSnapshotFindsMemberDifferencesAndKeepsUncertainTagsOut(t *testing.T) {
	ctx := t.Context()
	db := tagDatabase(t)
	scope := Scope{TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "source"}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE TABLE knowledge_bases(id TEXT,tenant_id INTEGER,type TEXT,deleted_at TEXT);
INSERT INTO knowledge_bases VALUES('kb-a',7,'document',NULL);
CREATE TABLE knowledges(id TEXT,tenant_id INTEGER,knowledge_base_id TEXT,deleted_at TEXT);
INSERT INTO knowledges VALUES('source',7,'kb-a',NULL),('target',7,'kb-a',NULL),('legacy',7,'kb-a',NULL),
('unknown',7,'kb-a',NULL),('orphan',7,'kb-a',NULL),('foreign',8,'kb-a',NULL),('deleted',7,'kb-a','deleted');
CREATE TABLE knowledge_tags(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,name TEXT,deleted_at TEXT);
CREATE TABLE knowledge_tag_relations(knowledge_id TEXT,tag_id TEXT);
INSERT INTO knowledge_tags VALUES('ordinary',7,'kb-a','private fixture heading',NULL),('legacy-id',7,'kb-a','gov:state:pending',NULL),
('renamed-id',7,'kb-a','an ordinary display name',NULL),('inactive-id',7,'kb-a','gov:state:failed','deleted');
INSERT INTO ext_kb_tag_mapping VALUES('7','kb-a','gov:state:pending','legacy-id',1),
('7','kb-a','gov:family:old','renamed-id',1),('7','kb-a','gov:state:failed','inactive-id',1);
INSERT INTO knowledge_tag_relations VALUES('source','ordinary'),('legacy','legacy-id'),('legacy','renamed-id'),('orphan','gone');
INSERT INTO ext_lineage_node VALUES('source-version','7','kb-a','document_version','source','now'),('target-version','7','kb-a','document_version','target','now');
INSERT INTO ext_document_version_family VALUES('chain','7','kb-a','source','','source-version','source-version',1,'now','now');
INSERT INTO ext_business_document_families VALUES('7','kb-a','business','Business',1,'now','now');
INSERT INTO ext_business_document_family_members VALUES('7','kb-a','source','business');
INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,status,confidence,revision)
VALUES('7','kb-a','relation','source','kb-a','target','source-version','target-version','cites','active',1,1);`); err != nil {
			return err
		}
		for code, attached := range map[string]string{
			"gov:state:active": "unknown", "gov:state:archived": "source", "gov:family:business": "source", "gov:relation:cites": "target",
		} {
			id := managedTagID(scope, code)
			if _, err := tx.Exec(`INSERT INTO knowledge_tags VALUES(?,7,'kb-a',?,NULL)`, id, code); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES('7','kb-a',?,?,1)`, code, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO knowledge_tag_relations VALUES(?,?)`, attached, id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: "event", TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "source",
		ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	docs := []string{"source", "target", "legacy", "unknown", "orphan", "foreign", "deleted"}
	var report ProjectionSnapshotReport
	if err := db.View(ctx, func(tx *sql.Tx) error {
		var err error
		report, err = ReconcileProjectionSnapshot(ctx, tx, tx, 7, "kb-a", docs)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if report.OmittedCount != 2 || len(report.Documents) != 5 || len(report.Directory) != 6 {
		t.Fatalf("unexpected scope or directory: %+v", report)
	}
	state := report.Documents[0].Categories[0]
	if state.Status != "drift" || !reflect.DeepEqual(state.Missing, []string{"gov:state:active"}) || !reflect.DeepEqual(state.Extra, []string{"gov:state:archived"}) {
		t.Fatalf("equal counts concealed different members: %+v", state)
	}
	for _, tc := range []struct {
		doc, category int
		status        string
	}{{0, 1, "matched"}, {0, 2, "drift"}, {1, 2, "matched"}, {2, 0, "blocked"}, {2, 1, "blocked"}, {3, 0, "unknown"}, {4, 0, "blocked"}} {
		diff := report.Documents[tc.doc].Categories[tc.category]
		if diff.Status != tc.status || (tc.status == "blocked" || tc.status == "unknown") && len(diff.Missing)+len(diff.Extra) != 0 {
			t.Errorf("doc %d category %d: %+v", tc.doc, tc.category, diff)
		}
	}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE ext_document_relations SET status='revoked' WHERE relation_id='relation'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(ctx, func(tx *sql.Tx) error {
		var err error
		report, err = ReconcileProjectionSnapshot(ctx, tx, tx, 7, "kb-a", []string{"target"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if diff := report.Documents[0].Categories[2]; !diff.FactKnown || !reflect.DeepEqual(diff.Extra, []string{"gov:relation:cites"}) {
		t.Fatalf("confirmed revocation did not report the leftover relation: %+v", diff)
	}
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES('7','kb-a','gov:relation:implements',?,1)`, managedTagID(scope, "gov:relation:cites"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.View(ctx, func(tx *sql.Tx) error {
		var err error
		report, err = ReconcileProjectionSnapshot(ctx, tx, tx, 7, "kb-a", []string{"target"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if diff := report.Documents[0].Categories[2]; diff.Status != "blocked" || len(diff.Extra) != 0 ||
		len(diff.Issues) != 2 || diff.Issues[0].Reason != "duplicate_mapping_id" || diff.Issues[1].Reason != "duplicate_mapping_id" {
		t.Fatalf("ambiguous relation identity became a deletion candidate: %+v", diff)
	}
}
