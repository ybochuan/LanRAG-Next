package agentrag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type coreClient struct {
	base, setup, token string
	tenant             uint64
	userID             string
	admin              bool
	http               *http.Client
}

type coreStatus struct{ code int }

func (e coreStatus) Error() string { return fmt.Sprintf("Core HTTP status %d", e.code) }

func newCoreClient(base, setup string) *coreClient {
	return &coreClient{base: base + "/api/v1", setup: setup, http: &http.Client{
		Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *coreClient) request(ctx context.Context, method, path string, body any, machine *state, output any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return errors.New("invalid desktop Core request")
	}
	r.Header.Set("Content-Type", "application/json")
	switch {
	case path == "/auth/auto-setup":
		r.Header.Set("X-WeKnora-Desktop-Token", c.setup)
	case machine != nil:
		r.Header.Set("X-API-Key", machine.APIKey)
		r.Header.Set("X-Tenant-ID", strconv.FormatUint(machine.Tenant, 10))
	default:
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(r)
	if err != nil {
		return errors.New("desktop Core request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return coreStatus{res.StatusCode}
	}
	if output != nil && json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(output) != nil {
		return errors.New("invalid desktop Core response")
	}
	return nil
}

type kbRow struct {
	ID        string `json:"id"`
	Tenant    uint64 `json:"tenant_id"`
	Type      string `json:"type"`
	Creator   string `json:"creator_id"`
	Temporary bool   `json:"is_temporary"`
}

type kbList struct {
	Success bool    `json:"success"`
	Data    []kbRow `json:"data"`
}

func validKBID(id string) bool {
	return id != "" && !strings.ContainsAny(id, ",\r\n")
}

func (l kbList) ids(tenant uint64) ([]string, error) {
	if !l.Success {
		return nil, errors.New("Core did not confirm knowledge base listing")
	}
	var ids []string
	for _, kb := range l.Data {
		if kb.Tenant == tenant {
			if !validKBID(kb.ID) {
				return nil, errors.New("invalid knowledge base returned by Core")
			}
			ids = append(ids, kb.ID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// scopeSnapshot is one consistent view of the desktop account's knowledge bases.
type scopeSnapshot struct {
	Tenant     uint64
	IDs        []string // every knowledge base of the tenant: the Host key scope
	Documents  []string // document knowledge bases of the tenant
	Authorized []string // document knowledge bases this account may govern
}

// mayGovern mirrors Core's OwnedKBOrAdmin rule: the creator may govern its own
// knowledge base, everybody else needs an owner or admin tenant role.
func (c *coreClient) mayGovern(kb kbRow) bool {
	if c.userID != "" && kb.Creator == c.userID {
		return true
	}
	return c.admin
}

func (c *coreClient) snapshot(ctx context.Context) (scopeSnapshot, error) {
	if c.token == "" {
		if err := c.login(ctx); err != nil {
			return scopeSnapshot{}, err
		}
	}
	var list kbList
	if err := c.request(ctx, http.MethodGet, "/knowledge-bases", nil, nil, &list); err != nil {
		var status coreStatus
		if errors.As(err, &status) && status.code == http.StatusUnauthorized {
			c.token = ""
		}
		return scopeSnapshot{}, err
	}
	ids, err := list.ids(c.tenant)
	if err != nil {
		return scopeSnapshot{}, err
	}
	snap := scopeSnapshot{Tenant: c.tenant, IDs: ids}
	for _, kb := range list.Data {
		if kb.Tenant != c.tenant || kb.Type != "document" || kb.Temporary || !validKBID(kb.ID) {
			continue
		}
		snap.Documents = append(snap.Documents, kb.ID)
		if c.mayGovern(kb) {
			snap.Authorized = append(snap.Authorized, kb.ID)
		}
	}
	slices.Sort(snap.Documents)
	snap.Documents = slices.Compact(snap.Documents)
	slices.Sort(snap.Authorized)
	snap.Authorized = slices.Compact(snap.Authorized)
	return snap, nil
}

// scope keeps the pre-switch contract for callers that only need the key scope
// and the tenant document libraries.
func (c *coreClient) scope(ctx context.Context) (uint64, []string, []string, error) {
	snap, err := c.snapshot(ctx)
	return snap.Tenant, snap.IDs, snap.Documents, err
}

func (c *coreClient) login(ctx context.Context) error {
	var login struct {
		Token string `json:"token"`
		User  struct {
			ID     string `json:"id"`
			Tenant uint64 `json:"tenant_id"`
		} `json:"user"`
		Memberships []struct {
			Tenant uint64 `json:"tenant_id"`
			Role   string `json:"role"`
		} `json:"memberships"`
	}
	if err := c.request(ctx, http.MethodPost, "/auth/auto-setup", nil, nil, &login); err != nil {
		return err
	}
	if login.Token == "" || login.User.Tenant == 0 {
		return errors.New("desktop authentication did not return a local tenant")
	}
	c.token, c.tenant, c.userID = login.Token, login.User.Tenant, login.User.ID
	c.admin = false
	for _, m := range login.Memberships {
		if m.Tenant == c.tenant && (m.Role == "owner" || m.Role == "admin") {
			c.admin = true
		}
	}
	return nil
}

func (c *coreClient) bind(ctx context.Context, saved *state, tenant uint64, ids []string) (bool, error) {
	if tenant == 0 || len(ids) == 0 || len(ids) > 1000 {
		return false, errors.New("desktop Host needs an explicit knowledge base scope")
	}
	if saved.APIKey != "" && saved.Tenant == tenant && slices.Equal(saved.KBs, ids) {
		var list kbList
		err := c.request(ctx, http.MethodGet, "/knowledge-bases", nil, saved, &list)
		if err == nil {
			actual, err := list.ids(tenant)
			if err != nil {
				return false, err
			}
			if slices.Equal(actual, ids) {
				return false, nil
			}
		} else {
			var status coreStatus
			if !errors.As(err, &status) || (status.code != http.StatusUnauthorized && status.code != http.StatusForbidden) {
				return false, err
			}
		}
	}
	if err := c.issueKey(ctx, saved, tenant, ids); err != nil {
		return false, err
	}
	return true, nil
}

// issueKey always mints a fresh scoped key. The runtime rebind uses it so the
// running child keeps its old credential until it has been stopped.
func (c *coreClient) issueKey(ctx context.Context, saved *state, tenant uint64, ids []string) error {
	if tenant == 0 || len(ids) == 0 || len(ids) > 1000 {
		return errors.New("desktop Host needs an explicit knowledge base scope")
	}
	var created struct {
		Success bool `json:"success"`
		Data    struct {
			ID  uint64 `json:"id"`
			Key string `json:"token"`
		} `json:"data"`
	}
	path := fmt.Sprintf("/tenants/%d/api-keys", tenant)
	input := map[string]any{
		"name": "LanRAG Lite Extension Host", "full_access": false,
		"knowledge_base_ids": ids, "capabilities": []string{"retrieve", "ingest", "manage_kbs"},
	}
	if err := c.request(ctx, http.MethodPost, path, input, nil, &created); err != nil {
		return err
	}
	if !created.Success || created.Data.ID == 0 || created.Data.Key == "" {
		return errors.New("Core did not confirm the scoped Host key")
	}
	saved.APIKey, saved.KeyID, saved.Tenant, saved.KBs = created.Data.Key, created.Data.ID, tenant, ids
	return nil
}

// errKeyNotFound reports a Host key Core no longer knows. It is the same end
// state as a confirmed revocation.
var errKeyNotFound = errors.New("desktop Host key not found")

// revokeKey deletes one Host key. Core answering 404 means the key is already
// gone; every other error leaves the revocation unconfirmed.
func (c *coreClient) revokeKey(ctx context.Context, tenant, id uint64) error {
	if tenant == 0 || id == 0 {
		return nil
	}
	err := c.request(ctx, http.MethodDelete, fmt.Sprintf("/tenants/%d/api-keys/%d", tenant, id), nil, nil, nil)
	var status coreStatus
	if errors.As(err, &status) && status.code == http.StatusNotFound {
		return errKeyNotFound
	}
	return err
}
