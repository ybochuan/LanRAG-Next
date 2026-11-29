package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/repository"
	"github.com/Tencent/WeKnora/internal/application/service"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestParseCommaSeparatedTagIDs(t *testing.T) {
	assert.Nil(t, parseCommaSeparatedTagIDs(""))
	assert.Equal(t, []string{"a", "b"}, parseCommaSeparatedTagIDs("a,b"))
	assert.Equal(t, []string{"a", "b"}, parseCommaSeparatedTagIDs(" a , b "))
	assert.Equal(t, []string{"a"}, parseCommaSeparatedTagIDs("a,__untagged__,,"))
}

func TestGetKnowledgeTagIDsReturnsErrorOnRepositoryFailure(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "tags.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.Exec(`CREATE TABLE knowledges (id TEXT PRIMARY KEY, tenant_id INTEGER, knowledge_base_id TEXT, deleted_at DATETIME)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledges (id, tenant_id, knowledge_base_id) VALUES ('doc-a', 7, 'kb-a'), ('doc-other', 8, 'kb-other')`).Error)
	require.NoError(t, db.AutoMigrate(&types.KnowledgeTag{}, &types.KnowledgeTagRelation{}))
	kg, err := service.NewKnowledgeService(nil, repository.NewKnowledgeRepository(db),
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	h := &KnowledgeHandler{kgService: kg}
	router := gin.New()
	router.Use(middleware.ErrorHandler(), func(c *gin.Context) {
		ctx := context.WithValue(c.Request.Context(), types.TenantIDContextKey, uint64(7))
		c.Request = c.Request.WithContext(types.WithCaller(ctx, types.Caller{TenantID: 7, UserID: "viewer", Role: types.TenantRoleViewer}))
	})
	router.GET("/api/v1/knowledge/:id/tags/ids", h.GetKnowledgeTagIDs)
	get := func(docID string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/knowledge/%s/tags/ids", docID), nil))
		return w
	}

	empty := get("doc-a")
	require.Equal(t, http.StatusOK, empty.Code, empty.Body.String())
	assert.JSONEq(t, `{"success":true,"data":{"knowledge_id":"doc-a","tenant_id":7,"knowledge_base_id":"kb-a","tags":[],"tags_verified":true}}`, empty.Body.String())
	require.NoError(t, db.Exec(`INSERT INTO knowledge_tags (id, seq_id, tenant_id, knowledge_base_id, name) VALUES ('tag-a', 1, 7, 'kb-a', 'Business')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledge_tag_relations (knowledge_id, tag_id) VALUES ('doc-a', 'tag-a')`).Error)
	tagged := get("doc-a")
	require.Equal(t, http.StatusOK, tagged.Code, tagged.Body.String())
	assert.JSONEq(t, `{"success":true,"data":{"knowledge_id":"doc-a","tenant_id":7,"knowledge_base_id":"kb-a","tags":[{"id":"tag-a","tenant_id":7,"knowledge_base_id":"kb-a","name":"Business"}],"tags_verified":true}}`, tagged.Body.String())

	// Break the repository query on the fixture while document authorization still works.
	require.NoError(t, db.Migrator().DropTable(&types.KnowledgeTagRelation{}))
	failed := get("doc-a")
	require.Equal(t, http.StatusInternalServerError, failed.Code, failed.Body.String())
	assert.JSONEq(t, `{"success":false,"error":{"code":1007,"message":"Failed to read knowledge tags","details":null}}`, failed.Body.String())
	assert.Equal(t, http.StatusNotFound, get("missing").Code)
	assert.Equal(t, http.StatusForbidden, get("doc-other").Code)
}
