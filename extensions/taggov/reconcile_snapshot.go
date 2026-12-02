package taggov

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

const stateNamespace = "gov:state:"

// ProjectionSnapshotReport is a diagnostic for the supplied offline scope.
// Differences are expressed as canonical codes, never as write instructions.
type ProjectionSnapshotReport struct {
	Documents    []DocumentProjectionDiff `json:"documents"`
	OmittedCount int                      `json:"omitted_count"`
	Directory    []ProjectionIssue        `json:"directory_issues"`
}

type DocumentProjectionDiff struct {
	DocumentID string                   `json:"document_id"`
	Categories []CategoryProjectionDiff `json:"categories"`
	Issues     []ProjectionIssue        `json:"association_issues,omitempty"`
}

type CategoryProjectionDiff struct {
	Category  string            `json:"category"`
	Status    string            `json:"status"`
	FactKnown bool              `json:"fact_known"`
	Missing   []string          `json:"missing,omitempty"`
	Extra     []string          `json:"extra,omitempty"`
	Issues    []ProjectionIssue `json:"issues,omitempty"`
}

type ProjectionIssue struct {
	Code   string `json:"code,omitempty"`
	TagID  string `json:"tag_id,omitempty"`
	Reason string `json:"reason"`
}

// ReconcileProjectionSnapshot compares explicitly authorized live documents in
// checkpointed SQLite snapshots. It never initializes, remaps or reapplies tags.
func ReconcileProjectionSnapshot(ctx context.Context, native, extension *sql.Tx, tenant uint64, kb string, documents []string) (ProjectionSnapshotReport, error) {
	var report ProjectionSnapshotReport
	if native == nil || extension == nil || tenant == 0 || !weknora.ValidID(kb) || len(documents) == 0 || len(documents) > 1000 {
		return report, errors.New("tenant, knowledge base and 1..1000 authorized documents required")
	}
	seen := make(map[string]bool, len(documents))
	for _, doc := range documents {
		if !weknora.ValidID(doc) || seen[doc] {
			return report, errors.New("invalid or duplicate authorized document")
		}
		seen[doc] = true
	}
	var kbType string
	if err := native.QueryRowContext(ctx, `SELECT type FROM knowledge_bases WHERE tenant_id=? AND id=? AND deleted_at IS NULL`, tenant, kb).Scan(&kbType); err != nil {
		return report, err
	}
	if kbType != "document" {
		return report, errors.New("projection reconciliation requires a document knowledge base")
	}
	scope := Scope{TenantID: tenant, KnowledgeBaseID: kb}
	directory, err := readProjectionDirectory(ctx, native, extension, "main", scope)
	if err != nil {
		return report, err
	}
	report.Directory = directory.issues()
	associations, err := readProjectionAssociations(ctx, native, scope, documents)
	if err != nil {
		return report, err
	}
	report.OmittedCount = len(documents) - len(associations)
	report.Documents = make([]DocumentProjectionDiff, 0, len(associations))
	for _, doc := range documents {
		ids, ok := associations[doc]
		if !ok {
			continue
		}
		scope.DocumentID = doc
		facts, err := readProjectionFacts(ctx, extension, scope)
		if err != nil {
			return ProjectionSnapshotReport{}, err
		}
		diff := DocumentProjectionDiff{DocumentID: doc}
		for _, id := range ids {
			if _, ok := directory.native[id]; !ok {
				diff.Issues = append(diff.Issues, ProjectionIssue{TagID: id, Reason: "unverified_native_association"})
			}
		}
		for _, fact := range facts {
			diff.Categories = append(diff.Categories, compareCategory(directory, fact, ids, len(diff.Issues) > 0))
		}
		report.Documents = append(report.Documents, diff)
	}
	return report, nil
}

func readProjectionAssociations(ctx context.Context, tx *sql.Tx, scope Scope, documents []string) (map[string][]string, error) {
	ids, err := json.Marshal(documents)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT k.id,r.tag_id FROM knowledges k
LEFT JOIN knowledge_tag_relations r ON r.knowledge_id=k.id
WHERE k.tenant_id=? AND k.knowledge_base_id=? AND k.deleted_at IS NULL
AND k.id IN (SELECT value FROM json_each(?)) ORDER BY k.id,r.tag_id`, scope.TenantID, scope.KnowledgeBaseID, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string][]string, len(documents))
	for rows.Next() {
		var doc string
		var id sql.NullString
		if err := rows.Scan(&doc, &id); err != nil {
			return nil, err
		}
		list := result[doc]
		if id.Valid {
			list = append(list, id.String)
		}
		result[doc] = list
	}
	return result, rows.Err()
}

type projectionFact struct {
	namespace string
	known     bool
	codes     []string
}

func readProjectionFacts(ctx context.Context, tx *sql.Tx, scope Scope) ([]projectionFact, error) {
	facts := []projectionFact{{namespace: stateNamespace}, {namespace: familyNamespace}, {namespace: relationNamespace}}
	state, _, err := store.ReadLifecycleCurrentTx(ctx, tx, scope.TenantID, scope.KnowledgeBaseID, scope.DocumentID)
	if err == nil && supportedScopeState(state) {
		facts[0].known, facts[0].codes = true, []string{stateNamespace + state}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, store.ErrLifecycleInconsistent) {
		return nil, err
	}
	family, err := publishedFamilyTx(ctx, tx, scope)
	if err == nil {
		facts[1].known = true
		if family != "" {
			facts[1].codes = []string{familyNamespace + family}
		}
	} else if !errors.Is(err, errFamilyProjectionUnmanaged) {
		return nil, err
	}
	types, known, err := relationFactsTx(ctx, tx, scope, true)
	if err != nil {
		return nil, err
	}
	facts[2].known = known
	for _, kind := range types {
		facts[2].codes = append(facts[2].codes, relationNamespace+kind)
	}
	return facts, nil
}

func compareCategory(directory projectionDirectory, fact projectionFact, ids []string, unknownAssociation bool) CategoryProjectionDiff {
	diff := CategoryProjectionDiff{Category: strings.TrimSuffix(strings.TrimPrefix(fact.namespace, "gov:"), ":"), FactKnown: fact.known}
	actual := make(map[string]bool)
	for _, id := range ids {
		tag, found := directory.native[id]
		if !found {
			continue
		}
		for _, code := range directory.codesForAssociation(id, tag.name, fact.namespace) {
			if issue := directory.check(code); issue.Reason != "" {
				if issue.TagID == "" {
					issue.TagID = id
				}
				diff.Issues = append(diff.Issues, issue)
			} else if code != tag.name {
				diff.Issues = append(diff.Issues, ProjectionIssue{TagID: id, Reason: "binding_name_mismatch"})
			} else {
				actual[code] = true
			}
		}
	}
	if fact.known {
		for _, code := range fact.codes {
			if issue := directory.check(code); issue.Reason != "" {
				diff.Issues = append(diff.Issues, issue)
				continue
			}
			if !actual[code] {
				diff.Missing = append(diff.Missing, code)
			}
			delete(actual, code)
		}
		for code := range actual {
			diff.Extra = append(diff.Extra, code)
		}
		slices.Sort(diff.Extra)
	}
	switch {
	case len(diff.Issues) > 0 || unknownAssociation:
		diff.Status = "blocked"
		diff.Missing, diff.Extra = nil, nil
	case !fact.known:
		diff.Status = "unknown"
	case len(diff.Missing)+len(diff.Extra) > 0:
		diff.Status = "drift"
	default:
		diff.Status = "matched"
	}
	diff.Issues = uniqueProjectionIssues(diff.Issues)
	return diff
}
