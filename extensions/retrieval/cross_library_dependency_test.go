package retrieval

import (
	"context"
	"database/sql"
	"errors"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"slices"
	"strings"
	"testing"
	"time"
)

// The incoming list is the native candidate set, not a grant to return
// dependencies. An active supplement may require checking a pin in a different
// Host-registered library; the fresh lookup must use that exact library.
func TestCrossKBDeclaredDependencyPinnedSourceAndIndependentCandidates(t *testing.T) {
	db, req := dependencyFixture(t)
	ctx := t.Context()
	if _, err := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: "foreign-event", TenantID: 7, KnowledgeBaseID: "peer", DocumentID: "formal-parent", ToState: lifecycle.Active, Reason: "fixture", OccurredAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	err := db.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			"INSERT INTO ext_lineage_node VALUES('peer-v','7','peer','document_version','formal-parent','2026-11-01T00:00:00Z')",
			"INSERT INTO ext_document_version_family VALUES('peer-family','7','peer','formal-parent','','peer-v','peer-v',1,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')",
			"INSERT INTO ext_document_version VALUES('peer-v','7','peer','peer-family','formal-parent',?,1,'foreign-event','','fixture','2026-11-01T00:00:00Z')",
			"INSERT INTO ext_supplement_cross_parents VALUES('decl','7','kb','child','peer','formal-parent','peer-v','foreign-event')"} {
			var args []any
			if strings.Contains(q, "?") {
				args = []any{strings.Repeat("f", 64)}
			}
			if _, e := tx.Exec(q, args...); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	req.KnowledgeIDs = []string{"child", "parent"}
	for _, mode := range []string{"rag", "agent"} {
		for _, test := range []string{"live", "unconfigured", "offline", "changed", "wrong-doc", "no-authority"} {
			t.Run(mode+"/"+test, func(t *testing.T) {
				req.Mode = mode
				scope := []string{"kb", "peer"}
				if test == "unconfigured" {
					scope = scope[:1]
				}
				p, e := NewPolicy(db, 7, scope)
				if e != nil {
					t.Fatal(e)
				}
				seenPeer := false
				if test != "no-authority" {
					p.WithSources(refreshFunc(func(ctx context.Context, s provenance.Scope, doc string) (lineage.Version, error) {
						if doc == "formal-parent" {
							if s.KnowledgeBaseID != "peer" || s.TenantID != 7 {
								t.Fatalf("cross-KB pin read against wrong authority: %+v", s)
							}
							seenPeer = true
							switch test {
							case "unconfigured":
								t.Fatal("unregistered library read")
							case "offline":
								return lineage.Version{}, errors.New("fixture authority unavailable")
							case "changed":
								return lineage.Version{DocumentID: doc, ID: "new-v"}, nil
							case "wrong-doc":
								return lineage.Version{DocumentID: "unrelated", ID: "peer-v"}, nil
							}
							return lineage.Version{ID: "peer-v", DocumentID: doc}, nil
						}
						if s.KnowledgeBaseID != "kb" {
							t.Fatal(s)
						}
						return lineage.Version{ID: doc + "-v", DocumentID: doc}, nil
					}))
				}
				got, e := p.ExcludedDocumentIDs(ctx, req)
				if e != nil {
					t.Fatal("one unavailable pin must not stop independent candidate", e)
				}
				if test == "live" {
					if !seenPeer || len(got) != 0 {
						t.Fatalf("valid cross-library supplement rejected: %v, peer checked %v", got, seenPeer)
					}
				} else if !slices.Equal(got, []string{"child"}) {
					t.Fatalf("expected to withhold only dependent child: %v", got)
				}
			})
		}
	}
}
