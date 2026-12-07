package management

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/taggov"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

// workbenchOverview serves the opt-in paginated list. Legacy overview calls
// retain the original mixed document/attachment response.
func (s *Server) workbenchOverview(ctx context.Context, r Request, counts map[string]int) (map[string]any, error) {
	order, err := workbenchOrder(r)
	if err != nil {
		return nil, err
	}
	var groups taggov.WorkbenchTagGroups
	filtered := len(r.TagFilter) != 0
	if filtered {
		groups, err = parseWorkbenchTagFilter(r.TagFilter)
		if err != nil {
			return nil, err
		}
	}
	if s.nativeDB == "" {
		return nil, errDatabase
	}
	// Only link identities that are visible in the authorized native scope.
	// The links CTE retains missing parents solely to classify their children.
	base := `WITH scope(tenant, kb, needle) AS (VALUES (?, ?, lower(?))),
		scoped AS (
			SELECT n.id,n.title,n.file_name,n.tenant_id,n.knowledge_base_id
			FROM ` + s.db.NativeSchema() + `.knowledges n, scope q
			WHERE n.tenant_id=q.tenant AND n.knowledge_base_id=q.kb AND COALESCE(n.deleted_at,'')=''
		),
		links AS (
			SELECT l.attachment_id,l.parent_document_id,p.id IS NULL AS orphan,
				COALESCE(a.attachment_sequence,0) AS sequence,
				q.needle<>'' AND (
					instr(lower(COALESCE(ch.title,'')),q.needle)>0 OR
					instr(lower(COALESCE(ch.file_name,'')),q.needle)>0 OR
					(p.id IS NOT NULL AND (
						instr(lower(COALESCE(a.display_name,'')),q.needle)>0 OR
						instr(lower(COALESCE(a.original_filename,'')),q.needle)>0
					))
				) AS hit
			FROM scope q JOIN ext_attachment_links l ON l.tenant_id=CAST(q.tenant AS TEXT) AND l.knowledge_base_id=q.kb
			JOIN scoped ch ON ch.id=l.attachment_id
			LEFT JOIN scoped p ON p.id=l.parent_document_id
			LEFT JOIN ext_attachment_semantics a ON a.tenant_id=q.tenant AND a.knowledge_base_id=q.kb
				AND a.attachment_id=ch.id AND a.parent_document_id=l.parent_document_id
			WHERE l.removed_at IS NULL AND l.retired_at IS NULL
		)`
	from := ` FROM scoped k CROSS JOIN scope q
		LEFT JOIN ext_lifecycle_current c ON c.tenant_id=CAST(q.tenant AS TEXT) AND c.knowledge_base_id=q.kb AND c.document_id=k.id` + store.LifecycleEventJoinSQL
	state := `CASE WHEN ` + store.LifecycleCurrentVerifiedSQL + ` THEN c.state ELSE 'pending' END`
	var selected string
	var listArgs []any
	extra := `,0 AS attachment_count,0 AS matching_attachments,links.hit,links.sequence`
	switch r.ListMode {
	case "main":
		base += `, attachment_counts AS (
			SELECT parent_document_id,COUNT(*) AS total,SUM(hit) AS hits
			FROM links WHERE orphan=0 GROUP BY parent_document_id
		)`
		from += ` LEFT JOIN attachment_counts a ON a.parent_document_id=k.id
			LEFT JOIN ext_document_annotations d ON d.tenant_id=CAST(q.tenant AS TEXT) AND d.knowledge_base_id=q.kb AND d.document_id=k.id
			LEFT JOIN ext_business_document_family_members m ON m.tenant_id=CAST(q.tenant AS TEXT) AND m.knowledge_base_id=q.kb AND m.document_id=k.id
			LEFT JOIN ext_business_document_families f ON f.tenant_id=m.tenant_id AND f.knowledge_base_id=m.knowledge_base_id AND f.business_family_id=m.business_family_id`
		from += ` WHERE NOT EXISTS (
				SELECT 1 FROM ext_attachment_links l
				WHERE l.tenant_id=CAST(q.tenant AS TEXT) AND l.knowledge_base_id=q.kb AND l.attachment_id=k.id AND l.removed_at IS NULL
			) AND (
				q.needle='' OR
				instr(lower(COALESCE(k.title,'')),q.needle)>0 OR
				instr(lower(COALESCE(k.file_name,'')),q.needle)>0 OR
				a.hits>0
			)`
		extra = `,COALESCE(a.total,0) AS attachment_count,COALESCE(a.hits,0) AS matching_attachments,0 AS hit,
			NULLIF(f.label,'') AS family,julianday(d.effective_until) AS effective_until`
		selected = ` WHERE (?='' OR state=?)`
		listArgs = []any{r.State, r.State}
	case "children":
		state = nativeOverviewState()
		from += ` JOIN links ON links.attachment_id=k.id AND links.orphan=0 AND links.parent_document_id=?`
		listArgs = []any{r.DocumentID}
	case "orphans":
		from += ` JOIN links ON links.attachment_id=k.id AND links.orphan=1 WHERE (q.needle='' OR links.hit)`
	}
	candidates := `, candidates AS (
		SELECT k.id,` + state + ` AS state,COALESCE(c.last_event_id,'') AS last_event_id,
		COALESCE(k.title,'') AS title,CASE WHEN ` + store.LifecycleCurrentVerifiedSQL + ` THEN 1 ELSE 0 END AS verified,
		c.document_id IS NOT NULL AS observed` + extra + from
	end := `), selected AS (SELECT * FROM candidates` + selected + `) `

	docs := []document{}
	var total, attachments, orphans int
	var inconsistent bool
	err = s.db.ViewNative(ctx, s.nativeDB, func(tx *sql.Tx) error {
		pageSQL := base + candidates
		args := []any{r.TenantID, r.KnowledgeBaseID, r.Title}
		if filtered {
			tags, err := taggov.ResolveWorkbenchTags(ctx, tx, s.db.NativeSchema(),
				taggov.Scope{TenantID: r.TenantID, KnowledgeBaseID: r.KnowledgeBaseID}, groups)
			if err != nil {
				return err
			}
			if len(tags.Ordinary) != 0 {
				pageSQL += ` AND EXISTS (SELECT 1 FROM ` + s.db.NativeSchema() + `.knowledge_tag_relations tr
					WHERE tr.knowledge_id=k.id AND tr.tag_id IN (SELECT value FROM json_each(?)))`
				args = append(args, tagValues(tags.Ordinary))
			}
			if len(tags.State) != 0 {
				pageSQL += ` AND c.state IN (SELECT value FROM json_each(?)) AND (` + store.LifecycleCurrentVerifiedSQL + `)`
				args = append(args, tagValues(tags.State))
			}
		}
		args = append(args, listArgs...)
		pageSQL += end
		if r.ListMode == "main" {
			countSQL := pageSQL + ` SELECT state,COUNT(*),SUM(attachment_count),MAX(observed AND NOT verified) FROM selected GROUP BY state`
			rows, err := tx.QueryContext(ctx, countSQL, args...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var state string
				var n, children int
				var invalid bool
				if err := rows.Scan(&state, &n, &children, &invalid); err != nil {
					rows.Close()
					return err
				}
				counts[state] = n
				total += n
				attachments += children
				inconsistent = inconsistent || invalid
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			// A main-document tag selection may show children of matched parents.
			// Orphan attachments are outside that result.
			if !filtered {
				if err := tx.QueryRowContext(ctx, pageSQL+`SELECT COUNT(*) FROM links CROSS JOIN scope WHERE orphan=1 AND (needle='' OR hit)`, args...).Scan(&orphans); err != nil {
					return err
				}
			}
		} else if err := tx.QueryRowContext(ctx, pageSQL+`SELECT COUNT(*) FROM selected`, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, pageSQL+`SELECT id,state,last_event_id,title,verified,observed,
			attachment_count,matching_attachments,hit FROM selected ORDER BY `+order+` LIMIT ? OFFSET ?`,
			append(args, r.PageSize, (r.Page-1)*r.PageSize)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d document
			var observed bool
			if err := rows.Scan(&d.DocumentID, &d.State, &d.LastEventID, &d.Title, &d.lifecycleVerified, &observed,
				&d.AttachmentCount, &d.MatchingAttachments, &d.SearchMatch); err != nil {
				return err
			}
			inconsistent = inconsistent || observed && !d.lifecycleVerified
			docs = append(docs, d)
		}
		return rows.Err()
	})
	if errors.Is(err, taggov.ErrInvalidWorkbenchTags) {
		return nil, err
	}
	if err != nil {
		return nil, errDatabase
	}
	degraded, err := s.enrichOverviewRows(ctx, r, docs, false, inconsistent)
	if err != nil {
		return nil, err
	}
	if r.ListMode != "main" {
		return map[string]any{"list_mode": r.ListMode, "documents": docs, "total": total, "page": r.Page, "page_size": r.PageSize}, nil
	}
	payload, err := s.overviewResponse(ctx, r, docs, total, counts, false, inconsistent, degraded)
	if err != nil {
		return nil, err
	}
	payload["list_mode"] = r.ListMode
	payload["attachment_total"] = attachments
	payload["orphan_total"] = orphans
	payload["tag_filter_version"] = workbenchTagFilterVersion
	if filtered {
		payload["tag_filter_applied"] = true
	}
	return payload, nil
}

func workbenchOrder(r Request) (string, error) {
	if r.ListMode == "children" {
		if !weknora.ValidID(r.DocumentID) {
			return "", errors.New("missing attachment parent")
		}
		return "hit DESC, sequence, title COLLATE NOCASE, id", nil
	}
	if r.ListMode == "orphans" {
		return "title COLLATE NOCASE, id", nil
	}
	if r.ListMode != "main" {
		return "", errors.New("invalid list mode")
	}
	var column string
	switch r.SortBy {
	case "", "title":
		column = "title COLLATE NOCASE"
	case "state":
		column = "state"
	case "family":
		column = "family COLLATE NOCASE"
	case "effective_until":
		column = "effective_until"
	default:
		return "", errors.New("invalid list sort")
	}
	direction := "ASC"
	switch r.SortOrder {
	case "", "asc":
	case "desc":
		direction = "DESC"
	default:
		return "", errors.New("invalid sort order")
	}
	return column + " " + direction + " NULLS LAST, id", nil
}
