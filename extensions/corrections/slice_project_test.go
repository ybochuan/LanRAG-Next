package corrections_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/corrections"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func projectSliceDB(t *testing.T, extras int) (*store.DB, time.Time) {
	t.Helper()
	ctx := t.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Now().UTC()
	if _, err = lifecycle.NewStore(db).Append(ctx, lifecycle.Event{EventID: "event", TenantID: 7, KnowledgeBaseID: "kb", DocumentID: "doc", ToState: lifecycle.Active, Reason: "fixture", OccurredAt: now}); err != nil {
		t.Fatal(err)
	}
	h := strings.Repeat("c", 64)
	if err = db.Write(ctx, func(tx *sql.Tx) error {
		for _, stmt := range []string{
			"INSERT INTO ext_lineage_node VALUES('v1','7','kb','document_version','doc','now')",
			"INSERT INTO ext_document_version_family VALUES('family','7','kb','doc','','v1','v1',1,'now','now')",
			"INSERT INTO ext_document_version VALUES('v1','7','kb','family','doc','" + h + "',1,'event','','fixture','now')",
			`INSERT INTO ext_source_snapshot_evidence VALUES('7','kb','v1','{"chunks":[{"id":"x","chunk_index":0,"content_hash":"` + h + `"},{"id":"y","chunk_index":1,"content_hash":"` + h + `"}]}','` + h + `')`,
		} {
			if _, e := tx.Exec(stmt); e != nil {
				return e
			}
		}
		type fixtureRow struct {
			id, chunk, project, applies string
			idx                         int
		}
		rows := []fixtureRow{
			{"general", "x", "", "invoices reimbursement", 0}, {"special", "x", "Apollo", "reimbursement", 0}, {"other", "y", "Apollo", "deadline", 1},
		}
		for i := 0; i < extras; i++ {
			rows = append(rows, fixtureRow{fmt.Sprintf("extra-%03d", i), "x", "", "invoices", 0})
		}
		for _, row := range rows {
			for _, q := range []struct {
				s string
				a []any
			}{
				{`INSERT INTO ext_qa_feedback(tenant_id,knowledge_base_id,feedback_id,submitted_at,rating,reason,text,submitted_context,citation_chunks,feedback_anchor,status,revision) VALUES('7','kb',?,'now','correction','','','{}','[]',json_object('applies_project',?),'approved',2)`, []any{row.id, row.project}},
				{`INSERT INTO ext_feedback_events VALUES('7','kb',?,'manual','review','',0,'now')`, []any{row.id}},
				{`INSERT INTO ext_feedback_staging VALUES('7','kb',?,'review','fixture','medium','active',3,'now')`, []any{row.id}},
				{`INSERT INTO ext_feedback_guidances VALUES('7','kb',?,?,'feedback','review','fixture',0.75,'active',1,'now')`, []any{row.id, row.id}},
				{`INSERT INTO ext_feedback_corrections VALUES('7','kb',?,'doc','v1',?,?,?,'approved fixture',?,'2020-01-01T00:00:00Z','2020-01-02T00:00:00Z',NULL)`, []any{row.id, row.chunk, row.idx, h, row.applies}},
			} {
				if _, e := tx.Exec(q.s, q.a...); e != nil {
					return e
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return db, now
}
func TestSliceProjectRequiredNotHiddenByGeneralCorrection(t *testing.T) {
	ctx := t.Context()
	db, now := projectSliceDB(t, 0)

	for _, tc := range []struct {
		name, query, question string
		project               bool
		n                     int
	}{
		{"separate-clause", "invoices deadline", "invoices deadline", true, 0},
		{"same-clause", "reimbursement", "reimbursement", true, 0},
		{"nonmatching-project-clause", "invoices", "invoices", false, 1},
		{"no-relevant-corrections", "weather", "weather", false, 0},
		{"project-in-rewritten-query-only", "Apollo reimbursement", "reimbursement", true, 0},
		{"other-explicit", "reimbursement", "Project: Beryl\nreimbursement", false, 1},
		{"other-chinese", "reimbursement", "项目：南桥项目，reimbursement", false, 1},
		{"unknown-project", "reimbursement", "Project: unknown\nreimbursement", true, 0},
		{"known-project", "reimbursement deadline", "Apollo reimbursement deadline", false, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pins := []corrections.SlicePin{{DocumentID: "doc", VersionID: "v1", ChunkID: "x"}, {DocumentID: "doc", VersionID: "v1", ChunkID: "y"}}
			if e := db.View(ctx, func(tx *sql.Tx) error {
				got, need, e := corrections.SliceEvidenceTx(ctx, tx, corrections.Scope{TenantID: 7, KnowledgeBaseID: "kb"}, now, pins, tc.query, tc.question)
				if e == nil && (need != tc.project || len(got) != tc.n) {
					t.Errorf("needs project=%t, public corrections=%d; want %t,%d", need, len(got), tc.project, tc.n)
				}
				return e
			}); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestVersionedCorrectionDiscoveryReadsOnlyPinsAndIndicatesPartial(t *testing.T) {
	for _, tc := range []struct {
		name, mode, query string
		ids               []string
		extras, n         int
		partial, project  bool
		code              int
	}{
		{"explicit missing project", "documents", "reimbursement", []string{"doc"}, 0, 1, false, true, 200},
		{"different explicit project", "whole", "Project: Beryl\ndeadline", nil, 0, 0, false, false, 200},
		{"whole unfiltered", "whole", "Apollo deadline", nil, 0, 1, false, false, 200},
		{"restricted unrelated doc", "documents", "deadline", []string{"other"}, 0, 0, false, false, 200},
		{"empty explicit list", "documents", "deadline", nil, 0, 0, false, false, 200},
		{"whole with supplied ids is ambiguous", "whole", "deadline", []string{"doc"}, 0, 0, false, false, 400},
		{"budget scan truncated", "whole", "invoices", nil, 67, 1, true, false, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, now := projectSliceDB(t, tc.extras)
			key := strings.Repeat("s", 32)
			h := &bridge.CorrectionSourcesHandler{Key: key, TenantID: 7, KnowledgeBaseIDs: []string{"kb"}, Corrections: corrections.New(db, func() time.Time { return now })}
			b, _ := json.Marshal(map[string]any{"tenant_id": 7, "knowledge_base_id": "kb", "knowledge_ids": tc.ids, "lookup_version": 2, "scope_mode": tc.mode, "query": tc.query, "question": tc.query})
			req := httptest.NewRequest(http.MethodPost, "/bridge/correction-sources", strings.NewReader(string(b)))
			req.Header.Set("Authorization", "Bearer "+key)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("got %d want %d", rec.Code, tc.code)
			}
			if tc.code != 200 {
				return
			}
			var envelope struct {
				LookupVersion int
				TenantID      uint64
				KBID          string
				Partial       bool
				Pins          []struct {
					DocumentID, VersionID, ChunkID, ContentHash string
					ProjectRequired                             bool
				}
			}
			var raw map[string]json.RawMessage
			if e := json.Unmarshal(rec.Body.Bytes(), &raw); e != nil {
				t.Fatal(e)
			}
			if len(raw) != 5 || json.Unmarshal(raw["lookup_version"], &envelope.LookupVersion) != nil || envelope.LookupVersion != 2 || json.Unmarshal(raw["tenant_id"], &envelope.TenantID) != nil || envelope.TenantID != 7 || json.Unmarshal(raw["knowledge_base_id"], &envelope.KBID) != nil || envelope.KBID != "kb" || json.Unmarshal(raw["partial"], &envelope.Partial) != nil || envelope.Partial != tc.partial {
				t.Fatalf("unexpected v2 envelope: %s", rec.Body.String())
			}
			var pins []map[string]any
			if json.Unmarshal(raw["pins"], &pins) != nil || pins == nil || len(pins) != tc.n {
				t.Fatalf("unexpected pins %s", raw["pins"])
			}
			for _, p := range pins {
				if len(p) != 5 || p["document_id"] != "doc" || p["version_id"] != "v1" || p["content_hash"] != strings.Repeat("c", 64) || p["project_required"] != tc.project || p["chunk_id"] == nil {
					t.Fatalf("unexpected pin %#v", p)
				}
			}
		})
	}
}
