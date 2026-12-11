package extensionbridge

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

// CorrectionNativeReader uses native services, never the Host's candidate as source text.
type CorrectionNativeReader struct {
	GetDocument     func(context.Context, uint64, string) (*types.Knowledge, error)
	GetChunk        func(context.Context, uint64, string) (*types.Chunk, error)
	PermitDocuments func(context.Context, uint64, string, []string) (map[string]bool, error)
}

type CorrectionEvidence struct {
	Status                   string
	Rows                     []*types.SearchResult
	Checked                  []EvidenceSliceResult // aligned with Rows; includes approved wording and revision
	Partial, ProjectRequired bool
	ProjectKBs               []string // internal only: no blocked source or text leaves the gate
}

type discoverCorrectionFunc func(context.Context, uint64, string, []string, bool, string, string) (CorrectionPinPage, error)
type checkCorrectionFunc func(context.Context, string, []SourceInput, string, string) (EvidenceSliceResult, error)

func LoadCorrectionEvidence(ctx context.Context, targets types.SearchTargets, hitKBs []string, query, question string, reader CorrectionNativeReader) CorrectionEvidence {
	return loadCorrectionEvidence(ctx, targets, hitKBs, query, question, reader, discoverCorrectionPins, CheckEvidenceSlice)
}

// On a native miss try at most three existing grants and six reviewed anchors;
// when there are weak native hits, only those specific libraries participate.
func loadCorrectionEvidence(ctx context.Context, targets types.SearchTargets, hitKBs []string, query, question string, reader CorrectionNativeReader, discover discoverCorrectionFunc, check checkCorrectionFunc) CorrectionEvidence {
	out := CorrectionEvidence{Status: "unavailable"}
	state, _ := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	if state == nil || reader.GetDocument == nil || reader.GetChunk == nil || reader.PermitDocuments == nil || strings.TrimSpace(query) == "" || strings.TrimSpace(question) == "" {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	var order []string
	type grant struct {
		ids    []string
		whole  bool
		tenant uint64
		seen   map[string]bool
	}
	scopes := map[string]*grant{}
	for _, t := range targets {
		if t == nil || (len(hitKBs) > 0 && !slices.Contains(hitKBs, t.KnowledgeBaseID)) {
			continue
		}
		kb := t.KnowledgeBaseID
		g := state.grants[kb]
		tenant := t.TenantID
		if tenant == 0 {
			tenant, _ = types.TenantIDFromContext(ctx)
		}
		if g == nil || g.conflict || g.tenant != tenant || tenant == 0 {
			out.Partial = true
			continue
		}
		if len(t.TagIDs) > 0 {
			out.Partial = true
			continue
		}
		whole := t.Type == types.SearchTargetTypeKnowledgeBase && len(t.KnowledgeIDs) == 0 && len(t.ScopeTagIDs) == 0 && g.whole
		if !whole && t.Type != types.SearchTargetTypeKnowledge {
			out.Partial = true
			continue
		}
		s := scopes[kb]
		if s == nil {
			s = &grant{tenant: tenant, seen: map[string]bool{}}
			scopes[kb] = s
			order = append(order, kb)
		}
		s.whole = s.whole || whole
		if !whole {
			for _, d := range t.KnowledgeIDs {
				if !sourceID(d) || !g.whole && !g.docs[d] {
					out.Partial = true
					continue
				}
				if !s.seen[d] {
					if len(s.ids) >= MaxRetrieveDocuments {
						out.Partial = true
						continue
					}
					s.seen[d] = true
					s.ids = append(s.ids, d)
				}
			}
		}
	}
	if len(hitKBs) > 0 {
		ordered := make([]string, 0, len(order))
		for _, kb := range hitKBs {
			if scopes[kb] != nil && !slices.Contains(ordered, kb) {
				ordered = append(ordered, kb)
			}
		}
		order = ordered
	}
	var budget = 6
	completed := false
	for i, kb := range order {
		if i >= 3 || budget == 0 || ctx.Err() != nil {
			out.Partial = true
			break
		}
		s := scopes[kb]
		if !s.whole && len(s.ids) == 0 {
			continue
		}
		ids := s.ids
		if s.whole {
			ids = nil
		}
		kbCtx := context.WithValue(ctx, types.TenantIDContextKey, s.tenant)
		page, err := discover(kbCtx, s.tenant, kb, ids, s.whole, query, question)
		if err != nil {
			out.Partial = true
			continue
		}
		completed = true
		out.Partial = out.Partial || page.Partial
		pins := page.Pins
		if len(pins) > budget {
			pins = pins[:budget]
			out.Partial = true
		}
		budget -= len(pins)
		if len(pins) == 0 {
			continue
		}
		var docs []string
		for _, p := range pins {
			if (s.whole || s.seen[p.DocumentID]) && !slices.Contains(docs, p.DocumentID) {
				docs = append(docs, p.DocumentID)
			}
		}
		if len(docs) == 0 {
			out.Partial = true
			continue
		}
		permit, err := reader.PermitDocuments(kbCtx, s.tenant, kb, docs)
		if err != nil {
			out.Partial = true
			continue
		}
		start := len(out.Rows)
		for _, p := range pins {
			if ctx.Err() != nil {
				out.Partial = true
				break
			}
			if !slices.Contains(docs, p.DocumentID) || !permit[p.DocumentID] {
				out.Partial = true
				continue
			}
			d, err := reader.GetDocument(kbCtx, s.tenant, p.DocumentID)
			if err != nil || d == nil || d.ID != p.DocumentID || d.TenantID != s.tenant || d.KnowledgeBaseID != kb || d.DeletedAt.Valid || d.EnableStatus != "enabled" || d.ParseStatus != types.ParseStatusCompleted {
				out.Partial = true
				continue
			}
			c, err := reader.GetChunk(kbCtx, s.tenant, p.ChunkID)
			if err != nil || c == nil || c.ID != p.ChunkID || c.KnowledgeID != d.ID || c.KnowledgeBaseID != kb || c.TenantID != s.tenant || c.DeletedAt.Valid || !c.IsEnabled || c.IndexStatus != "" && c.IndexStatus != "ready" || c.ChunkType != types.ChunkTypeText || c.ImageInfo != "" || strings.TrimSpace(c.Content) == "" || !p.MatchesContent(c.Content) {
				out.Partial = true
				continue
			}
			fields := []SourceInput{{DocumentID: d.ID, ChunkID: c.ID, Field: "content", ValueHash: SourceFieldHash(c.Content)}, {DocumentID: d.ID, ChunkID: c.ID, Field: "content_revision", ValueHash: SourceFieldHash(c.ContentRevision)}}
			if d.Title != "" {
				fields = append(fields, SourceInput{DocumentID: d.ID, Field: "title", ValueHash: SourceFieldHash(d.Title)})
			}
			if d.FileName != "" {
				fields = append(fields, SourceInput{DocumentID: d.ID, Field: "file_name", ValueHash: SourceFieldHash(d.FileName)})
			}
			ev, err := check(kbCtx, kb, fields, query, question)
			if err != nil || ctx.Err() != nil || !p.MatchesVerifiedSource(d.ID, ev.Versions[d.ID], c.ID, c.Content) {
				out.Partial = true
				continue
			}
			if ev.Status == "project_required" {
				if !p.ProjectRequired {
					out.Partial = true
					continue
				} // broad text relevance alone cannot stop unrelated answers
				out.ProjectRequired = true
				out.ProjectKBs = append(out.ProjectKBs, kb)
				out.Rows = out.Rows[:start]
				out.Checked = out.Checked[:start]
				break
			}
			if ev.Status == "checked_no_match" {
				continue
			}
			if ev.Status != "applied" || len(ev.CorrectionItems) == 0 || ev.CorrectionContent == "" || ev.AnnotationPolicy == "" || slices.ContainsFunc(ev.CorrectionItems, func(r types.CorrectionReference) bool {
				return r.DocumentID != d.ID || r.VersionID != p.VersionID || r.ChunkID != c.ID
			}) {
				out.Partial = true
				continue
			}
			out.Rows = append(out.Rows, &types.SearchResult{ID: c.ID, KnowledgeID: d.ID, KnowledgeBaseID: kb, KnowledgeTitle: d.Title, KnowledgeFilename: d.FileName, Content: c.Content, ContentRevision: c.ContentRevision, ChunkIndex: c.ChunkIndex, ChunkType: string(c.ChunkType), Metadata: map[string]string{"source_version_id": p.VersionID}})
			out.Checked = append(out.Checked, ev)
		}
	}
	switch {
	case len(out.Rows) > 0 && (out.ProjectRequired || out.Partial):
		out.Status = "partial"
		out.Partial = true
	case len(out.Rows) > 0:
		out.Status = "applied"
	case out.ProjectRequired:
		out.Status = "project_required"
	case !completed:
		out.Status = "unavailable"
	case out.Partial:
		out.Status = "partial"
	default:
		out.Status = "no_match"
	}
	return out
}
