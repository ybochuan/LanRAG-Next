package management

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
)

func TestWorkbenchUnlinkedMentions(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "native.db")
	native, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	s.WithNativeSQLite(path, nil)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := native.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE knowledges(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,title TEXT,type TEXT,
		custom_metadata TEXT,metadata TEXT,channel TEXT,file_hash TEXT,parse_status TEXT,enable_status TEXT,deleted_at TEXT);
		CREATE TABLE chunks(id TEXT PRIMARY KEY,tenant_id INTEGER,knowledge_base_id TEXT,knowledge_id TEXT,chunk_type TEXT,
		chunk_index INTEGER,content_revision INTEGER,content TEXT,index_status TEXT,is_enabled INTEGER,deleted_at TEXT,source_locators TEXT)`)
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339)
	digest := func(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }
	add := func(id, title, metadata, body, state string) {
		t.Helper()
		var fileHash, locators string
		if id == "a" {
			fileHash = "fixture-file-hash"
			locators = `[{"type":"text","start":0,"source_hash":"fixture-file-hash"}]`
		}
		exec(`INSERT INTO knowledges VALUES(?,7,'kb',?,'file',?,'{}','',?,'completed','enabled',NULL)`, id, title, metadata, fileHash)
		if _, err := lifecycle.NewStore(s.db).Append(ctx, lifecycle.Event{
			EventID: "event-" + id, TenantID: 7, KnowledgeBaseID: "kb", DocumentID: id,
			ToState: lifecycle.State(state), Reason: "fixture", OccurredAt: now,
		}); err != nil {
			t.Fatal(err)
		}
		if body == "" {
			return
		}
		node, family, chunk := "v-"+id, "f-"+id, "chunk-"+id
		exec(`INSERT INTO chunks VALUES(?,7,'kb',?,'text',0,0,?,'ready',1,NULL,?)`, chunk, id, body, locators)
		if err := s.db.Write(ctx, func(tx *sql.Tx) error {
			if _, err := tx.Exec(`INSERT INTO ext_lineage_node VALUES(?,'7','kb','document_version',?,?)`, node, id, stamp); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_document_version_family VALUES(?,'7','kb',?,'',?,?,1,?,?)`, family, id, node, node, stamp, stamp); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO ext_document_version VALUES(?,'7','kb',?,?,?,1,?,'','fixture',?)`, node, family, id, digest(body), "event-"+id, stamp); err != nil {
				return err
			}
			snapshot, _ := json.Marshal(map[string]any{
				"header_fields": map[string]string{"enable_status": digest(`"enabled"`), "file_hash": digest(`"` + fileHash + `"`)},
				"chunks": []map[string]any{
					{"id": chunk, "content_hash": digest(body), "content_revision": 0, "chunk_index": 0},
				},
			})
			_, err := tx.Exec(`INSERT INTO ext_source_snapshot_evidence VALUES('7','kb',?,?,?)`, node, snapshot, digest(string(snapshot)))
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	const number = "安规〔2026〕17号"
	add("target", "通用规则", `{"文号":"安规〔2026〕17号"}`, "关于流程的规定。", "active")
	add("title-target", "档案保管办法", "{}", "本办法适用于档案保管。", "active")
	add("duplicate", "重名办法", "{}", "这是甲版本。", "active")
	add("duplicate-again", "重名办法", "{}", "这是另一份同名文件。", "active")
	add("a", "通知 A", "{}", "首段说明。依照安规〔2026〕17号办理。下段说明。", "active")
	add("b", "通知 B", "{}", "遵守《安规〔2026〕17号》，并参照《档案保管办法》。", "active")
	add("confirmed", "已关联", "{}", "执行安规〔2026〕17号。", "active")
	add("reverse", "仅有反向关系", "{}", "引用安规〔2026〕17号。", "active")
	add("similar", "只有词项", "{}", "安规另列；2026 年第 17 号。另参照《重名办法》。", "active")
	add("title-only", "仅引用有文号目标的标题", "{}", "执行《通用规则》。", "active")
	add("longer-title", "更长标题", "{}", "执行《地方档案保管办法》。", "active")
	add("stale", "失效旧件", "{}", "引用安规〔2026〕17号。", "active")
	add("unreadable", "不可读", "{}", "引用安规〔2026〕17号。", "active")
	add("unverified", "无正文证据", "{}", "", "active")
	add("changed", "正文变动未核验", "{}", "发布时的内容。", "active")
	exec(`UPDATE chunks SET content='引用安规〔2026〕17号。' WHERE knowledge_id='changed'`)
	exec(`UPDATE knowledges SET deleted_at=? WHERE id='unreadable'`, stamp)
	if _, err := lifecycle.NewStore(s.db).Append(ctx, lifecycle.Event{
		EventID: "retire-stale", TenantID: 7, KnowledgeBaseID: "kb", DocumentID: "stale",
		FromState: lifecycle.Active, ToState: lifecycle.Stale, Reason: "fixture", OccurredAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ext_document_relations
			(tenant_id,knowledge_base_id,relation_id,document_id,target_knowledge_base_id,target_document_id,source_version_id,target_version_id,edge_type,status,confidence,revision)
			VALUES('7','kb','confirmed-link','confirmed','kb','target','v-confirmed','v-target','cites','active',1,1),
			      ('7','kb','reverse-link','target','kb','reverse','v-target','v-reverse','cites','active',1,1),
			      ('7','kb','pending-link','a','kb','target','v-a','v-target','related_to','candidate',0.8,1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	type item struct {
		DocumentID string `json:"document_id"`
		Excerpt    string `json:"-"`
		Match      string `json:"match"`
		ChunkID    string `json:"chunk_id"`
		Hash       string `json:"content_hash"`
		Protected  string `json:"evidence"`
	}
	check := func(target string, page int, coverage string, total *int, want *item) {
		t.Helper()
		body, _ := json.Marshal(Request{
			Action: "business_related", TenantID: 7, KnowledgeBaseID: "kb", State: "workbench-unlinked-mentions",
			DocumentID: target, Page: page, PageSize: 1,
		})
		w := call(s, string(body), s.key)
		var result struct {
			Data struct {
				Coverage string `json:"coverage"`
				Total    *int   `json:"total"`
				Items    []item `json:"items"`
			} `json:"data"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("target %s page %d HTTP %d: %s", target, page, w.Code, w.Body.String())
		}
		got := result.Data
		for i := range got.Items {
			it := &got.Items[i]
			payload, ok := strings.CutPrefix(it.Protected, "data:application/json;base64,")
			decoded, decodeErr := base64.StdEncoding.DecodeString(payload)
			var evidence struct {
				Excerpt  string          `json:"excerpt"`
				Title    string          `json:"title"`
				Locators json.RawMessage `json:"source_locators"`
			}
			if !ok || decodeErr != nil || json.Unmarshal(decoded, &evidence) != nil ||
				strings.Contains(w.Body.String(), evidence.Excerpt) || strings.Contains(w.Body.String(), evidence.Title) {
				t.Fatalf("document text must use the existing Core log redaction format")
			}
			if it.DocumentID == "a" && !strings.Contains(string(evidence.Locators), `"source_hash":"fixture-file-hash"`) {
				t.Fatal("verified source locator missing from protected evidence")
			}
			it.Excerpt, it.Protected = evidence.Excerpt, ""
		}
		if got.Coverage != coverage || (got.Total == nil) != (total == nil) || total != nil && *got.Total != *total ||
			want == nil && len(got.Items) != 0 || want != nil && (len(got.Items) != 1 || got.Items[0] != *want) {
			t.Fatalf("target %s page %d: %s", target, page, w.Body.String())
		}
	}
	three, one := 3, 1
	check("target", 1, "available_only", &three, &item{"a", "依照" + number + "办理。", "document_number", "chunk-a", digest("首段说明。依照" + number + "办理。下段说明。"), ""})
	check("target", 2, "available_only", &three, &item{"b", "遵守《" + number + "》，并参照《档案保管办法》。", "document_number", "chunk-b", digest("遵守《" + number + "》，并参照《档案保管办法》。"), ""})
	check("target", 3, "available_only", &three, &item{"reverse", "引用" + number + "。", "document_number", "chunk-reverse", digest("引用" + number + "。"), ""})
	check("target", 4, "available_only", &three, nil)
	check("title-target", 1, "available_only", &one, &item{"b", "遵守《" + number + "》，并参照《档案保管办法》。", "title", "chunk-b", digest("遵守《" + number + "》，并参照《档案保管办法》。"), ""})
	check("duplicate", 1, "ambiguous_title", nil, nil)
	exec(`UPDATE knowledges SET enable_status='disabled' WHERE id IN ('changed','unverified')`)
	check("target", 4, "complete", &three, nil)
	add("oversize", "超预算夹具", "{}", strings.Repeat("x", 8<<20+1), "active")
	check("target", 1, "incomplete", nil, nil)
}
