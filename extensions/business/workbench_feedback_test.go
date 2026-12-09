package business

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestWorkbenchFeedbackFiltersBeforePaging(t *testing.T) {
	s, db, _ := fixture(t)
	ctx := context.Background()
	list := cmd("feedback_list", "")
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		for i := 0; i < 30; i++ {
			status, kb, tenant := "record_only", "kb", 7
			switch i {
			case 0:
				status = "needs_evidence"
			case 1:
				status = "pending_review"
			case 2:
				status = "received"
			case 28:
				status, kb = "pending_review", "other"
			case 29:
				status, tenant = "pending_review", 8
			}
			_, err := tx.Exec(`INSERT INTO ext_qa_feedback(tenant_id,knowledge_base_id,feedback_id,submitted_at,rating,reason,text,submitted_context,citation_chunks,status,revision)
VALUES(?,?,?,?,'correction','','private text','{}','[]',?,1)`, tenant, kb, fmt.Sprintf("item-%02d", i), fmt.Sprintf("2026-11-01T00:00:%02dZ", i), status)
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	list.ListStatus = "workbench-actionable"
	for page, want := range []string{"item-01", "item-00", ""} {
		list.Page, list.PageSize = page+1, 1
		rows, err := s.List(ctx, list)
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if len(rows) != 0 {
				t.Fatal(rows)
			}
			continue
		}
		if len(rows) != 1 || rows[0]["id"] != want || rows[0]["workbench_reason"] == nil || rows[0]["text"] != nil {
			t.Fatal(rows)
		}
	}
	list.Page, list.PageSize = 1, 21
	if _, err := s.List(ctx, list); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	list.PageSize = 20
	list.ListStatus = ""
	rows, err := s.List(ctx, list)
	if err != nil || len(rows) != 20 || rows[0]["id"] != "item-27" || rows[0]["workbench_reason"] != nil {
		t.Fatal(rows, err)
	}
	list.ID = "item-02"
	rows, err = s.List(ctx, list)
	if err != nil || len(rows) != 1 || rows[0]["status"] != "received" {
		t.Fatal(rows, err)
	}
	list.Action, list.ID, list.ListStatus, list.Scope.KnowledgeBaseID, list.IncludeFeedbackContext = "qa_feedback_list", "", "workbench-actionable", "", true
	if _, err := s.List(ctx, list); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestWorkbenchFeedbackHumanActivationAndSample(t *testing.T) {
	s, db, clock := fixture(t)
	ctx := context.Background()
	old := feedbackSamplePercent
	feedbackSamplePercent = 100
	defer func() { feedbackSamplePercent = old }()
	list := cmd("feedback_list", "")
	list.ListStatus = "workbench-actionable"
	create := func(risk string) Result {
		c := cmd("feedback_create", "create-"+risk)
		c.Payload = Payload{Text: "test guidance", Topic: "topic-" + risk, Risk: risk}
		r, e := s.Execute(ctx, c)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	low, high := create("low"), create("high")
	c := cmd("feedback_approve", "approve-high")
	c.ID, c.ExpectedRevision = high.ID, high.Revision
	if _, e := s.Execute(ctx, c); e != nil {
		t.Fatal(e)
	}
	rows, e := s.List(ctx, list)
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
	*clock = clock.Add(72*time.Hour - time.Nanosecond)
	rows, e = s.List(ctx, list)
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
	*clock = clock.Add(time.Nanosecond)
	rows, e = s.List(ctx, list)
	if e != nil || len(rows) != 1 || rows[0]["id"] != high.ID || rows[0]["workbench_reason"] != "confirm_activation" {
		t.Fatal(rows, e)
	}
	if e = s.SweepFeedbackActivations(ctx, testScope()); e != nil {
		t.Fatal(e)
	}
	rows, e = s.List(ctx, list)
	if e != nil || len(rows) != 2 {
		t.Fatal(rows, e)
	}
	for _, row := range rows {
		if row["id"] != low.ID {
			continue
		}
		if row["workbench_reason"] != "sample_review" {
			t.Fatal(row)
		}
		review := cmd("feedback_sample_review", "sample-pass")
		review.ID, review.ExpectedRevision = low.ID, row["revision"].(int64)
		review.Payload.SampleDecision = "passed"
		if _, err := s.Execute(ctx, review); err != nil {
			t.Fatal(err)
		}
	}
	// The high-risk item is due but two unrecovered negative events stop
	// activation. Passing sample review also makes the active row historical.
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		for i := 0; i < 2; i++ {
			_, err := tx.Exec(`INSERT INTO ext_feedback_events VALUES('7','kb',?,'manual','topic-high','feedback',1,?)`, fmt.Sprintf("negative-%d", i), clock.UTC().Format(time.RFC3339Nano))
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows, e = s.List(ctx, list)
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
}
