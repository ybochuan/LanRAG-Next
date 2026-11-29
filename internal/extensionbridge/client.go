// Package extensionbridge contains the thin local HTTP boundary to AgentRAG.
package extensionbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// MaxRetrieveDocuments mirrors the v1 Bridge document-ID limit.
const MaxRetrieveDocuments = 10000

const maxRetrieveBytes = 1 << 20

// ErrRetrieveScopeTooLarge is safe to forward to the existing QA error stream.
var ErrRetrieveScopeTooLarge = errors.New("检索范围过大，请缩小知识库范围或选择具体文档后重试")

var bridgeHTTPClient = &http.Client{
	Timeout:   500 * time.Millisecond,
	Transport: &http.Transport{Proxy: nil},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// BeforeRetrieve validates a bounded HTTP policy decision. The native adapter
// must enforce DenyAll and remove ExcludedDocumentIDs before forwarding results.
func BeforeRetrieve(ctx context.Context, payload any) (Decision, error) {
	return retrieveDecision(ctx, "before-retrieve", "", payload)
}

func retrieveDecision(ctx context.Context, hook, bearer string, payload any) (Decision, error) {
	var decision Decision
	body, err := json.Marshal(payload)
	if err != nil {
		return decision, fmt.Errorf("encode %s request: %w", hook, err)
	}
	if len(body) > maxRetrieveBytes {
		return decision, ErrRetrieveScopeTooLarge
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://127.0.0.1:8090/bridge/"+hook, bytes.NewReader(body))
	if err != nil {
		return decision, fmt.Errorf("create %s request: %w", hook, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-AgentRAG-Bridge-Version", "1")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := bridgeHTTPClient.Do(request)
	if err != nil {
		return decision, fmt.Errorf("call %s: %w", hook, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if hook == "resolve-tag-scope" && response.StatusCode == http.StatusForbidden {
			return decision, ErrIncompatibleTagScope
		}
		return decision, fmt.Errorf("%s returned HTTP %d", hook, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxRetrieveBytes+1))
	if err != nil {
		return decision, fmt.Errorf("read %s response: %w", hook, err)
	}
	return decodeDecision(data, body)
}
