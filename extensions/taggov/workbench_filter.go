package taggov

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// WorkbenchTagGroups is the initial v2 workbench selection for one document KB.
// State contains native tag IDs before validation and state codes afterwards.
type WorkbenchTagGroups struct {
	Ordinary []string
	State    []string
}

// ErrInvalidWorkbenchTags covers absent, foreign, deleted and misclassified IDs.
var ErrInvalidWorkbenchTags = errors.New("invalid tag selection for workbench scope")

// ResolveWorkbenchTags verifies tag identities in the same native snapshot as
// the eventual page. Ordinary IDs stay native and lifecycle IDs become codes.
func ResolveWorkbenchTags(ctx context.Context, tx *sql.Tx, schema string, scope Scope, groups WorkbenchTagGroups) (WorkbenchTagGroups, error) {
	var kbType string
	err := tx.QueryRowContext(ctx, `SELECT type FROM `+schema+`.knowledge_bases
		WHERE id=? AND tenant_id=? AND deleted_at IS NULL`, scope.KnowledgeBaseID, scope.TenantID).Scan(&kbType)
	if errors.Is(err, sql.ErrNoRows) || err == nil && kbType != "document" {
		return WorkbenchTagGroups{}, ErrInvalidWorkbenchTags
	}
	if err != nil {
		return WorkbenchTagGroups{}, err
	}
	directory, err := readProjectionDirectory(ctx, tx, tx, schema, scope)
	if err != nil {
		return WorkbenchTagGroups{}, err
	}
	for _, id := range groups.Ordinary {
		tag := directory.native[id]
		if !tag.live || strings.TrimSpace(tag.name) == "" || strings.HasPrefix(normalizeCode(tag.name), "gov:") || len(directory.boundIDs[id]) != 0 {
			return WorkbenchTagGroups{}, ErrInvalidWorkbenchTags
		}
	}
	result := WorkbenchTagGroups{Ordinary: groups.Ordinary}
	for _, id := range groups.State {
		tag := directory.native[id]
		state, ok := strings.CutPrefix(tag.name, stateNamespace)
		if !tag.live || !ok || !supportedScopeState(state) || directory.bindings[tag.name].id != id || directory.check(tag.name).Reason != "" {
			return WorkbenchTagGroups{}, ErrInvalidWorkbenchTags
		}
		result.State = append(result.State, state)
	}
	return result, nil
}
