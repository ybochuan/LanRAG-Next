package extensionbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// CorrectionPin locates a reviewed source but does not authorize a citation or
// supply wording. Re-read the native row and its current version before use.
type CorrectionPin struct {
	CorrectionSource
	VersionID       string `json:"version_id"`
	ProjectRequired bool   `json:"project_required"`
}

// MatchesVerifiedSource binds a freshly read row to the independently checked
// native version. The same bytes copied into a later version are not this pin.
func (p CorrectionPin) MatchesVerifiedSource(docID, versionID, chunkID, content string) bool {
	return p.DocumentID == docID && p.VersionID == versionID && p.ChunkID == chunkID && p.MatchesContent(content)
}

type CorrectionPinPage struct {
	Pins    []CorrectionPin
	Partial bool
}

// DiscoverCorrectionPins cannot promote an empty document list to whole-KB.
func DiscoverCorrectionPins(ctx context.Context, tenantID uint64, kbID string, allowedDocIDs []string, query, question string) (CorrectionPinPage, error) {
	return discoverCorrectionPins(ctx, tenantID, kbID, allowedDocIDs, false, query, question)
}

// DiscoverWholeKBCorrectionPins uses an existing native whole-library grant.
// Narrow file and chunk-tag grants are never sufficient for this call.
func DiscoverWholeKBCorrectionPins(ctx context.Context, tenantID uint64, kbID, query, question string) (CorrectionPinPage, error) {
	return discoverCorrectionPins(ctx, tenantID, kbID, nil, true, query, question)
}
func discoverCorrectionPins(ctx context.Context, tenantID uint64, kbID string, ids []string, whole bool, query, question string) (CorrectionPinPage, error) {
	var zero CorrectionPinPage
	state, _ := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	if state == nil || tenantID == 0 || !sourceID(kbID) || len(ids) > MaxRetrieveDocuments {
		return zero, ErrUnattributed
	}
	g := state.grants[kbID]
	if g == nil || g.conflict || g.tenant != tenantID || whole && !g.whole {
		return zero, ErrUnattributed
	}
	if !whole && len(ids) == 0 {
		return zero, nil
	}
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !sourceID(id) || (!g.whole && !g.docs[id]) {
			return zero, ErrUnattributed
		}
		allowed[id] = true
	}
	key := hookCredential("AGENTRAG_CORRECTION_SOURCES_KEY")
	query, question = boundedCorrectionQuestion(query), boundedCorrectionQuestion(question)
	if len(key) < 32 || query == "" || question == "" {
		return zero, ErrUnattributed
	}
	scopeMode := "documents"
	if whole {
		scopeMode = "whole"
	}
	data, err := json.Marshal(struct {
		Version  int      `json:"lookup_version"`
		Mode     string   `json:"scope_mode"`
		Tenant   uint64   `json:"tenant_id"`
		KB       string   `json:"knowledge_base_id"`
		IDs      []string `json:"knowledge_ids"`
		Query    string   `json:"query"`
		Question string   `json:"question"`
	}{2, scopeMode, tenantID, kbID, ids, query, question})
	if err != nil || len(data) > maxRetrieveBytes {
		return zero, ErrUnattributed
	}
	budget, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(budget, http.MethodPost, "http://127.0.0.1:8090/bridge/correction-sources", bytes.NewReader(data))
	if err != nil {
		return zero, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-AgentRAG-Bridge-Version", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := bridgeHTTPClient.Do(req)
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return zero, ErrUnattributed
	}
	const limit = 16 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return zero, ErrUnattributed
	}
	var out struct {
		Version int    `json:"lookup_version"`
		Tenant  uint64 `json:"tenant_id"`
		KB      string `json:"knowledge_base_id"`
		Partial *bool  `json:"partial"`
		Pins    []struct {
			CorrectionSource
			VersionID       string `json:"version_id"`
			ProjectRequired *bool  `json:"project_required"`
		} `json:"pins"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&out) != nil || dec.Decode(new(any)) != io.EOF || out.Version != 2 || out.Tenant != tenantID || out.KB != kbID || out.Pins == nil || len(out.Pins) > 12 || out.Partial == nil {
		return zero, ErrUnattributed
	}
	result := CorrectionPinPage{Partial: *out.Partial}
	seen := map[[2]string]bool{}
	for _, p := range out.Pins {
		k := [2]string{p.DocumentID, p.ChunkID}
		if !sourceID(p.DocumentID) || (!whole && !allowed[p.DocumentID]) || !sourceID(p.VersionID) || !sourceID(p.ChunkID) || !sourceDigest(p.ContentHash) || p.ProjectRequired == nil || seen[k] {
			return zero, ErrUnattributed
		}
		seen[k] = true
		result.Pins = append(result.Pins, CorrectionPin{CorrectionSource: p.CorrectionSource, VersionID: p.VersionID, ProjectRequired: *p.ProjectRequired})
	}
	return result, nil
}
