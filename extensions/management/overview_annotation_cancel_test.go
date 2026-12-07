package management

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
)

type overviewAnnotationFixture struct {
	batch func(context.Context) error
	one   func(context.Context, string) (lifecycle.Snapshot, error)
	calls []string
}

func (f *overviewAnnotationFixture) AnnotationsForDocuments(ctx context.Context, _ lifecycle.Scope, _ []string) (map[string]lifecycle.Annotations, error) {
	f.calls = append(f.calls, "batch")
	return nil, f.batch(ctx)
}

func (f *overviewAnnotationFixture) Snapshot(ctx context.Context, scope lifecycle.Scope) (lifecycle.Snapshot, error) {
	f.calls = append(f.calls, scope.DocumentID)
	return f.one(ctx, scope.DocumentID)
}

func TestOverviewAnnotationsStopOnCancellation(t *testing.T) {
	bad := errors.New("malformed annotation")
	for _, scenario := range []struct {
		name  string
		when  string
		cause error
		calls []string
	}{
		{"already canceled", "before", context.Canceled, nil},
		{"batch returns cancellation", "batch", context.Canceled, []string{"batch"}},
		{"batch returns a deadline", "batch", context.DeadlineExceeded, []string{"batch"}},
		{"driver masks context error", "masked", context.Canceled, []string{"batch"}},
		{"canceled during single row fallback", "one", context.Canceled, []string{"batch", "first"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario.when == "before" {
				cancel()
			}
			fixture := &overviewAnnotationFixture{
				batch: func(_ context.Context) error {
					if scenario.when == "batch" {
						return fmt.Errorf("blocked read: %w", scenario.cause)
					}
					if scenario.when == "masked" {
						cancel()
					}
					return bad
				},
				one: func(_ context.Context, _ string) (lifecycle.Snapshot, error) {
					if scenario.when == "one" {
						cancel()
					}
					return lifecycle.Snapshot{}, bad
				},
			}
			ids := []document{{DocumentID: "first"}, {DocumentID: "second"}}
			degraded, err := enrichOverviewAnnotations(ctx, fixture, lifecycle.Scope{}, ids)
			if degraded || !errors.Is(err, scenario.cause) || !reflect.DeepEqual(fixture.calls, scenario.calls) {
				t.Fatalf("degraded=%v err=%v reads=%v; want err=%v reads=%v", degraded, err, fixture.calls, scenario.cause, scenario.calls)
			}
		})
	}
}

func TestOverviewAnnotationsKeepHealthyRowsOnDecodeFailure(t *testing.T) {
	bad := errors.New("malformed annotation")
	fixture := &overviewAnnotationFixture{
		batch: func(_ context.Context) error { return bad },
		one: func(_ context.Context, id string) (lifecycle.Snapshot, error) {
			if id == "bad" {
				return lifecycle.Snapshot{}, bad
			}
			return lifecycle.Snapshot{Annotations: lifecycle.Annotations{Revision: 3}}, nil
		},
	}
	ids := []document{{DocumentID: "bad"}, {DocumentID: "healthy"}}
	degraded, err := enrichOverviewAnnotations(context.Background(), fixture, lifecycle.Scope{}, ids)
	if err != nil || !degraded || !ids[0].Degraded || ids[1].Degraded || ids[1].Annotations.Revision != 3 {
		t.Fatalf("degraded=%v err=%v rows=%+v", degraded, err, ids)
	}
}
