package repository

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	werrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/mattn/go-sqlite3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func governedTagConflict() error {
	return werrors.NewConflictError("governed_tag_conflict")
}

// nativeTagTransaction retries a whole deferred SQLite transaction when another
// process wins the write lock after its read snapshot. No remote side effects
// may run in the callback.
func nativeTagTransaction(db *gorm.DB, apply func(*gorm.DB) error) error {
	if _, nested := db.Statement.ConnPool.(gorm.TxCommitter); nested {
		return db.Transaction(apply)
	}
	for attempt := 0; ; attempt++ {
		err := db.Transaction(apply)
		var lock sqlite3.Error
		if attempt == 4 || !errors.As(err, &lock) || (lock.Code != sqlite3.ErrBusy && lock.Code != sqlite3.ErrLocked) {
			return err
		}
		select {
		case <-db.Statement.Context.Done():
			return db.Statement.Context.Err()
		case <-time.After(10 * time.Millisecond << attempt):
		}
	}
}

func loadTagMutationDocument(tx *gorm.DB, id string) (types.Knowledge, error) {
	var document types.Knowledge
	err := tx.Select("id", "tenant_id", "knowledge_base_id", "parse_status").First(&document, "id = ?", id).Error
	return document, err
}

func liveNativeTags(tx *gorm.DB, tenant uint64, kb string, ids []string) (map[string]types.KnowledgeTag, error) {
	result := make(map[string]types.KnowledgeTag, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	var tags []types.KnowledgeTag
	err := tx.Select("id", "name").Where("tenant_id = ? AND knowledge_base_id = ? AND id IN ? AND deleted_at IS NULL", tenant, kb, ids).Find(&tags).Error
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		result[tag.ID] = tag
	}
	if len(result) != len(ids) {
		return nil, governedTagConflict()
	}
	return result, nil
}

// currentNativeTags retains every association, including dangling or otherwise
// unverified rows. Only a live in-scope tag has a known name.
func currentNativeTags(tx *gorm.DB, document types.Knowledge) (map[string]string, error) {
	var rows []struct {
		TagID string
		Name  string
	}
	err := tx.Table("knowledge_tag_relations r").Select("r.tag_id, COALESCE(t.name, '') AS name").
		Joins(`LEFT JOIN knowledge_tags t ON t.id = r.tag_id AND t.tenant_id = ?
			AND t.knowledge_base_id = ? AND t.deleted_at IS NULL`, document.TenantID, document.KnowledgeBaseID).
		Where("r.knowledge_id = ?", document.ID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	current := make(map[string]string, len(rows))
	for _, row := range rows {
		current[row.TagID] = row.Name
	}
	return current, nil
}

func tagIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			set[id] = true
		}
	}
	return set
}

func replaceOrdinaryTags(tx *gorm.DB, document types.Knowledge, ids []string) error {
	if tx.Dialector.Name() != "sqlite" || document.ParseStatus == types.ParseStatusDeleting {
		return governedTagConflict()
	}
	current, err := currentNativeTags(tx, document)
	if err != nil {
		return err
	}
	tags, err := liveNativeTags(tx, document.TenantID, document.KnowledgeBaseID, slices.Collect(maps.Keys(tagIDSet(ids))))
	if err != nil {
		return err
	}
	desired := make(map[string]bool)
	for id, tag := range tags {
		if !types.ReservedGovernanceTagName(tag.Name) {
			desired[id] = true
			continue
		}
		if current[id] != tag.Name {
			return governedTagConflict()
		}
	}
	ordinary := make(map[string]bool)
	for id, name := range current {
		if name != "" && !types.ReservedGovernanceTagName(name) {
			ordinary[id] = true
		}
	}
	return writeNativeTagDelta(tx, document.ID, ordinary, desired)
}

// ApplyGovernedKnowledgeTags conditionally updates a single managed category.
// Scope and directory identity are read again inside the native transaction.
func (r *knowledgeRepository) ApplyGovernedKnowledgeTags(ctx context.Context, tenant uint64, kb, documentID string, update types.GovernedTagUpdate) ([]string, error) {
	if !types.ProtectNativeTags(tenant, kb) || r.db.Dialector.Name() != "sqlite" ||
		(update.Category != "state" && update.Category != "family" && update.Category != "relation") ||
		update.Directory == nil || update.ExpectedIDs == nil || update.DesiredIDs == nil ||
		len(update.Directory) > 1000 || len(update.ExpectedIDs) > 1000 || len(update.DesiredIDs) > 1000 ||
		update.FactVersion == "" || update.OperationID == "" ||
		(update.Category == "state" && (len(update.DesiredIDs) > 1 || len(update.DesiredIDs) == 0 && !update.AllowEmpty)) {
		return nil, governedTagConflict()
	}
	directory := make(map[string]string, len(update.Directory))
	names := make(map[string]bool, len(update.Directory))
	for _, tag := range update.Directory {
		if tag.ID == "" || directory[tag.ID] != "" || names[tag.Name] || types.ManagedTagCategory(tag.Name) != update.Category {
			return nil, governedTagConflict()
		}
		directory[tag.ID] = tag.Name
		names[tag.Name] = true
	}
	expected, desired := tagIDSet(update.ExpectedIDs), tagIDSet(update.DesiredIDs)
	if len(expected) != len(update.ExpectedIDs) || len(desired) != len(update.DesiredIDs) {
		return nil, governedTagConflict()
	}
	for _, id := range append(slices.Clone(update.ExpectedIDs), update.DesiredIDs...) {
		if directory[id] == "" {
			return nil, governedTagConflict()
		}
	}
	result := slices.Clone(update.DesiredIDs)
	slices.Sort(result)
	err := nativeTagTransaction(r.db.WithContext(ctx), func(tx *gorm.DB) error {
		doc, err := loadTagMutationDocument(tx, documentID)
		if err != nil {
			return err
		}
		if doc.TenantID != tenant || doc.KnowledgeBaseID != kb || doc.ParseStatus == types.ParseStatusDeleting {
			return governedTagConflict()
		}
		tags, err := liveNativeTags(tx, tenant, kb, slices.Collect(maps.Keys(directory)))
		if err != nil {
			return err
		}
		for id, tag := range tags {
			if tag.Name != directory[id] {
				return governedTagConflict()
			}
		}
		current, err := currentNativeTags(tx, doc)
		if err != nil {
			return err
		}
		managed := make(map[string]bool)
		namespace := "gov:" + update.Category + ":"
		for id, name := range current {
			if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), namespace) {
				continue
			}
			if directory[id] != name {
				return governedTagConflict()
			}
			managed[id] = true
		}
		if maps.Equal(managed, desired) {
			return nil
		}
		if !maps.Equal(managed, expected) {
			return governedTagConflict()
		}
		return writeNativeTagDelta(tx, documentID, managed, desired)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func writeNativeTagDelta(tx *gorm.DB, documentID string, current, desired map[string]bool) error {
	var remove []string
	for id := range current {
		if !desired[id] {
			remove = append(remove, id)
		}
	}
	var add []types.KnowledgeTagRelation
	for id := range desired {
		if !current[id] {
			add = append(add, types.KnowledgeTagRelation{KnowledgeID: documentID, TagID: id})
		}
	}
	if len(remove) > 0 {
		if err := tx.Where("knowledge_id = ? AND tag_id IN ?", documentID, remove).Delete(&types.KnowledgeTagRelation{}).Error; err != nil {
			return err
		}
	}
	if len(add) > 0 {
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&add).Error
	}
	return nil
}
