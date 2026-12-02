package taggov

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"strings"
)

type snapshotTag struct {
	name string
	live bool
}

type snapshotBinding struct {
	id       string
	verified bool
}

type projectionDirectory struct {
	scope    Scope
	native   map[string]snapshotTag
	names    map[string][]string
	bindings map[string]snapshotBinding
	boundIDs map[string][]string
}

func normalizeCode(code string) string { return strings.ToLower(strings.TrimSpace(code)) }

func canonicalProjectionCode(code string) bool {
	if value, ok := strings.CutPrefix(code, stateNamespace); ok {
		return supportedScopeState(value)
	}
	for _, ns := range []string{familyNamespace, relationNamespace} {
		if value, ok := strings.CutPrefix(code, ns); ok && value != "" && len(code) <= 128 {
			return strings.IndexFunc(value, func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
			}) < 0
		}
	}
	return false
}

func readProjectionDirectory(ctx context.Context, native, extension *sql.Tx, nativeSchema string, scope Scope) (projectionDirectory, error) {
	d := projectionDirectory{scope: scope, native: make(map[string]snapshotTag), names: make(map[string][]string), bindings: make(map[string]snapshotBinding), boundIDs: make(map[string][]string)}
	rows, err := native.QueryContext(ctx, `SELECT id,name,deleted_at IS NULL FROM `+nativeSchema+`.knowledge_tags WHERE tenant_id=? AND knowledge_base_id=?`, scope.TenantID, scope.KnowledgeBaseID)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var id string
		var tag snapshotTag
		if err := rows.Scan(&id, &tag.name, &tag.live); err != nil {
			rows.Close()
			return d, err
		}
		d.native[id] = tag
		code := normalizeCode(tag.name)
		if strings.HasPrefix(code, "gov:") {
			d.names[code] = append(d.names[code], id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}
	rows, err = extension.QueryContext(ctx, `SELECT canonical_name,tag_id,verified_at>0 FROM ext_kb_tag_mapping WHERE tenant_id=? AND knowledge_base_id=? ORDER BY canonical_name`,
		strconv.FormatUint(scope.TenantID, 10), scope.KnowledgeBaseID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var binding snapshotBinding
		if err := rows.Scan(&code, &binding.id, &binding.verified); err != nil {
			return d, err
		}
		d.bindings[code] = binding
		d.boundIDs[binding.id] = append(d.boundIDs[binding.id], code)
	}
	return d, rows.Err()
}

func (d projectionDirectory) check(code string) ProjectionIssue {
	binding, mapped := d.bindings[code]
	ids := d.names[normalizeCode(code)]
	issue := ProjectionIssue{TagID: binding.id}
	if issue.TagID == "" && len(ids) == 1 {
		issue.TagID = ids[0]
	}
	if !canonicalProjectionCode(code) {
		issue.Reason = "unsupported_or_noncanonical_code"
		return issue
	}
	issue.Code = code
	tag, exists := d.native[binding.id]
	switch {
	case len(ids) > 1:
		issue.Reason = "ambiguous_native_name"
	case mapped && len(d.boundIDs[binding.id]) > 1:
		issue.Reason = "duplicate_mapping_id"
	case !mapped && len(ids) == 0:
		issue.Reason = "directory_missing"
	case !mapped:
		issue.Reason = "binding_missing"
	case !exists:
		issue.Reason = "native_tag_missing_or_out_of_scope"
	case !tag.live:
		issue.Reason = "native_tag_inactive"
	case tag.name != code:
		issue.Reason = "binding_name_mismatch"
	case !binding.verified:
		issue.Reason = "binding_unverified"
	case managedTagID(d.scope, code) != binding.id:
		issue.Reason = "legacy_binding_requires_provenance"
	}
	return issue
}

func (d projectionDirectory) issues() []ProjectionIssue {
	result := []ProjectionIssue{}
	for _, code := range managedLifecycleNames() {
		if issue := d.check(code); issue.Reason != "" {
			result = append(result, issue)
		}
	}
	for code := range d.bindings {
		if issue := d.check(code); issue.Reason != "" {
			result = append(result, issue)
		}
	}
	for id, tag := range d.native {
		if strings.HasPrefix(normalizeCode(tag.name), "gov:") && d.bindings[tag.name].id != id {
			issue := d.check(tag.name)
			issue.TagID = id
			result = append(result, issue)
		}
	}
	return uniqueProjectionIssues(result)
}

func (d projectionDirectory) codesForAssociation(id, name, namespace string) []string {
	var codes []string
	if strings.HasPrefix(normalizeCode(name), namespace) {
		codes = append(codes, name)
	}
	for _, code := range d.boundIDs[id] {
		if code != name && strings.HasPrefix(normalizeCode(code), namespace) {
			codes = append(codes, code)
		}
	}
	return codes
}

func uniqueProjectionIssues(issues []ProjectionIssue) []ProjectionIssue {
	slices.SortFunc(issues, func(a, b ProjectionIssue) int {
		if n := strings.Compare(a.Code, b.Code); n != 0 {
			return n
		}
		if n := strings.Compare(a.TagID, b.TagID); n != 0 {
			return n
		}
		return strings.Compare(a.Reason, b.Reason)
	})
	return slices.Compact(issues)
}
