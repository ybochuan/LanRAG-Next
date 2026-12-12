package provenance

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
)

type scopedSliceStub struct {
	inputFixture
	*testAuthority
	parentKB      string
	parentVersion string
	onParent      func()
	remoteScopes  []string
}

func (x *scopedSliceStub) VerifySliceDocument(ctx context.Context, s Scope, doc string, fields []InputEvidence) (SourceRef, error) {
	if s.TenantID != 7 {
		return SourceRef{}, ErrEvidence
	}
	if s.KnowledgeBaseID == "child-kb" && doc == "child" && len(fields) > 0 {
		return SourceRef{doc, "child-v"}, nil
	}
	if s.KnowledgeBaseID == x.parentKB && doc == "parent" && len(fields) == 0 {
		x.remoteScopes = append(x.remoteScopes, s.KnowledgeBaseID)
		if x.onParent != nil {
			x.onParent()
		}
		return SourceRef{doc, x.parentVersion}, nil
	}
	return SourceRef{}, ErrEvidence
}
func (x *scopedSliceStub) VerifyCurrent(context.Context, Scope, []SourceRef) error {
	return ErrEvidence
} // no refreshing/writing
func (x *scopedSliceStub) VerifyCurrentTx(ctx context.Context, tx *sql.Tx, s Scope, refs []SourceRef) error {
	for _, r := range refs {
		var v string
		if err := tx.QueryRowContext(ctx, "SELECT current_version_node_id FROM ext_document_version_family WHERE tenant_id=? AND knowledge_base_id=? AND document_id=?", s.TenantID, s.KnowledgeBaseID, r.DocumentID).Scan(&v); err != nil || v != r.VersionID {
			return ErrEvidence
		}
	}
	return nil
}
func TestQASliceFollowsDependencyInItsOwnAuthorizedKB(t *testing.T) {
	t.Run("legacy", func(t *testing.T) { testScopedQA(t, false) })
	t.Run("current", func(t *testing.T) { testScopedQA(t, true) })
}

func testScopedQA(t *testing.T, current bool) {
	for _, tc := range []struct {
		name, parentKB      string
		grants              []relatedGrant
		stale, withdraw, ok bool
	}{
		{"global", "parent-kb", []relatedGrant{{KB: "child-kb", Whole: true}, {KB: "parent-kb", Whole: true}}, false, false, true},
		{"explicit-both", "parent-kb", []relatedGrant{{KB: "child-kb", Docs: []string{"child"}}, {KB: "parent-kb", Docs: []string{"parent"}}}, false, false, true},
		{"explicit-child-only", "parent-kb", []relatedGrant{{KB: "child-kb", Docs: []string{"child"}}}, false, false, false},
		{"explicit-other-parent", "parent-kb", []relatedGrant{{KB: "child-kb", Whole: true}, {KB: "parent-kb", Docs: []string{"other"}}}, false, false, false},
		{"no-cross-proof", "parent-kb", nil, false, false, false},
		{"same-key-legacy", "child-kb", nil, false, false, true},
		{"remote-version-changed", "parent-kb", []relatedGrant{{KB: "child-kb", Whole: true}, {KB: "parent-kb", Whole: true}}, true, false, false},
		{"withdrawn-between-reads", "parent-kb", []relatedGrant{{KB: "child-kb", Whole: true}, {KB: "parent-kb", Whole: true}}, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			l, a := setup(t)
			s := Scope{7, "child-kb"}
			x := &scopedSliceStub{testAuthority: a, parentKB: tc.parentKB, parentVersion: "parent-v"}
			if tc.stale {
				x.parentVersion = "changed"
			}
			r := NewRuns(l.db, x, x, []byte(strings.Repeat("k", 32)))
			for _, p := range [][2]string{{s.KnowledgeBaseID, "child"}, {tc.parentKB, "parent"}} {
				kb, doc := p[0], p[1]
				if _, err := lifecycle.NewStore(l.db).Append(ctx, lifecycle.Event{EventID: "e-" + doc, TenantID: 7, KnowledgeBaseID: kb, DocumentID: doc, ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now()}); err != nil {
					t.Fatal(err)
				}
				if err := l.db.Write(ctx, func(tx *sql.Tx) error {
					v := doc + "-v"
					f := doc + "-f"
					if _, e := tx.Exec("insert into ext_lineage_node values(?,'7',?,'document_version',?,'2026-11-01T00:00:00Z')", v, kb, doc); e != nil {
						return e
					}
					if _, e := tx.Exec("insert into ext_document_version_family values(?,'7',?,?,'',?,?,1,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')", f, kb, doc, v, v); e != nil {
						return e
					}
					_, e := tx.Exec("insert into ext_document_version values(?,'7',?,?,?,?,1,?,'','fixture','2026-11-01T00:00:00Z')", v, kb, f, doc, strings.Repeat("a", 64), "e-"+doc)
					return e
				}); err != nil {
					t.Fatal(err)
				}
			}
			if e := l.db.Write(ctx, func(tx *sql.Tx) error {
				if _, e := tx.Exec("insert into ext_supplement_declarations values('d','7','child-kb','child',1,'child-v','e-child','actor','op',?,'active','2026-11-01T00:00:00Z')", strings.Repeat("b", 64)); e != nil {
					return e
				}
				if _, e := tx.Exec("insert into ext_supplement_cross_parents values('d','7','child-kb','child',?,'parent','parent-v','e-parent')", tc.parentKB); e != nil {
					return e
				}
				_, e := tx.Exec("insert into ext_supplement_current values('7','child-kb','child',1,'d')")
				return e
			}); e != nil {
				t.Fatal(e)
			}
			if tc.withdraw {
				x.onParent = func() {
					if e := l.db.Write(ctx, func(tx *sql.Tx) error {
						_, e := tx.Exec("update ext_supplement_declarations set status='revoked' where declaration_id='d'")
						return e
					}); e != nil {
						t.Fatal(e)
					}
				}
			}
			out, e := r.CheckSlice(ctx, s, SliceRequest{CurrentEvidence: current, Inputs: []InputEvidence{{DocumentID: "child", ChunkID: "leaf", Field: "content", ValueHash: strings.Repeat("a", 64)}}, Query: "invoices reimbursement", Question: "invoices reimbursement", Grants: tc.grants})
			if tc.ok && (!current || tc.grants != nil) {
				if e != nil || current != out.CurrentEvidence || len(out.Versions) != 1 || out.Versions["child"] != "child-v" || out.Versions["parent"] != "" || len(x.remoteScopes) != 1 {
					t.Fatalf("owning KB or content-only response: %+v %v, reads %v", out, e, x.remoteScopes)
				}
			} else if !errors.Is(e, ErrEvidence) || len(out.Versions) > 0 {
				t.Fatalf("unselected/stale/withdrawn dependency accepted: %+v %v", out, e)
			}
		})
	}
}

func TestQASliceHostIntersectsRequestedGrantsBeforeCheckingDependencies(t *testing.T) {
	r, h := runFixture(t)
	s := NewHTTPServer(r, r.ledger, strings.Repeat("a", 32), []Scope{h.Scope, {TenantID: 8, KnowledgeBaseID: "foreign"}, {TenantID: h.Scope.TenantID, KnowledgeBaseID: "not-managed"}})
	s.correctionKBs = []string{h.Scope.KnowledgeBaseID}
	granted, err := s.sliceGrants(h.Scope, []relatedGrant{{KB: h.Scope.KnowledgeBaseID, Docs: []string{"doc"}}, {KB: "foreign", Whole: true}, {KB: "not-managed", Whole: true}})
	if err != nil || len(granted) != 1 || granted[0].Whole || len(granted[0].Docs) != 1 || granted[0].Docs[0] != "doc" {
		t.Fatalf("scope expanded: %#v %v", granted, err)
	}
	none, err := s.sliceGrants(h.Scope, []relatedGrant{{KB: "foreign", Whole: true}})
	if err != nil || none == nil || len(none) > 0 {
		t.Fatal("filtered set may not become legacy full-KB grant", none, err)
	}
	if legacy, e := s.sliceGrants(h.Scope, nil); e != nil || legacy != nil {
		t.Fatalf("legacy: %v, %v", legacy, e)
	}
	for _, bad := range [][]relatedGrant{{}, {{KB: "kb", Whole: true, Docs: []string{"doc"}}}, {{KB: "kb", Whole: true}, {KB: "kb", Whole: true}}} {
		if _, e := s.sliceGrants(h.Scope, bad); !errors.Is(e, ErrInvalid) {
			t.Fatal("accepted malformed grant")
		}
	}
}
