package tools

import (
	"context"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
)

func attachCheckedDownloads(ctx context.Context, refs []*types.SearchResult, targets types.SearchTargets, enrich func(context.Context, string, map[string]string, []*types.SearchResult, types.SearchTargets) extensionbridge.BoundAttachmentState, skipped ...map[string]bool) map[string]extensionbridge.BoundAttachmentState {
	groups := map[string][]*types.SearchResult{}
	var pinned []*types.SearchResult
	for _, r := range refs {
		if r != nil && r.Metadata["source_version_id"] != "" {
			pinned = append(pinned, r)
			groups[r.KnowledgeBaseID] = append(groups[r.KnowledgeBaseID], r)
		}
	}
	states := map[string]extensionbridge.BoundAttachmentState{}
	ctx, cancel := context.WithTimeout(ctx, extensionbridge.BoundAttachmentBudget)
	defer cancel()
	for _, kb := range extensionbridge.OrderedAttachmentKBs(pinned) {
		rows := groups[kb]
		if ctx.Err() != nil || len(skipped) > 0 && skipped[0][kb] {
			states[kb] = extensionbridge.BoundAttachmentsPartial
			continue
		}
		pins := map[string]string{}
		for _, r := range rows {
			if v := r.Metadata["source_version_id"]; v != "" {
				pins[r.KnowledgeID] = v
			}
		}
		states[kb] = enrich(ctx, kb, pins, rows, targets)
	}
	return states
}
