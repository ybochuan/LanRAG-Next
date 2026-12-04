package attachmentworkbench

import (
	"context"
	"testing"

	"github.com/ybochuan/LanRAG-Next/extensions/business"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
)

// recordingRelationReader records which relation entry point the workbench chose.
type recordingRelationReader struct {
	scopedCalls, legacyCalls int
	readable                 []string
}

func (r *recordingRelationReader) QueryRelated(context.Context, provenance.Scope, string) ([]business.Related, error) {
	r.legacyCalls++
	return nil, nil
}

func (r *recordingRelationReader) QueryRelatedWithin(_ context.Context, _ provenance.Scope, _ string, readable []string) ([]business.Related, error) {
	r.scopedCalls++
	r.readable = readable
	return nil, nil
}

// legacyOnlyRelationReader only implements the original entry point.
type legacyOnlyRelationReader struct{ legacyCalls int }

func (r *legacyOnlyRelationReader) QueryRelated(context.Context, provenance.Scope, string) ([]business.Related, error) {
	r.legacyCalls++
	return nil, nil
}

func TestRelatedFilesUsesScopedRelationRead(t *testing.T) {
	scoped := &recordingRelationReader{}
	service := &Service{relations: scoped}
	scope := Scope{Tenant: 7, KB: "kb", ReadableKBs: []string{"kb"}}
	if _, err := service.relatedFiles(context.Background(), scope, "parent", nil); err != nil {
		t.Fatalf("scoped relatedFiles: %v", err)
	}
	if scoped.scopedCalls != 1 || scoped.legacyCalls != 0 {
		t.Fatalf("scoped calls = %d, legacy calls = %d", scoped.scopedCalls, scoped.legacyCalls)
	}
	if len(scoped.readable) != 1 || scoped.readable[0] != "kb" {
		t.Fatalf("readable libraries = %v", scoped.readable)
	}

	legacy := &legacyOnlyRelationReader{}
	if _, err := (&Service{relations: legacy}).relatedFiles(context.Background(), scope, "parent", nil); err != nil {
		t.Fatalf("legacy relatedFiles: %v", err)
	}
	if legacy.legacyCalls != 1 {
		t.Fatalf("legacy reader calls = %d", legacy.legacyCalls)
	}

	// Internal callers that do not carry a readable set keep the whole-tenant read.
	unscoped := &recordingRelationReader{}
	if _, err := (&Service{relations: unscoped}).relatedFiles(context.Background(), Scope{Tenant: 7, KB: "kb"}, "parent", nil); err != nil {
		t.Fatalf("unscoped relatedFiles: %v", err)
	}
	if unscoped.legacyCalls != 1 || unscoped.scopedCalls != 0 {
		t.Fatalf("unscoped legacy calls = %d, scoped calls = %d", unscoped.legacyCalls, unscoped.scopedCalls)
	}
}
