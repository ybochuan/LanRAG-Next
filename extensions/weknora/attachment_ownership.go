package weknora

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
)

// AttachmentOwnership is the native ownership evidence of one document. Reason
// is non-empty when the record cannot be trusted, so callers never have to
// guess a parent or treat an unusable row as an attachment.
type AttachmentOwnership struct {
	ID               string
	TenantID         uint64
	KnowledgeBaseID  string
	FileName         string
	FolderPath       string
	ParseStatus      string
	IsAttachment     bool
	ParentDocumentID string
	Reason           string
}

// maxAttachmentOwnershipPages bounds one read-only ownership scan to 20000
// documents so a takeover can never turn into an unbounded crawl.
const maxAttachmentOwnershipPages = 200

func (c *Client) decodeAttachmentOwnership(d nativeAttachmentDocument, kbs map[string]bool) (AttachmentOwnership, error) {
	if !ValidID(d.ID) || d.TenantID != c.tenant || !kbs[d.KBID] {
		return AttachmentOwnership{}, errors.New("attachment ownership scope mismatch")
	}
	out := AttachmentOwnership{ID: d.ID, TenantID: d.TenantID, KnowledgeBaseID: d.KBID, FileName: d.FileName, FolderPath: d.FolderPath, ParseStatus: d.ParseStatus}
	var flag string
	if raw, ok := d.Metadata["is_attachment"]; ok && json.Unmarshal(raw, &flag) != nil {
		out.Reason = "invalid_attachment_metadata"
		return out, nil
	}
	out.IsAttachment = flag == "true"
	if !out.IsAttachment {
		return out, nil
	}
	out.ParentDocumentID = d.value("parent_document_id")
	if !ValidID(out.ParentDocumentID) || out.ParentDocumentID == out.ID {
		out.Reason = "invalid_attachment_parent"
	}
	return out, nil
}

// ListAttachmentOwnership reads every document of one library without changing
// any record. Unlike ListAttachmentDocuments it does not fail on a single
// unusable attachment row: the reason travels with that row instead, so one
// broken record cannot block a takeover.
func (c *Client) ListAttachmentOwnership(ctx context.Context, kb string) ([]AttachmentOwnership, error) {
	if !ValidID(kb) {
		return nil, errors.New("invalid attachment KB")
	}
	result := []AttachmentOwnership{}
	seen := map[string]bool{}
	for page := 1; page != 0; {
		if page > maxAttachmentOwnershipPages {
			return nil, errors.New("attachment ownership scan exceeds page limit")
		}
		var out struct {
			Pagination
			Data []nativeAttachmentDocument `json:"data"`
		}
		if e := c.JSON(ctx, "GET", "/api/v1/knowledge-bases/"+url.PathEscape(kb)+"/knowledge", url.Values{"page": {strconv.Itoa(page)}, "page_size": {"100"}}, nil, &out); e != nil {
			return nil, e
		}
		next, e := out.Pagination.Next(page, 100, len(out.Data))
		if e != nil {
			return nil, e
		}
		for _, d := range out.Data {
			v, e := c.decodeAttachmentOwnership(d, map[string]bool{kb: true})
			if e != nil {
				return nil, e
			}
			if seen[v.ID] {
				return nil, errors.New("duplicate attachment ownership identity")
			}
			seen[v.ID] = true
			result = append(result, v)
		}
		page = next
	}
	return result, nil
}
