package store

import "strings"

// AnswerEligibleCTE requires a current and effective version in this tenant. Bind tenant at ?1 and Unix ms at ?4.
var AnswerEligibleCTE = `  eligible AS NOT MATERIALIZED (
    SELECT c.knowledge_base_id AS kb,c.document_id AS doc,f.current_version_node_id AS v
    FROM ext_clause_eligible_documents c
    JOIN ext_document_version_family f USING(tenant_id,knowledge_base_id,document_id)
    JOIN ext_document_version v ON (v.tenant_id,v.knowledge_base_id,v.document_id,v.version_node_id)=
                                  (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)
    JOIN ext_source_snapshot_evidence ss ON (ss.tenant_id,ss.knowledge_base_id,ss.version_node_id)=
                                  (v.tenant_id,v.knowledge_base_id,v.version_node_id)
    WHERE c.tenant_id=?1 AND NOT ` + PublicationTargetPendingSQL + ` AND NOT ` + strings.Replace(FamilyReplacementDueSQL, "?", "?4", 1) + `
      AND NOT EXISTS (SELECT 1 FROM ext_document_availability av WHERE
         (av.tenant_id,av.knowledge_base_id,av.document_id)=(c.tenant_id,c.knowledge_base_id,c.document_id) AND av.status<>'active')
  )`

// RepealDeclarationSQL authenticates the parties and scheduled date of notice r.
const RepealDeclarationSQL = `EXISTS(SELECT 1 FROM ext_business_audit a WHERE
          (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status)=
          (r.tenant_id,r.knowledge_base_id,r.notice_id,'repeal_create',1,'pending_review')
          AND json_extract(a.payload_json,'$.payload.document_id')=r.document_id
          AND json_extract(a.payload_json,'$.payload.target_document_id')=r.target_document_id
          AND EXISTS (SELECT 1 FROM json_each(a.payload_json,'$.payload') dt
            WHERE dt.key='effective_at' AND dt.type='text'
            -- Go UnixMilli truncates; SQLite rounds any extra decimal places.
            AND round(unixepoch(CASE WHEN substr(dt.value,20,1)='.' AND substr(dt.value,24,1) GLOB '[0-9]'
               THEN substr(dt.value,1,23)||CASE WHEN substr(dt.value,-1)='Z' THEN 'Z' ELSE substr(dt.value,-6) END
               ELSE dt.value END,'subsec')*1000)=r.effective_at_ms))`

// AnswerDocumentRolesSQL returns one-hop routing receipts, not a grant to read.
// Bind tenant, anchor KB, document, now (Unix milliseconds). The caller must
// intersect its native scope before any limit. Navigation must not acquire
// lifecycle semantics. A scheduled notice is NOT proof that repeal has occurred.
var AnswerDocumentRolesSQL = `WITH
` + AnswerEligibleCTE + `,
  edges(id,revision,kb,doc,v,tail_kb,tail_doc,tail_v,kind,due,confidence) AS (
    SELECT r.relation_id,r.revision,r.knowledge_base_id,r.document_id,r.source_version_id,
           r.target_knowledge_base_id,r.target_document_id,r.target_version_id,r.edge_type,0,r.confidence
    FROM ext_document_relations r
    WHERE r.tenant_id=?1 AND r.status='active' AND r.revision=1
      AND ((r.knowledge_base_id,r.document_id)=(?2,?3) OR (r.target_knowledge_base_id,r.target_document_id)=(?2,?3))
      AND ((r.edge_type IN ('cites','explains_more','reading_note') AND r.knowledge_base_id=r.target_knowledge_base_id)
        OR (r.edge_type IN ('amends','interprets') AND (
            (r.knowledge_base_id=r.target_knowledge_base_id AND EXISTS (
                SELECT 1 FROM ext_lineage_edge e WHERE
                 (e.tenant_id,e.knowledge_base_id,e.edge_id,e.from_node_id,e.to_node_id,e.edge_type,e.edge_class)=
                 (r.tenant_id,r.knowledge_base_id,r.edge_id,r.source_version_id,r.target_version_id,r.edge_type,'governance_critical')))
            OR (r.knowledge_base_id<>r.target_knowledge_base_id AND EXISTS (
                SELECT 1 FROM ext_lineage_edge_cross_kb e WHERE
                 (e.tenant_id,e.source_knowledge_base_id,e.edge_id,e.source_node_id,e.target_knowledge_base_id,e.target_node_id,e.edge_type,e.edge_class)=
                 (r.tenant_id,r.knowledge_base_id,r.cross_edge_id,r.source_version_id,r.target_knowledge_base_id,r.target_version_id,r.edge_type,'governance_critical'))))))
      AND (EXISTS (SELECT 1 FROM ext_business_audit a
          WHERE (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status)=
                (r.tenant_id,r.knowledge_base_id,r.relation_id,'relation_declare',r.revision,'active')
            AND json_extract(a.payload_json,'$.payload.edge_type')=r.edge_type
            AND json_extract(a.payload_json,'$.payload.document_id')=r.document_id
            AND json_extract(a.payload_json,'$.payload.target_document_id')=r.target_document_id
            AND coalesce(nullif(json_extract(a.payload_json,'$.payload.target_knowledge_base_id'),''),r.knowledge_base_id)=r.target_knowledge_base_id)
        OR (r.knowledge_base_id=r.target_knowledge_base_id AND r.edge_type IN ('amends','interprets') AND EXISTS(
            SELECT 1 FROM ext_family_suggestions s WHERE
               (s.tenant_id,s.knowledge_base_id,s.applied_id,s.kind,s.edge_type,s.document_id,s.source_version_id,s.target_document_id,s.target_version_id,s.status)=
               (r.tenant_id,r.knowledge_base_id,r.relation_id,'relationship',r.edge_type,r.document_id,r.source_version_id,r.target_document_id,r.target_version_id,'confirmed'))))
    UNION ALL
    SELECT r.notice_id,r.revision,r.knowledge_base_id,r.document_id,r.source_version_id,
           r.knowledge_base_id,r.target_document_id,r.target_version_id,'repeals',r.effective_at_ms,1
    FROM ext_repeal_notices r
    WHERE r.tenant_id=?1 AND r.knowledge_base_id=?2 AND ?3 IN (r.document_id,r.target_document_id)
      AND r.status='scheduled' AND r.revision=2 AND r.effective_at_ms>?4
      AND ` + RepealDeclarationSQL + `
      AND EXISTS(SELECT 1 FROM ext_business_audit a WHERE
          (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status)=
          (r.tenant_id,r.knowledge_base_id,r.notice_id,'repeal_approve',r.revision,'scheduled'))
  )
  SELECT e.id AS relation_id,e.revision,e.kind AS edge_type,e.kb AS source_kb,e.due AS effective_at_ms, e.confidence AS confidence,
         CASE WHEN (e.kb,e.doc)=(?2,?3) THEN 'outgoing' ELSE 'incoming' END AS direction,
         CASE WHEN (e.kb,e.doc)=(?2,?3) THEN e.tail_kb ELSE e.kb END AS peer_kb,
         CASE WHEN (e.kb,e.doc)=(?2,?3) THEN e.tail_doc ELSE e.doc END AS peer,
         CASE WHEN (e.kb,e.doc)=(?2,?3) THEN e.v ELSE e.tail_v END AS anchor_version,
         CASE WHEN (e.kb,e.doc)=(?2,?3) THEN e.tail_v ELSE e.v END AS peer_version
  FROM edges e
  JOIN eligible src ON (src.kb,src.doc,src.v)=(e.kb,e.doc,e.v)
  JOIN eligible dst ON (dst.kb,dst.doc,dst.v)=(e.tail_kb,e.tail_doc,e.tail_v)`

// AnswerSupplementsCTE takes a scoped current anchor(tn,kb,doc,v). An
// authoritative supplement needs both the active declaration and its exact
// projected edge. Callers still check the child's current head, grants and
// lifecycle before exposing a download or reading the child.
const AnswerSupplementsCTE = `
 parents(tn,kb,doc,decl,version) AS (
 SELECT p.tenant_id,p.knowledge_base_id,p.document_id,p.declaration_id,e.from_node_id FROM anchor a
 JOIN ext_supplement_parents p ON (p.tenant_id,p.knowledge_base_id,p.parent_document_id,p.parent_version_node_id)=(a.tn,a.kb,a.doc,a.v)
 JOIN ext_supplement_edge_facts fact USING(tenant_id,knowledge_base_id,document_id,declaration_id,parent_document_id)
 JOIN ext_lineage_edge e ON (e.tenant_id,e.knowledge_base_id,e.edge_id,e.to_node_id,e.edge_type)=(p.tenant_id,p.knowledge_base_id,fact.edge_id,a.v,'supplements') AND e.edge_class='governance_critical'
 UNION ALL
 SELECT p.tenant_id,p.knowledge_base_id,p.document_id,p.declaration_id,e.source_node_id FROM anchor a
 JOIN ext_supplement_cross_parents p ON (p.tenant_id,p.parent_knowledge_base_id,p.parent_document_id,p.parent_version_node_id)=(a.tn,a.kb,a.doc,a.v)
 JOIN ext_supplement_cross_edge_facts fact USING(tenant_id,knowledge_base_id,document_id,declaration_id,parent_knowledge_base_id,parent_document_id)
 JOIN ext_supplement_cross_edges e ON (e.tenant_id,e.source_knowledge_base_id,e.edge_id,e.target_knowledge_base_id,e.target_node_id,e.edge_type)=(a.tn,p.knowledge_base_id,fact.cross_edge_id,a.kb,a.v,'supplements')
 ),
 declared_supplements(tn,kb,doc,v) AS (
 SELECT p.tn,p.kb,p.doc,p.version FROM parents p
 JOIN ext_supplement_current c ON (c.tenant_id,c.knowledge_base_id,c.document_id,c.declaration_id)=(p.tn,p.kb,p.doc,p.decl)
 JOIN ext_supplement_declarations d ON (d.tenant_id,d.knowledge_base_id,d.document_id,d.declaration_id,d.revision,d.child_version_node_id,d.status)=(p.tn,p.kb,p.doc,p.decl,c.revision,p.version,'active')
 )`
