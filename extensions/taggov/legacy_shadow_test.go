package taggov

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
)

func TestLegacyStateTagShadow(t *testing.T) {
	ctx := context.Background()
	ext := tagDatabase(t)
	native, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "native.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	_, err = native.Exec(`
CREATE TABLE knowledge_tags(id TEXT, tenant_id INTEGER, knowledge_base_id TEXT, name TEXT, deleted_at TEXT);
CREATE TABLE knowledges(id TEXT, tenant_id INTEGER, knowledge_base_id TEXT, deleted_at TEXT);
CREATE TABLE knowledge_tag_relations(knowledge_id TEXT, tag_id TEXT);
INSERT INTO knowledge_tags VALUES ('legacy',7,'kb','gov:state:active',NULL),('human',7,'kb','采购',NULL),
 ('unmapped',7,'kb','gov:state:stale',NULL),('foreign',8,'kb','gov:state:active',NULL);
INSERT INTO knowledges VALUES ('legacy-only',7,'kb',NULL),('fact-only',7,'kb',NULL),
 ('matching',7,'kb',NULL),('missing',7,'kb',NULL),('outside',8,'kb',NULL),('other-kb',7,'private',NULL);
INSERT INTO knowledge_tag_relations VALUES ('legacy-only','legacy'),('matching','legacy'),('outside','legacy'),('other-kb','legacy');`)
	if err != nil {
		t.Fatal(err)
	}
	for doc, state := range map[string]lifecycle.State{"legacy-only": lifecycle.Stale, "fact-only": lifecycle.Active, "matching": lifecycle.Active} {
		_, err := lifecycle.NewStore(ext).Append(ctx, lifecycle.Event{
			EventID: "event-" + doc, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: doc,
			ToState: state, OccurredAt: time.Now(), Reason: "shadow fixture",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := ext.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES ('7','kb','gov:state:active','legacy',1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tx, err := native.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	check := func(tag string, docs []string, expected LegacyTagShadow) {
		t.Helper()
		var result LegacyTagShadow
		err := ext.View(ctx, func(extension *sql.Tx) error {
			var err error
			result, err = CompareLegacyStateTag(ctx, tx, extension, 7, "kb", tag, docs)
			return err
		})
		if err != nil || result != expected {
			t.Fatalf("%s: got %+v (%v), want %+v", tag, result, err, expected)
		}
	}
	check("legacy", []string{"legacy-only", "fact-only", "matching", "outside", "other-kb"}, LegacyTagShadow{
		Decision: "different", Compared: 3, LegacyOnly: 1, FactOnly: 1,
	})
	check("legacy", []string{"matching", "matching"}, LegacyTagShadow{Decision: "equal", Compared: 1})
	check("legacy", []string{"missing"}, LegacyTagShadow{Decision: "incompatible", Compared: 1, Unverified: 1})
	check("legacy", []string{"outside", "other-kb"}, LegacyTagShadow{Decision: "incompatible"})
	check("unmapped", []string{"matching"}, LegacyTagShadow{Decision: "incompatible"})
	check("unknown", []string{"matching"}, LegacyTagShadow{Decision: "incompatible"})
	check("foreign", []string{"matching"}, LegacyTagShadow{Decision: "incompatible"})
	check("human", []string{"matching"}, LegacyTagShadow{Decision: "retain_native"})
	if err := ext.View(ctx, func(extension *sql.Tx) error {
		_, err := CompareLegacyStateTag(ctx, tx, extension, 7, "kb", "legacy", nil)
		return err
	}); err == nil {
		t.Fatal("empty authorization scope must fail closed")
	}
}
