package handler

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type qaFeedbackChunks interface {
	ListChunksByID(context.Context, uint64, []string) ([]*types.Chunk, error)
}

func (h *QAFeedbackHandler) WithCitationChunks(chunks qaFeedbackChunks) { h.chunks = chunks }

type feedbackPin struct {
	DocumentID  string `json:"document_id"`
	VersionID   string `json:"version_id"`
	ChunkID     string `json:"chunk_id"`
	ChunkIndex  int    `json:"chunk_index"`
	ContentHash string `json:"content_hash"`
}
type feedbackChoice struct {
	Handle            string `json:"selection_handle"`
	ReferenceIndex    int    `json:"reference_index"`
	KnowledgeBaseName string `json:"knowledge_base_name"`
	DocumentTitle     string `json:"document_title"`
	SubmissionState   string `json:"submission_state,omitempty"`
}
type feedbackChoiceCandidate struct {
	kb        string
	pin       feedbackPin
	choice    feedbackChoice
	excerpt   string
	canReview bool
}
type feedbackPinRequest struct {
	SessionID string        `json:"session_id"`
	MessageID string        `json:"message_id"`
	Pins      []feedbackPin `json:"citation_pins,omitempty"`
	Pin       *feedbackPin  `json:"selected_citation,omitempty"`
	Text      string        `json:"text,omitempty"`
	Context   *struct {
		Rating string `json:"rating"`
	} `json:"feedback_context,omitempty"`
}

func validCitationHandle(v string) bool {
	if len(v) != 64 || strings.ToLower(v) != v {
		return false
	}
	_, e := hex.DecodeString(v)
	return e == nil
}

var errCitationChanged = errors.New("selected source changed")
var errCitationUnavailable = errors.New("citation verification unavailable")

func feedbackChoiceHandle(caller types.Caller, m *types.Message, a types.FeedbackCitationAnchor) string {
	return extensionbridge.SourceFieldHash(struct {
		V                       int
		Tenant                  uint64
		Owner, Session, Message string
		Pin                     types.FeedbackCitationAnchor
	}{1, caller.TenantID, caller.UserID, m.SessionID, m.ID, a})
}

// Read current native identities in two tenant-bounded batch reads; require the
// exact final reference and pin, not a current substitute. For a selected preview
// or submission only the selected library is consulted.
func (h *QAFeedbackHandler) citationCandidates(ctx context.Context, caller types.Caller, m *types.Message, selected string) ([]feedbackChoiceCandidate, error) {
	a := m.ExecutionContext.FeedbackCitationAnchors
	if len(a) == 0 || len(a) > qaFeedbackMaxSources || !m.FeedbackCitationEligible() || m.AgentTenantID != 0 && m.AgentTenantID != caller.TenantID {
		return nil, nil
	}
	if h.chunks == nil || h.knowledge == nil || h.knowledgeBases == nil {
		return nil, errCitationUnavailable
	}
	groups := map[string][]types.FeedbackCitationAnchor{}
	var kbs, docIDs, chunkIDs []string
	for _, x := range m.CurrentFeedbackCitations(caller.TenantID) {
		if x.TenantID != caller.TenantID || !qaFeedbackID(x.KnowledgeBaseID) || !qaFeedbackID(x.DocumentID) || !qaFeedbackID(x.VersionID) || !qaFeedbackID(x.ChunkID) || !validCitationHandle(x.ContentHash) || x.ChunkIndex < 0 || x.ReferenceIndex < 1 || x.ReferenceIndex > len(m.KnowledgeReferences) {
			continue
		}
		if selected != "" && feedbackChoiceHandle(caller, m, x) != selected {
			continue
		}
		if _, seen := groups[x.KnowledgeBaseID]; !seen {
			kbs = append(kbs, x.KnowledgeBaseID)
		}
		groups[x.KnowledgeBaseID] = append(groups[x.KnowledgeBaseID], x)
	}
	allowed := map[string]*types.KnowledgeBase{}
	canReview := map[string]bool{}
	var partial error
	for _, id := range kbs {
		if tenant, ok := types.TenantInfoFromContext(ctx); ok && tenant.ChatHistoryConfig != nil && tenant.ChatHistoryConfig.KnowledgeBaseID == id {
			continue
		}
		kb, e := h.knowledgeBases.GetKnowledgeBaseByID(ctx, id)
		if e != nil {
			if !errors.Is(e, repository.ErrKnowledgeBaseNotFound) && !errors.Is(e, gorm.ErrRecordNotFound) {
				partial = errCitationUnavailable
			}
			continue
		}
		if kb == nil || kb.ID != id || kb.TenantID != caller.TenantID || kb.Type != types.KnowledgeBaseTypeDocument || kb.IsTemporary || kb.DeletedAt.Valid {
			continue
		}
		grant, e := access.ResolveKB(ctx, access.KBRequest{Caller: caller}, kb, types.OrgRoleViewer, nil, nil)
		if e != nil {
			continue
		}
		allowed[id] = kb
		canReview[id] = lifecycleCanWrite(caller, kb, grant.Permission)
		for _, x := range groups[id] {
			docIDs = append(docIDs, x.DocumentID)
			chunkIDs = append(chunkIDs, x.ChunkID)
		}
	}
	if len(chunkIDs) == 0 {
		return nil, partial
	}
	docs, e := h.knowledge.GetKnowledgeBatch(ctx, caller.TenantID, docIDs)
	if e != nil {
		return nil, errCitationUnavailable
	}
	chunks, e := h.chunks.ListChunksByID(ctx, caller.TenantID, chunkIDs)
	if e != nil {
		return nil, errCitationUnavailable
	}
	byDoc := map[string]*types.Knowledge{}
	for _, d := range docs {
		if d != nil && d.TenantID == caller.TenantID && !d.DeletedAt.Valid && d.ParseStatus == types.ParseStatusCompleted && d.EnableStatus == "enabled" {
			byDoc[d.ID] = d
		}
	}
	byID := map[string]*types.Chunk{}
	for _, v := range chunks {
		if v != nil && v.TenantID == caller.TenantID && !v.DeletedAt.Valid && v.IsEnabled && v.ChunkType == types.ChunkTypeText {
			byID[v.ID] = v
		}
	}
	var out []feedbackChoiceCandidate
	for _, kbID := range kbs {
		kb := allowed[kbID]
		if kb == nil {
			continue
		}
		candidates := map[feedbackPin]feedbackChoiceCandidate{}
		q := feedbackPinRequest{SessionID: m.SessionID, MessageID: m.ID}
		for _, x := range groups[kbID] {
			d, v := byDoc[x.DocumentID], byID[x.ChunkID]
			if d == nil || v == nil || d.KnowledgeBaseID != kbID || v.KnowledgeBaseID != kbID || v.KnowledgeID != x.DocumentID {
				continue
			}
			if v.ChunkIndex != x.ChunkIndex || v.Content == "" || extensionbridge.SourceFieldHash(v.Content) != x.ContentHash {
				if selected != "" {
					return nil, errCitationChanged
				}
				continue
			}
			// Field proof hashes JSON(text), while the version snapshot hashes native
			// UTF-8 bytes. Convert only after checking the immutable field proof.
			pin := feedbackPin{x.DocumentID, x.VersionID, x.ChunkID, x.ChunkIndex, extensionbridge.SourceHash([]byte(v.Content))}
			if _, duplicate := candidates[pin]; duplicate {
				return nil, errCitationChanged
			}
			excerpt, _ := feedbackExcerpt(v.Content, 2048)
			title := d.Title
			if title == "" {
				title = d.FileName
			}
			candidates[pin] = feedbackChoiceCandidate{kbID, pin, feedbackChoice{Handle: feedbackChoiceHandle(caller, m, x), ReferenceIndex: x.ReferenceIndex, KnowledgeBaseName: kb.Name, DocumentTitle: title}, excerpt, canReview[kbID]}
			q.Pins = append(q.Pins, pin)
		}
		if len(q.Pins) == 0 {
			continue
		}
		req := qaFeedbackRequest(caller, "qa_feedback_citation_choices")
		req.KnowledgeBaseID = kbID
		req.Business, _ = json.Marshal(struct {
			Payload feedbackPinRequest `json:"payload"`
		}{q})
		data, e := h.manage(ctx, req)
		if e != nil {
			switch extensionbridge.ManagementStatus(e) {
			case 403, 404:
			default:
				partial = errCitationUnavailable
			}
			continue
		}
		var valid []struct {
			feedbackPin
			Submitted bool `json:"submitted"`
		}
		if json.Unmarshal(data, &valid) != nil || len(valid) > len(q.Pins) {
			return nil, errCitationUnavailable
		}
		for _, v := range valid {
			info, ok := candidates[v.feedbackPin]
			if !ok {
				return nil, errCitationUnavailable
			}
			delete(candidates, v.feedbackPin)
			if v.Submitted {
				info.choice.SubmissionState = "submitted"
			}
			out = append(out, info)
		}
		if selected != "" && len(out) == 0 {
			return nil, errCitationChanged
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].choice.ReferenceIndex < out[j].choice.ReferenceIndex })
	return out, partial
}

func (h *QAFeedbackHandler) selectedFeedback(c *gin.Context, ctx context.Context, caller types.Caller, m *types.Message, handle string, in qaFeedbackSubmission) {
	rows, e := h.citationCandidates(ctx, caller, m, handle)
	if e != nil {
		if errors.Is(e, errCitationChanged) {
			lifecycleError(c, 409)
		} else {
			lifecycleError(c, 503)
		}
		return
	}
	if len(rows) != 1 {
		lifecycleError(c, 404)
		return
	}
	row := rows[0]
	digest := extensionbridge.SourceFieldHash([]string{"feedback-citation-1", handle, row.choice.DocumentTitle, row.choice.KnowledgeBaseName, row.excerpt})
	if c.Request.Method == http.MethodGet {
		c.JSON(200, gin.H{"success": true, "data": gin.H{"snapshot_digest": digest, "selected_citation": struct {
			feedbackChoice
			Excerpt string `json:"excerpt"`
		}{row.choice, row.excerpt}}})
		return
	}
	if in.SnapshotDigest != digest {
		lifecycleError(c, 409)
		return
	}
	q := feedbackPinRequest{SessionID: m.SessionID, MessageID: m.ID, Pin: &row.pin, Text: in.Text, Context: &struct {
		Rating string `json:"rating"`
	}{"correction"}}
	req := qaFeedbackRequest(caller, "qa_feedback_submit")
	req.KnowledgeBaseID = row.kb
	req.OperationID = in.OperationID
	req.Business, _ = json.Marshal(struct {
		Payload feedbackPinRequest `json:"payload"`
	}{q})
	data, e := h.manage(ctx, req)
	if e != nil {
		lifecycleError(c, extensionbridge.ManagementStatus(e))
		return
	}
	var result struct {
		ID       string `json:"id"`
		Revision int    `json:"revision"`
		Status   string `json:"status"`
		Scoped   bool   `json:"citation_scoped"`
	}
	if json.Unmarshal(data, &result) != nil || !qaFeedbackID(result.ID) || result.Status != "pending_review" || result.Revision != 1 || !result.Scoped {
		lifecycleError(c, 503)
		return
	}
	resp := gin.H{"id": result.ID, "status": result.Status, "revision": result.Revision}
	if row.canReview {
		resp["review_knowledge_base_id"] = row.kb
	}
	c.JSON(200, gin.H{"success": true, "data": resp})
}
