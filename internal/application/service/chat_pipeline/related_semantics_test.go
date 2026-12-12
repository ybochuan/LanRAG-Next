package chatpipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/extensionbridge"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestRelatedAnswerSemanticPinsMatchFinalQuestionContexts(t *testing.T) {
	for _, mode := range []string{"effective", "trimmed", "wrong-pin", "no-proof"} {
		t.Run(mode, func(t *testing.T) {
			a := extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: "kb-a", DocumentID: "doc-rule-opaque", VersionID: "v-rule"}, ChunkID: "c-rule"}
			b := extensionbridge.RelatedHit{RelatedAnchor: extensionbridge.RelatedAnchor{KnowledgeBaseID: "kb-a", DocumentID: "doc-notice-opaque", VersionID: "v-notice"}, ChunkID: "c-notice"}
			row := func(h extensionbridge.RelatedHit) *types.SearchResult {
				return &types.SearchResult{ID: h.ChunkID, KnowledgeBaseID: h.KnowledgeBaseID, KnowledgeID: h.DocumentID, KnowledgeTitle: "doc " + h.DocumentID, Content: "checked body " + strings.TrimSuffix(strings.TrimPrefix(h.DocumentID, "doc-"), "-opaque"), ChunkType: "text", Metadata: map[string]string{"source_version_id": h.VersionID}}
			}
			check := func(h extensionbridge.RelatedHit) extensionbridge.EvidenceSliceResult {
				return extensionbridge.EvidenceSliceResult{Status: "checked_no_match", Versions: map[string]string{h.DocumentID: h.VersionID}, FeedbackSources: []types.FeedbackCitationAnchor{{TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: h.DocumentID, ChunkID: h.ChunkID, VersionID: h.VersionID, ContentHash: types.FeedbackCitationContentHash(row(h).Content)}}}
			}
			m := &answerEvidence{status: "checked_no_match", attachmentPins: map[string]map[string]string{"kb-a": {"doc-rule-opaque": "v-rule"}}, slices: []extensionbridge.EvidenceSliceResult{check(a)}}
			cm := &types.ChatManage{}
			cm.Query = "Which rule applies?"
			cm.MergeResult = []*types.SearchResult{row(a)}
			noop := func(context.Context, uint64, string, string, string) ([]*types.SearchResult, bool, error) {
				return nil, false, nil
			}
			expand := func(_ context.Context, hits []extensionbridge.RelatedHit, _, _ string, _ extensionbridge.RelatedBodyReader) extensionbridge.RelatedExpansion {
				require.Equal(t, []extensionbridge.RelatedHit{a}, hits)
				h := extensionbridge.RelatedHint{Source: b, Target: a, Kind: "conflicts_with", AppliesWhen: "night-only", Resolution: "prefer_source", DecisionNote: "reviewed <note>"}
				if mode == "wrong-pin" {
					h.Source.VersionID = "stale"
				}
				slice := check(b)
				if mode == "no-proof" {
					slice.FeedbackSources = nil
				}
				hints := []extensionbridge.RelatedHint{h}
				for _, kind := range []string{"amends", "interprets", "repeals", "cites", "explains_more", "reading_note"} {
					extra := extensionbridge.RelatedHint{Source: h.Source, Target: a, Kind: kind}
					if kind == "repeals" {
						extra.EffectiveAtMS = 4102444800000
					}
					hints = append(hints, extra)
				}
				for _, role := range [][2]string{{"supersedes", "published"}, {"split_from", "published"}, {"derived_from", "projection_only"}, {"rendition_of", "binding_only"}, {"repeals", "applied"}} {
					hints = append(hints, extensionbridge.RelatedHint{Source: h.Source, Kind: role[0], SourceStatus: role[1]})
				}
				return extensionbridge.RelatedExpansion{Status: "checked", Hints: hints, Sources: []extensionbridge.RelatedSource{{Anchor: a.RelatedAnchor, Target: b.RelatedAnchor, Kind: "conflicts_with", Rows: []*types.SearchResult{row(b)}, Check: slice}}}
			}
			require.NoError(t, m.related(t.Context(), cm, noop, expand))
			messages, reg := prepareMessagesWithModelContext(t.Context(), cm)
			msgs := reg.EncodeMessages(messages)
			if mode == "trimmed" {
				for i := range msgs {
					msgs[i].Content = strings.ReplaceAll(msgs[i].Content, "checked body notice", "cut body")
				}
			}
			got := m.addProviderGuidance(msgs, reg)
			require.NotContains(t, got[0].Content, "night-only")
			require.NotContains(t, got[0].Content, "reviewed <note>")
			user := got[len(got)-1].Content
			for _, want := range []string{"checked_source_roles", "supersedes", "split_from", "derived_from", "rendition_of", "applied", "scheduled_for_utc", "2100-01-01T00:00:00Z", "amends", "interprets", "cites", "explains_more", "reading_note"} {
				if mode == "effective" {
					require.Contains(t, user, want)
				} else {
					require.NotContains(t, user, want)
				}
			}
			if mode == "effective" {
				require.Contains(t, user, "checked body rule")
				require.Contains(t, user, "checked body notice")
				require.Contains(t, user, `"source":"`+reg.ChunkHandle(b.ChunkID)+`","target":"`+reg.ChunkHandle(a.ChunkID)+`"`)
				require.Contains(t, user, "prefer_source")
				require.Contains(t, user, "night-only")
				require.Contains(t, user, `reviewed \u003cnote\u003e`)
				require.NotContains(t, user, "v-notice")
				require.Equal(t, "checked_no_match", m.status)
			} else {
				require.NotContains(t, user, "night-only")
				require.Equal(t, "partial_sources", m.status)
			}
		})
	}
}
