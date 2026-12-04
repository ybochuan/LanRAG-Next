package management

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/ybochuan/LanRAG-Next/extensions/dependencies"
	"github.com/ybochuan/LanRAG-Next/extensions/lineage"
)

// readableKnowledgeBases is the per-request library set the native facade
// resolved for this caller. The request's own library is always readable, and a
// Core that sends no readable scope therefore displays only the root library.
func (s *Server) readableKnowledgeBases(r Request) map[string]bool {
	kbs := s.relationKnowledgeBases(r)
	readable := make(map[string]bool, len(kbs))
	for _, kb := range kbs {
		readable[kb] = true
	}
	return readable
}

// readableAssessment drops dependency rows in libraries the caller cannot read.
// The document's own governance facts (configured, reason, holds, review due)
// stay: they carry no peer identifier and the workbench needs them to explain a
// stale or blocked state. Hidden rows are removed outright and never counted.
func readableAssessment(a dependencies.Assessment, readable map[string]bool) dependencies.Assessment {
	parents := make([]dependencies.Parent, 0, len(a.Parents))
	sources := make([]dependencies.SourceRef, 0, len(a.Sources))
	dropped := false
	for _, parent := range a.Parents {
		if readable[parent.KnowledgeBaseID] {
			parents = append(parents, parent)
			continue
		}
		dropped = true
	}
	for _, source := range a.Sources {
		if readable[source.KnowledgeBaseID] {
			sources = append(sources, source)
			continue
		}
		dropped = true
	}
	if !dropped {
		return a
	}
	a.Parents, a.Sources = parents, sources
	return a
}

// readableSupplementView filters the declaration's parallel parent arrays and
// its dependency assessment with the same readable set. A parent whose library
// is missing from the parallel array is treated as unreadable.
func readableSupplementView(view lineage.SupplementView, readable map[string]bool) lineage.SupplementView {
	parents := make([]string, 0, len(view.Parents))
	kbs := make([]string, 0, len(view.Parents))
	for i, id := range view.Parents {
		kb := ""
		if i < len(view.ParentKnowledgeBaseIDs) {
			kb = view.ParentKnowledgeBaseIDs[i]
		}
		if !readable[kb] {
			continue
		}
		parents = append(parents, id)
		kbs = append(kbs, kb)
	}
	view.Parents, view.ParentKnowledgeBaseIDs = parents, kbs
	view.Assessment = readableAssessment(view.Assessment, readable)
	return view
}

// unreadableSupplementParents reports whether the current declaration of this
// document names parents in libraries the caller cannot read. The editor
// rebuilds a declaration from the parents it can see, so saving a filtered view
// would silently delete cross-library parents; callers must refuse that write.
func (s *Server) unreadableSupplementParents(ctx context.Context, r Request, readable map[string]bool) (bool, error) {
	tenant := strconv.FormatUint(r.TenantID, 10)
	unreadable := false
	err := s.db.View(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT p.knowledge_base_id FROM ext_supplement_parents p
			JOIN ext_supplement_current c ON c.tenant_id=p.tenant_id AND c.knowledge_base_id=p.knowledge_base_id AND c.document_id=p.document_id AND c.declaration_id=p.declaration_id
			WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.document_id=?
			UNION ALL
			SELECT p.parent_knowledge_base_id FROM ext_supplement_cross_parents p
			JOIN ext_supplement_current c ON c.tenant_id=p.tenant_id AND c.knowledge_base_id=p.knowledge_base_id AND c.document_id=p.document_id AND c.declaration_id=p.declaration_id
			WHERE c.tenant_id=? AND c.knowledge_base_id=? AND c.document_id=?`,
			tenant, r.KnowledgeBaseID, r.DocumentID, tenant, r.KnowledgeBaseID, r.DocumentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kb string
			if err := rows.Scan(&kb); err != nil {
				return err
			}
			if !readable[kb] {
				unreadable = true
			}
		}
		return rows.Err()
	})
	return unreadable, err
}
