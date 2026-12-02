package handler

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"

	"github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

func authorizeNativeTagWrite(c *gin.Context, kb string) error {
	ctx := c.Request.Context()
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	key := os.Getenv("AGENTRAG_NATIVE_TAG_WRITE_KEY")
	if !types.IsNativeTagWriter(ctx) || err != nil || !net.ParseIP(host).IsLoopback() || len(key) < 32 ||
		subtle.ConstantTimeCompare([]byte(c.GetHeader("X-AgentRAG-Native-Tag-Key")), []byte(key)) != 1 ||
		!types.ProtectNativeTags(types.CallerFromContext(ctx).TenantID, kb) {
		return errors.NewForbiddenError("native tag writer authorization required")
	}
	if c.GetHeader("X-AgentRAG-Bridge-Version") != "1" {
		return errors.NewBadRequestError("unsupported native tag writer protocol")
	}
	return requireTenantAPIKeyKnowledgeBases(ctx, kb)
}

func decodeNativeTagWrite(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

// EnsureGovernedTag admits only the configured Host's native tag writer.
func (h *TagHandler) EnsureGovernedTag(c *gin.Context) {
	kb := c.Param("id")
	if err := authorizeNativeTagWrite(c, kb); err != nil {
		_ = c.Error(err)
		return
	}
	var req struct {
		Name        string `json:"name"`
		OperationID string `json:"operation_id"`
	}
	if !decodeNativeTagWrite(c, &req) || req.OperationID == "" || types.ManagedTagCategory(req.Name) == "" {
		_ = c.Error(errors.NewBadRequestError("invalid native tag creation"))
		return
	}
	service, ok := h.tagService.(interface {
		EnsureGovernedTag(context.Context, string, string) (types.KnowledgeTag, error)
	})
	if !ok {
		_ = c.Error(errors.NewServiceUnavailableError("native tag governance unavailable"))
		return
	}
	tag, err := service.EnsureGovernedTag(c.Request.Context(), kb, req.Name)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": tag})
}

// ApplyGovernedTags changes only the verified category for the selected document.
func (h *KnowledgeHandler) ApplyGovernedTags(c *gin.Context) {
	kb := c.Param("id")
	if err := authorizeNativeTagWrite(c, kb); err != nil {
		_ = c.Error(err)
		return
	}
	var req types.GovernedTagUpdate
	if !decodeNativeTagWrite(c, &req) {
		_ = c.Error(errors.NewBadRequestError("invalid native tag update"))
		return
	}
	service, ok := h.kgService.(interface {
		ApplyGovernedKnowledgeTags(context.Context, string, string, types.GovernedTagUpdate) ([]string, error)
	})
	if !ok {
		_ = c.Error(errors.NewServiceUnavailableError("native tag governance unavailable"))
		return
	}
	ids, err := service.ApplyGovernedKnowledgeTags(c.Request.Context(), kb, c.Param("knowledge_id"), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"tag_ids": ids}})
}
