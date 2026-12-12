package extensionbridge

import (
	"context"
	"encoding/json"
	"regexp"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

type selectedAttachmentFence struct{}

const selectedDownloadMarker = "selected_attachment_download"

// Match a request for the parent's download links, not a checklist, a
// particular appendix, a description of a download process or a query rewrite.
const (
	zhAttachment = `(?:附件|附表|附录|附錄)`
	enAttachment = `\b(?:attachments?|annex(?:es)?|appendi(?:x|ces))\b`
	linkName     = `(?:链接|連結|地址|入口|按钮|按鈕)`
)

var (
	downloadNoun    = regexp.MustCompile(`(?i)` + zhAttachment + `|` + enAttachment)
	downloadRequest = regexp.MustCompile(`(?i)(?:` +
		`(?:下载|下載)` + linkName + `|` + zhAttachment + `的?` + linkName + `|` +
		`(?:下载|下載)(?:这份|全部|所有|该|本|此|的|制度|文件|\s)*` + zhAttachment + `|` +
		zhAttachment + `(?:下载|下載)|` +
		`\bdownload\s+(?:(?:the|all|these|its|this|document['’]s)\s+)*` + enAttachment + `|` +
		enAttachment + `\s+(?:download(?: links?)?|links?)|\blinks?\s+(?:to|for)\s+(?:the )?` + enAttachment +
		`)(?:在哪里|在哪|在哪儿|怎么拿到|可以吗|可以嗎|一下|please|吗|嗎|呢)?[\s。！!？?.]*$`)
	excludedDownload = regexp.MustCompile(`(?i)不要|不用|无需|不需要|不必|禁止|勿|旧版|舊版|历史|歷史|上一版|废止|已失效|字段|欄位|\b(no|not|never|don['’]t|without|previous|old|historical|archived|expired|fields?)\b`)
)

func attachSelectedDownloads(ctx context.Context, a types.FeedbackCitationAnchor, metadata map[string]string) {
	delete(metadata, "related_attachments")
	delete(metadata, selectedDownloadMarker)
	question := OriginalCorrectionQuestion(ctx)
	if !downloadNoun.MatchString(question) || !downloadRequest.MatchString(question) || specificAnnex.MatchString(question) || excludedDownload.MatchString(question) {
		return
	}
	q := boundPinsRequest{uuid.NewString(), a.TenantID, a.KnowledgeBaseID, map[string]string{a.DocumentID: a.VersionID}}
	res, ok := checkedBoundCards(ctx, q, fetchBoundCards)
	if !ok || res.Partial || len(res.Links[a.DocumentID]) >= 32 {
		return
	}
	var cards []RelatedAttachment
	seen := map[string]bool{}
	for _, card := range res.Links[a.DocumentID] {
		if seen[card.KnowledgeID] {
			return
		}
		seen[card.KnowledgeID] = true
		if card.MappingStatus == "manual" || card.MappingStatus == "confirmed" {
			cards = append(cards, card)
		}
	}
	if len(cards) == 0 {
		return
	}
	if raw, err := json.Marshal(cards); err == nil {
		metadata["related_attachments"] = string(raw)
		metadata[selectedDownloadMarker] = a.VersionID
	}
}
