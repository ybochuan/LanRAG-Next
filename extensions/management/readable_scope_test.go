package management

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

const readableKey = "management-test-credential-32-bytes"

func readableFixture(t *testing.T) *Server {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "ext.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db, readableKey, []lifecycle.PolicyScope{
		{TenantID: 7, KnowledgeBaseID: "kb"},
		{TenantID: 7, KnowledgeBaseID: "kb-peer"},
	})
}

// seedReadableDeclaration gives "child" in kb one same-library parent and one
// parent in the peer library kb-peer, with every referenced version current.
func seedReadableDeclaration(t *testing.T, s *Server) {
	t.Helper()
	ctx := context.Background()
	for _, doc := range []struct{ kb, id string }{
		{"kb", "child"},
		{"kb", "local-parent"},
		{"kb-peer", "peer-parent"},
	} {
		if _, err := lifecycle.NewStore(s.db).Append(ctx, lifecycle.Event{
			EventID: "event-" + doc.id, TenantID: 7, KnowledgeBaseID: doc.kb, DocumentID: doc.id,
			ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		err := s.db.Write(ctx, func(tx *sql.Tx) error {
			if _, err := tx.Exec("INSERT INTO ext_lineage_node VALUES(?, '7', ?, 'document_version', ?, '2026-11-01T00:00:00Z')", doc.id+"-v", doc.kb, doc.id); err != nil {
				return err
			}
			if _, err := tx.Exec("INSERT INTO ext_document_version_family VALUES(?, '7', ?, ?, '', ?, ?, 1, '2026-11-01T00:00:00Z', '2026-11-01T00:00:00Z')", doc.id+"-family", doc.kb, doc.id, doc.id+"-v", doc.id+"-v"); err != nil {
				return err
			}
			_, err := tx.Exec("INSERT INTO ext_document_version VALUES(?, '7', ?, ?, ?, ?, 1, ?, '', 'fixture', '2026-11-01T00:00:00Z')", doc.id+"-v", doc.kb, doc.id+"-family", doc.id, strings.Repeat("a", 64), "event-"+doc.id)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.db.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO ext_supplement_declarations(declaration_id,tenant_id,knowledge_base_id,document_id,revision,child_version_node_id,child_event_id,actor_id,operation_id,payload_hash,status,created_at)
			VALUES('decl-readable','7','kb','child',1,'child-v','event-child','actor','op-readable',?,'active','2026-11-01T00:00:00Z')`, strings.Repeat("b", 64)); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO ext_supplement_current(tenant_id,knowledge_base_id,document_id,revision,declaration_id) VALUES('7','kb','child',1,'decl-readable')"); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO ext_supplement_parents VALUES('decl-readable','7','kb','child','local-parent','local-parent-v','event-local-parent')"); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO ext_supplement_cross_parents(declaration_id,tenant_id,knowledge_base_id,document_id,parent_knowledge_base_id,parent_document_id,parent_version_node_id,parent_event_id)
			VALUES('decl-readable','7','kb','child','kb-peer','peer-parent','peer-parent-v','event-peer-parent')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSupplementAndDocumentViewsHideUnreadableParents(t *testing.T) {
	s := readableFixture(t)
	seedReadableDeclaration(t, s)
	for _, tc := range []struct {
		name, action, scope string
		wantPeer            bool
	}{
		{"wide supplements", "supplements", `,"readable_knowledge_base_ids":["kb","kb-peer"]`, true},
		{"narrow supplements", "supplements", `,"readable_knowledge_base_ids":["kb"]`, false},
		{"legacy supplements", "supplements", "", false},
		{"wide document", "document", `,"readable_knowledge_base_ids":["kb","kb-peer"]`, true},
		{"narrow document", "document", `,"readable_knowledge_base_ids":["kb"]`, false},
		{"legacy document", "document", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"action":"` + tc.action + `","tenant_id":7,"knowledge_base_id":"kb","document_id":"child"` + tc.scope + `}`
			w := call(s, body, readableKey)
			if w.Code != 200 {
				t.Fatalf("status %d body %s", w.Code, w.Body.String())
			}
			got := w.Body.String()
			if peer := strings.Contains(got, "peer-parent") || strings.Contains(got, "kb-peer"); peer != tc.wantPeer {
				t.Fatalf("peer markers present=%v want %v: %s", peer, tc.wantPeer, got)
			}
			if !strings.Contains(got, "local-parent") {
				t.Fatalf("same-library parent must stay visible: %s", got)
			}
			if !strings.Contains(got, `"configured":true`) {
				t.Fatalf("own dependency facts must stay: %s", got)
			}
		})
	}
}

func TestSupplementWriteRefusesUnreadableParents(t *testing.T) {
	s := readableFixture(t)
	seedReadableDeclaration(t, s)
	const put = `{"action":"put_supplements","tenant_id":7,"knowledge_base_id":"kb","document_id":"child","can_write":true,"actor_id":"native-actor","operation_id":"op-put","expected_revision":1,"parents":["local-parent"],"parent_knowledge_base_ids":["kb"]`
	narrow := call(s, put+`,"readable_knowledge_base_ids":["kb"]}`, readableKey)
	if narrow.Code != 409 {
		t.Fatalf("narrow put status %d body %s", narrow.Code, narrow.Body.String())
	}
	if body := narrow.Body.String(); strings.Contains(body, "peer-parent") || strings.Contains(body, "kb-peer") {
		t.Fatalf("refusal must not expose unreadable parents: %s", body)
	}
	assertDeclarationUnchanged(t, s)
	// The same write is not refused for readability once the peer is readable;
	// this fixture has no trusted registry, so it stops at the 503 check instead.
	wide := call(s, put+`,"readable_knowledge_base_ids":["kb","kb-peer"]}`, readableKey)
	if wide.Code == 409 {
		t.Fatalf("wide put must not be refused as a conflict: %s", wide.Body.String())
	}
	assertDeclarationUnchanged(t, s)
}

// assertDeclarationUnchanged proves a refused or unperformed write left the
// stored declaration, its parents, its current pointer and its cross edges
// exactly as seeded: the refusal writes nothing.
func assertDeclarationUnchanged(t *testing.T, s *Server) {
	t.Helper()
	if err := s.db.View(context.Background(), func(tx *sql.Tx) error {
		for _, check := range []struct {
			query string
			want  int
		}{
			{"SELECT COUNT(*) FROM ext_supplement_declarations WHERE declaration_id='decl-readable'", 1},
			{"SELECT COUNT(*) FROM ext_supplement_current WHERE tenant_id='7' AND knowledge_base_id='kb' AND document_id='child' AND declaration_id='decl-readable'", 1},
			{"SELECT COUNT(*) FROM ext_supplement_parents WHERE declaration_id='decl-readable'", 1},
			{"SELECT COUNT(*) FROM ext_supplement_cross_parents WHERE declaration_id='decl-readable'", 1},
			{"SELECT COUNT(*) FROM ext_supplement_cross_edges", 0},
		} {
			var got int
			if err := tx.QueryRow(check.query).Scan(&got); err != nil {
				return err
			}
			if got != check.want {
				return fmt.Errorf("%s = %d, want %d", check.query, got, check.want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
