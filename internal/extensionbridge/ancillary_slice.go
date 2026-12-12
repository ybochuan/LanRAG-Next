package extensionbridge

import (
	"context"
	"regexp"
	"strings"
)

type strictNamedDocumentKey struct{}

// Native retrieval may incidentally return an unversioned annex, but an
// expressly named file or requested appendix must never be silently skipped.
func WithNamedDocumentCheck(ctx context.Context, query, question string, names ...string) context.Context {
	if ctx.Value(strictNamedDocumentKey{}) == true {
		return ctx
	}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n != "" && (strings.Contains(strings.ToLower(question), strings.ToLower(n)) || strings.Contains(strings.ToLower(query), strings.ToLower(n))) {
			return context.WithValue(ctx, strictNamedDocumentKey{}, true)
		}
	}
	return ctx
}

var ancillaryIntent = regexp.MustCompile(`(?i)附件|附录|附錄|附表|附页|附頁|付録|添付|別紙|별첨|부록|첨부|приложени|вложени|\b(annex(es)?|appendi(x|ces)|attachments?|enclosures?|exhibits?|attached|download)\b`)

func asksForAttachment(s string) bool { return ancillaryIntent.MatchString(s) }

func (r EvidenceSliceResult) validCoverage(docs map[string]bool, allow bool) bool {
	if len(r.Versions) == 0 || len(r.OmittedAncillaryDocumentIDs) > 0 && !allow || len(r.Versions)+len(r.OmittedAncillaryDocumentIDs) != len(docs) {
		return false
	}
	for id, v := range r.Versions {
		if !docs[id] || !sourceID(v) {
			return false
		}
	}
	omitted := map[string]bool{}
	for _, d := range r.OmittedAncillaryDocumentIDs {
		if !docs[d] || omitted[d] || r.Versions[d] != "" {
			return false
		}
		omitted[d] = true
	}
	return true
}
