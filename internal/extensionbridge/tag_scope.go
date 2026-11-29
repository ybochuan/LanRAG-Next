package extensionbridge

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/google/uuid"
)

// ErrIncompatibleTagScope signals an unknown or out-of-scope tag reference.
var ErrIncompatibleTagScope = errors.New("retrieval tag scope cannot be resolved in this knowledge base")

// ErrEmptyTagScope prevents an empty tag selection from becoming a full KB target.
var ErrEmptyTagScope = errors.New("no authorized documents match the requested tag scope")

// UsesLocalTagScope enables the resolver for governed SQLite deployments.
func UsesLocalTagScope() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("DB_DRIVER")), "sqlite") &&
		(os.Getenv("AGENTRAG_MANAGEMENT_KEY") != "" || os.Getenv("AGENTRAG_BUILTIN_MCP") == "1")
}

// ResolveTagScope accepts only a nonempty subset of native-authorized documents.
// The returned selection still requires the current before-retrieve permit.
func ResolveTagScope(ctx context.Context, tenant uint64, kb string, tags, candidates []string) ([]string, error) {
	if len(candidates) == 0 {
		return nil, ErrEmptyTagScope
	}
	if len(candidates) > MaxRetrieveDocuments {
		return nil, ErrRetrieveScopeTooLarge
	}
	key := os.Getenv("AGENTRAG_MANAGEMENT_KEY")
	if len(key) < 32 {
		return nil, errors.New("tag scope bridge credential unavailable")
	}
	trace := uuid.NewString()
	decision, err := retrieveDecision(ctx, "resolve-tag-scope", key, map[string]any{
		"request_id": trace, "session_id": trace, "mode": "rag",
		"tenant_id": tenant, "knowledge_base_ids": []string{kb},
		"knowledge_ids": candidates, "tag_scopes": map[string][]string{kb: tags},
	})
	if err != nil {
		return nil, err
	}
	if decision.DenyAll {
		return nil, ErrEmptyTagScope
	}
	return decision.KnowledgeIDs, nil
}
