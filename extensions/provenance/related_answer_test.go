package provenance

import (
	"context"
	"database/sql"
	"testing"
)

func TestAnswerRelatedHostRechecksProvisionedScopeAndExplicitAnchor(t *testing.T) {
	r, handle := runFixture(t)
	s := NewHTTPServer(r, r.ledger, "local fixture only", []Scope{testScope})
	q := &relatedRequest{Document: "doc", Version: "v1", Grants: []relatedGrant{{KB: "other", Whole: true}}}
	if _, e := s.answerRelatedTargets(t.Context(), handle.Scope, q); e != ErrEvidence {
		t.Fatal("unbound source scope", e)
	}
	q.Grants = []relatedGrant{{KB: testScope.KnowledgeBaseID, Docs: []string{"other-doc"}}}
	if _, e := s.answerRelatedTargets(t.Context(), handle.Scope, q); e != ErrEvidence {
		t.Fatal("explicit source grant", e)
	}
	q.Grants = []relatedGrant{{KB: testScope.KnowledgeBaseID, Whole: true}, {KB: "other", Whole: true}}
	v, e := s.answerRelatedTargets(t.Context(), handle.Scope, q)
	if e != nil || len(v.Targets) != 0 || v.Truncated {
		t.Fatal(v, e)
	}
}

// Use isolated SQLite with the actual migrated schema. Only fixture inserts omit unrelated
// immutable-node/audit-receipt parents; the query still runs over real tables and columns.
func TestAnswerRelatedOnlyDeclaredPinsAndNativeTargetGrants(t *testing.T) {
	l, _ := setup(t)
	ctx := context.Background()
	// Run the production selector on an identical in-memory schema, without live knowledge rows.
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var ddl []string
	e = l.db.View(ctx, func(tx *sql.Tx) error {
		rs, e := tx.Query("SELECT sql FROM sqlite_master WHERE type='table' AND name LIKE 'ext_%'")
		if e != nil {
			return e
		}
		defer rs.Close()
		for rs.Next() {
			var s string
			if e = rs.Scan(&s); e != nil {
				return e
			}
			ddl = append(ddl, s)
		}
		return rs.Err()
	})
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range ddl {
		if _, e = db.Exec(s); e != nil {
			t.Fatal(e)
		}
	}
	exec := func(q string, a ...any) {
		t.Helper()
		if _, e := db.Exec(q, a...); e != nil {
			t.Fatal(e)
		}
	}
	for _, v := range [][3]string{{"A", "a", "va"}, {"B", "b", "vb"}, {"B", "noise", "vn"}, {"B", "c", "vc"}} {
		exec("INSERT INTO ext_document_version_family(family_id,tenant_id,knowledge_base_id,document_id,root_version_node_id,current_version_node_id,observation_sequence,created_at,updated_at)VALUES(?,7,?,?,?,?,1,'','')", v[1], v[0], v[1], v[2], v[2])
		exec("INSERT INTO ext_lifecycle_current VALUES(7,?,?,'active','event')", v[0], v[1])
	}
	for _, r := range [][6]string{{"A", "a", "va", "B", "b", "vb"}, {"A", "a", "va", "B", "noise", "vn"}, {"B", "b", "vb", "B", "c", "vc"}} {
		exec("INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,status,confidence,revision) VALUES(7,?,?, ?,?,?,?,?, 'related_to','active',1,2)", r[0], r[4], r[1], r[3], r[4], r[2], r[5])
		if r[4] != "noise" {
			exec("INSERT INTO ext_business_audit(tenant_id,knowledge_base_id,operation_id,actor_id,action,aggregate_id,revision,status,occurred_at,payload_json)VALUES(7,?,'op','user','relation_confirm',?,2,'active','','{}')", r[0], r[4])
		}
	}
	q := relatedRequest{Document: "a", Version: "va", Grants: []relatedGrant{{KB: "A", Whole: true}, {KB: "B", Whole: true}}}
	query := func() relatedList {
		tx, e := db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		v, e := queryRelatedTargets(ctx, tx, Scope{7, "A"}, q)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	got := query()
	if len(got.Targets) != 1 || got.Targets[0].Target.DocumentID != "b" || got.Targets[0].Kind != "context" {
		t.Fatal(got)
	}
	// A formal B supplement of A takes precedence in candidate budgeting only.
	exec("INSERT INTO ext_supplement_declarations(declaration_id,tenant_id,knowledge_base_id,document_id,revision,child_version_node_id,child_event_id,actor_id,operation_id,payload_hash,status,created_at) VALUES('decl',7,'B','b',1,'vb','event','user','op',printf('%064d',0),'active','')")
	exec("INSERT INTO ext_supplement_current VALUES(7,'B','b',1,'decl')")
	exec("INSERT INTO ext_supplement_cross_parents VALUES('decl',7,'B','b','A','a','va','event')")
	exec("INSERT INTO ext_supplement_cross_edges VALUES('xe',7,'B','vb','A','va','supplements','governance_critical','')")
	exec("INSERT INTO ext_supplement_cross_edge_facts VALUES('decl',7,'B','b','A','a','xe')")
	if v := query(); len(v.Targets) != 1 || v.Targets[0].Kind != "supplement" {
		t.Fatal("current declared supplement not selected", v)
	}
	exec("UPDATE ext_supplement_declarations SET status='revoked'")
	if v := query(); len(v.Targets) != 1 || v.Targets[0].Kind != "context" {
		t.Fatal("revoked supplement persisted", v)
	}
	q.Grants[1] = relatedGrant{KB: "B", Docs: []string{"c"}}
	if len(query().Targets) != 0 {
		t.Fatal("document selection widened")
	}
	q.Grants[1] = relatedGrant{KB: "B", Whole: true}
	q.Version = "old"
	if len(query().Targets) != 0 {
		t.Fatal("stale anchor")
	}
	q.Version = "va"
	exec("UPDATE ext_document_version_family SET current_version_node_id='new' WHERE document_id='b'")
	if len(query().Targets) != 0 {
		t.Fatal("stale target")
	}
}
