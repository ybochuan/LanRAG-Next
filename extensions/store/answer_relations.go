package store

// AnswerRelationsSQL reads one-hop reviewed business relations. Bind tenant,
// KB, anchor document, then now (Unix ms). These four relations are local to
// one KB by construction. Incoming means the other end is the recorded source;
// a conflict decision ALWAYS refers to the stored direction, not the caller.
// The caller must still apply its native grant before limiting results. This
// selects routing data, not permission to quote a body or apply an exception.
const AnswerRelationsSQL = `WITH
 edges AS (
    SELECT r.relation_id, r.revision, r.document_id, r.source_version_id,
           r.target_document_id, r.target_version_id, r.edge_type, r.status,
           r.source_chunk_id, r.target_chunk_id, r.applies_when, r.resolution, r.decision_note
    FROM ext_clause_relations r
    WHERE r.tenant_id=?1 AND r.knowledge_base_id=?2 AND ?3 IN (r.document_id,r.target_document_id)
      AND length(CAST(r.applies_when AS BLOB)) BETWEEN 1 AND 4000
      AND EXISTS (SELECT 1 FROM ext_business_audit a
          WHERE (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status)=
                (r.tenant_id,r.knowledge_base_id,r.relation_id,'clause_create',1,'pending_review')
            AND json_extract(a.payload_json,'$.payload.edge_type')=r.edge_type
            AND json_extract(a.payload_json,'$.payload.document_id')=r.document_id
            AND json_extract(a.payload_json,'$.payload.target_document_id')=r.target_document_id
            AND json_extract(a.payload_json,'$.payload.source_clause.chunk_id')=r.source_chunk_id
            AND json_extract(a.payload_json,'$.payload.source_clause.content_hash')=r.source_content_hash
            AND json_extract(a.payload_json,'$.payload.target_clause.chunk_id')=r.target_chunk_id
            AND json_extract(a.payload_json,'$.payload.target_clause.content_hash')=r.target_content_hash
            AND trim(json_extract(a.payload_json,'$.payload.applies_when'),` + auditWhitespaceSQL + `)=r.applies_when)
      AND EXISTS (SELECT 1 FROM ext_business_audit a
          WHERE (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status)=
                (r.tenant_id,r.knowledge_base_id,r.relation_id,'clause_confirm',2,
                 CASE r.edge_type WHEN 'exception_to' THEN 'active' ELSE 'awaiting_resolution' END))
      AND ((r.revision=2 AND r.status IN ('active','awaiting_resolution') AND r.resolution='' AND r.decision_note='')
        OR (r.status='resolved' AND r.revision=3 AND length(CAST(r.decision_note AS BLOB)) BETWEEN 1 AND 4000
          AND EXISTS (SELECT 1 FROM ext_business_audit a
            WHERE (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status,a.actor_id)=
                  (r.tenant_id,r.knowledge_base_id,r.relation_id,'clause_resolve',r.revision,'resolved',r.resolved_by)
              AND json_extract(a.payload_json,'$.payload.resolution')=r.resolution
              AND trim(json_extract(a.payload_json,'$.payload.text'),` + auditWhitespaceSQL + `)=r.decision_note)))
      AND EXISTS (SELECT 1 FROM ext_source_snapshot_evidence e, json_each(e.snapshot_json,'$.chunks') leaf
          WHERE (e.tenant_id,e.knowledge_base_id,e.version_node_id)=(r.tenant_id,r.knowledge_base_id,r.source_version_id)
            AND json_extract(leaf.value,'$.id')=r.source_chunk_id AND json_extract(leaf.value,'$.content_hash')=r.source_content_hash)
      AND EXISTS (SELECT 1 FROM ext_source_snapshot_evidence e, json_each(e.snapshot_json,'$.chunks') leaf
          WHERE (e.tenant_id,e.knowledge_base_id,e.version_node_id)=(r.tenant_id,r.knowledge_base_id,r.target_version_id)
            AND json_extract(leaf.value,'$.id')=r.target_chunk_id AND json_extract(leaf.value,'$.content_hash')=r.target_content_hash)
    UNION ALL
    SELECT r.relation_id, r.revision, r.document_id, r.source_version_id,
           r.target_document_id, r.target_version_id, r.edge_type,r.status,'','','','',''
    FROM ext_document_relations r
    WHERE r.tenant_id=?1 AND r.knowledge_base_id=?2 AND r.target_knowledge_base_id=?2
      AND ?3 IN (r.document_id,r.target_document_id)
      AND r.edge_type IN ('implements','template_for') AND r.status='active'
      AND EXISTS (SELECT 1 FROM ext_business_audit a
          WHERE (a.tenant_id,a.knowledge_base_id,a.aggregate_id,a.action,a.revision,a.status)=
                (r.tenant_id,r.knowledge_base_id,r.relation_id,'relation_declare',r.revision,'active')
            AND json_extract(a.payload_json,'$.payload.edge_type')=r.edge_type
            AND json_extract(a.payload_json,'$.payload.document_id')=r.document_id
            AND json_extract(a.payload_json,'$.payload.target_document_id')=r.target_document_id)
 ),
 eligible AS NOT MATERIALIZED (
    SELECT c.document_id, f.current_version_node_id AS version_id
    FROM ext_clause_eligible_documents c
    JOIN ext_document_version_family f USING(tenant_id,knowledge_base_id,document_id)
    JOIN ext_document_version v ON (v.tenant_id,v.knowledge_base_id,v.document_id,v.version_node_id)=
                                  (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)
    WHERE c.tenant_id=?1 AND c.knowledge_base_id=?2
      AND NOT ` + PublicationTargetPendingSQL + ` AND NOT ` + FamilyReplacementDueSQL + `
      AND NOT EXISTS (SELECT 1 FROM ext_document_availability av WHERE
         (av.tenant_id,av.knowledge_base_id,av.document_id)=(c.tenant_id,c.knowledge_base_id,c.document_id) AND av.status<>'active')
 )
 SELECT e.relation_id,e.revision,e.edge_type,e.status,
        CASE WHEN e.document_id=?3 THEN 'outgoing' ELSE 'incoming' END AS direction,
        CASE WHEN e.document_id=?3 THEN e.target_document_id ELSE e.document_id END AS peer,
        CASE WHEN e.document_id=?3 THEN e.source_version_id ELSE e.target_version_id END AS anchor_version,
        CASE WHEN e.document_id=?3 THEN e.target_version_id ELSE e.source_version_id END AS peer_version,
        CASE WHEN e.document_id=?3 THEN e.source_chunk_id ELSE e.target_chunk_id END AS anchor_chunk,
        CASE WHEN e.document_id=?3 THEN e.target_chunk_id ELSE e.source_chunk_id END AS peer_chunk,
        e.applies_when,e.resolution,e.decision_note
 FROM edges e
 JOIN eligible src ON (src.document_id,src.version_id)=(e.document_id,e.source_version_id)
 JOIN eligible dst ON (dst.document_id,dst.version_id)=(e.target_document_id,e.target_version_id)`

// Mirrors strings.TrimSpace used by the clause writer, including full-width spaces.
const auditWhitespaceSQL = `char(9,10,11,12,13,32,133,160,5760,8192,8193,8194,8195,8196,8197,8198,8199,8200,8201,8202,8232,8233,8239,8287,12288)`
