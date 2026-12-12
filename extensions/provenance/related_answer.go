package provenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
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
	Roles     bool           `json:"-"`
	Semantics bool           `json:"-"`
	Document  string         `json:"document"`
	Version   string         `json:"version"`
	Grants    []relatedGrant `json:"grants"`
}
type relatedTarget struct {
	EffectiveAtMS int64         `json:"effective_at_ms,omitempty"`
	Direction     string        `json:"direction,omitempty"`
	RelationID    string        `json:"relation_id,omitempty"`
	Revision      int64         `json:"revision,omitempty"`
	AnchorChunkID string        `json:"anchor_chunk_id,omitempty"`
	TargetChunkID string        `json:"target_chunk_id,omitempty"`
	AppliesWhen   string        `json:"applies_when,omitempty"`
	Resolution    string        `json:"resolution,omitempty"`
	DecisionNote  string        `json:"decision_note,omitempty"`
	Target        RelatedAnchor `json:"target"`
	Kind          string        `json:"kind"`
}
type relatedList struct {
	SourceRoles []AnswerSourceRole `json:"source_roles,omitempty"`
	Targets     []relatedTarget    `json:"targets"`
	Truncated   bool               `json:"truncated"`
}

// This endpoint accepts only the native Core's server-side read grant. It returns
// pins and, for opt-in clients, reviewed relation metadata, never document
// titles, snippets, download URLs or document bodies. Native Core separately
// reads and hashes each actual chunk against its pinned, effective source.
func (s *HTTPServer) answerRelatedTargets(ctx context.Context, scope Scope, q *relatedRequest) (relatedList, error) {
	var out relatedList
	if q == nil || !id(q.Document) || !id(q.Version) || len(q.Grants) == 0 || len(q.Grants) > 64 {
		return out, ErrInvalid
	}
	allowed := false
	cnt := 0
	seen := map[string]bool{}
	req := *q
	req.Grants = nil
	for _, g := range q.Grants {
		if !id(g.KB) || seen[g.KB] || g.Whole && len(g.Docs) > 0 || !g.Whole && len(g.Docs) == 0 {
			return out, ErrInvalid
		}
		seen[g.KB] = true
		for _, d := range g.Docs {
			if !id(d) {
				return out, ErrInvalid
			}
		}
		cnt += len(g.Docs)
		if cnt > 256 {
			return out, ErrInvalid
		}
		if !s.scopes[Scope{scope.TenantID, g.KB}] || s.correctionKBs != nil && !slices.Contains(s.correctionKBs, g.KB) {
			continue
		}
		req.Grants = append(req.Grants, g)
		if scope.KnowledgeBaseID == g.KB && (g.Whole || slices.Contains(g.Docs, q.Document)) {
			allowed = true
		}
	}
	if !allowed {
		return out, ErrEvidence
	}
	ctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	err := s.runs.db.View(ctx, func(tx *sql.Tx) error { var e error; out, e = queryRelatedTargets(ctx, tx, scope, req); return e })
	return out, err
}
func queryRelatedTargets(ctx context.Context, tx *sql.Tx, s Scope, q relatedRequest) (relatedList, error) {
	var out relatedList
	grants, e := json.Marshal(q.Grants)
	if e != nil {
		return out, e
	}
	rows, e := tx.QueryContext(ctx, answerRelatedSQL, strconv.FormatUint(s.TenantID, 10), s.KnowledgeBaseID, q.Document, q.Version, string(grants), q.Roles)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var v relatedTarget
		var priority int
		if e := rows.Scan(&v.Target.KnowledgeBaseID, &v.Target.DocumentID, &v.Target.VersionID, &priority); e != nil {
			return relatedList{}, e
		}
		if len(out.Targets) == 4 {
			out.Truncated = true
			break
		}
		v.Kind = "context"
		if priority == 0 {
			v.Kind = "supplement"
		}
		out.Targets = append(out.Targets, v)
	}
	if err := rows.Err(); err != nil {
		return relatedList{}, err
	}
	if !q.Semantics {
		return out, nil
	}
	if err := rows.Close(); err != nil {
		return relatedList{}, err
	}
	return semanticTargets(ctx, tx, s, q, out)
}

// semanticTargets runs in the same snapshot as legacy discovery. Keep formal
// supplements first and preserve separate clause identities, even if several
// clauses share a document. Review metadata never replaces body verification.
func semanticTargets(ctx context.Context, tx *sql.Tx, s Scope, q relatedRequest, base relatedList) (relatedList, error) {
	var grant relatedGrant
	for _, g := range q.Grants {
		if g.KB == s.KnowledgeBaseID {
			grant = g
			break
		}
	}
	docs, err := json.Marshal(grant.Docs)
	if err != nil {
		return relatedList{}, err
	}

	// Old clients opt in only to clause semantics. New clients receive
	// reviewed, directional roles instead of generic context; similarity
	// stays discoverable solely in MCP, never as an extra source here.
	query := `SELECT * FROM (SELECT ?2 AS peer_kb,peer,peer_version,edge_type,direction,relation_id,revision,anchor_chunk,peer_chunk,
        applies_when,resolution,decision_note,0 AS due FROM (` + store.AnswerRelationsSQL + `)
        WHERE anchor_version=?5 AND (?6 OR peer IN (SELECT value FROM json_each(?7)))`
	args := []any{strconv.FormatUint(s.TenantID, 10), s.KnowledgeBaseID, q.Document, time.Now().UnixMilli(), q.Version, grant.Whole, string(docs)}
	if q.Roles {
		grantJSON, err := json.Marshal(q.Grants)
		if err != nil {
			return relatedList{}, err
		}
		args = append(args, string(grantJSON))
		query += ` UNION ALL SELECT peer_kb,peer,peer_version,edge_type,direction,relation_id,revision,'','','','','',effective_at_ms
          FROM (` + store.AnswerDocumentRolesSQL + `) roles WHERE anchor_version=?5 AND EXISTS (
          SELECT 1 FROM json_each(?8) g WHERE json_extract(g.value,'$.kb')=roles.peer_kb AND
          (json_extract(g.value,'$.whole')=1 OR roles.peer IN (SELECT value FROM json_each(g.value,'$.docs'))))`
	}
	query += `) ORDER BY CASE edge_type WHEN 'conflicts_with' THEN 0 WHEN 'exception_to' THEN 1
        WHEN 'repeals' THEN 2 WHEN 'amends' THEN 3 WHEN 'implements' THEN 4 WHEN 'template_for' THEN 5
        WHEN 'interprets' THEN 6 WHEN 'cites' THEN 7 WHEN 'explains_more' THEN 8 ELSE 9 END,
        peer_kb,peer,anchor_chunk,peer_chunk,relation_id LIMIT 5`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return relatedList{}, err
	}
	defer rows.Close()
	pos := 0
	for pos < len(base.Targets) && base.Targets[pos].Kind == "supplement" {
		pos++
	}
	var additions []relatedTarget
	for rows.Next() {
		var v relatedTarget
		if err := rows.Scan(&v.Target.KnowledgeBaseID, &v.Target.DocumentID, &v.Target.VersionID, &v.Kind, &v.Direction, &v.RelationID, &v.Revision, &v.AnchorChunkID, &v.TargetChunkID, &v.AppliesWhen, &v.Resolution, &v.DecisionNote, &v.EffectiveAtMS); err != nil {
			return relatedList{}, err
		}
		additions = append(additions, v)
	}
	if err := rows.Err(); err != nil {
		return relatedList{}, err
	}
	if err := rows.Close(); err != nil {
		return relatedList{}, err
	}
	if q.Roles && grant.Whole {
		base.SourceRoles, err = AnswerSourceRolesTx(ctx, tx, s, q.Document, q.Version)
		if err != nil {
			return relatedList{}, err
		}
	}
	base.Targets = slices.Insert(base.Targets, pos, additions...)
	if len(base.Targets) > 4 {
		base.Truncated = true
		base.Targets = base.Targets[:4]
	}
	return base, nil
}

// A declared supplement is discovered from its parent. The declaration must
// still own the projected edge. Formal business relations can be traversed
// in either direction, but only from the original hit, never a generated hit.
const answerRelatedSQL = `WITH
 anchor AS (SELECT f.tenant_id tn,f.knowledge_base_id kb,f.document_id doc,f.current_version_node_id v
 FROM ext_document_version_family f JOIN ext_lifecycle_current lc USING(tenant_id,knowledge_base_id,document_id)
 WHERE f.tenant_id=?1 AND f.knowledge_base_id=?2 AND f.document_id=?3 AND f.current_version_node_id=?4 AND lc.state='active'),
 grants AS (SELECT value g FROM json_each(?5)),
 ` + store.AnswerSupplementsCTE + `,
 candidate(tn,kb,doc,v,priority) AS (
 SELECT tn,kb,doc,v,0 FROM declared_supplements
 UNION ALL
 SELECT a.tn,CASE WHEN r.knowledge_base_id=a.kb AND r.document_id=a.doc THEN r.target_knowledge_base_id ELSE r.knowledge_base_id END,
 CASE WHEN r.knowledge_base_id=a.kb AND r.document_id=a.doc THEN r.target_document_id ELSE r.document_id END,
 CASE WHEN r.knowledge_base_id=a.kb AND r.document_id=a.doc THEN r.target_version_id ELSE r.source_version_id END,1
 FROM anchor a JOIN ext_document_relations r ON r.tenant_id=a.tn AND
 ((r.knowledge_base_id,r.document_id,r.source_version_id)=(a.kb,a.doc,a.v) OR (r.target_knowledge_base_id,r.target_document_id,r.target_version_id)=(a.kb,a.doc,a.v))
 WHERE NOT ?6 AND r.status='active' AND r.edge_type IN ('amends','interprets','related_to') AND
 (EXISTS(SELECT 1 FROM ext_business_audit au WHERE (au.tenant_id,au.knowledge_base_id,au.aggregate_id,au.revision,au.status)=(r.tenant_id,r.knowledge_base_id,r.relation_id,r.revision,'active') AND (au.action='relation_confirm' OR (au.action='relation_declare' AND r.edge_type<>'related_to')))
 OR EXISTS(SELECT 1 FROM ext_family_suggestions sg WHERE (sg.tenant_id,sg.knowledge_base_id,sg.applied_id,sg.edge_type,sg.source_version_id,sg.target_version_id,sg.status)=(r.tenant_id,r.knowledge_base_id,r.relation_id,r.edge_type,r.source_version_id,r.target_version_id,'confirmed')))
 )
 SELECT t.kb,t.doc,t.v,MIN(t.priority) priority FROM candidate t
 JOIN ext_document_version_family f ON (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)=(t.tn,t.kb,t.doc,t.v)
 JOIN ext_lifecycle_current l ON (l.tenant_id,l.knowledge_base_id,l.document_id,l.state)=(t.tn,t.kb,t.doc,'active')
 WHERE (t.kb,t.doc)<>(?2,?3) AND EXISTS(SELECT 1 FROM grants WHERE json_extract(g,'$.kb')=t.kb AND (json_extract(g,'$.whole')=1 OR t.doc IN (SELECT value FROM json_each(g,'$.docs'))))
 GROUP BY t.kb,t.doc,t.v ORDER BY priority,t.kb,t.doc,t.v LIMIT 5`
