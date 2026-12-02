package service

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestGovernedTagProtectionRejectsBeforeDeletingFAQContent(t *testing.T) {
	f := newFAQWriteFixture(t)
	t.Setenv("AGENTRAG_NATIVE_TAG_GOVERNANCE", "1")
	t.Setenv("AGENTRAG_TENANT_ID", "7")
	t.Setenv("AGENTRAG_KB_IDS", "kb")
	require.NoError(t, f.db.Model(&types.KnowledgeTag{}).Where("id = ?", "tag").Update("name", " Gov:relation:cites ").Error)
	_, err := f.tags.CreateTag(f.ctx, "kb", " GOV:state:active ", "", 0)
	require.ErrorContains(t, err, "governed_tag_conflict")
	_, err = f.tags.FindOrCreateTagByName(f.ctx, "kb", " Gov:relation:cites ")
	require.ErrorContains(t, err, "governed_tag_conflict")
	_, err = f.tags.UpdateTag(f.ctx, "tag", nil, nil, nil)
	require.ErrorContains(t, err, "governed_tag_conflict")
	for _, contentOnly := range []bool{true, false} {
		require.ErrorContains(t, f.tags.DeleteTag(f.ctx, "tag", true, contentOnly, nil), "governed_tag_conflict")
	}
	protected := "tag"
	require.ErrorContains(t, f.svc.UpdateFAQEntryTag(f.ctx, "kb", "one", &protected), "governed_tag_conflict")
	var chunk types.Chunk
	require.NoError(t, f.db.First(&chunk, "id = ?", "one").Error)
	require.Equal(t, "tag", chunk.TagID)
	require.Empty(t, f.index.tags)
	_, err = f.tags.CreateTag(f.ctx, "kb", "有效", "", 0)
	require.NoError(t, err)
}
