package extensionbridge

import (
	"context"
	"github.com/Tencent/WeKnora/internal/types"
	"slices"
)

// Only a successful miss or derived-only recall is eligible for optional reverse discovery.
func CorrectionMissLibraries(rows []*types.SearchResult) ([]string, bool) {
	var kbs []string
	for _, r := range rows {
		if r == nil || r.KnowledgeBaseID == "" || r.ChunkType != string(types.ChunkTypeSummary) {
			return nil, false
		}
		if !slices.Contains(kbs, r.KnowledgeBaseID) {
			kbs = append(kbs, r.KnowledgeBaseID)
		}
	}
	return kbs, true
}

// On a global question, a healthy hit in A does not mean the relevant
// corrected clause in B was also retrieved. Try unseen permitted libraries
// first; the shared loader enforces three lookups and six native pins total.
func CorrectionProbeLibraries(rows []*types.SearchResult, ts types.SearchTargets) ([]string, bool) {
	if len(rows) == 0 {
		return nil, true
	}
	var found, missing []string
	for _, r := range rows {
		if r != nil && r.KnowledgeBaseID != "" && !slices.Contains(found, r.KnowledgeBaseID) {
			found = append(found, r.KnowledgeBaseID)
		}
	}
	for _, k := range ts.GetAllKnowledgeBaseIDs() {
		if !slices.Contains(found, k) {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return append(missing, found...), true
	}
	if len(found) > 1 {
		return found, true
	}
	return CorrectionMissLibraries(rows)
}

// Rechecking at answer assembly must still select the same registered correction
// on the same original bytes and version. A formerly applicable pin is not
// independent native recall once the correction has been withdrawn.
func (e CorrectionEvidence) AllowsFinalSlice(kb string, inputs []SourceInput, final EvidenceSliceResult) bool {
	if slices.Contains(e.ProjectKBs, kb) {
		return false
	}
	for i, r := range e.Rows {
		if r.KnowledgeBaseID != kb {
			continue
		}
		for _, f := range inputs {
			if f.DocumentID != r.KnowledgeID || f.ChunkID != r.ID || f.Field != "content" {
				continue
			}
			if final.Status == "project_required" {
				return final.Versions[f.DocumentID] == r.Metadata["source_version_id"] && f.ValueHash == SourceFieldHash(r.Content)
			}
			if i >= len(e.Checked) || final.Status != "applied" || final.Versions[f.DocumentID] != r.Metadata["source_version_id"] || f.ValueHash != SourceFieldHash(r.Content) {
				return false
			}
			for _, prev := range e.Checked[i].CorrectionItems {
				if !slices.ContainsFunc(final.CorrectionItems, func(item types.CorrectionReference) bool {
					return item.ID == prev.ID && item.Revision == prev.Revision && item.VersionID == prev.VersionID && item.DocumentID == prev.DocumentID && item.ChunkID == prev.ChunkID
				}) {
					return false
				}
			}
		}
	}
	return true
}

func (e CorrectionEvidence) FinalChecker(check func(context.Context, string, []SourceInput, string, string) (EvidenceSliceResult, error)) func(context.Context, string, []SourceInput, string, string) (EvidenceSliceResult, error) {
	return func(ctx context.Context, kb string, inputs []SourceInput, q, question string) (EvidenceSliceResult, error) {
		v, err := check(ctx, kb, inputs, q, question)
		if err == nil && !e.AllowsFinalSlice(kb, inputs, v) {
			return EvidenceSliceResult{}, ErrUnattributed
		}
		return v, err
	}
}
