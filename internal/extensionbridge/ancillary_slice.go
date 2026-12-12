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

// Checklist questions ask for the parent's requirements. A request for
// the contents of a particular appendix must still pass strict verification.
var listIntent = regexp.MustCompile(`(?i)哪些|清单|列表|列出|列举|有什么|有哪些|哪几|什么表|哪些表|\b(which|list|what forms|what attachments)\b`)
var specificAnnex = regexp.MustCompile(`(?i)(附件|附表|附录)\s*[一二三四五六七八九十0-9A-Za-z]|\b(appendix|annex|attachment)\s+[a-z0-9]\b`)

func ParentChecklist(question string) bool {
	return asksForAttachment(question) && listIntent.MatchString(question) && !specificAnnex.MatchString(question)
}

const ChecklistPolicy = "仅按核验过的主制度条款和适用勘误回答，逐项引用并区分适用条件。附件卡仅供下载，不是附件正文或必填依据。不可根据文件名推断必填项。请明确告知用户无法确认完整清单，不得编造未核验的表格或链接。"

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
