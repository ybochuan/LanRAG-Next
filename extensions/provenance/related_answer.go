package provenance

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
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
	Target RelatedAnchor `json:"target"`
	Kind   string        `json:"kind"`
}
type relatedList struct {
	Targets   []relatedTarget `json:"targets"`
	Truncated bool            `json:"truncated"`
}

// This endpoint accepts only the native Core's server-side read grant. It returns
// pins, never titles, snippets, download URLs or text. Native Core separately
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
	rows, e := tx.QueryContext(ctx, answerRelatedSQL, strconv.FormatUint(s.TenantID, 10), s.KnowledgeBaseID, q.Document, q.Version, string(grants))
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
	return out, rows.Err()
}

// A declared supplement is discovered from its parent. The declaration must
// still own the projected edge. Formal business relations can be traversed
// in either direction, but only from the original hit, never a generated hit.
const answerRelatedSQL = `WITH
 anchor AS (SELECT f.tenant_id tn,f.knowledge_base_id kb,f.document_id doc,f.current_version_node_id v
 FROM ext_document_version_family f JOIN ext_lifecycle_current lc USING(tenant_id,knowledge_base_id,document_id)
 WHERE f.tenant_id=?1 AND f.knowledge_base_id=?2 AND f.document_id=?3 AND f.current_version_node_id=?4 AND lc.state='active'),
 grants AS (SELECT value g FROM json_each(?5)),
 parents(tn,kb,doc,decl,version) AS (
 SELECT p.tenant_id,p.knowledge_base_id,p.document_id,p.declaration_id,e.from_node_id FROM anchor a
 JOIN ext_supplement_parents p ON (p.tenant_id,p.knowledge_base_id,p.parent_document_id,p.parent_version_node_id)=(a.tn,a.kb,a.doc,a.v)
 JOIN ext_supplement_edge_facts fact USING(tenant_id,knowledge_base_id,document_id,declaration_id,parent_document_id)
 JOIN ext_lineage_edge e ON (e.tenant_id,e.knowledge_base_id,e.edge_id,e.to_node_id,e.edge_type)=(p.tenant_id,p.knowledge_base_id,fact.edge_id,a.v,'supplements')
 UNION ALL
 SELECT p.tenant_id,p.knowledge_base_id,p.document_id,p.declaration_id,e.source_node_id FROM anchor a
 JOIN ext_supplement_cross_parents p ON (p.tenant_id,p.parent_knowledge_base_id,p.parent_document_id,p.parent_version_node_id)=(a.tn,a.kb,a.doc,a.v)
 JOIN ext_supplement_cross_edge_facts fact USING(tenant_id,knowledge_base_id,document_id,declaration_id,parent_knowledge_base_id,parent_document_id)
 JOIN ext_supplement_cross_edges e ON (e.tenant_id,e.source_knowledge_base_id,e.edge_id,e.target_knowledge_base_id,e.target_node_id,e.edge_type)=(a.tn,p.knowledge_base_id,fact.cross_edge_id,a.kb,a.v,'supplements')
 ),
 candidate(tn,kb,doc,v,priority) AS (
 SELECT p.tn,p.kb,p.doc,p.version,0 FROM parents p
 JOIN ext_supplement_current c ON (c.tenant_id,c.knowledge_base_id,c.document_id,c.declaration_id)=(p.tn,p.kb,p.doc,p.decl)
 JOIN ext_supplement_declarations d ON (d.tenant_id,d.knowledge_base_id,d.document_id,d.declaration_id,d.revision,d.child_version_node_id,d.status)=(p.tn,p.kb,p.doc,p.decl,c.revision,p.version,'active')
 UNION ALL
 SELECT a.tn,CASE WHEN r.knowledge_base_id=a.kb AND r.document_id=a.doc THEN r.target_knowledge_base_id ELSE r.knowledge_base_id END,
 CASE WHEN r.knowledge_base_id=a.kb AND r.document_id=a.doc THEN r.target_document_id ELSE r.document_id END,
 CASE WHEN r.knowledge_base_id=a.kb AND r.document_id=a.doc THEN r.target_version_id ELSE r.source_version_id END,1
 FROM anchor a JOIN ext_document_relations r ON r.tenant_id=a.tn AND
 ((r.knowledge_base_id,r.document_id,r.source_version_id)=(a.kb,a.doc,a.v) OR (r.target_knowledge_base_id,r.target_document_id,r.target_version_id)=(a.kb,a.doc,a.v))
 WHERE r.status='active' AND r.edge_type IN ('amends','interprets','related_to') AND
 (EXISTS(SELECT 1 FROM ext_business_audit au WHERE (au.tenant_id,au.knowledge_base_id,au.aggregate_id,au.revision,au.status)=(r.tenant_id,r.knowledge_base_id,r.relation_id,r.revision,'active') AND (au.action='relation_confirm' OR (au.action='relation_declare' AND r.edge_type<>'related_to')))
 OR EXISTS(SELECT 1 FROM ext_family_suggestions sg WHERE (sg.tenant_id,sg.knowledge_base_id,sg.applied_id,sg.edge_type,sg.source_version_id,sg.target_version_id,sg.status)=(r.tenant_id,r.knowledge_base_id,r.relation_id,r.edge_type,r.source_version_id,r.target_version_id,'confirmed')))
 )
 SELECT t.kb,t.doc,t.v,MIN(t.priority) priority FROM candidate t
 JOIN ext_document_version_family f ON (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)=(t.tn,t.kb,t.doc,t.v)
 JOIN ext_lifecycle_current l ON (l.tenant_id,l.knowledge_base_id,l.document_id,l.state)=(t.tn,t.kb,t.doc,'active')
 WHERE (t.kb,t.doc)<>(?2,?3) AND EXISTS(SELECT 1 FROM grants WHERE json_extract(g,'$.kb')=t.kb AND (json_extract(g,'$.whole')=1 OR t.doc IN (SELECT value FROM json_each(g,'$.docs'))))
 GROUP BY t.kb,t.doc,t.v ORDER BY priority,t.kb,t.doc,t.v LIMIT 5`
