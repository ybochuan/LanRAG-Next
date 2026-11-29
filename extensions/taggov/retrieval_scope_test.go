package taggov_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
)

func TestRetrievalTagScopeThroughBridge(t *testing.T) {
	for _, shared := range []bool{false, true} {
		mode := "dual"
		if shared {
			mode = "shared"
		}
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "weknora.db")
			core, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = core.Exec(`
				PRAGMA journal_mode=WAL;
				CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
				INSERT INTO schema_migrations VALUES(51);
				CREATE TABLE knowledge_bases(id TEXT PRIMARY KEY);
				CREATE TABLE chunks(id TEXT PRIMARY KEY);
				CREATE TABLE knowledge_tags(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,name TEXT,deleted_at TEXT);
				CREATE TABLE knowledges(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,deleted_at TEXT,
					enable_status TEXT DEFAULT 'enabled',parse_status TEXT DEFAULT 'completed');
				CREATE TABLE knowledge_tag_relations(knowledge_id TEXT,tag_id TEXT);
				INSERT INTO knowledge_tags VALUES
					('manual-a',7,'kb','staff',NULL),('manual-b',7,'kb','finance',NULL),
					('unverified',7,'kb','gov:state:active',NULL),('foreign',8,'kb','secret',NULL),
					('other-kb',7,'private','private',NULL),('stale',7,'kb','gov:state:stale',NULL);
				INSERT INTO knowledges(id,tenant_id,knowledge_base_id,deleted_at) VALUES
					('a',7,'kb',NULL),('b',7,'kb',NULL),('fact',7,'kb',NULL),
					('old',7,'kb',NULL),('out-of-scope',7,'kb',NULL),('excluded-kb',7,'private',NULL),
					('excluded-tenant',8,'kb',NULL),('deleted',7,'kb','date'),('disabled',7,'kb',NULL);
				UPDATE knowledges SET enable_status='disabled' WHERE id='disabled';
				INSERT INTO knowledge_tag_relations VALUES
					('a','manual-a'),('b','manual-b'),('old','retired-id'),('out-of-scope','manual-a'),
					('excluded-kb','manual-a'),('excluded-tenant','manual-a'),('deleted','manual-a'),('disabled','manual-a');`)
			closeErr := core.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("prepare Core database: %v %v", err, closeErr)
			}
			var db *store.DB
			if shared {
				db, err = store.OpenSharedDurable(ctx, path)
			} else {
				db, err = store.OpenDurable(ctx, filepath.Join(t.TempDir(), "agentrag_ext.db"))
			}
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			for id, state := range map[string]lifecycle.State{"fact": lifecycle.Active, "old": lifecycle.Stale} {
				if _, err := lifecycle.NewStore(db).Append(ctx, lifecycle.Event{
					EventID: "event-" + id, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: id,
					ToState: state, OccurredAt: time.Now().UTC(), Reason: "tag scope fixture",
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec(`INSERT INTO ext_kb_tag_mapping VALUES
					('7','kb','gov:state:active','retired-id',1),('7','kb','gov:state:stale','stale',1),
					('7','kb','gov:family:business','family-id',1),('7','kb','gov:relation:amends','relation-id',1);
					INSERT INTO ext_lineage_node VALUES('v-a','7','kb','document_version','a','now'),
						('v-b','7','kb','document_version','b','now');
					INSERT INTO ext_document_version_family VALUES('f-a','7','kb','a','','v-a','v-a',1,'now','now');
					INSERT INTO ext_business_document_families VALUES('7','kb','business','Business',1,'now','now');
					INSERT INTO ext_business_document_family_members VALUES('7','kb','a','business');
					INSERT INTO ext_document_relations(tenant_id,knowledge_base_id,relation_id,document_id,
						target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,status,confidence,revision)
						VALUES('7','kb','rel-1','a','kb','b','v-a','v-b','amends','active',1,1);`)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			key := strings.Repeat("k", 32)
			scopeHandler, err := bridge.NewTagScopeHandler(7, []string{"kb"}, key, taggov.RetrievalScope{DB: db, NativePath: path})
			if err != nil {
				t.Fatal(err)
			}
			policy, err := retrieval.NewPolicy(db, 7, []string{"kb"})
			if err != nil {
				t.Fatal(err)
			}
			gate, err := bridge.NewRetrieveHandler(7, []string{"kb"}, policy)
			if err != nil {
				t.Fatal(err)
			}
			handler := bridge.NewServerWithServices(bridge.Services{ResolveTagScope: scopeHandler, BeforeRetrieve: gate}).Handler
			call := func(route, bearer, version, kb string, tenant uint64, docs, tags []string) (int, contract.BeforeRetrieveResponse) {
				t.Helper()
				body, err := json.Marshal(contract.Context{RequestID: "trace", SessionID: "session", Mode: "rag", TenantID: tenant,
					KnowledgeBaseIDs: []string{kb}, KnowledgeIDs: docs, TagScopes: map[string][]string{kb: tags},
					Metadata: map[string]json.RawMessage{}})
				if err != nil {
					t.Fatal(err)
				}
				r := httptest.NewRequest(http.MethodPost, "/bridge/"+route, bytes.NewReader(body))
				r.Header.Set("X-AgentRAG-Bridge-Version", version)
				r.Header.Set("Authorization", "Bearer "+bearer)
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				var result contract.BeforeRetrieveResponse
				if w.Code == http.StatusOK {
					if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
						t.Fatal(err)
					}
				}
				return w.Code, result
			}
			docs := []string{"a", "b", "fact", "old", "excluded-kb", "excluded-tenant", "deleted", "disabled"}
			for _, tc := range []struct {
				name string
				tags []string
				want []string
				code int
			}{
				{"manual single", []string{"manual-a"}, []string{"a"}, 200},
				{"manual OR", []string{"manual-a", "manual-b"}, []string{"a", "b"}, 200},
				{"historical ID uses fact", []string{"retired-id"}, []string{"fact"}, 200},
				{"combined OR", []string{"manual-a", "retired-id"}, []string{"a", "fact"}, 200},
				{"business family", []string{"family-id"}, []string{"a"}, 200},
				{"relation endpoints", []string{"relation-id"}, []string{"a", "b"}, 200},
				{"unmapped governance", []string{"unverified"}, nil, 403},
				{"unknown mixed with valid", []string{"manual-a", "unknown"}, nil, 403},
				{"cross tenant", []string{"foreign"}, nil, 403},
				{"cross KB", []string{"other-kb"}, nil, 403},
			} {
				t.Run(tc.name, func(t *testing.T) {
					status, decision := call("resolve-tag-scope", key, "1", "kb", 7, docs, tc.tags)
					if status != tc.code || !reflect.DeepEqual(decision.KnowledgeIDs, tc.want) {
						t.Fatalf("status %d, allowed %v, want %d %v", status, decision.KnowledgeIDs, tc.code, tc.want)
					}
				})
			}
			status, empty := call("resolve-tag-scope", key, "1", "kb", 7, []string{}, []string{"manual-a"})
			if status != 200 || !empty.DenyAll || len(empty.KnowledgeIDs) != 0 {
				t.Fatalf("empty candidate scope returned %d %+v", status, empty)
			}
			if status, _ := call("resolve-tag-scope", "", "1", "kb", 7, docs, []string{"manual-a"}); status != 401 {
				t.Fatalf("unauthenticated lookup returned %d", status)
			}
			status, selection := call("resolve-tag-scope", key, "1", "kb", 7, docs, []string{"stale"})
			if status != 200 || !reflect.DeepEqual(selection.KnowledgeIDs, []string{"old"}) {
				t.Fatalf("unexpected stale selection: %d %+v", status, selection)
			}
			status, permit := call("before-retrieve", "", "1", "kb", 7, selection.KnowledgeIDs, []string{"stale"})
			if status != 200 || !permit.DenyAll || len(permit.KnowledgeIDs) != 0 {
				t.Fatalf("M2 permitted stale selection: %d %+v", status, permit)
			}
		})
	}
}
