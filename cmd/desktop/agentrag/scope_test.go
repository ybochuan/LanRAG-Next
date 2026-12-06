package agentrag

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func kb(id string, tenant uint64, kind, creator string) map[string]any {
	return map[string]any{"id": id, "tenant_id": tenant, "type": kind, "creator_id": creator, "is_temporary": false}
}

type scopeFixture struct {
	t             *testing.T
	server        *httptest.Server
	mu            sync.Mutex
	events        []string
	kbs           []map[string]any
	role          string
	userID        string
	failList      int
	failCreate    bool
	failRevoke    map[uint64]bool
	missingRevoke map[uint64]bool
	nextKeyID     int
	revokeTries   []uint64
	created       [][]string
	revoked       []uint64
	specs         []childSpec
	parserEnvs    [][]string
	envs          [][]string
	starts        int
	stops         int
}

func newScopeFixture(t *testing.T, role, userID string, kbs ...map[string]any) *scopeFixture {
	f := &scopeFixture{t: t, role: role, userID: userID, kbs: kbs}
	f.server = httptest.NewServer(f.handler())
	t.Cleanup(f.server.Close)
	return f
}

func (f *scopeFixture) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v1/auth/auto-setup":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token":       "test-session",
				"user":        map[string]any{"id": f.userID, "tenant_id": 7},
				"memberships": []any{map[string]any{"tenant_id": 7, "role": f.role}},
			})
		case "GET /api/v1/knowledge-bases":
			f.mu.Lock()
			fail := f.failList > 0
			if fail {
				f.failList--
			}
			kbs := append([]map[string]any(nil), f.kbs...)
			f.mu.Unlock()
			if fail {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": kbs})
		case "POST /api/v1/tenants/7/api-keys":
			var input struct {
				FullAccess bool     `json:"full_access"`
				IDs        []string `json:"knowledge_base_ids"`
				Caps       []string `json:"capabilities"`
			}
			_ = json.NewDecoder(r.Body).Decode(&input)
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.failCreate {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if input.FullAccess || !reflect.DeepEqual(input.Caps, []string{"retrieve", "ingest", "manage_kbs"}) {
				f.t.Errorf("unexpected machine key request: %+v", input)
			}
			f.nextKeyID++
			id := f.nextKeyID
			f.created = append(f.created, input.IDs)
			f.events = append(f.events, fmt.Sprintf("create:%d", id))
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"id": id, "token": fmt.Sprintf("key-%d", id)}})
		default:
			const prefix = "/api/v1/tenants/7/api-keys/"
			if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix) {
				var id uint64
				_, _ = fmt.Sscanf(strings.TrimPrefix(r.URL.Path, prefix), "%d", &id)
				f.mu.Lock()
				f.revokeTries = append(f.revokeTries, id)
				fail := f.failRevoke[id]
				missing := f.missingRevoke[id]
				if !fail && !missing {
					f.revoked = append(f.revoked, id)
					f.events = append(f.events, fmt.Sprintf("revoke:%d", id))
				}
				f.mu.Unlock()
				if missing {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				if fail {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
				return
			}
			f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func (f *scopeFixture) runner(h *Host) func(context.Context, childSpec, func(context.Context)) error {
	return func(ctx context.Context, spec childSpec, started func(context.Context)) error {
		env := h.childEnv(spec, "")
		var parser []string
		for _, kv := range env {
			if strings.HasPrefix(kv, parserEnvPrefix) {
				parser = append(parser, kv)
			}
		}
		f.mu.Lock()
		f.starts++
		n := f.starts
		f.specs = append(f.specs, spec)
		f.parserEnvs = append(f.parserEnvs, parser)
		f.envs = append(f.envs, env)
		f.events = append(f.events, fmt.Sprintf("start:%d", n))
		f.mu.Unlock()
		if started != nil {
			started(ctx)
		}
		<-ctx.Done()
		f.mu.Lock()
		f.stops++
		f.events = append(f.events, fmt.Sprintf("stop:%d", n))
		f.mu.Unlock()
		return nil
	}
}

func (f *scopeFixture) add(event string) {
	f.mu.Lock()
	f.events = append(f.events, event)
	f.mu.Unlock()
}

func (f *scopeFixture) log() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.events...)
}

func (f *scopeFixture) setKBs(kbs ...map[string]any) {
	f.mu.Lock()
	f.kbs = kbs
	f.mu.Unlock()
}

func (f *scopeFixture) failQueries(n int) {
	f.mu.Lock()
	f.failList = n
	f.mu.Unlock()
}

func (f *scopeFixture) failKeyCreation(fail bool) {
	f.mu.Lock()
	f.failCreate = fail
	f.mu.Unlock()
}

func (f *scopeFixture) failRevocation(id uint64, fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failRevoke == nil {
		f.failRevoke = map[uint64]bool{}
	}
	f.failRevoke[id] = fail
}

func (f *scopeFixture) missingRevocation(id uint64, missing bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.missingRevoke == nil {
		f.missingRevoke = map[uint64]bool{}
	}
	f.missingRevoke[id] = missing
}

func (f *scopeFixture) revokeAttempts() []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]uint64(nil), f.revokeTries...)
}

func (f *scopeFixture) spec(i int) childSpec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.specs[i]
}

func (f *scopeFixture) parserEnv(i int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.parserEnvs[i]
}

func (f *scopeFixture) env(i int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.envs[i]
}

func (f *scopeFixture) counts() (starts, stops, created, revoked int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts, f.stops, len(f.created), len(f.revoked)
}

func (f *scopeFixture) waitEvent(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range f.log() {
			if e == want || strings.HasPrefix(e, want) {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q; events=%v", want, f.log())
}

func assertOrder(t *testing.T, events []string, want ...string) {
	t.Helper()
	next := 0
	for _, e := range events {
		if next < len(want) && (e == want[next] || strings.HasPrefix(e, want[next])) {
			next++
		}
	}
	if next != len(want) {
		t.Fatalf("expected order %v inside %v", want, events)
	}
}

func newScopeHost(t *testing.T, f *scopeFixture, allDocuments bool, selected []string) *Host {
	h, _ := startScopeHost(t, f, t.TempDir(), allDocuments, selected)
	return h
}

// startScopeHost runs one Host over a profile directory. Starting a second Host
// on the same directory replays a desktop restart, including the persisted key
// state and any pending revocations.
func startScopeHost(t *testing.T, f *scopeFixture, dir string, allDocuments bool, selected []string) (*Host, func()) {
	t.Helper()
	h := &Host{
		dir: dir, binary: "unused", dbMode: "separate",
		nativeTags: true, allDocuments: allDocuments, selectedTagKBs: selected,
		pollInterval: 10 * time.Millisecond, debounce: 2,
	}
	h.childRunner = f.runner(h)
	saved, err := loadState(dir)
	if err != nil {
		// A real profile always carries generated governance keys; seed them so
		// the persisted state stays loadable after the key is retired.
		saved = state{
			Management: generateKey(32), BeforeGenerate: generateKey(32),
			Corrections: generateKey(32), Parser: generateKey(32), AESKey: generateKey(24), // base64 of 24 bytes is exactly 32 characters
		}
		if err := saveState(dir, saved); err != nil {
			t.Fatalf("seed state: %v", err)
		}
	}
	h.current = saved
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.run(ctx, f.server.URL, "setup-token", func(code string) { f.add("report:" + code) })
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
	t.Cleanup(stop)
	return h, stop
}

func TestSwitchOffKeepsWhitelistAndFullParserScope(t *testing.T) {
	t.Setenv("AGENTRAG_PARSER_UPSTREAM_URL", "http://127.0.0.1:1")
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-2"),
		kb("kb-faq", 7, "faq", "user-1"),
		kb("kb-other", 8, "document", "user-1"),
	)
	newScopeHost(t, f, false, []string{"kb-a"})
	f.waitEvent(t, "start:1")
	spec := f.spec(0)
	if !reflect.DeepEqual(spec.ids, []string{"kb-a", "kb-b", "kb-faq"}) {
		t.Fatalf("key scope changed: %v", spec.ids)
	}
	if !reflect.DeepEqual(spec.parserIDs, []string{"kb-a", "kb-b", "kb-faq"}) {
		t.Fatalf("parser scope changed: %v", spec.parserIDs)
	}
	if spec.tagScope != "kb-a" {
		t.Fatalf("governance scope is not the whitelist: %q", spec.tagScope)
	}
	if !hasParserKey(f.parserEnv(0), "AGENTRAG_PARSER_SCOPES=") {
		t.Fatalf("parser scopes missing: %v", f.parserEnv(0))
	}
}

func TestSwitchOnGovernsOnlyWritableDocuments(t *testing.T) {
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-2"),
		kb("kb-faq", 7, "faq", "user-1"),
		kb("kb-other", 8, "document", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	spec := f.spec(0)
	if spec.tagScope != "kb-a" {
		t.Fatalf("a contributor must only govern its own document library: %q", spec.tagScope)
	}
	if !reflect.DeepEqual(spec.parserIDs, []string{"kb-a"}) {
		t.Fatalf("parser scope must follow the authorized documents: %v", spec.parserIDs)
	}
	if !reflect.DeepEqual(spec.ids, []string{"kb-a", "kb-b", "kb-faq"}) {
		t.Fatalf("key scope must stay the tenant scope: %v", spec.ids)
	}
}

func TestSwitchOnOwnerGovernsEveryTenantDocument(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-9",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-2"),
		kb("kb-faq", 7, "faq", "user-1"),
		kb("kb-other", 8, "document", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	spec := f.spec(0)
	if spec.tagScope != "kb-a,kb-b" {
		t.Fatalf("an owner must govern every tenant document library and nothing else: %q", spec.tagScope)
	}
	if !reflect.DeepEqual(spec.parserIDs, []string{"kb-a", "kb-b"}) {
		t.Fatalf("parser scope must exclude FAQ and foreign tenants: %v", spec.parserIDs)
	}
}

func TestRuntimeScopeChangeRebindsInOrder(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.setKBs(kb("kb-a", 7, "document", "user-1"), kb("kb-b", 7, "document", "user-1"))
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "create:2", "stop:1", "revoke:1", "start:2")
	spec := f.spec(1)
	if spec.apiKey != "key-2" {
		t.Fatalf("replacement child did not use the new key: %q", spec.apiKey)
	}
	if !reflect.DeepEqual(spec.ids, []string{"kb-a", "kb-b"}) || spec.tagScope != "kb-a,kb-b" {
		t.Fatalf("replacement child scope wrong: %v %q", spec.ids, spec.tagScope)
	}
	f.waitEvent(t, "report:agentrag_scope_changed elapsed_ms=")
	var changed string
	for _, e := range f.log() {
		if strings.HasPrefix(e, "report:agentrag_scope_changed") {
			changed = e
		}
	}
	if !strings.Contains(changed, "host_down_ms=") {
		t.Fatalf("scope change report lacks the Host interruption time: %q", changed)
	}
}

func TestRebindFailureKeepsChildAndOldKey(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.failKeyCreation(true)
	f.setKBs(kb("kb-a", 7, "document", "user-1"), kb("kb-b", 7, "document", "user-1"))
	f.waitEvent(t, "report:agentrag_scope_rebind_failed")
	starts, stops, created, revoked := f.counts()
	if starts != 1 || stops != 0 || created != 1 || revoked != 0 {
		t.Fatalf("a failed rebind must not touch the running child or key: %d %d %d %d", starts, stops, created, revoked)
	}
	f.failKeyCreation(false)
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "report:agentrag_scope_rebind_failed", "create:2", "stop:1", "revoke:1", "start:2")
}

func TestScopeShrinkRevokesOldKey(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.setKBs(kb("kb-a", 7, "document", "user-1"))
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "create:2", "stop:1", "revoke:1", "start:2")
	spec := f.spec(1)
	if !reflect.DeepEqual(spec.ids, []string{"kb-a"}) || spec.tagScope != "kb-a" {
		t.Fatalf("shrunk scope not applied: %v %q", spec.ids, spec.tagScope)
	}
}

func TestEmptyScopeStopsChildAndRevokesKey(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	h := newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.setKBs()
	f.waitEvent(t, "report:agentrag_scope_empty")
	assertOrder(t, f.log(), "stop:1", "revoke:1", "report:agentrag_scope_empty")
	time.Sleep(150 * time.Millisecond)
	starts, _, created, revoked := f.counts()
	if starts != 1 || created != 1 || revoked != 1 {
		t.Fatalf("an empty scope must not restart the child: %d %d %d", starts, created, revoked)
	}
	saved, err := loadState(h.dir)
	if err != nil || saved.APIKey != "" || saved.KeyID != 0 {
		t.Fatalf("the revoked key is still persisted: %+v %v", saved, err)
	}
}

func TestQueryFailureChangesNothing(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.failQueries(6)
	f.waitEvent(t, "report:agentrag_scope_query_failed")
	f.failQueries(0)
	time.Sleep(200 * time.Millisecond)
	starts, stops, created, revoked := f.counts()
	if starts != 1 || stops != 0 || created != 1 || revoked != 0 {
		t.Fatalf("a failed query must not change or revoke anything: %d %d %d %d", starts, stops, created, revoked)
	}
}

func TestStableScopeDoesNotRestartChild(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	time.Sleep(250 * time.Millisecond)
	starts, stops, created, revoked := f.counts()
	if starts != 1 || stops != 0 || created != 1 || revoked != 0 {
		t.Fatalf("a stable scope must not rebind: %d %d %d %d", starts, stops, created, revoked)
	}
}

func TestEmptyAuthorizedScopeOmitsParserEnvironment(t *testing.T) {
	t.Setenv("AGENTRAG_PARSER_UPSTREAM_URL", "http://127.0.0.1:1")
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-b", 7, "document", "user-2"),
		kb("kb-faq", 7, "faq", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	if env := f.parserEnv(0); len(env) != 0 {
		t.Fatalf("the child received parser keys without an authorized scope: %v", env)
	}
	f.waitEvent(t, "report:agentrag_parser_scopes_empty")
	if spec := f.spec(0); spec.tagScope != "[]" || spec.parserIDs != nil {
		t.Fatalf("unexpected scope: %q %v", spec.tagScope, spec.parserIDs)
	}
}

func TestCreatorTransferWithSwitchOffDoesNotRestartChild(t *testing.T) {
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-2"),
	)
	newScopeHost(t, f, false, []string{"kb-a"})
	f.waitEvent(t, "start:1")
	f.setKBs(kb("kb-a", 7, "document", "user-1"), kb("kb-b", 7, "document", "user-1"))
	time.Sleep(250 * time.Millisecond)
	starts, stops, created, revoked := f.counts()
	if starts != 1 || stops != 0 || created != 1 || revoked != 0 {
		t.Fatalf("a creator transfer must not rebind while the switch is off: %d %d %d %d", starts, stops, created, revoked)
	}
}

func TestCreatorTransferWithSwitchOnRebinds(t *testing.T) {
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-2"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.setKBs(kb("kb-a", 7, "document", "user-1"), kb("kb-b", 7, "document", "user-1"))
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "create:2", "stop:1", "revoke:1", "start:2")
	if spec := f.spec(1); spec.tagScope != "kb-a,kb-b" {
		t.Fatalf("the transferred library must join the governed scope: %q", spec.tagScope)
	}
}

func TestDeauthorizedLibraryLeavesGovernedScope(t *testing.T) {
	t.Setenv("AGENTRAG_PARSER_UPSTREAM_URL", "http://127.0.0.1:1")
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-2"),
		kb("kb-c", 7, "document", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	if spec := f.spec(0); spec.tagScope != "kb-a,kb-c" || !reflect.DeepEqual(spec.parserIDs, []string{"kb-a", "kb-c"}) {
		t.Fatalf("unexpected initial scope: %q %v", spec.tagScope, spec.parserIDs)
	}
	// The library keeps existing, but this account can no longer write to it.
	f.setKBs(
		kb("kb-a", 7, "document", "user-2"),
		kb("kb-b", 7, "document", "user-2"),
		kb("kb-c", 7, "document", "user-1"),
	)
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "create:2", "stop:1", "revoke:1", "start:2")
	spec := f.spec(1)
	if !reflect.DeepEqual(spec.ids, []string{"kb-a", "kb-b", "kb-c"}) {
		t.Fatalf("the key scope must keep a still-listed library: %v", spec.ids)
	}
	if spec.tagScope != "kb-c" {
		t.Fatalf("the deauthorized library must leave the governed scope: %q", spec.tagScope)
	}
	if !reflect.DeepEqual(spec.parserIDs, []string{"kb-c"}) {
		t.Fatalf("the deauthorized library must leave the parser scope: %v", spec.parserIDs)
	}
	for _, kv := range f.env(1) {
		if strings.HasPrefix(kv, "AGENTRAG_NATIVE_TAG_KB_IDS=") || strings.HasPrefix(kv, parserEnvPrefix) {
			if strings.Contains(kv, "kb-a") {
				t.Fatalf("the child still receives the deauthorized library: %q", kv)
			}
		}
	}
	if !hasParserKey(f.parserEnv(1), "AGENTRAG_PARSER_SCOPES=") {
		t.Fatalf("the remaining library lost its parser scope: %v", f.parserEnv(1))
	}
}

func TestDeauthorizationRebindFailureSuspendsOldHost(t *testing.T) {
	t.Setenv("AGENTRAG_PARSER_UPSTREAM_URL", "http://127.0.0.1:1")
	f := newScopeFixture(t, "contributor", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-c", 7, "document", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.failKeyCreation(true)
	f.setKBs(kb("kb-a", 7, "document", "user-2"), kb("kb-c", 7, "document", "user-1"))
	// The library still exists but this account may no longer write to it. A
	// rebind that cannot be confirmed must not leave the old child writing.
	f.waitEvent(t, "report:agentrag_scope_suspended")
	if got := f.revokedIDs(); !reflect.DeepEqual(got, []uint64{1}) {
		t.Fatalf("the old key must be revoked before the retry: %v", got)
	}
	starts, stops, created, revoked := f.counts()
	if starts != 1 || stops != 1 || created != 1 || revoked != 1 {
		t.Fatalf("a deauthorized library must stop the child and revoke its key: %d %d %d %d", starts, stops, created, revoked)
	}
	f.failKeyCreation(false)
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "stop:1", "revoke:1", "report:agentrag_scope_suspended", "create:2", "report:agentrag_scope_resumed", "start:2")
	spec := f.spec(1)
	if spec.tagScope != "kb-c" || !reflect.DeepEqual(spec.parserIDs, []string{"kb-c"}) {
		t.Fatalf("the still-authorized library must keep working after recovery: %q %v", spec.tagScope, spec.parserIDs)
	}
	for _, kv := range f.env(1) {
		if (strings.HasPrefix(kv, "AGENTRAG_NATIVE_TAG_KB_IDS=") || strings.HasPrefix(kv, parserEnvPrefix)) && strings.Contains(kv, "kb-a") {
			t.Fatalf("the recovered child still receives the withdrawn library: %q", kv)
		}
	}
	if !hasParserKey(f.parserEnv(1), "AGENTRAG_PARSER_SCOPES=") {
		t.Fatalf("the remaining library lost its parser scope: %v", f.parserEnv(1))
	}
}

func hasParserKey(env []string, prefix string) bool {
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return true
		}
	}
	return false
}

func (f *scopeFixture) revokedIDs() []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]uint64(nil), f.revoked...)
}

// waitPending polls the persisted state until it holds want pending revocations.
func waitPending(t *testing.T, dir string, want int) state {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var saved state
	for time.Now().Before(deadline) {
		loaded, err := loadState(dir)
		if err == nil {
			saved = loaded
			if len(loaded.PendingRevokes) == want {
				return loaded
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d pending revocations: %+v", want, saved)
	return saved
}

func TestDeleteLibrarySuspendsOldHostWhenRebindFails(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-1"),
	)
	newScopeHost(t, f, true, nil)
	f.waitEvent(t, "start:1")
	f.failKeyCreation(true)
	f.setKBs(kb("kb-a", 7, "document", "user-1"))
	f.waitEvent(t, "report:agentrag_scope_suspended")
	if got := f.revokedIDs(); !reflect.DeepEqual(got, []uint64{1}) {
		t.Fatalf("the deleted library's key must be revoked before the retry: %v", got)
	}
	starts, stops, created, revoked := f.counts()
	if starts != 1 || stops != 1 || created != 1 || revoked != 1 {
		t.Fatalf("a deleted library must stop the child and revoke its key: %d %d %d %d", starts, stops, created, revoked)
	}
	f.failKeyCreation(false)
	f.waitEvent(t, "start:2")
	assertOrder(t, f.log(), "stop:1", "revoke:1", "report:agentrag_scope_suspended", "create:2", "report:agentrag_scope_resumed", "start:2")
	if spec := f.spec(1); spec.tagScope != "kb-a" {
		t.Fatalf("the surviving library must be governed after recovery: %q", spec.tagScope)
	}
}

func TestWhitelistShrinkOnRestartGovernsOnlyRemaining(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-1"),
	)
	dir := t.TempDir()
	_, stop := startScopeHost(t, f, dir, false, []string{"kb-a", "kb-b"})
	f.waitEvent(t, "start:1")
	if spec := f.spec(0); spec.tagScope != "kb-a,kb-b" {
		t.Fatalf("unexpected initial governance scope: %q", spec.tagScope)
	}
	stop()
	startScopeHost(t, f, dir, false, []string{"kb-a"})
	f.waitEvent(t, "start:2")
	starts, stops, created, revoked := f.counts()
	if starts != 2 || stops != 1 || created != 1 || revoked != 0 {
		t.Fatalf("a whitelist shrink on restart must not issue a new key: %d %d %d %d", starts, stops, created, revoked)
	}
	spec := f.spec(1)
	if spec.tagScope != "kb-a" {
		t.Fatalf("the removed whitelist entry must leave the governance scope: %q", spec.tagScope)
	}
	if !reflect.DeepEqual(spec.parserIDs, []string{"kb-a", "kb-b"}) {
		t.Fatalf("the parser scope must stay the tenant scope while the switch is off: %v", spec.parserIDs)
	}
	if spec.apiKey != "key-1" {
		t.Fatalf("the persisted key must be reused after a restart: %q", spec.apiKey)
	}
}

func TestEmptyScopePersistsFailedRevocationAndRecoversAfterRestart(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	dir := t.TempDir()
	_, stop := startScopeHost(t, f, dir, true, nil)
	f.waitEvent(t, "start:1")
	f.failRevocation(1, true)
	f.setKBs()
	f.waitEvent(t, "report:agentrag_scope_empty")
	saved := waitPending(t, dir, 1)
	if !reflect.DeepEqual(saved.PendingRevokes, []pendingRevoke{{Tenant: 7, KeyID: 1}}) {
		t.Fatalf("the failed revocation must be persisted: %+v", saved.PendingRevokes)
	}
	if saved.APIKey != "" || saved.KeyID != 0 {
		t.Fatalf("the retired key is still persisted: %+v", saved)
	}
	stop()
	f.failRevocation(1, false)
	startScopeHost(t, f, dir, true, nil)
	waitPending(t, dir, 0)
	attempts := f.revokeAttempts()
	if len(attempts) < 2 || attempts[0] != 1 || attempts[len(attempts)-1] != 1 {
		t.Fatalf("the retry after the restart must target the remembered key: %v", attempts)
	}
	time.Sleep(120 * time.Millisecond)
	starts, stops, _, revoked := f.counts()
	if starts != 1 || stops != 1 || revoked != 1 {
		t.Fatalf("an empty scope must not start a child after the retry: %d %d %d", starts, stops, revoked)
	}
}

func TestRevokeRetriesWhileChildKeepsRunning(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-1"),
	)
	dir := t.TempDir()
	startScopeHost(t, f, dir, true, nil)
	f.waitEvent(t, "start:1")
	f.failRevocation(1, true)
	f.setKBs(kb("kb-a", 7, "document", "user-1"))
	f.waitEvent(t, "start:2")
	waitPending(t, dir, 1)
	f.failRevocation(1, false)
	waitPending(t, dir, 0)
	time.Sleep(120 * time.Millisecond)
	starts, stops, created, revoked := f.counts()
	if starts != 2 || stops != 1 || created != 2 || revoked != 1 {
		t.Fatalf("the retry must not restart the child: %d %d %d %d", starts, stops, created, revoked)
	}
	if spec := f.spec(1); spec.apiKey != "key-2" {
		t.Fatalf("the running child must keep the replacement key: %q", spec.apiKey)
	}
}

func TestShrinkPersistsFailedRevocationAndRecoversAfterRestart(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1",
		kb("kb-a", 7, "document", "user-1"),
		kb("kb-b", 7, "document", "user-1"),
	)
	dir := t.TempDir()
	_, stop := startScopeHost(t, f, dir, true, nil)
	f.waitEvent(t, "start:1")
	f.failRevocation(1, true)
	f.setKBs(kb("kb-a", 7, "document", "user-1"))
	f.waitEvent(t, "start:2")
	saved := waitPending(t, dir, 1)
	if saved.APIKey != "key-2" || saved.KeyID != 2 {
		t.Fatalf("the replacement key must be persisted with the pending revocation: %+v", saved)
	}
	stop()
	f.failRevocation(1, false)
	startScopeHost(t, f, dir, true, nil)
	f.waitEvent(t, "start:3")
	waitPending(t, dir, 0)
	if got := f.revokedIDs(); !reflect.DeepEqual(got, []uint64{1}) {
		t.Fatalf("the remembered key must be revoked after the restart: %v", got)
	}
	spec := f.spec(2)
	if spec.apiKey != "key-2" || spec.tagScope != "kb-a" {
		t.Fatalf("the restart must reuse the surviving key and scope: %q %q", spec.apiKey, spec.tagScope)
	}
}

func TestRevokeMissingKeyCountsAsRevoked(t *testing.T) {
	f := newScopeFixture(t, "owner", "user-1", kb("kb-a", 7, "document", "user-1"))
	dir := t.TempDir()
	startScopeHost(t, f, dir, true, nil)
	f.waitEvent(t, "start:1")
	f.missingRevocation(1, true)
	f.setKBs()
	f.waitEvent(t, "report:agentrag_scope_empty")
	saved := waitPending(t, dir, 0)
	if len(saved.PendingRevokes) != 0 {
		t.Fatalf("a missing key must not be remembered: %+v", saved.PendingRevokes)
	}
	for _, e := range f.log() {
		if e == "report:agentrag_previous_key_revoke_failed" {
			t.Fatalf("a missing key must not be reported as a failed revocation: %v", f.log())
		}
	}
	if got := f.revokedIDs(); len(got) != 0 {
		t.Fatalf("a missing key is not a revocation: %v", got)
	}
}
