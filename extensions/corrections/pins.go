package corrections

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// VersionedSource is an internal discovery hint, never an answer reference or a
// statement that a correction applies. The answer needs fresh source checks.
type VersionedSource struct {
	Source
	VersionID       string `json:"version_id"`
	ProjectRequired bool   `json:"project_required"`
}

// DiscoverPins reads a bounded set of reviewed current entries in one authorized
// library. An empty explicit set is empty, not an implicit whole-library grant.
func (s *Service) DiscoverPins(ctx context.Context, scope Scope, whole bool, ids []string, query, question string) ([]VersionedSource, bool, error) {
	pins := []VersionedSource{}
	if s == nil || s.db == nil {
		return nil, false, ErrUnavailable
	}
	if scope.TenantID == 0 || !ValidID(scope.KnowledgeBaseID) || len(ids) > 10000 || whole && len(ids) > 0 || !ValidQuery(query) || !ValidQuery(question) || strings.TrimSpace(query) == "" || strings.TrimSpace(question) == "" {
		return nil, false, ErrInvalid
	}
	for _, id := range ids {
		if !ValidID(id) {
			return nil, false, ErrInvalid
		}
	}
	terms := searchTerms(query)
	if !whole && len(ids) == 0 || len(terms) == 0 {
		return pins, false, nil
	}
	filter := activeOnly
	var args []any
	if !whole {
		list, _ := json.Marshal(ids)
		filter += " AND p.document_id IN (SELECT value FROM json_each(?))"
		args = append(args, string(list))
	}
	const readCap, resultCap = 64, 12
	// Stable subset, including a sentinel row so capped reads never claim a
	// complete negative. Bound elapsed time as well as returned/reviewed rows.
	filter += " ORDER BY p.feedback_id LIMIT ?"
	args = append(args, readCap+1)
	budget, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	partial := false
	err := s.db.View(budget, func(tx *sql.Tx) error {
		rows, e := readTx(budget, tx, scope, s.now(), filter, args...)
		if e != nil {
			return e
		}
		if len(rows) > readCap {
			partial = true
			rows = rows[:readCap]
		}
		type key struct{ doc, version, chunk string }
		seen := map[key]int{}
		for _, r := range rows {
			if r.State != "active" || !matches(terms, r) {
				continue
			}
			k := key{r.DocumentID, r.VersionID, r.ChunkID}
			needs := !appliesToProject(r.AppliesProject, question)
			if needs && (explicitOtherProject(r.AppliesProject, question) || !originalNamesCondition(question, r.AppliesWhen)) {
				continue
			}
			if idx, ok := seen[k]; ok {
				if pins[idx].ContentHash != r.contentHash {
					return ErrUnavailable
				}
				pins[idx].ProjectRequired = pins[idx].ProjectRequired || needs
				continue
			}
			if len(pins) >= resultCap {
				partial = true
				continue
			}
			seen[k] = len(pins)
			pins = append(pins, VersionedSource{Source: Source{DocumentID: r.DocumentID, ChunkID: r.ChunkID, ContentHash: r.contentHash}, VersionID: r.VersionID, ProjectRequired: needs})
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return pins, partial, nil
}

func originalNamesCondition(question, condition string) bool {
	norm := func(s string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
	}
	q, c := norm(question), norm(condition)
	if c == "" || len(searchTerms(c)) == 0 {
		return false
	}
	if strings.IndexFunc(c, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
		return utf8.RuneCountInString(c) >= 4 && strings.Contains(q, c)
	}
	return utf8.RuneCountInString(c) >= 4 && strings.Contains(" "+q+" ", " "+c+" ")
}
