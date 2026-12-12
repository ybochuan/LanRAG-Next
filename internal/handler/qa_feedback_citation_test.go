package handler

import (
	"context"
	"encoding/json"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
	"time"
)

type scopeFixture struct {
	qaFeedbackTestStore
	kbs    map[string]*types.KnowledgeBase
	docs   []*types.Knowledge
	leaves []*types.Chunk
}

func (s *scopeFixture) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	return s.kbs[id], nil
}
func (s *scopeFixture) GetKnowledgeBatch(_ context.Context, t uint64, ids []string) ([]*types.Knowledge, error) {
	return s.docs, nil
}
func (s *scopeFixture) ListChunksByID(_ context.Context, t uint64, ids []string) ([]*types.Chunk, error) {
	return s.leaves, nil
}
func TestFeedbackSingleCitationTwoLibraries(t *testing.T) {
	_, seed, _ := qaFeedbackTestServer(t)
	s := &scopeFixture{qaFeedbackTestStore: *seed, kbs: map[string]*types.KnowledgeBase{}}
	ctx := qaFeedbackTestAuth(types.TenantRoleViewer, types.AuthSourceWeb, types.PrincipalWebUser)
	h := NewQAFeedbackHandler(s, s, s, s)
	h.chunks = s
	s.answer.ExecutionContext.KnowledgeBaseIDs = []string{"kA", "kB"}
	s.answer.Content = `saved answer <kb doc="A" chunk_id="cA" kb_id="kA" /> <kb doc="B" chunk_id="cB" kb_id="kB" />`
	for i, id := range []string{"A", "B"} {
		kb, doc, chunk := "k"+id, "d"+id, "c"+id
		body := id + " PRIVATE native"
		s.kbs[kb] = &types.KnowledgeBase{ID: kb, TenantID: 7, Type: types.KnowledgeBaseTypeDocument, Name: "library " + id, CreatorID: "owner"}
		s.docs = append(s.docs, &types.Knowledge{ID: doc, TenantID: 7, KnowledgeBaseID: kb, Title: "title " + id, ParseStatus: "completed", EnableStatus: "enabled"})
		s.leaves = append(s.leaves, &types.Chunk{ID: chunk, TenantID: 7, KnowledgeID: doc, KnowledgeBaseID: kb, Content: body, ChunkType: types.ChunkTypeText, IsEnabled: true, ChunkIndex: i})
		s.answer.KnowledgeReferences = append(s.answer.KnowledgeReferences, &types.SearchResult{ID: chunk, KnowledgeID: doc, KnowledgeBaseID: kb, Content: body, ChunkType: "text", ChunkIndex: i, Metadata: map[string]string{"source_version_id": "v" + id}})
		s.answer.ExecutionContext.FeedbackCitationAnchors = append(s.answer.ExecutionContext.FeedbackCitationAnchors, types.FeedbackCitationAnchor{TenantID: 7, KnowledgeBaseID: kb, DocumentID: doc, VersionID: "v" + id, ChunkID: chunk, ContentHash: extensionbridge.SourceFieldHash(body), ChunkIndex: i, ReferenceIndex: i + 1})
	}
	s.answer.CreatedAt = time.Now()
	var sent extensionbridge.ManagementRequest
	writes := 0
	h.manage = func(_ context.Context, r extensionbridge.ManagementRequest) (json.RawMessage, error) {
		if r.Action == "qa_feedback_citation_choices" {
			var b struct {
				Payload struct {
					Pins []map[string]any `json:"citation_pins"`
				}
			}
			require.NoError(t, json.Unmarshal(r.Business, &b))
			v, _ := json.Marshal(b.Payload.Pins)
			return v, nil
		}
		writes++
		sent = r
		return json.RawMessage(`{"id":"ticket","revision":1,"status":"pending_review","citation_scoped":true}`), nil
	}
	g := gin.New()
	g.GET("/api/v1/messages/:session_id/:id/feedback", h.OwnerFeedback)
	g.POST("/api/v1/messages/:session_id/:id/feedback", h.OwnerFeedback)
	get := func(path string) (map[string]any, int) {
		r := qaFeedbackTestCall(g, ctx, http.MethodGet, qaFeedbackOwnerPath+path, "")
		var data struct{ Data map[string]any }
		require.NoError(t, json.Unmarshal(r.Body.Bytes(), &data))
		return data.Data, r.Code
	}
	pre, code := get("")
	require.Equal(t, 200, code)
	require.Len(t, pre["citation_choices"], 2)
	handle := pre["citation_choices"].([]any)[1].(map[string]any)["selection_handle"].(string)
	selected, code := get("?selection_handle=" + handle)
	require.Equal(t, 200, code)
	info := selected["selected_citation"].(map[string]any)
	require.Equal(t, "B PRIVATE native", info["excerpt"])
	require.NotContains(t, selected, "question")
	require.NotContains(t, selected, "citation_choices")
	body, _ := json.Marshal(map[string]any{"selection_handle": handle, "snapshot_digest": selected["snapshot_digest"], "rating": "correction", "text": "B review", "operation_id": "op"})
	saved := qaFeedbackTestCall(g, ctx, http.MethodPost, qaFeedbackOwnerPath, string(body))
	require.Equal(t, 200, saved.Code, saved.Body.String())
	require.Equal(t, "kB", sent.KnowledgeBaseID)
	require.Contains(t, string(sent.Business), extensionbridge.SourceHash([]byte("B PRIVATE native")))
	require.NotContains(t, string(sent.Business), extensionbridge.SourceFieldHash("B PRIVATE native"))
	for _, bad := range []string{"title A", "A PRIVATE", "saved answer", "saved question", "kA", "dA"} {
		require.NotContains(t, string(sent.Business), bad)
	}
	require.NotContains(t, saved.Body.String(), "review_knowledge_base_id")
	for _, name := range []string{"removed-marker", "different-version", "missing-version", "index-drift", "legacy", "pending", "disabled", "revoked", "title-changed"} {
		t.Run(name, func(t *testing.T) {
			old := s.answer
			ref, leaf, kb, doc := *s.answer.KnowledgeReferences[1], *s.leaves[1], *s.kbs["kB"], *s.docs[1]
			defer func() {
				s.answer = old
				*s.answer.KnowledgeReferences[1], *s.leaves[1], *s.kbs["kB"], *s.docs[1] = ref, leaf, kb, doc
			}()
			switch name {
			case "removed-marker":
				s.answer.Content = `<kb doc="A" chunk_id="cA" kb_id="kA" />`
			case "different-version":
				s.answer.KnowledgeReferences[1].Metadata = map[string]string{"source_version_id": "v2"}
			case "missing-version":
				s.answer.KnowledgeReferences[1].Metadata = nil
			case "index-drift":
				s.answer.KnowledgeReferences[1].ChunkIndex++
			case "legacy":
				s.answer.ExecutionContext.FeedbackCitationAnchors = nil
			case "pending":
				s.answer.IsCompleted = false
			case "disabled":
				s.leaves[1].IsEnabled = false
			case "revoked":
				s.kbs["kB"].TenantID = 99
			case "title-changed":
				s.docs[1].Title = "new title"
			}
			before := writes
			res := qaFeedbackTestCall(g, ctx, http.MethodPost, qaFeedbackOwnerPath, string(body))
			require.NotEqual(t, 200, res.Code)
			require.Equal(t, before, writes)
		})
	}
	s.leaves[1].Content = "changed"
	_, code = get("?selection_handle=" + handle)
	require.NotEqual(t, 200, code)
	require.NotEqual(t, 200, qaFeedbackTestCall(g, ctx, http.MethodPost, qaFeedbackOwnerPath, string(body)).Code)
	s.leaves[1].Content = "B PRIVATE native"
	s.kbs["kB"].TenantID = 99
	_, code = get("?selection_handle=" + handle)
	require.NotEqual(t, 200, code)
	s.session.UserID = "other"
	_, code = get("")
	require.Equal(t, 404, code)
}
