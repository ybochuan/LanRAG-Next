package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

const archiveNotice = "【系统提示：以下内容来自历史归档文档，已失效，请在回答时提醒用户】"

type archivedChunk struct {
	KnowledgeBaseID string `json:"knowledge_base_id,omitempty"`
	VersionID       string `json:"version_id,omitempty"`
	position        int
	DocumentID      string `json:"document_id"`
	ChunkID         string `json:"chunk_id"`
	Title           string `json:"title"`
	State           string `json:"state"`
	Excerpt         string `json:"excerpt"`
}

func (s *Server) searchArchive(ctx context.Context, query string, scope nativeScope, rawPin json.RawMessage) ([]archivedChunk, error) {
	pin, e := archiveVersion(rawPin)
	if e != nil {
		return nil, e
	}
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 512 || s.DB == nil || s.NativeDBPath == "" || scope.Tenant == 0 || scope.Tenant != s.Tenant || len(scope.KBs) == 0 || len(scope.IDs)+len(scope.WholeKBs) == 0 {
		return nil, errors.New("archive search unavailable or unauthorized")
	}
	for _, kb := range scope.KBs {
		if !slices.Contains(s.KBs, kb) {
			return nil, errors.New("archive KB denied")
		}
	}
	kbs, _ := json.Marshal(scope.KBs)
	whole, _ := json.Marshal(scope.WholeKBs)
	ids, _ := json.Marshal(scope.IDs)
	hits := []archivedChunk{}
	err := s.DB.ViewNative(ctx, s.NativeDBPath, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `WITH matches AS (
SELECT c.knowledge_base_id, c.document_id, ch.id, coalesce(k.title,'') AS title, c.state, ch.content, ch.chunk_index,
       instr(lower(ch.content),lower(?1)) AS hit, instr(lower(k.title),lower(?1)) AS title_hit
FROM ext_lifecycle_current c `+store.LifecycleEventJoinSQL+`
JOIN `+s.DB.NativeSchema()+`.knowledges k ON k.id=c.document_id AND k.tenant_id=c.tenant_id AND k.knowledge_base_id=c.knowledge_base_id
JOIN `+s.DB.NativeSchema()+`.chunks ch ON ch.knowledge_id=k.id AND ch.tenant_id=k.tenant_id AND ch.knowledge_base_id=k.knowledge_base_id
WHERE c.tenant_id=?2 AND c.state IN ('stale','archived','superseded') AND (`+store.LifecycleCurrentVerifiedSQL+`)
  AND c.knowledge_base_id IN (SELECT value FROM json_each(?3))
  AND (c.knowledge_base_id IN (SELECT value FROM json_each(?4)) OR c.document_id IN (SELECT value FROM json_each(?5)))
  AND NOT `+store.PublicationTargetPendingSQL+`
  AND ((substr(coalesce(k.channel,''),1,length(?6))<>?6 AND substr(coalesce(k.channel,''),1,length(?7))<>?7)
       OR k.channel=`+store.PublishedPublicationChannelSQL+`)
  AND NOT (coalesce(k.channel,'')='api' AND substr(k.title,1,length(?8))=?8 AND EXISTS(
    SELECT 1 FROM ext_revision_proposals r WHERE r.tenant_id=c.tenant_id AND r.knowledge_base_id=c.knowledge_base_id
    AND r.publication_key=substr(k.title,length(?8)+1) AND `+store.LegacyPublicationUnreleasedSQL+`))
  AND (?9='' OR EXISTS (
     SELECT 1 FROM ext_document_version v WHERE v.version_node_id=?9
       AND v.tenant_id=c.tenant_id AND v.knowledge_base_id=c.knowledge_base_id AND v.document_id=c.document_id))
  AND k.deleted_at IS NULL AND k.parse_status='completed'
  AND ch.deleted_at IS NULL AND ch.is_enabled=1 AND ch.chunk_type='text'
)
SELECT knowledge_base_id,document_id,id,title,state,hit,
       CASE WHEN ?9='' THEN substr(content,max(1,hit-200),1200)
            WHEN length(CAST(content AS BLOB))<=1048576 THEN content ELSE '' END FROM matches
WHERE hit>0 OR title_hit>0 ORDER BY hit>0 DESC, document_id, chunk_index, id LIMIT 8`, query, strconv.FormatUint(s.Tenant, 10), string(kbs), string(whole), string(ids),
			weknora.SplitPublicationChannelPrefix, weknora.RevisionPublicationChannelPrefix, weknora.RevisionPublicationTitlePrefix, pin)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var hit archivedChunk
			if err := rows.Scan(&hit.KnowledgeBaseID, &hit.DocumentID, &hit.ChunkID, &hit.Title, &hit.State, &hit.position, &hit.Excerpt); err != nil {
				return err
			}
			if pin == "" {
				hit.KnowledgeBaseID = ""
			}
			hits = append(hits, hit)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if pin != "" {
		if e := s.verifyArchivePin(ctx, pin, hits); e != nil {
			return nil, e
		}
	}
	return hits, nil
}
