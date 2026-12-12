package provenance

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/parser"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// AnswerSourceRole is a fact about the current hit itself. It deliberately
// carries no counterpart identity, old text or download capability.
type AnswerSourceRole struct {
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

// AnswerSourceRolesTx requires an already-authorized whole-library grant.
// Model calls pin the exact version. Read-only MCP discovery may use the
// current version only and never receives an archive or a version redirect.
func AnswerSourceRolesTx(ctx context.Context, tx *sql.Tx, s Scope, doc, version string) ([]AnswerSourceRole, error) {
	rows, err := tx.QueryContext(ctx, sourceRolesSQL, strconv.FormatUint(s.TenantID, 10), s.KnowledgeBaseID, doc, time.Now().UnixMilli(), version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []AnswerSourceRole
	var identity, input, output string
	for rows.Next() {
		var r AnswerSourceRole
		var key, src, artifact string
		if err := rows.Scan(&r.Kind, &r.Status, &key, &src, &artifact); err != nil {
			return nil, err
		}
		if r.Kind == "rendition_of" {
			identity, input, output = key, src, artifact
			continue
		}
		roles = append(roles, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// Only a small, durable parser receipt may support a no-extra-vote
	// warning. Never stream artifact bytes to the model or fetch a new file.
	if identity != "" {
		a, e := parser.ReadRenditionTx(ctx, tx, s.TenantID, s.KnowledgeBaseID, doc, identity)
		if e == nil && a.SourceSHA256 == input && a.SHA256 == output {
			roles = append(roles, AnswerSourceRole{"rendition_of", "binding_only"})
		}
	}
	return roles, ctx.Err()
}

// A raw edge (in particular merged_into, for which there is no publication
// writer) is not a completed transition. Require the execution receipt AND
// latest retirement event for the old pin. One split part never asserts that
// the other parts are published. Projection roles do not assert authority.
var sourceRolesSQL = `WITH ` + store.AnswerEligibleCTE + `,
 anchor AS (SELECT * FROM eligible WHERE kb=?2 AND doc=?3 AND (?5='' OR v=?5)),
 retired AS NOT MATERIALIZED (
   SELECT c.document_id AS doc,f.current_version_node_id AS v,c.state,e.event_id,e.reason
   FROM ext_lifecycle_current c
   JOIN ext_document_version_family f USING(tenant_id,knowledge_base_id,document_id)
   JOIN ext_document_version v ON (v.tenant_id,v.knowledge_base_id,v.document_id,v.version_node_id)=
                      (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)
   JOIN ext_source_snapshot_evidence ss USING(tenant_id,knowledge_base_id,version_node_id)
   JOIN ext_lifecycle_events e ON (e.tenant_id,e.knowledge_base_id,e.document_id,e.event_id,e.to_state)=
                         (c.tenant_id,c.knowledge_base_id,c.document_id,c.last_event_id,c.state)
   WHERE c.tenant_id=?1 AND c.knowledge_base_id=?2 AND c.state IN ('archived','superseded')
     AND NOT EXISTS(SELECT 1 FROM ext_lifecycle_events x WHERE (x.tenant_id,x.knowledge_base_id,x.document_id)=(c.tenant_id,c.knowledge_base_id,c.document_id) AND x.sequence>e.sequence)
     AND NOT EXISTS(SELECT 1 FROM ext_document_availability av WHERE
      (av.tenant_id,av.knowledge_base_id,av.document_id)=(c.tenant_id,c.knowledge_base_id,c.document_id) AND av.status<>'active')
 ),
 audit AS NOT MATERIALIZED (SELECT aggregate_id,action,revision,status FROM ext_business_audit WHERE tenant_id=?1 AND knowledge_base_id=?2),
 published AS NOT MATERIALIZED (
   SELECT p.proposal_id,p.publication_key,a.v,old.v AS old_v,old.doc AS old_doc,old.event_id,old.reason FROM anchor a
   JOIN ext_revision_proposals p ON (p.tenant_id,p.knowledge_base_id,p.target_document_id,p.status)=(?1,?2,a.doc,'published')
   JOIN retired old ON (old.doc,old.v,old.state)=(p.source_document_id,p.source_version_id,'superseded')
   JOIN audit au ON (au.aggregate_id,au.action,au.revision,au.status)=(p.proposal_id,'revision_published',p.revision,'published')
   WHERE p.published_at IS NOT NULL AND julianday(p.published_at)<=julianday('now')
 ),
 edges AS NOT MATERIALIZED (
   SELECT edge_id,from_node_id AS src,to_node_id AS dst,edge_type AS kind
   FROM ext_lineage_edge WHERE tenant_id=?1 AND knowledge_base_id=?2
 ),
 facts(kind,status) AS (
   SELECT 'repeals','applied' FROM anchor a
   JOIN ext_repeal_notices r ON (r.tenant_id,r.knowledge_base_id,r.document_id,r.source_version_id,r.status)=(?1,?2,a.doc,a.v,'applied')
   JOIN retired old ON (old.doc,old.v,old.event_id,old.reason,old.state)=(r.target_document_id,r.target_version_id,r.applied_event_id,'repeal_effective','archived')
   JOIN audit au ON (au.aggregate_id,au.action,au.revision)=(r.notice_id,'repeal_approve',2)
   WHERE r.effective_at_ms<=?4 AND r.applied_event_id='repeal-'||r.notice_id AND julianday(r.applied_at)<=julianday('now')
    AND ` + store.RepealDeclarationSQL + `
    AND ((r.revision=2 AND au.status='applied') OR (r.revision=3 AND au.status='scheduled' AND EXISTS(
     SELECT 1 FROM audit app WHERE (app.aggregate_id,app.action,app.revision,app.status)=(r.notice_id,'repeal_apply',3,'applied'))))
   UNION
   SELECT 'supersedes','published' FROM published p
   JOIN edges e ON (e.src,e.dst,e.kind)=(p.v,p.old_v,'supersedes')
   WHERE p.event_id='revision-'||p.publication_key AND p.reason='revision_published'
    AND NOT EXISTS(SELECT 1 FROM ext_revision_split_parts part WHERE (part.tenant_id,part.knowledge_base_id,part.proposal_id)=(?1,?2,p.proposal_id))
   UNION
   SELECT 'supersedes','applied' FROM anchor a
   JOIN ext_business_document_family_heads h ON (h.tenant_id,h.knowledge_base_id,h.document_id,h.version_node_id)=(?1,?2,a.doc,a.v)
   JOIN ext_family_replacements r USING(tenant_id,knowledge_base_id,business_family_id,replacement_id)
   JOIN retired old ON (old.doc,old.v,old.event_id,old.reason,old.state)=(r.old_document_id,r.old_version_node_id,r.applied_event_id,'family_replacement_effective','superseded')
   JOIN edges e ON (e.src,e.dst,e.kind,e.edge_id)=(a.v,old.v,'supersedes',r.applied_event_id)
   JOIN audit au ON (au.aggregate_id,au.revision,au.status)=(r.replacement_id,r.revision,'applied')
   WHERE (r.new_document_id,r.new_version_node_id,r.status)=(a.doc,a.v,'applied') AND r.effective_at_ms<=?4
    AND julianday(r.applied_at)<=julianday('now') AND au.action IN ('family_replace_apply','family_replace_approve')
   UNION
   SELECT 'split_from','published' FROM published p
   JOIN ext_revision_split_parts part ON (part.tenant_id,part.knowledge_base_id,part.proposal_id,part.target_version_id)=(?1,?2,p.proposal_id,p.v)
   JOIN ext_revision_split_batches b USING(tenant_id,knowledge_base_id,batch_id)
   WHERE (b.source_document_id,b.source_version_id,b.status)=(p.old_doc,p.old_v,'approved') AND b.first_proposal_id IS NOT NULL
      AND p.event_id='split-'||b.batch_id AND p.reason='split_first_published'
   UNION
   SELECT 'derived_from','projection_only' FROM anchor a JOIN edges e ON (e.src,e.kind)=(a.v,'derived_from')
   JOIN eligible target ON (target.kb,target.v)=(a.kb,e.dst) AND target.doc<>a.doc
   UNION
   SELECT 'derived_from','projection_source' FROM anchor a JOIN edges e ON (e.dst,e.kind)=(a.v,'derived_from')
   JOIN eligible src ON (src.kb,src.v)=(a.kb,e.src) AND src.doc<>a.doc
 ),
 converted AS (
   SELECT b.identity_key,b.source_sha256,b.artifact_sha256 FROM anchor x
   JOIN ext_parser_rendition_bindings b ON (b.tenant_id,b.knowledge_base_id,b.document_id,b.source_version_id)=(?1,?2,x.doc,x.v)
   JOIN ext_lineage_node n ON (n.tenant_id,n.knowledge_base_id,n.node_id,n.node_type,n.native_id)=(?1,?2,b.artifact_node_id,'parser_artifact',b.identity_key)
   JOIN ext_parser_artifacts a ON (a.identity_key,a.tenant_id,a.knowledge_base_id,a.doc_id,a.sha256)=(b.identity_key,?1,?2,x.doc,b.artifact_sha256)
   JOIN ext_parser_documents d ON (d.identity_key,d.tenant_id,d.knowledge_base_id,d.doc_id)=(b.identity_key,?1,?2,x.doc)
   JOIN ext_parser_jobs j ON (j.identity_key,j.job_key)=(b.identity_key,a.job_key)
   WHERE length(a.middle_json) BETWEEN 1 AND 262144 AND length(d.snapshot)<=262144 AND length(j.receipt)<=16384
   ORDER BY b.bound_at DESC,b.identity_key LIMIT 1)
 SELECT kind,status,'','','' FROM facts
 UNION ALL SELECT 'rendition_of','binding_only',identity_key,source_sha256,artifact_sha256 FROM converted`
