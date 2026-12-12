package modelcontext

import (
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"html"
	"regexp"
	"strings"
)

// Select bodies from the provider-bound representation, after rendering and
// any tool-output budget. The opaque chunk handle is produced by this turn's
// registry; arbitrary question text, summaries and attachment cards cannot
// turn a retrieved row into a consumed source.
var feedbackChunkFrame = regexp.MustCompile(`(?s)<chunk id="(chunk://[0-9]+)" [^<>]*>(.*?)</chunk>`)
var feedbackBodyFrame = regexp.MustCompile(`(?s)<content>([^<]*)</content>`)

func (r *Registry) ConsumedFeedbackSources(proof []types.FeedbackCitationAnchor, messages []chat.Message, toolOnly bool) []types.FeedbackCitationAnchor {
	if r == nil || len(proof) == 0 {
		return nil
	}
	hashes := map[string]string{}
	for _, m := range messages {
		if (toolOnly && m.Role != "tool") || (!toolOnly && m.Role != "user" && m.Role != "system") {
			continue
		}
		for _, frame := range feedbackChunkFrame.FindAllStringSubmatch(m.Content, -1) {
			body := feedbackBodyFrame.FindStringSubmatch(frame[2])
			if len(body) != 2 {
				continue
			}
			hash := types.FeedbackCitationContentHash(html.UnescapeString(body[1]))
			if old, exists := hashes[frame[1]]; exists && old != hash {
				hash = ""
			}
			hashes[frame[1]] = hash
		}
	}
	var matched []types.FeedbackCitationAnchor
	for _, a := range proof {
		h := r.ChunkHandle(a.ChunkID)
		if strings.HasPrefix(h, "chunk://") && a.ContentHash != "" && hashes[h] == a.ContentHash {
			matched = append(matched, a)
		}
	}
	return matched
}
