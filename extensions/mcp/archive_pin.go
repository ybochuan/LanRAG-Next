package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/provenance"
)

func archiveTool() map[string]any {
	tool := readTool("search_archived_documents", "仅在用户明确查阅失效或归档文档时按短关键词 query 查阅。用户指定 version_id 时必须原样传入，失败不得改查其他版本。提醒用户历史结果已失效。", "query")
	properties := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	properties["version_id"] = map[string]string{"type": "string", "pattern": "^[0-9a-f]{32}$", "description": "仅使用用户指定的完整历史版本节点 ID，不能由年份或文件名推断。"}
	return tool
}

// Missing is the original keyword search. Empty, malformed or null is never
// equivalent to missing: silently dropping a pin could return a different edition.
func archiveVersion(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", nil
	}
	var id string
	if json.Unmarshal(raw, &id) != nil || len(id) != 32 || id != strings.ToLower(id) {
		return "", lineage.ErrEvidence
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", lineage.ErrEvidence
	}
	return id, nil
}

func archiveFieldHash(value string) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// A historical native document can remain readable after publication of a
// separate successor. Its OWN registered observation must still match the pin.
// A hash-only, in-place older observation is not an archive of those bytes.
func (s *Server) verifyArchivePin(ctx context.Context, pin string, hits []archivedChunk) error {
	if len(hits) == 0 {
		return lineage.ErrEvidence
	}
	first := hits[0]
	reader, err := lineage.NewHTTPReader(s.Client, []string{first.KnowledgeBaseID})
	if err != nil {
		return err
	}
	proof := lineage.NewComponentVerifier(reader, lineage.NewRegistry(s.DB, nil))
	fields := []provenance.InputEvidence{{DocumentID: first.DocumentID, Field: "title", ValueHash: archiveFieldHash(first.Title)}}
	for _, hit := range hits {
		if hit.DocumentID != first.DocumentID || hit.KnowledgeBaseID != first.KnowledgeBaseID || hit.Title != first.Title || hit.ChunkID == "" || strings.TrimSpace(hit.Excerpt) == "" || !utf8.ValidString(hit.Excerpt) {
			return lineage.ErrEvidence
		}
		fields = append(fields, provenance.InputEvidence{DocumentID: first.DocumentID, ChunkID: hit.ChunkID, Field: "content", ValueHash: archiveFieldHash(hit.Excerpt)})
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	ref, err := proof.VerifySliceDocument(ctx, provenance.Scope{TenantID: s.Tenant, KnowledgeBaseID: first.KnowledgeBaseID}, first.DocumentID, fields)
	if err != nil || ref.DocumentID != first.DocumentID || ref.VersionID != pin {
		return lineage.ErrEvidence
	}
	for i := range hits {
		hit := &hits[i]
		// SQLite instr reports a one-based character offset, not a UTF-8 byte offset.
		body := []rune(hit.Excerpt)
		start := min(len(body), max(0, hit.position-201))
		hit.Excerpt = string(body[start:min(len(body), start+1200)])
		hit.VersionID = pin
	}
	return nil
}
