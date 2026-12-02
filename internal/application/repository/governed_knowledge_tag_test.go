package repository

import (
	"context"
	"sync"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestGovernedTagsOrdinaryAndManagedWritesPreserveEachOther(t *testing.T) {
	db := setupKnowledgeTagTestDB(t)
	kb, doc, first, second := seedKnowledgeTagFixture(t, db)
	t.Setenv("AGENTRAG_NATIVE_TAG_GOVERNANCE", "1")
	t.Setenv("AGENTRAG_TENANT_ID", "1")
	t.Setenv("AGENTRAG_KB_IDS", kb)
	require.NoError(t, db.Exec(`ALTER TABLE knowledge_tags ADD COLUMN deleted_at DATETIME`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledge_tags(id,seq_id,tenant_id,knowledge_base_id,name,deleted_at)
		VALUES ('active',3,1,?,'gov:state:active',NULL),('archived',4,1,?,'gov:state:archived',NULL),
		('relation',5,1,?,'gov:relation:cites',NULL),('deleted',6,1,?,'gov:state:failed',CURRENT_TIMESTAMP),
		('foreign',7,2,?,'gov:state:active',NULL)`, kb, kb, kb, kb, kb).Error)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	// The Lite Core uses a single SQLite connection. Competing goroutines must
	// converge regardless of which operation acquires the connection first.
	sqlDB.SetMaxOpenConns(1)
	repo := &knowledgeRepository{db: db}
	ctx := context.Background()
	update := types.GovernedTagUpdate{
		Category: "state", FactVersion: "event", OperationID: "outbox",
		Directory:   []types.ManagedNativeTag{{ID: "active", Name: "gov:state:active"}, {ID: "archived", Name: "gov:state:archived"}},
		ExpectedIDs: []string{"active"}, DesiredIDs: []string{"archived"},
	}
	reset := func() {
		t.Helper()
		require.NoError(t, db.Exec(`DELETE FROM knowledge_tag_relations WHERE knowledge_id=?`, doc).Error)
		require.NoError(t, db.Exec(`INSERT INTO knowledge_tag_relations(knowledge_id,tag_id) VALUES (?,?),(?,'active'),(?,'relation'),(?,'unknown')`, doc, first, doc, doc, doc).Error)
	}
	ordinary := func() error { return repo.SetKnowledgeTags(ctx, doc, []string{second}) }
	managed := func() error {
		_, err := repo.ApplyGovernedKnowledgeTags(ctx, 1, kb, doc, update)
		return err
	}
	check := func(ids ...string) {
		t.Helper()
		var actual []string
		require.NoError(t, db.Model(&types.KnowledgeTagRelation{}).Where("knowledge_id = ?", doc).Pluck("tag_id", &actual).Error)
		require.ElementsMatch(t, ids, actual)
	}
	for _, operations := range [][]func() error{{ordinary, managed}, {managed, ordinary}} {
		reset()
		for _, operation := range operations {
			require.NoError(t, operation())
		}
		check(second, "archived", "relation", "unknown")
	}
	for range 16 {
		reset()
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, operation := range []func() error{ordinary, managed} {
			wg.Go(func() { errs <- operation() })
		}
		wg.Wait()
		require.NoError(t, <-errs)
		require.NoError(t, <-errs)
		check(second, "archived", "relation", "unknown")
	}
	require.NoError(t, repo.SetKnowledgeTags(ctx, doc, []string{"archived"}))
	check("archived", "relation", "unknown")
	require.NoError(t, repo.SetKnowledgeTags(ctx, doc, []string{}))
	require.Error(t, repo.SetKnowledgeTags(ctx, doc, []string{first, "active"}))
	require.Error(t, repo.AddKnowledgeTagRelations(ctx, 1, kb, doc, []string{first, "active"}))
	for _, tc := range []types.GovernedTagUpdate{
		{Category: "state", FactVersion: "event", OperationID: "incomplete", Directory: []types.ManagedNativeTag{{ID: "active", Name: "gov:state:active"}}, ExpectedIDs: []string{}, DesiredIDs: []string{"active"}},
		{Category: "state", FactVersion: "event", OperationID: "stale", Directory: update.Directory, ExpectedIDs: []string{}, DesiredIDs: []string{"active"}},
		{Category: "state", FactVersion: "event", OperationID: "null", Directory: update.Directory, ExpectedIDs: []string{"archived"}},
		{Category: "state", FactVersion: "event", OperationID: "deleted", Directory: []types.ManagedNativeTag{{ID: "deleted", Name: "gov:state:failed"}}, ExpectedIDs: []string{}, DesiredIDs: []string{"deleted"}},
		{Category: "state", FactVersion: "event", OperationID: "foreign", Directory: []types.ManagedNativeTag{{ID: "foreign", Name: "gov:state:active"}}, ExpectedIDs: []string{}, DesiredIDs: []string{"foreign"}},
	} {
		_, err := repo.ApplyGovernedKnowledgeTags(ctx, 1, kb, doc, tc)
		require.Error(t, err, tc.OperationID)
	}
	require.NoError(t, managed()) // idempotent retry after the commit
	check("archived", "relation", "unknown")
}

func TestGovernedTagCatalogRefusesLegacyClaimAndKeepsUnused(t *testing.T) {
	db := setupKnowledgeTagTestDB(t)
	kb, _, _, _ := seedKnowledgeTagFixture(t, db)
	t.Setenv("AGENTRAG_NATIVE_TAG_GOVERNANCE", "1")
	t.Setenv("AGENTRAG_TENANT_ID", "1")
	t.Setenv("AGENTRAG_KB_IDS", kb)
	require.NoError(t, db.Exec(`ALTER TABLE knowledge_tags ADD COLUMN deleted_at DATETIME;
		CREATE TABLE knowledge_bases(id TEXT PRIMARY KEY,tenant_id INTEGER,type TEXT,deleted_at DATETIME);`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,tenant_id,type) VALUES (?,1,'document');
		INSERT INTO knowledge_tags(id,seq_id,tenant_id,knowledge_base_id,name) VALUES ('legacy',3,1,?,' Gov:state:stale ');`, kb, kb).Error)
	repo := &knowledgeTagRepository{db: db}
	ctx := context.Background()
	_, err := repo.EnsureGovernedTag(ctx, 1, kb, "gov:state:stale")
	require.Error(t, err)
	first, err := repo.EnsureGovernedTag(ctx, 1, kb, "gov:state:active")
	require.NoError(t, err)
	second, err := repo.EnsureGovernedTag(ctx, 1, kb, "gov:state:active")
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID)
	deleted, err := repo.DeleteUnusedTags(ctx, 1, kb)
	require.NoError(t, err)
	require.EqualValues(t, 2, deleted)
	_, err = repo.GetByID(ctx, 1, first.ID)
	require.NoError(t, err)
	_, err = repo.GetByID(ctx, 1, "legacy")
	require.NoError(t, err)
}
