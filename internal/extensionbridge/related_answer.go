package extensionbridge

import (
	"context"
	"github.com/Tencent/WeKnora/internal/types"
	"slices"
	"sort"
	"strings"
	"time"
)

type RelatedAnchor struct {
	KnowledgeBaseID string `json:"knowledge_base_id"`
	DocumentID      string `json:"document_id"`
	VersionID       string `json:"version_id"`
}
type relatedGrant struct {
	KB    string   `json:"kb"`
	Whole bool     `json:"whole,omitempty"`
	Docs  []string `json:"docs,omitempty"`
}
type relatedRequest struct {
	Document string         `json:"document"`
	Version  string         `json:"version"`
	Grants   []relatedGrant `json:"grants"`
}
type relatedTarget struct {
	RelationSemantics
	Target RelatedAnchor `json:"target"`
	Kind   string        `json:"kind"`
}
type relatedList struct {
	SourceRoles []answerSourceRole `json:"source_roles,omitempty"`
	Targets     []relatedTarget    `json:"targets"`
	Truncated   bool               `json:"truncated"`
}

const relatedPath = "/provenance/answer-related-targets"

type RelatedBodyReader func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error)
type RelatedSource struct {
	Anchor, Target RelatedAnchor
	Kind           string
	Rows           []*types.SearchResult
	Check          EvidenceSliceResult
}
type RelatedExpansion struct {
	Hints           []RelatedHint
	Status          string
	Sources         []RelatedSource
	ProjectRequired bool
	ProjectAnchors  []RelatedAnchor
}

// A grant comes only from native search resolution, never from a graph node or model input.
type relatedDocumentFenceKey struct{}

// WithRelatedDocumentFence narrows an already-resolved native grant. It never
// authorizes a document, even if a caller supplies an ID from a different KB.
func WithRelatedDocumentFence(ctx context.Context, ids []string) context.Context {
	if len(ids) == 0 {
		return ctx
	}
	f := map[string]bool{}
	for _, id := range ids {
		if sourceID(id) {
			f[id] = true
		}
	}
	return context.WithValue(ctx, relatedDocumentFenceKey{}, f)
}
func relatedGrants(ctx context.Context, s *multiEvidence, tenant uint64) ([]relatedGrant, bool) {
	fence, _ := ctx.Value(relatedDocumentFenceKey{}).(map[string]bool)
	var ids []string
	for id, g := range s.grants {
		if !g.conflict && g.tenant == tenant && (g.whole || len(g.docs) > 0) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	var gs []relatedGrant
	remaining := 256
	partial := false
	for _, kb := range ids {
		if len(gs) >= 64 {
			partial = true
			break
		}
		g := s.grants[kb]
		v := relatedGrant{KB: kb, Whole: g.whole && fence == nil}
		if !v.Whole {
			if fence != nil {
				for d := range fence {
					if g.whole || g.docs[d] {
						v.Docs = append(v.Docs, d)
					}
				}
			} else {
				for d := range g.docs {
					v.Docs = append(v.Docs, d)
				}
			}
			sort.Strings(v.Docs)
			if len(v.Docs) > remaining {
				partial = true
				v.Docs = v.Docs[:remaining]
			}
			remaining -= len(v.Docs)
			if len(v.Docs) == 0 {
				continue
			}
		}
		gs = append(gs, v)
	}
	return gs, partial
}
func validRelated(a RelatedAnchor) bool {
	return sourceID(a.KnowledgeBaseID) && sourceID(a.DocumentID) && sourceID(a.VersionID)
}
func relatedAllowed(gs []relatedGrant, a RelatedAnchor) bool {
	for _, g := range gs {
		if g.KB == a.KnowledgeBaseID && (g.Whole || slices.Contains(g.Docs, a.DocumentID)) {
			return true
		}
	}
	return false
}

type relatedLister func(context.Context, uint64, RelatedAnchor, []relatedGrant) (relatedList, error)
type relatedSliceCheck func(context.Context, string, []SourceInput, string, string) (EvidenceSliceResult, error)

func ExploreCurrentRelations(ctx context.Context, anchors []RelatedHit, query, question string, read RelatedBodyReader) RelatedExpansion {
	return exploreRelated(ctx, anchors, query, question, read, func(ctx context.Context, t uint64, a RelatedAnchor, g []relatedGrant) (relatedList, error) {
		var v relatedList
		err := sourceCall(ctx, relatedPath, sourceRequest{Scope: SourceScope{t, a.KnowledgeBaseID}, Related: &relatedRequest{a.DocumentID, a.VersionID, g}}, &v)
		return v, err
	}, CheckEvidenceSlice)
}
func exploreRelated(ctx context.Context, anchors []RelatedHit, query, question string, read RelatedBodyReader, list relatedLister, check relatedSliceCheck) RelatedExpansion {
	out := RelatedExpansion{Status: "none"}
	if len(anchors) == 0 {
		return out
	}
	s, _ := ctx.Value(multiEvidenceKey{}).(*multiEvidence)
	if s == nil || read == nil {
		out.Status = "unavailable"
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	type path struct {
		a      RelatedAnchor
		t      relatedTarget
		tenant uint64
		grants []relatedGrant
	}
	var candidates []path
	type record struct {
		hit    RelatedHit
		tenant uint64
		grants []relatedGrant
		roles  []answerSourceRole
	}
	var receipts []record
	seenAnchor := map[RelatedAnchor]bool{}
	native := map[[2]string]bool{}
	// Only checked native hits are anchors. Additional rows can supply a target,
	// but never create a second hop or expand the native grant.
	available := make(map[RelatedAnchor][]string)
	for _, hit := range anchors {
		if sourceID(hit.ChunkID) {
			available[hit.RelatedAnchor] = append(available[hit.RelatedAnchor], hit.ChunkID)
		}
		native[[2]string{hit.KnowledgeBaseID, hit.DocumentID}] = true
	}
	partial, unavailable := false, false
	for _, hit := range anchors {
		a := hit.RelatedAnchor
		if seenAnchor[a] {
			continue
		}
		if len(seenAnchor) >= 4 {
			partial = true
			break
		}
		seenAnchor[a] = true
		g := s.grants[a.KnowledgeBaseID]
		if !validRelated(a) || g == nil || g.conflict || g.tenant == 0 {
			partial = true
			continue
		}
		gs, p := relatedGrants(ctx, s, g.tenant)
		partial = partial || p
		if !relatedAllowed(gs, a) {
			partial = true
			continue
		}
		ls, err := list(ctx, g.tenant, a, gs)
		if err != nil || len(ls.Targets) > 4 {
			unavailable = true
			continue
		}
		partial = partial || ls.Truncated
		if len(ls.SourceRoles) > 0 && sourceID(hit.ChunkID) && slices.ContainsFunc(gs, func(g relatedGrant) bool { return g.KB == a.KnowledgeBaseID && g.Whole }) {
			if len(ls.SourceRoles) <= 7 {
				receipts = append(receipts, record{hit, g.tenant, gs, ls.SourceRoles})
			} else {
				partial = true
			}
		}
		for _, v := range ls.Targets {
			if !validRelated(v.Target) || !relatedAllowed(gs, v.Target) {
				continue
			}
			if !v.validFor(a) {
				partial = true
				continue
			}
			// Low-authority navigation can connect already checked native hits.
			// It can never request new text, spend a fetch slot or grow the next hop.
			if v.Kind == "cites" || v.Kind == "explains_more" || v.Kind == "reading_note" {
				if len(available[v.Target]) == 0 {
					continue
				}
			}
			// Clause links matter only when the exact anchor clause reached this turn.
			// Test against native rows, before any expanded text can enter the pool.
			if v.AnchorChunkID != "" && !slices.Contains(available[a], v.AnchorChunkID) {
				continue
			}
			if v.RelationID != "" && len(available[a]) == 0 {
				partial = true
				continue
			}
			if native[[2]string{v.Target.KnowledgeBaseID, v.Target.DocumentID}] {
				if v.RelationID == "" {
					continue
				}
				if len(available[v.Target]) == 0 {
					partial = true
					continue
				}
			}
			candidates = append(candidates, path{a, v, g.tenant, gs})
		}
	}
	// Preserve the Host's priority across all anchor lists, not native rank order.
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].t.priority() < candidates[j].t.priority() })
	seen := map[[3]string]bool{}
	used := 0
	for _, p := range candidates {
		t := p.t.Target
		k := [3]string{t.KnowledgeBaseID, t.DocumentID, ""}
		if p.t.RelationID != "" {
			sourceKB := p.a.KnowledgeBaseID
			if p.t.Direction == "incoming" {
				sourceKB = t.KnowledgeBaseID
			}
			k = [3]string{sourceKB, p.t.RelationID, p.t.Kind}
		} else if len(available[t]) > 0 {
			continue
		}
		if seen[k] {
			continue
		}
		if len(seen) >= 3 {
			partial = true
			break
		}
		seen[k] = true
		if ctx.Err() != nil {
			unavailable = true
			break
		}
		// Re-use a verified chunk when both endpoints were already retrieved. Do
		// not duplicate the citation or lose the decision just because its document
		// is already present (possibly through a different clause).
		targetChunk := p.t.TargetChunkID
		if targetChunk == "" && len(available[t]) > 0 {
			targetChunk = available[t][0]
		}
		hintBytes := p.t.hintBytes()
		if used+hintBytes > 16<<10 {
			partial = true
			continue
		}
		stillCurrent := func() bool {
			ls, err := list(ctx, p.tenant, p.a, p.grants)
			if err != nil || len(ls.Targets) > 4 {
				unavailable = true
				return false
			}
			partial = partial || ls.Truncated
			if ctx.Err() != nil || !p.t.validFor(p.a) || !slices.Contains(ls.Targets, p.t) {
				partial = true
				return false
			}
			return true
		}
		if p.t.RelationID != "" && slices.Contains(available[t], targetChunk) {
			if stillCurrent() {
				out.Hints = append(out.Hints, p.t.hint(p.a, available[p.a][0], targetChunk))
				used += hintBytes
			}
			continue
		}
		rows, more, err := read(ctx, p.tenant, t.KnowledgeBaseID, t.DocumentID, targetChunk)
		if err != nil {
			unavailable = true
			continue
		}
		if len(rows) == 0 || len(rows) > 2 || targetChunk != "" && (len(rows) != 1 || rows[0] == nil || rows[0].ID != targetChunk) {
			partial = true
			continue
		}
		// Validate and strip every field before it can be rendered; never truncate the bytes being verified.
		var inputs []SourceInput
		var clean []*types.SearchResult
		chunks := map[string]bool{}
		size := hintBytes
		for i, r := range rows {
			if r == nil || !sourceID(r.ID) || chunks[r.ID] || r.KnowledgeBaseID != t.KnowledgeBaseID || r.KnowledgeID != t.DocumentID || r.ChunkType != "text" || r.Content == "" || r.ContentRewritten || strings.Contains(r.Content, "{{") || strings.Contains(r.KnowledgeTitle, "{{") || strings.Contains(r.KnowledgeFilename, "{{") {
				break
			}
			chunks[r.ID] = true
			size += len(r.Content) + len(r.KnowledgeTitle) + len(r.KnowledgeFilename)
			if size+used > 16<<10 {
				break
			}
			if i > 0 && (r.KnowledgeTitle != rows[0].KnowledgeTitle || r.KnowledgeFilename != rows[0].KnowledgeFilename) {
				break
			}
			add := func(field, ch string, v any) {
				inputs = append(inputs, SourceInput{DocumentID: t.DocumentID, ChunkID: ch, Field: field, ValueHash: SourceFieldHash(v)})
			}
			add("content", r.ID, r.Content)
			add("content_revision", r.ID, r.ContentRevision)
			if i == 0 {
				if r.KnowledgeTitle != "" {
					add("title", "", r.KnowledgeTitle)
				}
				if r.KnowledgeFilename != "" {
					add("file_name", "", r.KnowledgeFilename)
				}
			}
			clean = append(clean, &types.SearchResult{ID: r.ID, KnowledgeID: t.DocumentID, KnowledgeBaseID: t.KnowledgeBaseID, Content: r.Content, ContentRevision: r.ContentRevision, KnowledgeTitle: r.KnowledgeTitle, KnowledgeFilename: r.KnowledgeFilename, ChunkType: r.ChunkType, ChunkIndex: r.ChunkIndex})
		}
		if len(clean) != len(rows) {
			partial = true
			continue
		}
		ck, err := check(ctx, t.KnowledgeBaseID, inputs, query, question)
		if err != nil || ctx.Err() != nil {
			unavailable = true
			continue
		}
		if ck.Versions[t.DocumentID] != t.VersionID {
			partial = true
			continue
		}
		// Recheck the pinned relationship after reading. A revoked relationship must not promote body text.
		if !stillCurrent() {
			continue
		}
		if ck.Status == "project_required" {

			// A project-gated contextual reference is not itself an applicable rule.
			// Only a formal supplement can require clarification instead of answering from its parent.
			if p.t.Kind == "supplement" {
				out.ProjectRequired = true
				out.ProjectAnchors = append(out.ProjectAnchors, p.a)
			}
			partial = true
			continue
		}
		if ck.Status != "applied" && ck.Status != "checked_no_match" {
			unavailable = true
			continue
		}
		used += size
		out.Sources = append(out.Sources, RelatedSource{p.a, t, p.t.Kind, clean, ck})
		for _, r := range clean {
			available[t] = append(available[t], r.ID)
		}
		if p.t.RelationID != "" {
			out.Hints = append(out.Hints, p.t.hint(p.a, available[p.a][0], clean[0].ID))
		}
		partial = partial || more
	}
	// Apply one-document context only after the normal relationship budget,
	// never at the expense of a supplement, exception, conflict or user grant.
	// A second look validates the same status on the original pin. No peer reads.
	count := 0
	for _, r := range receipts {
		if ctx.Err() != nil || count >= 4 {
			partial = true
			break
		}
		again, err := list(ctx, r.tenant, r.hit.RelatedAnchor, r.grants)
		if err != nil || ctx.Err() != nil || len(again.SourceRoles) > 7 || len(again.Targets) > 4 {
			partial = true
			continue
		}
		partial = partial || again.Truncated
		for i, v := range r.roles {
			if slices.Contains(r.roles[:i], v) {
				continue
			}
			if v.instruction() == "" || !slices.Contains(again.SourceRoles, v) || count >= 4 || used+192 > 16<<10 {
				partial = true
				continue
			}
			out.Hints = append(out.Hints, RelatedHint{Source: r.hit, Kind: v.Kind, SourceStatus: v.Status})
			used += 192
			count++
		}
	}
	switch {
	case unavailable && len(out.Sources) == 0 && len(out.Hints) == 0:
		out.Status = "unavailable"
	case partial || unavailable:
		out.Status = "partial"
	case len(out.Sources) > 0 || len(out.Hints) > 0:
		out.Status = "checked"
	}
	return out
}

type relatedChunkReader interface {
	GetChunkByID(context.Context, uint64, string) (*types.Chunk, error)
	ListPagedChunksByKnowledgeID(context.Context, uint64, string, *types.Pagination, []types.ChunkType, []string, string, string, string, string, *bool) ([]*types.Chunk, int64, error)
}

func NewRelatedBodyReader(repo relatedChunkReader, get func(context.Context, uint64, string) (*types.Knowledge, error)) RelatedBodyReader {
	if repo == nil || get == nil {
		return nil
	}
	return func(ctx context.Context, t uint64, kb, id, pin string) ([]*types.SearchResult, bool, error) {
		allowed, e := AllowedDocumentsInScope(ctx, t, []string{kb}, []string{id})
		if e != nil || !allowed[id] {
			return nil, false, ErrUnattributed
		}
		d, e := get(ctx, t, id)
		if e != nil || d == nil || d.DeletedAt.Valid || d.ID != id || d.TenantID != t || d.KnowledgeBaseID != kb || d.EnableStatus != "enabled" || d.ParseStatus != types.ParseStatusCompleted {
			return nil, false, ErrUnattributed
		}
		var rows []*types.Chunk
		var n int64
		if pin != "" {
			// A clause may be on any page. Never substitute the first paragraph.
			r, err := repo.GetChunkByID(ctx, t, pin)
			if err != nil || r == nil || r.ID != pin {
				return nil, false, ErrUnattributed
			}
			rows, n = []*types.Chunk{r}, 1
		} else {
			yes := true
			rows, n, e = repo.ListPagedChunksByKnowledgeID(ctx, t, id, &types.Pagination{Page: 1, PageSize: 2}, []types.ChunkType{types.ChunkTypeText}, nil, "", "", "asc", "", &yes)
			if e != nil {
				return nil, false, e
			}
		}
		var out []*types.SearchResult
		for _, r := range rows {
			if r == nil || r.DeletedAt.Valid || r.TenantID != t || r.KnowledgeID != id || r.KnowledgeBaseID != kb || !r.IsEnabled || r.ChunkType != types.ChunkTypeText || (r.IndexStatus != "" && r.IndexStatus != "ready") {
				return nil, false, ErrUnattributed
			}
			out = append(out, &types.SearchResult{ID: r.ID, KnowledgeID: id, KnowledgeBaseID: kb, Content: r.Content, ContentRevision: r.ContentRevision, KnowledgeTitle: d.Title, KnowledgeFilename: d.FileName, ChunkIndex: r.ChunkIndex, ChunkType: string(r.ChunkType)})
		}
		return out, n > int64(len(out)), nil
	}
}
