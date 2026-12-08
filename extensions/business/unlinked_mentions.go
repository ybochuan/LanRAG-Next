package business

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

const (
	mentionDocumentLimit = 512
	mentionChunkLimit    = 2048
	mentionByteLimit     = 8 << 20
	mentionTimeLimit     = 1200 * time.Millisecond
)

var errMentionBudget = errors.New("mention check reached its read budget")

// UnlinkedMention contains one original excerpt per source, with its exact chunk identity.
type UnlinkedMention struct {
	DocumentID  string `json:"document_id"`
	Match       string `json:"match"`
	ChunkID     string `json:"chunk_id"`
	ContentHash string `json:"content_hash"`
	FileHash    string `json:"file_hash,omitempty"`
	Evidence    string `json:"evidence"`
}

// UnlinkedMentionPage distinguishes checked results from an unfinished read.
type UnlinkedMentionPage struct {
	Items    []UnlinkedMention `json:"items"`
	Total    *int              `json:"total,omitempty"`
	Coverage string            `json:"coverage"`
}

type mentionDocument struct {
	id, title, version, channel, parseStatus, fileHash string
	hasUnverifiedParent                                bool
	effectiveFrom, effectiveUntil                      sql.NullString
}

type mentionBudget struct {
	chunks int
	bytes  int
}

// UnlinkedMentions checks authorized current body rows in a single read-only snapshot.
func (s *Service) UnlinkedMentions(ctx context.Context, c Command, nativePath string) (UnlinkedMentionPage, error) {
	page := UnlinkedMentionPage{Items: []UnlinkedMention{}, Coverage: "complete"}
	if !validID(c.Payload.DocumentID) {
		return page, ErrInvalid
	}
	if err := c.normalizeListPage(); err != nil {
		return page, err
	}
	if s == nil || s.db == nil || nativePath == "" {
		return page, ErrUnavailable
	}
	checkCtx, cancel := context.WithTimeout(ctx, mentionTimeLimit)
	defer cancel()
	err := s.db.ViewNative(checkCtx, nativePath, func(tx *sql.Tx) error {
		return s.checkUnlinkedMentions(checkCtx, tx, c, &page)
	})
	if errors.Is(err, errMentionBudget) || errors.Is(checkCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return UnlinkedMentionPage{Items: []UnlinkedMention{}, Coverage: "incomplete"}, nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		err = errors.Join(ErrUnavailable, err)
	}
	return page, err
}

func (s *Service) checkUnlinkedMentions(ctx context.Context, tx *sql.Tx, c Command, page *UnlinkedMentionPage) error {
	schema := s.db.NativeSchema()
	targetID := c.Payload.DocumentID
	// Core has already resolved the JWT, the requested library, and the target's native membership.
	// Enabled and available rows remain in scope when body/version evidence has yet to arrive.
	docs := ` FROM ext_lifecycle_current c
		JOIN ` + schema + `.knowledges k ON k.tenant_id=CAST(c.tenant_id AS INTEGER)
			AND k.knowledge_base_id=c.knowledge_base_id AND k.id=c.document_id
		LEFT JOIN ext_document_version_family f USING(tenant_id,knowledge_base_id,document_id)
		LEFT JOIN ext_document_availability v USING(tenant_id,knowledge_base_id,document_id)
		` + store.LifecycleEventJoinSQL + store.LifecycleAnnotationJoinSQL + `
		WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.state='active'
		  AND ` + store.LifecycleReadableSQL + ` AND NOT ` + store.PublicationTargetPendingSQL + ` AND NOT ` + store.FamilyReplacementDueSQL + `
		  AND k.deleted_at IS NULL AND k.enable_status='enabled' AND COALESCE(v.status,'active')='active'
		  AND NOT (k.type='manual' AND COALESCE(CASE WHEN json_valid(k.metadata) THEN json_extract(k.metadata,'$.status') END,'')='draft')`
	docArgs := args(c.Scope, s.now().UnixMilli())
	const columns = `k.id,COALESCE(k.title,''),COALESCE(f.current_version_node_id,''),COALESCE(k.channel,''),
		COALESCE(k.parse_status,''),COALESCE(k.file_hash,''),(
		EXISTS(SELECT 1 FROM ext_attachment_links l WHERE l.tenant_id=c.tenant_id AND l.attachment_id=c.document_id)
		OR EXISTS(SELECT 1 FROM ext_supplement_current sc JOIN ext_supplement_declarations sd
			USING(tenant_id,knowledge_base_id,document_id,revision,declaration_id)
			WHERE sc.tenant_id=c.tenant_id AND sc.knowledge_base_id=c.knowledge_base_id AND sc.document_id=c.document_id AND sd.status='active')
		OR COALESCE(CASE WHEN json_valid(k.metadata) THEN json_extract(k.metadata,'$.is_attachment') END,'') IN ('true',1)
		OR COALESCE(CASE WHEN json_valid(k.metadata) THEN json_extract(k.metadata,'$.attachment_import_id') END,'')<>''
	),a.effective_from,a.effective_until`
	const documentNumber = `CASE WHEN json_valid(k.custom_metadata) THEN
		CASE WHEN json_type(k.custom_metadata,'$."文号"')='text' THEN trim(json_extract(k.custom_metadata,'$."文号"')) END
	END`
	var target mentionDocument
	var number string
	err := tx.QueryRowContext(ctx, "SELECT "+columns+",COALESCE("+documentNumber+",'')"+docs+" AND k.id=?", append(docArgs, targetID)...).
		Scan(&target.id, &target.title, &target.version, &target.channel, &target.parseStatus, &target.fileHash, &target.hasUnverifiedParent,
			&target.effectiveFrom, &target.effectiveUntil, &number)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !s.mentionDocumentCurrent(ctx, tx, c, target) {
		page.Coverage = "available_only"
		return nil
	}
	needle, match := strings.TrimSpace(number), "document_number"
	if needle == "" {
		needle, match = strings.TrimSpace(target.title), "title"
		if needle != "" {
			var unique bool
			err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM `+schema+`.knowledges
				WHERE tenant_id=CAST(? AS INTEGER) AND knowledge_base_id=? AND deleted_at IS NULL AND id<>? AND trim(title)=? COLLATE NOCASE)`,
				args(c.Scope, targetID, needle)...).Scan(&unique)
			if err != nil {
				return err
			}
			if !unique {
				page.Coverage = "ambiguous_title"
				return nil
			}
		}
	}
	if needle == "" || utf8.RuneCountInString(needle) > 256 || strings.ContainsAny(needle, "\r\n\x00") {
		page.Coverage = "no_identifier"
		return nil
	}

	rows, err := tx.QueryContext(ctx, "SELECT "+columns+docs+` AND k.id<>? AND NOT EXISTS (
		SELECT 1 FROM `+documentRelationRecords+` r
		WHERE r.tenant_id=c.tenant_id AND r.knowledge_base_id=c.knowledge_base_id
			AND r.target_knowledge_base_id=c.knowledge_base_id AND r.document_id=c.document_id AND r.target_document_id=?
			AND r.status IN ('active','supplement_declared','scheduled','applied','needs_review','awaiting_resolution','resolved','linked')
	) ORDER BY k.id LIMIT ?`, append(docArgs, targetID, targetID, mentionDocumentLimit+1)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var sources []mentionDocument
	for rows.Next() {
		var d mentionDocument
		if err := rows.Scan(&d.id, &d.title, &d.version, &d.channel, &d.parseStatus, &d.fileHash, &d.hasUnverifiedParent,
			&d.effectiveFrom, &d.effectiveUntil); err != nil {
			return err
		}
		sources = append(sources, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(sources) > mentionDocumentLimit {
		return errMentionBudget
	}
	budget := mentionBudget{chunks: mentionChunkLimit, bytes: mentionByteLimit}
	total := 0
	offset := (c.Page - 1) * c.PageSize
	for _, source := range sources {
		if effective, err := store.EffectiveAt(s.now(), source.effectiveFrom, source.effectiveUntil); !effective && err == nil {
			continue
		}
		if !s.mentionDocumentCurrent(ctx, tx, c, source) {
			page.Coverage = "available_only"
			continue
		}
		found, covered, err := s.mentionInDocument(ctx, tx, c, source, needle, match, &budget)
		if err != nil {
			return err
		}
		if !covered {
			page.Coverage = "available_only"
		}
		if found == nil {
			continue
		}
		if total >= offset && len(page.Items) < c.PageSize {
			page.Items = append(page.Items, *found)
		}
		total++
	}
	page.Total = &total
	return nil
}

func (s *Service) mentionDocumentCurrent(ctx context.Context, tx *sql.Tx, c Command, d mentionDocument) bool {
	// Attachment ownership and active supplement dependencies require a live parent/source check.
	// This read-only snapshot reports reduced coverage for those documents.
	if d.version == "" || d.parseStatus != "completed" || d.hasUnverifiedParent ||
		s.currentEnabled(ctx, tx, c.Scope, d.id, d.version) != nil {
		return false
	}
	if strings.HasPrefix(d.channel, contract.RevisionPublicationChannelPrefix) || strings.HasPrefix(d.channel, contract.SplitPublicationChannelPrefix) {
		var release string
		err := tx.QueryRowContext(ctx, "SELECT COALESCE("+store.PublishedPublicationChannelSQL+",'') FROM ext_lifecycle_current c WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.document_id=?",
			args(c.Scope, d.id)...).Scan(&release)
		if err != nil || release != d.channel {
			return false
		}
	}
	held, err := store.LegacyPublicationHeldTx(ctx, tx, c.Scope.TenantID, c.Scope.KnowledgeBaseID, d.id, d.channel, d.title)
	return err == nil && !held
}

func (s *Service) mentionInDocument(ctx context.Context, tx *sql.Tx, c Command, d mentionDocument, needle, match string, budget *mentionBudget) (*UnlinkedMention, bool, error) {
	var raw, evidenceHash string
	var size int
	err := tx.QueryRowContext(ctx, `SELECT length(CAST(snapshot_json AS BLOB)),
		CASE WHEN length(CAST(snapshot_json AS BLOB))<=? THEN snapshot_json ELSE '' END,evidence_hash
		FROM ext_source_snapshot_evidence WHERE tenant_id=? AND knowledge_base_id=? AND version_node_id=?`,
		append([]any{budget.bytes}, args(c.Scope, d.version)...)...).Scan(&size, &raw, &evidenceHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if size > budget.bytes {
		return nil, false, errMentionBudget
	}
	budget.bytes -= size
	var snapshot lineage.Snapshot
	if textHash(raw) != evidenceHash || json.Unmarshal([]byte(raw), &snapshot) != nil || len(snapshot.Chunks) == 0 {
		return nil, false, nil
	}
	leaves := make(map[string]lineage.ChunkLeaf, len(snapshot.Chunks))
	for _, leaf := range snapshot.Chunks {
		leaves[leaf.ID] = leaf
	}
	schema := s.db.NativeSchema()
	// Bound both row count and UTF-8 bytes in SQL before handing body values to Go.
	rows, err := tx.QueryContext(ctx, `WITH parts AS (
		SELECT id,COALESCE(chunk_index,-1) AS chunk_index,COALESCE(content_revision,-1) AS content_revision,
			COALESCE(chunk_type,'') AS chunk_type,COALESCE(index_status,'') AS index_status,COALESCE(is_enabled,0) AS is_enabled,
			CASE WHEN chunk_type='text' AND index_status='ready' AND is_enabled=1 THEN COALESCE(length(CAST(content AS BLOB)),0) ELSE 0 END AS bytes
		FROM `+schema+`.chunks
		WHERE tenant_id=CAST(? AS INTEGER) AND knowledge_base_id=? AND knowledge_id=? AND deleted_at IS NULL
		ORDER BY chunk_index,id LIMIT ?
	), bounded AS (
		SELECT *,sum(bytes) OVER (ORDER BY chunk_index,id) AS used,row_number() OVER (ORDER BY chunk_index,id) AS position FROM parts
	)
	SELECT b.id,b.chunk_index,b.content_revision,b.chunk_type,b.index_status,b.is_enabled,b.used,b.position,
		CASE WHEN b.bytes>0 AND b.used<=? AND b.position<=? THEN q.content END
	FROM bounded b JOIN `+schema+`.chunks q ON q.id=b.id ORDER BY b.position`,
		args(c.Scope, d.id, budget.chunks+1, budget.bytes, budget.chunks)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var found *UnlinkedMention
	var excerpt string
	var used, count, checked int
	covered := true
	for rows.Next() {
		var id, kind, status string
		var index, revision int
		var enabled bool
		var content sql.NullString
		if err := rows.Scan(&id, &index, &revision, &kind, &status, &enabled, &used, &count, &content); err != nil {
			return nil, false, err
		}
		if count > budget.chunks || used > budget.bytes {
			return nil, false, errMentionBudget
		}
		leaf, exists := leaves[id]
		if !exists || leaf.ChunkIndex != index || leaf.ContentRevision != revision || status != "ready" {
			covered = false
			continue
		}
		delete(leaves, id)
		if kind != "text" || !enabled {
			continue
		}
		if !content.Valid || textHash(content.String) != leaf.ContentHash {
			covered = false
			continue
		}
		checked++
		if found == nil {
			excerpt = mentionExcerpt(content.String, needle, match == "title")
			if excerpt != "" {
				found = &UnlinkedMention{DocumentID: d.id, Match: match,
					ChunkID: id, ContentHash: leaf.ContentHash}
				if fileHash, err := json.Marshal(d.fileHash); err == nil && revision == 0 &&
					snapshot.HeaderFields["file_hash"] == textHash(string(fileHash)) {
					found.FileHash = d.fileHash
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if err := rows.Close(); err != nil {
		return nil, false, err
	}
	budget.chunks -= count
	budget.bytes -= used
	if found != nil {
		var locators string
		if found.FileHash != "" {
			err := tx.QueryRowContext(ctx, `SELECT CASE WHEN length(CAST(source_locators AS BLOB))<=?
				AND json_valid(source_locators) THEN CAST(source_locators AS TEXT) ELSE 'null' END
				FROM `+schema+`.chunks WHERE tenant_id=CAST(? AS INTEGER) AND knowledge_base_id=? AND knowledge_id=? AND id=?`,
				append([]any{min(8<<10, budget.bytes)}, args(c.Scope, d.id, found.ChunkID)...)...).Scan(&locators)
			if err != nil {
				return nil, false, err
			}
			if locators != "null" {
				budget.bytes -= len(locators)
			}
		}
		evidence, err := json.Marshal(struct {
			Title    string          `json:"title"`
			Excerpt  string          `json:"excerpt"`
			Locators json.RawMessage `json:"source_locators,omitempty"`
		}{Title: d.title, Excerpt: excerpt, Locators: json.RawMessage(locators)})
		if err != nil {
			return nil, false, err
		}
		// The existing Core access logger redacts data URI payloads before writing JSON response bodies.
		found.Evidence = "data:application/json;base64," + base64.StdEncoding.EncodeToString(evidence)
	}
	return found, covered && checked > 0 && len(leaves) == 0, nil
}

func mentionExcerpt(body, needle string, title bool) string {
	for offset := 0; offset < len(body); {
		i := strings.Index(body[offset:], needle)
		if i < 0 {
			break
		}
		start := offset + i
		end := start + len(needle)
		before, _ := utf8.DecodeLastRuneInString(body[:start])
		after, _ := utf8.DecodeRuneInString(body[end:])
		isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }
		if title && (isWord(before) || isWord(after)) ||
			!title && (before <= unicode.MaxASCII && isWord(before) || after <= unicode.MaxASCII && isWord(after) || unicode.IsNumber(after)) {
			_, width := utf8.DecodeRuneInString(body[start:])
			offset = start + width
			continue
		}
		const sentenceBreaks = "\r\n。！？；!?;"
		for n := 0; start > 0 && n < 128; n++ {
			r, width := utf8.DecodeLastRuneInString(body[:start])
			if strings.ContainsRune(sentenceBreaks, r) {
				break
			}
			start -= width
		}
		for n := 0; end < len(body) && n < 128; n++ {
			r, width := utf8.DecodeRuneInString(body[end:])
			if r == '\r' || r == '\n' {
				break
			}
			end += width
			if strings.ContainsRune(sentenceBreaks, r) {
				break
			}
		}
		return strings.TrimSpace(body[start:end])
	}
	return ""
}
