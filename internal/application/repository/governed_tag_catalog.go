package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// EnsureGovernedTag creates a canonical tag with a stable ID for this trusted
// creation protocol. An older same-name row is a conflict requiring provenance.
func (r *knowledgeTagRepository) EnsureGovernedTag(ctx context.Context, tenant uint64, kb, name string) (types.KnowledgeTag, error) {
	if r.db.Dialector.Name() != "sqlite" || !types.ProtectNativeTags(tenant, kb) || types.ManagedTagCategory(name) == "" {
		return types.KnowledgeTag{}, governedTagConflict()
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "agentrag/native-tag/v1:%d:%s:%s", tenant, kb, name)).String()
	var tag types.KnowledgeTag
	err := nativeTagTransaction(r.db.WithContext(ctx), func(tx *gorm.DB) error {
		tag = types.KnowledgeTag{}
		var count int64
		if err := tx.Model(&types.KnowledgeBase{}).Where("tenant_id = ? AND id = ? AND type = ?", tenant, kb, types.KnowledgeBaseTypeDocument).Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return governedTagConflict()
		}
		var catalog []struct {
			types.KnowledgeTag
			Live bool
		}
		if err := tx.Model(&types.KnowledgeTag{}).Select("knowledge_tags.*, deleted_at IS NULL AS live").
			Where("tenant_id = ? AND knowledge_base_id = ?", tenant, kb).Find(&catalog).Error; err != nil {
			return err
		}
		for _, row := range catalog {
			if row.ID != id && !strings.EqualFold(strings.TrimSpace(row.Name), name) {
				continue
			}
			if row.ID != id || row.Name != name || !row.Live {
				return governedTagConflict()
			}
			tag = row.KnowledgeTag
		}
		if tag.ID != "" {
			return nil
		}
		tag = types.KnowledgeTag{ID: id, TenantID: tenant, KnowledgeBaseID: kb, Name: name}
		return tx.Create(&tag).Error
	})
	return tag, err
}
