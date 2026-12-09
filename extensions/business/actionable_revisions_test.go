package business

import (
	"database/sql"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestWorkbenchRevisionPageFiltersBeforePaginationAndKeepsHistory(t *testing.T) {
	s, db, now := fixture(t)
	c := cmd("revision_list", "")
	seedVersions(t, db, c.Scope)
	if err := db.Write(t.Context(), func(tx *sql.Tx) error {
		for i := 0; i < 23; i++ {
			insertLegacyPublication(t, tx, c.Scope, fmt.Sprintf("a-%02d", i), "family-source", "source", "target", "published", false)
		}
		for id, status := range map[string]string{"y-review": "pending_review", "y-approved": "approved", "y-indexed": "indexed", "y-retry": "publish_failed", "y-resume": "publishing", "old": "superseded", "rejected": "rejected", "busy": "publishing", "invalid-lease": "publish_failed"} {
			insertLegacyPublication(t, tx, c.Scope, id, "family-source", "source", "target", status, false)
		}
		for id, lease := range map[string]string{"busy": now.Add(time.Minute).Format(time.RFC3339Nano), "y-resume": now.Add(-time.Minute).Format(time.RFC3339Nano), "invalid-lease": "broken"} {
			if _, err := tx.Exec("UPDATE ext_revision_proposals SET publish_lease_until=? WHERE proposal_id=?", lease, id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	history, err := s.List(t.Context(), c)
	if err != nil || len(history) != 20 || history[0]["id"] != "a-00" {
		t.Fatal(history, err)
	}
	c.ListStatus = "workbench-actionable"
	c.PageSize = 2
	got := map[string]string{}
	var ids []string
	for page := 1; page <= 4; page++ {
		c.Page = page
		rows, err := s.List(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			id := row["id"].(string)
			reason, _ := row["workbench_reason"].(string)
			got[id] = reason
			ids = append(ids, id)
		}
	}
	want := map[string]string{"y-review": "revision_review", "y-approved": "revision_publish", "y-indexed": "revision_resume", "y-retry": "revision_resume", "y-resume": "revision_resume"}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(ids, []string{"y-approved", "y-indexed", "y-resume", "y-retry", "y-review"}) {
		t.Fatalf("tasks %v %v", ids, got)
	}
	c.ListStatus = ""
	c.Page = 1
	c.ID = "a-00"
	detail, err := s.List(t.Context(), c)
	if err != nil || len(detail) != 1 || detail[0]["workbench_reason"] != nil {
		t.Fatal(detail, err)
	}
	c.ID = ""
	c.Scope.KnowledgeBaseID = "other"
	c.ListStatus = "workbench-actionable"
	rows, err := s.List(t.Context(), c)
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}

func TestWorkbenchRevisionSplitShowsCanonicalBatchNotChildren(t *testing.T) {
	s, db, _, create, batch, members := setupSplit(t)
	c := Command{Scope: create.Scope, Action: "revision_list", ListStatus: "workbench-actionable"}
	check := func(reason string) {
		t.Helper()
		rows, err := s.List(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		if reason == "" {
			if len(rows) != 0 {
				t.Fatal(rows)
			}
			return
		}
		if len(rows) != 1 || rows[0]["id"] != batch.ID || rows[0]["workbench_reason"] != reason {
			t.Fatal(rows)
		}
	}
	check("split_review")
	s.WithRemote(&splitFixture{documents: map[string]RemoteDocument{}})
	approve := cmd("split_approve", "approve")
	approve.ID = batch.ID
	approve.ExpectedRevision = batch.Revision
	if _, err := s.Execute(t.Context(), approve); err != nil {
		t.Fatal(err)
	}
	check("split_members")
	if err := db.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE ext_revision_proposals SET status='published' WHERE proposal_id IN (?,?)", members[0], members[1])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check("")
}
