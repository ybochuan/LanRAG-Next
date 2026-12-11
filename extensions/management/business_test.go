package management

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
)

func TestBusinessManagementUsesExistingAuthorityAndReceipts(t *testing.T) {
	s := fixture(t)
	key := s.key
	body := `{"action":"business_guidance_seed","tenant_id":7,"knowledge_base_id":"kb","actor_id":"7:owner","operation_id":"seed","business":{"payload":{"text":"Check effective date","topic":"date"}}}`
	if w := call(s, body, key); w.Code != 403 {
		t.Fatalf("readonly business mutation=%d %s", w.Code, w.Body.String())
	}
	var request map[string]any
	if e := json.Unmarshal([]byte(body), &request); e != nil {
		t.Fatal(e)
	}
	request["can_write"] = true
	encoded, _ := json.Marshal(request)
	w := call(s, string(encoded), key)
	if w.Code != 200 {
		t.Fatalf("business not wired: %d %s", w.Code, w.Body.String())
	}
	again := call(s, string(encoded), key)
	if again.Code != 200 || again.Body.String() != w.Body.String() {
		t.Fatal("unstable receipt")
	}
	request["tenant_id"] = 8
	encoded, _ = json.Marshal(request)
	if call(s, string(encoded), key).Code != 403 {
		t.Fatal("foreign tenant accepted")
	}
	if call(s, `{"action":"business_guidance_list","tenant_id":7,"knowledge_base_id":"kb","business":{}}`, "bad").Code != 401 {
		t.Fatal("credential bypass")
	}
}

func TestRelationManagementListIsScopedAndReadonly(t *testing.T) {
	s := fixture(t)
	w := call(s, `{"action":"business_relation_list","tenant_id":7,"knowledge_base_id":"kb","can_write":false}`, s.key)
	if w.Code != 200 {
		t.Fatalf("readonly relation list: %d %s", w.Code, w.Body.String())
	}
	if w = call(s, `{"action":"business_relation_list","tenant_id":8,"knowledge_base_id":"kb"}`, s.key); w.Code != 403 {
		t.Fatal("foreign scope read", w.Code)
	}
}

func TestWorkbenchRevisionImpactListsReadableFixedReferencesAfterPublication(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	nativePath := filepath.Join(t.TempDir(), "native.db")
	native, err := sql.Open("sqlite", nativePath)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	s.WithNativeSQLite(nativePath, nil)
	if _, err := native.Exec(`CREATE TABLE knowledges(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,title TEXT,type TEXT,metadata TEXT,deleted_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	stamp, hash := now.Format(time.RFC3339), strings.Repeat("a", 64)
	docs := []string{"a", "b-old", "b-new", "c", "unreadable", "unrelated", "draft"}
	for _, doc := range docs {
		metadata := `{"status":"publish"}`
		if doc == "draft" {
			metadata = `{"status":"draft"}`
		}
		if _, err := native.Exec(`INSERT INTO knowledges VALUES(?,7,'kb',?,'manual',?,NULL)`, doc, "Title "+doc, metadata); err != nil {
			t.Fatal(err)
		}
		if _, err := lifecycle.NewStore(s.db).Append(ctx, lifecycle.Event{
			EventID: "event-" + doc, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: doc,
			ToState: lifecycle.Active, Reason: "fixture", OccurredAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := native.Exec(`UPDATE knowledges SET deleted_at=? WHERE id='unreadable'`, stamp); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Write(ctx, func(tx *sql.Tx) error {
		for _, doc := range docs {
			node, family := "v-"+doc, "f-"+doc
			if _, err := tx.Exec(`INSERT INTO ext_lineage_node VALUES(?,'7','kb','document_version',?,?)`, node, doc, stamp); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_document_version_family VALUES(?,'7','kb',?,'',?,?,1,?,?)`, family, doc, node, node, stamp, stamp); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_document_version VALUES(?,'7','kb',?,?,?,1,?,'','fixture',?)`, node, family, doc, hash, "event-"+doc, stamp); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO ext_lineage_node VALUES('v-other','7','other','document_version','other',?)`, stamp); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO ext_document_relations
			(tenant_id,knowledge_base_id,relation_id,document_id,target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,status,confidence,revision)
			VALUES('7','kb','01-unreadable','unreadable','kb','b-old','v-unreadable','v-b-old','related_to','active',0.8,2),
			      ('7','kb','02-revoked','a','kb','b-old','v-a','v-b-old','related_to','revoked',0.8,3),
			      ('7','kb','03-candidate','a','kb','b-old','v-a','v-b-old','related_to','candidate',0.8,1),
			      ('7','kb','04-unrelated','unrelated','kb','b-new','v-unrelated','v-b-new','related_to','active',0.8,2),
			      ('7','other','05-cross-kb','other','kb','b-old','v-other','v-b-old','related_to','active',0.8,2),
			      ('7','kb','06-reverse','b-old','kb','c','v-b-old','v-c','related_to','active',0.8,2),
			      ('7','kb','07-draft','draft','kb','b-old','v-draft','v-b-old','related_to','active',0.8,2),
			      ('7','kb','08-wrong-pin','a','kb','b-old','v-a','v-b-new','related_to','active',0.8,2),
			      ('7','kb','a-ref','a','kb','b-old','v-a','v-b-old','related_to','active',0.8,2),
			      ('7','kb','c-ref','c','kb','b-old','v-c','v-b-old','cites','active',1,1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	type impact struct {
		RelationID           string `json:"relation_id"`
		DocumentID           string `json:"document_id"`
		DocumentTitle        string `json:"document_title"`
		Direction            string `json:"direction"`
		BasisDocument        string `json:"basis_document_id"`
		BasisVersion         string `json:"basis_version_id"`
		NewDocument          string `json:"replacement_document_id"`
		NewVersion           string `json:"replacement_version_id"`
		Reason               string `json:"review_reason"`
		AttachmentRevisionID string `json:"attachment_revision_id,omitempty"`
	}
	check := func(page, total int, want ...impact) {
		t.Helper()
		body, err := json.Marshal(Request{Action: "business_relation_list", TenantID: 7, KnowledgeBaseID: "kb",
			State: "workbench-revision-impact", Page: page, PageSize: 1, ReadableKnowledgeBaseIDs: []string{"other"}})
		if err != nil {
			t.Fatal(err)
		}
		w := call(s, string(body), s.key)
		var result struct {
			Data struct {
				Items []impact `json:"items"`
				Total int      `json:"total"`
			} `json:"data"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("impact page %d HTTP %d: %s", page, w.Code, w.Body.String())
		}
		if result.Data.Total != total || (len(want) != 0 && !reflect.DeepEqual(result.Data.Items, want)) || len(result.Data.Items) != len(want) {
			t.Fatalf("impact page %d: got %+v, want total %d and %+v", page, result.Data, total, want)
		}
	}
	write := func(query string, args ...any) {
		t.Helper()
		if err := s.db.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(query, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	check(1, 0)
	write(`INSERT INTO ext_revision_proposals
		(tenant_id,knowledge_base_id,proposal_id,source_document_id,source_version_id,family_id,trigger_guidance_ids,proposed_patch,target_content_hash,status,revision,publication_key,target_document_id,created_at)
		VALUES('7','kb','proposal','b-old','v-b-old','f-b-old','[]','patch',?,'publishing',4,'pub-key','b-new',?)`, hash, stamp)
	check(1, 0)
	write(`UPDATE ext_revision_proposals SET status='published',published_at=? WHERE proposal_id='proposal'`, stamp)
	check(1, 0)
	write(`INSERT INTO ext_lineage_edge VALUES('edge','7','kb','v-b-new','v-b-old','supersedes','governance_critical',?)`, stamp)
	a := impact{"a-ref", "a", "Title a", "outgoing", "b-old", "v-b-old", "b-new", "v-b-new", "basis_version_changed", ""}
	c := impact{"c-ref", "c", "Title c", "outgoing", "b-old", "v-b-old", "b-new", "v-b-new", "basis_version_changed", ""}
	check(1, 2, a)
	check(2, 2, c)
	check(3, 2)
	w := call(s, `{"action":"business_related","tenant_id":7,"knowledge_base_id":"kb","state":"workbench-relations","document_id":"a","business":{"id":"a-ref"}}`, s.key)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"target_version_id":"v-b-old"`) || !strings.Contains(w.Body.String(), `"revision":2`) {
		t.Fatalf("original pinned record: HTTP %d %s", w.Code, w.Body.String())
	}
	for _, doc := range []string{"b-old", "b-new"} {
		if _, err := native.Exec(`UPDATE knowledges SET deleted_at=? WHERE id=?`, stamp, doc); err != nil {
			t.Fatal(err)
		}
		check(1, 0)
		if _, err := native.Exec(`UPDATE knowledges SET deleted_at=NULL WHERE id=?`, doc); err != nil {
			t.Fatal(err)
		}
	}
	// Binary proposals link to the compare view only with the exact published target pin.
	write(`UPDATE ext_revision_proposals SET proposed_patch='',target_content_hash='v-b-new' WHERE proposal_id='proposal'`)
	a.AttachmentRevisionID, c.AttachmentRevisionID = "proposal", "proposal"
	check(1, 2, a)
	check(2, 2, c)
	w = call(s, `{"action":"business_revision_list","tenant_id":7,"knowledge_base_id":"kb","state":"workbench-revision-attachments","business":{"id":"proposal"}}`, s.key)
	if w.Code != 403 {
		t.Fatalf("read-only comparison accepted: %d", w.Code)
	}
	write(`UPDATE ext_document_relations SET status='revoked' WHERE relation_id='a-ref'`)
	check(1, 1, c)
}

func TestWorkbenchSupplementRelationListAndDetail(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for _, doc := range []string{"child", "parent"} {
		if _, err := lifecycle.NewStore(s.db).Append(ctx, lifecycle.Event{
			EventID: "event-" + doc, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: doc,
			ToState: lifecycle.Active, Reason: "fixture", OccurredAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.db.Write(ctx, func(tx *sql.Tx) error {
		stamp, hash := now.Format(time.RFC3339), strings.Repeat("a", 64)
		for _, doc := range []string{"child", "parent"} {
			node, family := "version-"+doc, "family-"+doc
			if _, err := tx.Exec(`INSERT INTO ext_lineage_node VALUES(?,'7','kb','document_version',?,?)`, node, doc, stamp); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_document_version_family VALUES(?,'7','kb',?,'',?,?,1,?,?)`, family, doc, node, node, stamp, stamp); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_document_version VALUES(?,'7','kb',?,?,?,1,?,'','fixture',?)`, node, family, doc, hash, "event-"+doc, stamp); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO ext_lineage_edge VALUES('edge','7','kb','version-child','version-parent','supplements','governance_critical',?)`, stamp); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO ext_supplement_declarations VALUES('declaration','7','kb','child',1,'version-child','event-child','actor','declare',?,'active',?)`, hash, stamp); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO ext_supplement_parents VALUES('declaration','7','kb','child','parent','version-parent','event-parent');
			INSERT INTO ext_supplement_current VALUES('7','kb','child',1,'declaration');
			INSERT INTO ext_supplement_edge_facts VALUES('declaration','7','kb','child','parent','edge');`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	for _, query := range []struct {
		name, action, state, document, id string
		want                              int
	}{
		{name: "legacy list", action: "relation_list"},
		{name: "workbench list", action: "relation_list", state: "workbench-relations", want: 1},
		{name: "type and status", action: "relation_list", state: "workbench-relations:supplements:supplement_declared", want: 1},
		{name: "global detail", action: "relation_list", state: "workbench-relations", id: "supplement:edge", want: 1},
		{name: "incoming endpoint", action: "related", state: "workbench-relations:supplements:", document: "parent", want: 1},
		{name: "scoped detail", action: "related", state: "workbench-relations", document: "parent", id: "supplement:edge", want: 1},
		{name: "unrelated document", action: "related", state: "workbench-relations", document: "other", id: "supplement:edge"},
	} {
		t.Run(query.name, func(t *testing.T) {
			body, err := json.Marshal(Request{
				Action: "business_" + query.action, TenantID: 7, KnowledgeBaseID: "kb",
				State: query.state, DocumentID: query.document, Business: json.RawMessage(`{"id":"` + query.id + `"}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			w := call(s, string(body), s.key)
			var result struct {
				Data []struct {
					ID       string `json:"id"`
					EdgeType string `json:"edge_type"`
					Status   string `json:"status"`
				} `json:"data"`
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Data) != query.want {
				t.Fatalf("want %d records, got HTTP %d %s", query.want, w.Code, w.Body.String())
			}
			if query.want == 1 {
				row := result.Data[0]
				if row.ID != "supplement:edge" || row.EdgeType != "supplements" || row.Status != "supplement_declared" {
					t.Fatalf("unexpected relation: %+v", row)
				}
			}
		})
	}
}
