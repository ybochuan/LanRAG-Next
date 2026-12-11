package ingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

type batchSpy struct {
	single int
	sizes  []int
}

func (s *batchSpy) Observe(context.Context, Observation) error { s.single++; return nil }
func (s *batchSpy) ObserveBatch(_ context.Context, obs []Observation) error {
	s.sizes = append(s.sizes, len(obs))
	return nil
}

func TestSweepBatchesOnlyAfterPageValidation(t *testing.T) {
	scope := Scope{TenantID: 7, KnowledgeBaseID: "kb-a"}
	data := make([]Snapshot, 130)
	for i := range data {
		data[i] = Snapshot{Scope: scope, DocumentID: fmt.Sprintf("doc-%d", i), ParseStatus: "completed", UpdatedAt: time.Now()}
	}
	sink := &batchSpy{}
	valid := false
	r := &Reconciler{Sink: sink, Source: sourceFunc(func(_ context.Context, _ Scope, page int) (Page, error) {
		if page == 1 {
			return Page{Documents: data[:100], NextPage: 2}, nil
		}
		if !valid {
			return Page{Documents: data[99:]}, nil
		}
		return Page{Documents: data[100:]}, nil
	})}
	if err := r.Sweep(t.Context(), scope); err == nil || sink.single != 0 || len(sink.sizes) != 0 {
		t.Fatalf("invalid scan wrote observations: single=%d batch=%v err=%v", sink.single, sink.sizes, err)
	}
	valid = true
	if err := r.Sweep(t.Context(), scope); err != nil {
		t.Fatal(err)
	}
	if sink.single != 0 || !reflect.DeepEqual(sink.sizes, []int{128, 2}) {
		t.Fatalf("validated page scan did not use bounded batches: single=%d batch=%v", sink.single, sink.sizes)
	}
}

func TestUnchangedBatchRollsBackOnMismatchAndResumesLifecycle(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenDurable(ctx, filepath.Join(t.TempDir(), "batch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	o := NewLifecycleObserver(db, time.Now)
	a := observation()
	b := a
	b.DocumentID = "doc-b"
	// Simulate a process exit after persisting two completed observations,
	// before any lifecycle facts were created.
	for _, obs := range []Observation{a, b} {
		if err := o.observations.Observe(ctx, obs); err != nil {
			t.Fatal(err)
		}
	}
	touchA, touchB := a, b
	touchA.ObservedAt = a.ObservedAt.Add(2 * time.Second)
	touchB.ObservedAt = touchA.ObservedAt
	staleB := touchB
	staleB.UpdatedAt = b.UpdatedAt.Add(-time.Second)
	if err := o.observations.touchUnchanged(ctx, []Observation{touchA, staleB}); !errors.Is(err, errBatchChanged) {
		t.Fatalf("mismatch did not fall back: %v", err)
	}
	if c, err := o.observations.Current(ctx, a.Scope, a.DocumentID); err != nil || !c.ObservedAt.Equal(a.ObservedAt) {
		t.Fatalf("partial batch touch committed: %+v %v", c, err)
	}
	if err := o.ObserveBatch(ctx, []Observation{staleB, touchA}); !errors.Is(err, ErrStaleObservation) {
		t.Fatalf("stale fallback=%v", err)
	}
	const first = "doc-a"
	if err := o.ObserveBatch(ctx, []Observation{touchA, touchB}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first, "doc-b"} {
		s := lifecycle.Scope{TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: id}
		c, err := lifecycle.NewStore(db).Current(ctx, s)
		if err != nil || c.State != lifecycle.Active {
			t.Fatalf("crash recovery missed %s: %+v %v", id, c, err)
		}
	}
	if err := o.observations.touchUnchanged(ctx, []Observation{a, b}); err != nil {
		t.Fatal(err)
	}
	if c, err := o.observations.Current(ctx, a.Scope, a.DocumentID); err != nil || !c.ObservedAt.Equal(touchA.ObservedAt) {
		t.Fatalf("old sighting moved time backwards: %+v %v", c, err)
	}
	// When one source changes, the old path must still write just that new
	// observation, preserving labels/decision behavior and monotonic sightings.
	changed := touchB
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Second)
	changed.ParseStatus = "failed"
	if err := o.ObserveBatch(ctx, []Observation{touchA, changed}); err != nil {
		t.Fatal(err)
	}
	if c, err := o.observations.Current(ctx, b.Scope, b.DocumentID); err != nil || c.ParseStatus != "failed" || !c.UpdatedAt.Equal(changed.UpdatedAt) {
		t.Fatalf("changed source lost: %+v %v", c, err)
	}
	conflict := changed
	conflict.ParseStatus = "completed"
	if err := o.ObserveBatch(ctx, []Observation{conflict, touchA}); !errors.Is(err, ErrObservationConflict) {
		t.Fatalf("equal-time contradiction accepted: %v", err)
	}
	if err := db.View(ctx, func(tx *sql.Tx) error {
		var observations, events int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM ext_ingest_observations),(SELECT count(*) FROM ext_lifecycle_events)").Scan(&observations, &events); err != nil {
			return err
		}
		if observations != 3 || events != 4 {
			t.Fatalf("unexpected duplicate facts: %d %d", observations, events)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wrong := touchB
	wrong.Scope.KnowledgeBaseID = "kb-other"
	if err := o.ObserveBatch(ctx, []Observation{touchA, wrong}); err == nil {
		t.Fatal("mixed scope accepted")
	}
}
