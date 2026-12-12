package types

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

// FeedbackCitationAnchor is a server-only, immutable locator. ContentHash
// uses the native verifier's JSON-string field encoding, not a display excerpt.
type FeedbackCitationAnchor struct {
	TenantID        uint64 `json:"tenant_id"`
	KnowledgeBaseID string `json:"knowledge_base_id"`
	DocumentID      string `json:"document_id"`
	VersionID       string `json:"version_id"`
	ChunkID         string `json:"chunk_id"`
	ContentHash     string `json:"content_hash"`
	ChunkIndex      int    `json:"chunk_index"`
	ReferenceIndex  int    `json:"reference_index"`
}

func FeedbackCitationContentHash(s string) string {
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (m *Message) FeedbackCitationEligible() bool {
	return m != nil && m.ID != "" && m.SessionID != "" && m.Role == "assistant" && m.IsCompleted && m.RunState == "" && !m.IsFallback && strings.TrimSpace(m.Content) != ""
}

// The registry strips provider-authored public tags, then emits this canonical
// form only for citable handles. Do not recover sources from URLs or prose.
var visibleFeedbackKBTag = regexp.MustCompile(`<kb doc="[^"]*" chunk_id="([^"]+)" kb_id="([^"]+)" />`)

func (m *Message) SealFeedbackCitations(tenant uint64, consumed []FeedbackCitationAnchor) {
	if !m.FeedbackCitationEligible() || tenant == 0 || len(consumed) == 0 || len(m.ExecutionContext.FeedbackCitationAnchors) != 0 {
		return
	}
	m.ExecutionContext.FeedbackCitationAnchors = m.matchFeedbackCitations(tenant, consumed)
}

// CurrentFeedbackCitations rechecks the persisted answer and reference ordering
// against the immutable seal. Never reconstruct a missing pin from live data.
func (m *Message) CurrentFeedbackCitations(tenant uint64) []FeedbackCitationAnchor {
	if !m.FeedbackCitationEligible() {
		return nil
	}
	sealed := m.ExecutionContext.FeedbackCitationAnchors
	exact := make(map[FeedbackCitationAnchor]bool, len(sealed))
	for _, a := range sealed {
		exact[a] = true
	}
	var current []FeedbackCitationAnchor
	for _, a := range m.matchFeedbackCitations(tenant, sealed) {
		if exact[a] {
			current = append(current, a)
		}
	}
	return current
}

func (m *Message) matchFeedbackCitations(tenant uint64, consumed []FeedbackCitationAnchor) []FeedbackCitationAnchor {
	var matched []FeedbackCitationAnchor
	type key struct{ kb, chunk string }
	visible := map[key]bool{}
	for _, tag := range visibleFeedbackKBTag.FindAllStringSubmatch(m.Content, -1) {
		visible[key{html.UnescapeString(tag[2]), html.UnescapeString(tag[1])}] = true
	}
	accepted := map[key]FeedbackCitationAnchor{}
	bad := map[key]bool{}
	for _, a := range consumed {
		k := key{a.KnowledgeBaseID, a.ChunkID}
		if !visible[k] || a.TenantID != tenant || a.KnowledgeBaseID == "" || a.ChunkID == "" || a.DocumentID == "" || a.VersionID == "" || a.ContentHash == "" {
			continue
		}
		if old, ok := accepted[k]; ok && old != a {
			bad[k] = true
		}
		accepted[k] = a
	}
	first := map[key]int{}
	for i, r := range m.KnowledgeReferences {
		if r == nil {
			continue
		}
		k := key{r.KnowledgeBaseID, r.ID}
		a, ok := accepted[k]
		if !ok {
			continue
		}
		if a.DocumentID != r.KnowledgeID || r.ChunkType != string(ChunkTypeText) || r.Content == "" || r.ContentRewritten || a.ContentHash != FeedbackCitationContentHash(r.Content) || r.Metadata["source_version_id"] != a.VersionID {
			bad[k] = true
			continue
		}
		if _, exists := first[k]; !exists {
			first[k] = i
		}
	}
	for i, r := range m.KnowledgeReferences {
		if r == nil {
			continue
		}
		k := key{r.KnowledgeBaseID, r.ID}
		idx, ok := first[k]
		if !ok || idx != i || bad[k] {
			continue
		}
		a := accepted[k]
		a.ReferenceIndex = i + 1
		a.ChunkIndex = r.ChunkIndex
		matched = append(matched, a)
	}
	return matched
}
