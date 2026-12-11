package provenance

import (
	"errors"
	"strings"
	"testing"
)

// Two libraries in a single authorized QA attempt still have disjoint ledgers.
// A per-library input check is not a receipt for an entire mixed model call.
func TestMultiKBGuidanceCannotUseAnotherLibraryStepOrSealOnlyCheckedFields(t *testing.T) {
	ctx := t.Context()
	r, a := runFixture(t)
	identityA, err := r.Inspect(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	identityB := identityA.Identity
	identityB.Scope.KnowledgeBaseID = "kb-b"
	identityB.AuthorizedDocumentIDs = []string{"doc-b"}
	b, err := r.Begin(ctx, identityB, "begin-kb-b")
	if err != nil {
		t.Fatal(err)
	}
	start := func(run RunHandle) string {
		t.Helper()
		s, err := r.BeginStep(ctx, run, StepRequest{OperationID: "model-step", Kind: "model"})
		if err != nil {
			t.Fatal(err)
		}
		return s.StepID
	}
	stepA, stepB := start(a), start(b)
	q := GuidanceRequest{CallID: strings.Repeat("1", 64), StepID: stepB, CorrectionEvidence: true, Query: "effective rule", Question: "effective rule"}
	if _, err := r.PrepareGuidance(ctx, a, q); !errors.Is(err, ErrConflict) {
		t.Fatalf("A accepted B's model step or returned the wrong error: %v", err)
	}
	input := InputRequest{OperationID: "input-a", StepID: stepA, Evidence: InputEvidence{
		DocumentID: "doc", ChunkID: "chunk-a", Field: "content", ValueHash: strings.Repeat("a", 64),
	}}
	if err := r.RecordInput(ctx, a, input); err != nil {
		t.Fatalf("positive control for A's actual document: %v", err)
	}
	q.StepID = stepA
	if _, err := r.PrepareGuidance(ctx, a, q); err != nil {
		t.Fatalf("positive control for A's local model step: %v", err)
	}
	v, err := r.Inspect(ctx, a)
	if err != nil || len(v.Sources) != 1 || v.Sources[0].DocumentID != "doc" {
		t.Fatalf("check did not record only A's document: %+v, %v", v, err)
	}
	// Deliberately do not send a per-library model request; guessing its
	// input/output digest would misrepresent what the actual provider saw.
	if _, err := r.Finish(ctx, a, FinishRequest{OperationID: "seal-a-check", ExpectedRevision: v.Revision}); !errors.Is(err, ErrEvidence) {
		t.Fatalf("a check without a provider call cannot seal a run: %v", err)
	}
	input.OperationID, input.Evidence.DocumentID = "foreign-input", "doc-b"
	if err := r.RecordInput(ctx, a, input); !errors.Is(err, ErrEvidence) {
		t.Fatalf("A accepted B's document or returned the wrong error: %v", err)
	}
	v, err = r.Inspect(ctx, a)
	if err != nil || v.State != "unattributed" {
		t.Fatalf("rejected input must stay unattributed: %q, %v", v.State, err)
	}
}
