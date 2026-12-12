// Package mcp exposes AgentRAG's scoped read-only Agent tools.
package mcp

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
	"github.com/ybochuan/LanRAG-Next/extensions/retrieval"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// Server uses the worker's existing scoped API client and lifecycle policy.
type Server struct {
	DB           *store.DB
	Client       *weknora.Client
	Policy       *retrieval.Policy
	Key          string
	Tenant       uint64
	KBs          []string
	NativeDBPath string // Lite database; required for archived chunk reads.
}
type nativeScope struct {
	Tenant   uint64   `json:"tenant_id"`
	KBs      []string `json:"knowledge_base_ids"`
	IDs      []string `json:"knowledge_ids"`
	WholeKBs []string `json:"whole_kb_ids"`
}

type relatedDocument struct {
	KnowledgeBaseID string  `json:"knowledge_base_id"`
	DocumentID      string  `json:"document_id"`
	EdgeType        string  `json:"edge_type"`
	Confidence      float64 `json:"confidence"`
	Direction       string  `json:"direction"`
	ReviewStatus    string  `json:"review_status,omitempty"`
}

func relatedDocumentKey(kb, id string) string { return kb + "\x00" + id }

func (scope nativeScope) allows(kb, id string) bool {
	return slices.Contains(scope.KBs, kb) && (slices.Contains(scope.IDs, id) || slices.Contains(scope.WholeKBs, kb))
}

func (s *Server) query(ctx context.Context, id string, scope nativeScope) (map[string]any, error) {
	if !weknora.ValidID(id) || scope.Tenant != s.Tenant || len(scope.KBs) == 0 {
		return nil, errors.New("invalid scope")
	}
	allowedKB := map[string]bool{}
	for _, kb := range s.KBs {
		allowedKB[kb] = true
	}
	for _, kb := range scope.KBs {
		if !allowedKB[kb] {
			return nil, errors.New("KB denied")
		}
	}
	docs, e := s.Client.AttachmentDocuments(ctx, scope.KBs, []string{id})
	if e != nil || len(docs) != 1 {
		return nil, errors.New("document unavailable")
	}
	kb := docs[0].KnowledgeBaseID
	if !scope.allows(kb, id) {
		return nil, errors.New("document outside native scope")
	}
	req := contract.BeforeRetrieveRequest{Context: contract.Context{RequestID: "query-related", SessionID: "mcp", Mode: "agent", TenantID: s.Tenant, KnowledgeBaseIDs: []string{kb}, KnowledgeIDs: []string{id}}}
	excluded, e := s.Policy.ExcludedDocumentIDs(ctx, req)
	if e != nil || len(excluded) > 0 {
		return nil, errors.New("document inactive")
	}
	var sourceRoles []provenance.AnswerSourceRole
	idsByKB := map[string][]string{}
	e = s.DB.View(ctx, func(tx *sql.Tx) error {
		if slices.Contains(scope.WholeKBs, kb) {
			var err error
			sourceRoles, err = provenance.AnswerSourceRolesTx(ctx, tx, provenance.Scope{TenantID: s.Tenant, KnowledgeBaseID: kb}, id, "")
			if err != nil {
				return err
			}
		}
		// supplements edges point from the notice version to the parent version.
		rows, e := tx.QueryContext(ctx, `WITH
   anchor(tn,kb,doc,v) AS (
     SELECT tenant_id,knowledge_base_id,document_id,current_version_node_id
     FROM ext_document_version_family
     WHERE tenant_id=? AND knowledge_base_id=? AND document_id=?),
   `+store.AnswerSupplementsCTE+`
   SELECT d.kb,d.doc FROM declared_supplements d
   JOIN ext_document_version_family f ON (f.tenant_id,f.knowledge_base_id,f.document_id,f.current_version_node_id)=(d.tn,d.kb,d.doc,d.v)`,
			fmt.Sprint(s.Tenant), kb, id)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var childKB, doc string
			if e = rows.Scan(&childKB, &doc); e != nil {
				return e
			}
			if scope.allows(childKB, doc) {
				idsByKB[childKB] = append(idsByKB[childKB], doc)
			}
		}
		return rows.Err()
	})
	if e != nil {
		return nil, e
	}
	notices := []contract.RelatedAttachment{}
	for childKB, ids := range idsByKB {
		req.KnowledgeBaseIDs = []string{childKB}
		req.KnowledgeIDs = ids
		blocked, e := s.Policy.ExcludedDocumentIDs(ctx, req)
		if e != nil {
			return nil, e
		}
		deny := map[string]bool{}
		for _, v := range blocked {
			deny[v] = true
		}
		found, e := s.Client.AttachmentDocuments(ctx, []string{childKB}, ids)
		if e != nil {
			return nil, e
		}
		for _, d := range found {
			if !deny[d.ID] {
				notices = append(notices, contract.RelatedAttachment{KnowledgeID: d.ID, KnowledgeBaseID: childKB, ParentDocumentID: id, FileName: d.FileName, DownloadURL: "/api/v1/knowledge/" + url.PathEscape(d.ID) + "/download"})
			}
		}
	}
	req.KnowledgeBaseIDs = []string{kb}
	req.KnowledgeIDs = []string{id}
	links, e := s.Policy.AttachmentLinks(ctx, req)
	if e != nil {
		return nil, e
	}
	attachments := []contract.RelatedAttachment{}
	var inherited []string
	for _, item := range links[id] {
		if !scope.allows(item.KnowledgeBaseID, item.KnowledgeID) && item.KnowledgeBaseID == kb && item.ParentDocumentID == id {
			inherited = append(inherited, item.KnowledgeID)
		}
	}
	var owners map[string]store.AttachmentOwnership
	if len(inherited) > 0 {
		if e = s.DB.View(ctx, func(tx *sql.Tx) error {
			owners, e = store.AttachmentOwnershipsTx(ctx, tx, s.Tenant, inherited)
			return e
		}); e != nil {
			return nil, e
		}
	}
	for _, item := range links[id] {
		owner, owned := owners[item.KnowledgeID]
		if scope.allows(item.KnowledgeBaseID, item.KnowledgeID) ||
			(owned && !owner.Historical && item.KnowledgeBaseID == kb && owner.KnowledgeBaseID == kb && item.ParentDocumentID == id && owner.ParentDocumentID == id) {
			if !scope.allows(item.KnowledgeBaseID, item.ParentDocumentID) {
				// Selecting a child authorizes its link, but not parent-derived text.
				item = contract.RelatedAttachment{KnowledgeID: item.KnowledgeID, KnowledgeBaseID: item.KnowledgeBaseID,
					FileName: item.FileName, DownloadURL: item.DownloadURL}
			}
			attachments = append(attachments, item)
		}
	}
	all := append(append([]contract.RelatedAttachment{}, notices...), attachments...)
	relations, truncated, e := s.relatedDocuments(ctx, kb, id, scope)
	if e != nil {
		return nil, e
	}
	result := map[string]any{"document_id": id, "supplements": notices, "relations": relations, "attachments": attachments, "related_attachments": all}
	if len(sourceRoles) != 0 {
		result["source_roles"] = sourceRoles
		result["source_notice"] = "仅描述这份文件的发布或溯源记录，不含另一端正文。不得推断整篇承继、额外效力或把派生件、识读件重复计为依据。"
	}
	for _, row := range relations {
		if row.ReviewStatus != "" {
			result["relation_notice"] = "仅为关联线索，并非条款正文。须核对双方原文、适用条件及已生效裁决；待裁决不能判定优先，存在模板不代表必填。预定废止并不表示已经废止，修订登记不代表已换版。解释、引用、提示和相似资料不能单凭关联改写现行规定。"
			break
		}
	}
	if truncated {
		result["relations_truncated"] = true
	}
	return result, nil
}

// relatedDocuments returns version-pinned relationship metadata only. Target
// documents must be covered by the caller's native scope and current lifecycle.
func (s *Server) relatedDocuments(ctx context.Context, kb, id string, scope nativeScope) ([]relatedDocument, bool, error) {
	candidates := []relatedDocument{}
	err := s.DB.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT r.target_knowledge_base_id,r.target_document_id,r.edge_type,r.confidence,'outgoing',r.knowledge_base_id,r.relation_id,'discovery_only'
			FROM ext_document_relations r
			WHERE r.tenant_id=?1 AND r.knowledge_base_id=?2 AND r.document_id=?3 AND r.status='active' AND r.edge_type='related_to'
			  AND (r.confidence>=0.7 OR EXISTS(
			    SELECT 1 FROM ext_family_suggestions s
			    WHERE s.tenant_id=r.tenant_id AND s.knowledge_base_id=r.knowledge_base_id
			      AND s.applied_id=r.relation_id AND s.edge_type='related_to' AND s.status='confirmed'
			      AND s.source_version_id=r.source_version_id AND s.target_version_id=r.target_version_id))
			  AND EXISTS (SELECT 1 FROM ext_document_version_family f
			    WHERE f.tenant_id=r.tenant_id AND f.knowledge_base_id=r.knowledge_base_id AND f.document_id=r.document_id AND f.current_version_node_id=r.source_version_id)
			  AND EXISTS (SELECT 1 FROM ext_document_version_family t
			    WHERE t.tenant_id=r.tenant_id AND t.knowledge_base_id=r.target_knowledge_base_id AND t.document_id=r.target_document_id AND t.current_version_node_id=r.target_version_id)
			UNION ALL
			SELECT r.knowledge_base_id,r.document_id,r.edge_type,r.confidence,'incoming',r.knowledge_base_id,r.relation_id,'discovery_only'
			FROM ext_document_relations r
			WHERE r.tenant_id=?1 AND r.target_knowledge_base_id=?2 AND r.target_document_id=?3 AND r.status='active' AND r.edge_type='related_to'
			  AND (r.confidence>=0.7 OR EXISTS(
			    SELECT 1 FROM ext_family_suggestions s
			    WHERE s.tenant_id=r.tenant_id AND s.knowledge_base_id=r.knowledge_base_id
			      AND s.applied_id=r.relation_id AND s.edge_type='related_to' AND s.status='confirmed'
			      AND s.source_version_id=r.source_version_id AND s.target_version_id=r.target_version_id))
			  AND EXISTS (SELECT 1 FROM ext_document_version_family f
			    WHERE f.tenant_id=r.tenant_id AND f.knowledge_base_id=r.knowledge_base_id AND f.document_id=r.document_id AND f.current_version_node_id=r.source_version_id)
			  AND EXISTS (SELECT 1 FROM ext_document_version_family t
			    WHERE t.tenant_id=r.tenant_id AND t.knowledge_base_id=r.target_knowledge_base_id AND t.document_id=r.target_document_id AND t.current_version_node_id=r.target_version_id)
			UNION ALL
			SELECT ?2,peer,edge_type,1,direction,?2,relation_id,status
			FROM (`+store.AnswerRelationsSQL+`)
      UNION ALL
      SELECT peer_kb,peer,edge_type,confidence,direction,source_kb,relation_id,
             CASE edge_type WHEN 'repeals' THEN 'scheduled' ELSE 'active' END
      FROM (`+store.AnswerDocumentRolesSQL+`)
			ORDER BY 5, 1, 2, 3, 4 DESC, 6, 7`, fmt.Sprint(s.Tenant), kb, id, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var row relatedDocument
			var sourceKB, relationID string
			if err = rows.Scan(&row.KnowledgeBaseID, &row.DocumentID, &row.EdgeType, &row.Confidence, &row.Direction, &sourceKB, &relationID, &row.ReviewStatus); err != nil {
				return err
			}
			if scope.allows(row.KnowledgeBaseID, row.DocumentID) {
				candidates = append(candidates, row)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, false, err
	}
	byKB := map[string][]string{}
	seen := map[string]bool{}
	for _, row := range candidates {
		key := relatedDocumentKey(row.KnowledgeBaseID, row.DocumentID)
		if !seen[key] {
			seen[key] = true
			byKB[row.KnowledgeBaseID] = append(byKB[row.KnowledgeBaseID], row.DocumentID)
		}
	}
	blocked := map[string]bool{}
	// Keep policy batches bounded; the result limit is applied only to permitted rows.
	for targetKB, ids := range byKB {
		for batch := range slices.Chunk(ids, 100) {
			req := contract.BeforeRetrieveRequest{Context: contract.Context{RequestID: "query-related-relation", SessionID: "mcp", Mode: "agent", TenantID: s.Tenant, KnowledgeBaseIDs: []string{targetKB}, KnowledgeIDs: batch}}
			excluded, err := s.Policy.ExcludedDocumentIDs(ctx, req)
			if err != nil {
				return nil, false, err
			}
			for _, doc := range excluded {
				blocked[relatedDocumentKey(targetKB, doc)] = true
			}
		}
	}
	out := []relatedDocument{}
	for _, row := range candidates {
		if !blocked[relatedDocumentKey(row.KnowledgeBaseID, row.DocumentID)] {
			if len(out) == 100 {
				return out, true, nil
			}
			out = append(out, row)
		}
	}
	return out, false, nil
}

// ServeHTTP is a stateless Streamable HTTP JSON-RPC endpoint (JSON responses).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(s.Key) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.Key)) != 1 {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	var in struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil || in.JSONRPC != "2.0" {
		http.Error(w, "invalid request", 400)
		return
	}
	if len(in.ID) == 0 && strings.HasPrefix(in.Method, "notifications/") {
		w.WriteHeader(202)
		return
	}
	var result any
	var rpcError any
	switch in.Method {
	case "initialize":
		var p struct {
			Version string `json:"protocolVersion"`
		}
		json.Unmarshal(in.Params, &p)
		if p.Version != "2024-11-05" && p.Version != "2025-03-26" && p.Version != "2025-06-18" {
			p.Version = "2025-03-26"
		}
		result = map[string]any{"protocolVersion": p.Version, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "AgentRAG", "version": "1.0"}}
	case "ping":
		result = map[string]any{}
	case "tools/list":
		tools := []any{readTool("query_related_docs", "查询制度的有效补充通知、确认关联和附件下载链接。先从已授权检索结果获取document_id。", "document_id")}
		if s.NativeDBPath != "" {
			tools = append(tools, archiveTool())
		}
		result = map[string]any{"tools": tools}
	case "tools/call":
		var p struct {
			Name string `json:"name"`
			Args struct {
				ID    string          `json:"document_id"`
				Query string          `json:"query"`
				Pin   json.RawMessage `json:"version_id"`
				Scope nativeScope     `json:"_native_scope"`
			} `json:"arguments"`
		}
		if json.Unmarshal(in.Params, &p) != nil {
			rpcError = map[string]any{"code": -32602, "message": "invalid arguments"}
			break
		}
		if p.Name == "search_archived_documents" {
			hits, err := s.searchArchive(r.Context(), p.Args.Query, p.Args.Scope, p.Args.Pin)
			if err != nil {
				message := "历史文档不可用：请检查查询词、授权范围及 Lite 数据库"
				if p.Args.Pin != nil {
					message = "无法核对指定历史版本的原文，请检查版本编号、关键词和访问范围。不得改用其他版本。"
				}
				result = map[string]any{"isError": true, "content": []any{map[string]string{"type": "text", "text": message}}}
				break
			}
			raw, _ := json.Marshal(hits)
			result = map[string]any{"content": []any{map[string]string{"type": "text", "text": archiveNotice + "\n" + string(raw)}}}
			break
		}
		if p.Name != "query_related_docs" {
			rpcError = map[string]any{"code": -32601, "message": "unknown tool"}
			break
		}
		data, e := s.query(r.Context(), p.Args.ID, p.Args.Scope)
		if e != nil {
			result = map[string]any{"isError": true, "content": []any{map[string]string{"type": "text", "text": "关联文档不可用：请检查授权范围及生命周期"}}}
			break
		}
		raw, _ := json.Marshal(data)
		result = map[string]any{"structuredContent": data, "content": []any{map[string]string{"type": "text", "text": string(raw)}}}
	default:
		rpcError = map[string]any{"code": -32601, "message": "method not found"}
	}
	w.Header().Set("Content-Type", "application/json")
	out := map[string]any{"jsonrpc": "2.0", "id": in.ID}
	if rpcError != nil {
		out["error"] = rpcError
	} else {
		out["result"] = result
	}
	json.NewEncoder(w).Encode(out)
}

func readTool(name, description, argument string) map[string]any {
	return map[string]any{
		"name": name, "description": description,
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{argument: map[string]string{"type": "string"}}, "required": []string{argument}, "additionalProperties": false},
		"annotations": map[string]bool{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false},
	}
}
