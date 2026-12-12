package types

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFeedbackCitationAnchorsOnlyExactCompletedVisibleSource(t *testing.T) {
	rows := References{&SearchResult{KnowledgeBaseID: "A", KnowledgeID: "da", ID: "a", Content: "A body", ChunkType: "text"}, &SearchResult{KnowledgeBaseID: "B", KnowledgeID: "db", ID: "b", Content: "B body", ChunkType: "text", ChunkIndex: 3, Metadata: map[string]string{"source_version_id": "v2"}}}
	anchors := []FeedbackCitationAnchor{{TenantID: 1, KnowledgeBaseID: "A", DocumentID: "da", VersionID: "v1", ChunkID: "a", ContentHash: FeedbackCitationContentHash("A body")}, {TenantID: 1, KnowledgeBaseID: "B", DocumentID: "db", VersionID: "v2", ChunkID: "b", ContentHash: FeedbackCitationContentHash("B body")}}
	msg := &Message{SessionID: "s", ID: "m", Role: "assistant", IsCompleted: true, KnowledgeReferences: rows, Content: `answer <kb doc="B" chunk_id="b" kb_id="B" />`}
	msg.SealFeedbackCitations(1, anchors)
	got := msg.ExecutionContext.FeedbackCitationAnchors
	if len(got) != 1 || got[0].VersionID != "v2" || got[0].ChunkIndex != 3 || got[0].ReferenceIndex != 2 {
		t.Fatalf("anchors=%+v", got)
	}
	raw, _ := json.Marshal(msg)
	if strings.Contains(string(raw), "feedback_citation_anchors") {
		t.Fatal("server context serialized to client")
	}
	encoded, _ := msg.ExecutionContext.Value()
	var restored MessageExecutionContext
	if err := restored.Scan(encoded); err != nil || len(restored.FeedbackCitationAnchors) != 1 {
		t.Fatal("missing stored proof", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*Message)
	}{
		{"missing version", func(m *Message) { r := *rows[1]; r.Metadata = nil; m.KnowledgeReferences = References{&r} }},
		{"content drift", func(m *Message) { r := *rows[1]; r.Content = "later"; m.KnowledgeReferences = References{&r} }},
		{"version drift", func(m *Message) {
			r := *rows[1]
			r.Metadata = map[string]string{"source_version_id": "later"}
			m.KnowledgeReferences = References{&r}
		}},
		{"wrong scope", func(m *Message) { m.Content = `<kb doc="B" chunk_id="b" kb_id="A" />` }},
		{"unfinished", func(m *Message) { m.IsCompleted = false }}, {"fallback", func(m *Message) { m.IsFallback = true }},
		{"suspended", func(m *Message) { m.RunState = MessageRunStateAwaitingInput }},
		{"without proved body", func(m *Message) { m.Content = `<kb doc="X" chunk_id="x" kb_id="B" />` }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := *msg
			m.ExecutionContext = MessageExecutionContext{}
			tc.mutate(&m)
			m.SealFeedbackCitations(1, anchors)
			if len(m.ExecutionContext.FeedbackCitationAnchors) != 0 {
				t.Fatal(m.ExecutionContext.FeedbackCitationAnchors)
			}
		})
	}
}
