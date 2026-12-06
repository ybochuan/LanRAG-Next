package agentrag

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultPollInterval     = 2 * time.Second
	scopeDebounce           = 2
	queryFailureReportEvery = 30 * time.Second
	maxRevokeRetryDelay     = 30 * time.Second
	parserEnvPrefix         = "AGENTRAG_PARSER_"
)

// Host manages the installed Extension Host for one native desktop profile.
type Host struct {
	dir, binary    string
	current        state
	dbMode         string
	nativeTags     bool
	allDocuments   bool
	scopeMu        sync.RWMutex
	selectedTagKBs []string
	pollInterval   time.Duration
	debounce       int
	revokeFailures int
	revokeRetryAt  time.Time
	childRunner    func(context.Context, childSpec, func(context.Context)) error
	provisionMCP   func(context.Context, *coreClient, string) error
	cancel         context.CancelFunc
	done           chan struct{}
}

// childSpec is one resolved Extension Host launch: the scope it may serve and
// the credentials it has to use.
type childSpec struct {
	url         string
	tenant      string
	tenantID    uint64
	kbs         string
	ids         []string
	parserIDs   []string // nil: the child must not receive any AGENTRAG_PARSER_* key
	apiKey      string
	writerKeyID string
	tagScope    string
}

// scopeChange is a scope the poller confirmed after it stayed identical for
// debounce consecutive queries.
type scopeChange struct {
	snap     scopeSnapshot
	detected time.Time
}

type scopeAction int

const (
	actionStop scopeAction = iota
	actionChildExited
	actionEmpty
	actionChanged
)

// New prepares persistent credentials before the native router starts.
func New(dir, binary string, sharedDB bool) (*Host, error) {
	s, err := loadState(dir)
	if err != nil {
		return nil, err
	}
	settings := map[string]string{
		"AGENTRAG_MANAGEMENT_KEY":         s.Management,
		"AGENTRAG_BEFORE_GENERATE_KEY":    s.BeforeGenerate,
		"AGENTRAG_CORRECTION_SOURCES_KEY": s.Corrections,
		"AGENTRAG_INGEST_EVENT_KEY":       generateKey(32), // Shared by Core and its child Host for this session.
		"AGENTRAG_PARSER_PROXY_ADDR":      "",
	}
	if os.Getenv("SYSTEM_AES_KEY") == "" {
		settings["SYSTEM_AES_KEY"] = s.AESKey
	}
	if os.Getenv("AGENTRAG_PARSER_UPSTREAM_URL") != "" {
		settings["AGENTRAG_PARSER_PROXY_ADDR"] = "http://127.0.0.1:8090"
		settings["AGENTRAG_PARSER_PROXY_KEY"] = s.Parser
	}
	mode := "separate"
	if sharedDB {
		mode = "shared"
	}
	h := &Host{
		dir: dir, binary: binary, current: s, dbMode: mode,
		pollInterval: pollIntervalFromEnv(),
		debounce:     scopeDebounce,
		allDocuments: os.Getenv("AGENTRAG_NATIVE_TAG_ALL_DOCUMENT_KBS") == "1",
	}
	h.childRunner = h.child
	h.provisionMCP = func(ctx context.Context, c *coreClient, key string) error {
		return c.provisionHostMCP(ctx, key)
	}
	if os.Getenv("AGENTRAG_NATIVE_TAG_GOVERNANCE") == "1" {
		h.nativeTags = true
		for _, id := range strings.Split(os.Getenv("AGENTRAG_NATIVE_TAG_KB_IDS"), ",") {
			if id = strings.TrimSpace(id); id != "" && id != "[]" {
				h.selectedTagKBs = append(h.selectedTagKBs, id)
			}
		}
		settings["AGENTRAG_NATIVE_TAG_WRITE_KEY"] = generateKey(32)
		settings["AGENTRAG_NATIVE_TAG_WRITER_KEY_ID"] = strconv.FormatUint(s.KeyID, 10)
		settings["AGENTRAG_NATIVE_TAG_KB_IDS"] = h.nativeTagScope(s.DocumentKBs)
		settings["AGENTRAG_TENANT_ID"] = strconv.FormatUint(s.Tenant, 10)
	}
	for k, v := range settings {
		if err := os.Setenv(k, v); err != nil {
			return nil, err
		}
	}
	return h, nil
}

func pollIntervalFromEnv() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("AGENTRAG_HOST_POLL_INTERVAL")); err == nil && d > 0 {
		return d
	}
	return defaultPollInterval
}

// tagWhitelist returns the operator's governance whitelist. The lock only
// guards a runtime whitelist change; the value never contains secrets.
func (h *Host) tagWhitelist() []string {
	h.scopeMu.RLock()
	defer h.scopeMu.RUnlock()
	return h.selectedTagKBs
}

func (h *Host) nativeTagScope(documents []string) string {
	whitelist := h.tagWhitelist()
	var allowed []string
	for _, kb := range documents {
		if slices.Contains(whitelist, kb) {
			allowed = append(allowed, kb)
		}
	}
	if len(allowed) == 0 {
		return "[]"
	}
	return strings.Join(allowed, ",")
}

// governanceScope lists the document knowledge bases the Extension Host may
// govern. Without the all-document switch it stays the operator whitelist; with
// the switch it also covers every document library this desktop account may
// write to. Listing a library is never treated as permission to govern it.
func (h *Host) governanceScope(snap scopeSnapshot) []string {
	whitelist := h.tagWhitelist()
	var allowed []string
	for _, kb := range snap.Documents {
		if slices.Contains(whitelist, kb) {
			allowed = append(allowed, kb)
		}
	}
	if h.allDocuments {
		for _, kb := range snap.Authorized {
			if !slices.Contains(allowed, kb) {
				allowed = append(allowed, kb)
			}
		}
	}
	slices.Sort(allowed)
	return slices.Compact(allowed)
}

func (h *Host) tagScope(snap scopeSnapshot) string {
	allowed := h.governanceScope(snap)
	if len(allowed) == 0 {
		return "[]"
	}
	return strings.Join(allowed, ",")
}

// parserScope is the knowledge base list handed to the parser proxy. With the
// switch off it stays the tenant library list the Host always passed before the
// switch existed, so turning governance off never widens parsing; with the
// switch on it narrows to the document libraries this account may govern. A nil
// result means the child must not receive any AGENTRAG_PARSER_* key at all.
func (h *Host) parserScope(snap scopeSnapshot) []string {
	if !h.allDocuments {
		return snap.IDs
	}
	if len(snap.Authorized) == 0 {
		return nil
	}
	return snap.Authorized
}

// sameScope reports whether two snapshots resolve to the same child scope. It
// only compares what the current switch turns into a scope, so a fact such as a
// transferred library creator never restarts the Host while the switch is off.
func (h *Host) sameScope(a, b scopeSnapshot) bool {
	return a.Tenant == b.Tenant && slices.Equal(a.IDs, b.IDs) && slices.Equal(a.Documents, b.Documents) &&
		h.tagScope(a) == h.tagScope(b) && slices.Equal(h.parserScope(a), h.parserScope(b))
}

// narrowed reports whether a confirmed change removes a library from the
// governance or the parser scope. Such a change must never leave the old child
// writing under its previous authorization when the rebind fails.
func (h *Host) narrowed(prev, next scopeSnapshot) bool {
	return losesScope(h.governanceScope(prev), h.governanceScope(next)) ||
		losesScope(h.parserScope(prev), h.parserScope(next))
}

func losesScope(prev, next []string) bool {
	for _, kb := range prev {
		if !slices.Contains(next, kb) {
			return true
		}
	}
	return false
}

func (h *Host) spec(url string, snap scopeSnapshot) childSpec {
	return childSpec{
		url:         url,
		tenant:      strconv.FormatUint(snap.Tenant, 10),
		tenantID:    snap.Tenant,
		kbs:         strings.Join(snap.IDs, ","),
		ids:         snap.IDs,
		parserIDs:   h.parserScope(snap),
		apiKey:      h.current.APIKey,
		writerKeyID: strconv.FormatUint(h.current.KeyID, 10),
		tagScope:    h.tagScope(snap),
	}
}

// Start waits for the signed-in local desktop account to have a knowledge base.
func (h *Host) Start(coreURL, setupToken string, report func(string)) {
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel, h.done = cancel, make(chan struct{})
	go func() {
		defer close(h.done)
		h.run(ctx, coreURL, setupToken, report)
	}()
}

// Stop closes the child's stdin and joins its graceful shutdown.
func (h *Host) Stop() {
	if h.cancel != nil {
		h.cancel()
		<-h.done
	}
}

func (h *Host) run(ctx context.Context, url, setupToken string, report func(string)) {
	h.normalize()
	client := newCoreClient(url, setupToken)
	tick := time.NewTicker(h.pollInterval)
	defer tick.Stop()
	report("agentrag_waiting_for_knowledge_base")
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		snap, err := client.snapshot(ctx)
		if err != nil {
			continue
		}
		h.retryRevokes(ctx, client, report)
		if len(snap.IDs) == 0 {
			continue
		}
		if !h.acquire(ctx, client, snap, report) {
			return
		}
		if !h.supervise(ctx, client, url, snap, report) {
			return
		}
	}
}

func (h *Host) normalize() {
	if h.childRunner == nil {
		h.childRunner = h.child
	}
	if h.pollInterval <= 0 {
		h.pollInterval = defaultPollInterval
	}
	if h.debounce < 1 {
		h.debounce = scopeDebounce
	}
}

// acquire binds the Host key to one scope and persists it. It reports false
// when the desktop Host has to stop.
func (h *Host) acquire(ctx context.Context, client *coreClient, snap scopeSnapshot, report func(string)) bool {
	previous := h.current
	changed, err := client.bind(ctx, &h.current, snap.Tenant, snap.IDs)
	if err != nil {
		report("agentrag_scope_binding_failed")
		return false
	}
	if changed || !slices.Equal(snap.Documents, h.current.DocumentKBs) {
		h.current.DocumentKBs = snap.Documents
		if err := saveState(h.dir, h.current); err != nil {
			if changed {
				h.revokeState(ctx, client, h.current, report)
			}
			report("agentrag_scope_persist_failed")
			return false
		}
		if changed && previous.Tenant == h.current.Tenant {
			h.revokeState(ctx, client, previous, report)
		}
	}
	h.publish(snap)
	return true
}

// publish mirrors the resolved scope into the desktop process environment.
func (h *Host) publish(snap scopeSnapshot) {
	_ = os.Setenv("AGENTRAG_TENANT_ID", strconv.FormatUint(snap.Tenant, 10))
	_ = os.Setenv("AGENTRAG_KB_IDS", strings.Join(snap.IDs, ","))
	if h.nativeTags {
		_ = os.Setenv("AGENTRAG_NATIVE_TAG_WRITER_KEY_ID", strconv.FormatUint(h.current.KeyID, 10))
		_ = os.Setenv("AGENTRAG_NATIVE_TAG_KB_IDS", h.tagScope(snap))
	}
}

// supervise keeps one child alive while the scope is watched. It reports false
// when the desktop Host has to stop; otherwise the caller re-acquires the scope.
func (h *Host) supervise(ctx context.Context, client *coreClient, url string, applied scopeSnapshot, report func(string)) bool {
	failures := 0
	for {
		spec := h.spec(url, applied)
		if spec.parserIDs == nil && os.Getenv("AGENTRAG_PARSER_UPSTREAM_URL") != "" {
			report("agentrag_parser_scopes_empty")
		}
		childCtx, stopChild := context.WithCancel(ctx)
		exited := make(chan error, 1)
		go func() { exited <- h.childRunner(childCtx, spec, h.mcpRegistrar(client, report)) }()

		restart := false
		for !restart {
			action, change := h.awaitChange(ctx, client, applied, exited, report)
			switch action {
			case actionStop:
				stopChild()
				<-exited
				return false
			case actionChildExited:
				stopChild()
				if ctx.Err() != nil {
					return false
				}
				report("agentrag_host_stopped_check_log")
				select {
				case <-ctx.Done():
					return false
				case <-time.After(5 * time.Second):
				}
				return true
			case actionEmpty:
				stopChild()
				<-exited
				h.retire(ctx, client, report)
				report("agentrag_scope_empty")
				return true
			case actionChanged:
				next, err := h.rebind(ctx, client, change, report)
				if err != nil {
					failures++
					report("agentrag_scope_rebind_failed")
					if !h.narrowed(applied, change.snap) {
						if !h.backoff(ctx, failures) {
							stopChild()
							<-exited
							return false
						}
						continue
					}
					// Fail closed: the running child still holds a key that
					// authorizes the withdrawn library, so it stops writing
					// before a rebind confirms the narrowed scope.
					stopChild()
					<-exited
					h.retire(ctx, client, report)
					report("agentrag_scope_suspended")
					resumed, ok := h.resumeNarrowed(ctx, client, change, report)
					if !ok {
						return false
					}
					if len(resumed.IDs) == 0 {
						report("agentrag_scope_empty")
						return true
					}
					failures = 0
					applied = resumed
					restart = true
					continue
				}
				failures = 0
				down := time.Now()
				stopChild()
				<-exited
				previous := h.current
				h.current = next
				applied = change.snap
				h.publish(applied)
				h.revokeState(ctx, client, previous, report)
				report(fmt.Sprintf("agentrag_scope_changed elapsed_ms=%d host_down_ms=%d",
					time.Since(change.detected).Milliseconds(), time.Since(down).Milliseconds()))
				restart = true
			}
		}
	}
}

// awaitChange watches the scope until it confirms a change, the child exits or
// the desktop Host shuts down.
func (h *Host) awaitChange(ctx context.Context, client *coreClient, applied scopeSnapshot, exited <-chan error, report func(string)) (scopeAction, scopeChange) {
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	changes := make(chan scopeChange, 1)
	go h.watch(watchCtx, client, applied, changes, report)
	tick := time.NewTicker(h.pollInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return actionStop, scopeChange{}
		case <-exited:
			return actionChildExited, scopeChange{}
		case <-tick.C:
			// A key whose revocation failed is retried here, while the child is
			// still running, without waiting for the next scope change.
			h.retryRevokes(ctx, client, report)
		case change := <-changes:
			if len(change.snap.IDs) == 0 {
				return actionEmpty, change
			}
			return actionChanged, change
		}
	}
}

// watch polls the scope and only reports a change that stayed identical for
// debounce consecutive successful queries. A failed query never changes or
// revokes anything; it only breaks the confirmation chain.
func (h *Host) watch(ctx context.Context, client *coreClient, applied scopeSnapshot, out chan<- scopeChange, report func(string)) {
	tick := time.NewTicker(h.pollInterval)
	defer tick.Stop()
	var candidate *scopeSnapshot
	var detected time.Time
	var lastFailure time.Time
	stable := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		snap, err := client.snapshot(ctx)
		if err != nil {
			candidate, stable = nil, 0
			if time.Since(lastFailure) >= queryFailureReportEvery {
				lastFailure = time.Now()
				report("agentrag_scope_query_failed")
			}
			continue
		}
		if h.sameScope(snap, applied) {
			candidate, stable = nil, 0
			continue
		}
		if candidate != nil && h.sameScope(snap, *candidate) {
			stable++
		} else {
			candidate, detected, stable = &snap, time.Now(), 1
		}
		if stable < h.debounce {
			continue
		}
		change := scopeChange{snap: snap, detected: detected}
		candidate, stable = nil, 0
		select {
		case out <- change:
		case <-ctx.Done():
			return
		}
	}
}

// rebind mints the replacement key and persists it before the running child is
// touched, so a failure leaves the current child, key and scope untouched.
func (h *Host) rebind(ctx context.Context, client *coreClient, change scopeChange, report func(string)) (state, error) {
	next := h.current
	if err := client.issueKey(ctx, &next, change.snap.Tenant, change.snap.IDs); err != nil {
		return state{}, err
	}
	next.DocumentKBs = change.snap.Documents
	if err := saveState(h.dir, next); err != nil {
		h.revokeState(ctx, client, next, report) // the replacement key was never used
		return state{}, err
	}
	return next, nil
}

// resumeNarrowed retries the narrowed rebind while the child stays stopped and
// the old key stays revoked. It returns the applied snapshot, or ok=false when
// the desktop Host has to exit. An empty snapshot means the tenant lost every
// library during the retry; the caller then idles until a library reappears.
func (h *Host) resumeNarrowed(ctx context.Context, client *coreClient, change scopeChange, report func(string)) (scopeSnapshot, bool) {
	failures := 0
	for {
		next, err := h.rebind(ctx, client, change, report)
		if err == nil {
			h.current = next
			h.publish(change.snap)
			report(fmt.Sprintf("agentrag_scope_resumed elapsed_ms=%d", time.Since(change.detected).Milliseconds()))
			return change.snap, true
		}
		failures++
		report("agentrag_scope_rebind_failed")
		if !h.backoff(ctx, failures) {
			return scopeSnapshot{}, false
		}
		fresh, err := client.snapshot(ctx)
		if err != nil {
			continue
		}
		if len(fresh.IDs) == 0 {
			return scopeSnapshot{}, true
		}
		change = scopeChange{snap: fresh, detected: change.detected}
	}
}

// retire drops the Host key once the scope is confirmed empty. The caller has
// already stopped the child.
func (h *Host) retire(ctx context.Context, client *coreClient, report func(string)) {
	h.revokeState(ctx, client, h.current, report)
	h.current.APIKey, h.current.KeyID, h.current.KBs, h.current.DocumentKBs = "", 0, nil, nil
	if err := saveState(h.dir, h.current); err != nil {
		report("agentrag_scope_persist_failed")
	}
}

// revokeState revokes one Host key and remembers it when Core does not confirm
// the revocation. A missing key already counts as revoked.
func (h *Host) revokeState(ctx context.Context, client *coreClient, s state, report func(string)) {
	h.revokeKey(ctx, client, pendingRevoke{Tenant: s.Tenant, KeyID: s.KeyID}, report)
}

func (h *Host) revokeKey(ctx context.Context, client *coreClient, key pendingRevoke, report func(string)) {
	if key.Tenant == 0 || key.KeyID == 0 {
		return
	}
	err := client.revokeKey(ctx, key.Tenant, key.KeyID)
	if err == nil || errors.Is(err, errKeyNotFound) {
		h.forgetRevoke(key, report)
		return
	}
	h.rememberRevoke(key, report)
	report("agentrag_previous_key_revoke_failed")
}

// rememberRevoke persists a key id so a later run retries its revocation. The
// record never contains the key secret.
func (h *Host) rememberRevoke(key pendingRevoke, report func(string)) {
	if key.Tenant == 0 || key.KeyID == 0 || slices.Contains(h.current.PendingRevokes, key) {
		return
	}
	h.current.PendingRevokes = append(h.current.PendingRevokes, key)
	slices.SortFunc(h.current.PendingRevokes, func(a, b pendingRevoke) int {
		if a.Tenant != b.Tenant {
			return cmp.Compare(a.Tenant, b.Tenant)
		}
		return cmp.Compare(a.KeyID, b.KeyID)
	})
	if err := saveState(h.dir, h.current); err != nil {
		report("agentrag_scope_persist_failed")
	}
}

// forgetRevoke drops a record only after Core confirmed the revocation or
// reported that the key no longer exists.
func (h *Host) forgetRevoke(key pendingRevoke, report func(string)) {
	index := slices.Index(h.current.PendingRevokes, key)
	if index < 0 {
		return
	}
	h.current.PendingRevokes = slices.Delete(h.current.PendingRevokes, index, index+1)
	if err := saveState(h.dir, h.current); err != nil {
		report("agentrag_scope_persist_failed")
	}
}

// retryRevokes retries every remembered revocation with backoff. It runs while
// a child is alive and after a restart, and never clears a record Core did not
// confirm as revoked.
func (h *Host) retryRevokes(ctx context.Context, client *coreClient, report func(string)) {
	if len(h.current.PendingRevokes) == 0 || time.Now().Before(h.revokeRetryAt) {
		return
	}
	remaining := make([]pendingRevoke, 0, len(h.current.PendingRevokes))
	failed := false
	for _, key := range h.current.PendingRevokes {
		err := client.revokeKey(ctx, key.Tenant, key.KeyID)
		if err == nil || errors.Is(err, errKeyNotFound) {
			continue
		}
		remaining = append(remaining, key)
		failed = true
	}
	h.current.PendingRevokes = remaining
	if err := saveState(h.dir, h.current); err != nil {
		report("agentrag_scope_persist_failed")
	}
	if failed {
		h.revokeFailures++
		h.revokeRetryAt = time.Now().Add(h.revokeRetryDelay(h.revokeFailures))
		report("agentrag_previous_key_revoke_failed")
		return
	}
	h.revokeFailures, h.revokeRetryAt = 0, time.Time{}
}

// revokeRetryDelay grows the wait between revocation retries up to a cap.
func (h *Host) revokeRetryDelay(failures int) time.Duration {
	wait := h.pollInterval
	for i := 1; i < failures && i < 5; i++ {
		wait *= 2
	}
	if wait > maxRevokeRetryDelay {
		return maxRevokeRetryDelay
	}
	return wait
}

func (h *Host) backoff(ctx context.Context, failures int) bool {
	wait := h.pollInterval * 2
	for i := 1; i < failures && i < 4; i++ {
		wait *= 2
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}

func (h *Host) mcpRegistrar(client *coreClient, report func(string)) func(context.Context) {
	return func(childCtx context.Context) {
		if h.provisionMCP == nil {
			return
		}
		if err := h.provisionMCP(childCtx, client, h.current.Management); err != nil {
			if errors.Is(err, errHostMCPDisabled) {
				report("agentrag_mcp_disabled")
			} else if childCtx.Err() == nil {
				report("agentrag_mcp_registration_failed: " + err.Error())
			}
			return
		}
		report("agentrag_mcp_ready")
	}
}

func (h *Host) child(ctx context.Context, spec childSpec, started func(context.Context)) error {
	log, err := os.OpenFile(filepath.Join(h.dir, "extension-host.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(h.binary, "-parent-stdin")
	cmd.Dir = h.dir
	cmd.Stdout, cmd.Stderr = log, log
	extPath := ""
	if h.dbMode != "shared" {
		extPath = filepath.Join(h.dir, "agentrag_ext.db")
	}
	cmd.Env = h.childEnv(spec, extPath)
	return runChild(ctx, cmd, started)
}

// childEnv builds the child environment for one scope. Keys the Host owns are
// appended last so they win over inherited values.
func (h *Host) childEnv(spec childSpec, extPath string) []string {
	env := os.Environ()
	if os.Getenv("AGENTRAG_PARSER_UPSTREAM_URL") != "" {
		if spec.parserIDs == nil {
			env = withoutPrefix(env, parserEnvPrefix)
		} else {
			type scope struct {
				Tenant uint64 `json:"tenant_id"`
				KB     string `json:"knowledge_base_id"`
			}
			scopes := make([]scope, 0, len(spec.parserIDs))
			for _, id := range spec.parserIDs {
				scopes = append(scopes, scope{spec.tenantID, id})
			}
			encoded, _ := json.Marshal(scopes)
			env = append(env, "AGENTRAG_PARSER_SCOPES="+string(encoded),
				"AGENTRAG_PARSER_ARTIFACT_ROOT="+filepath.Join(h.dir, "parser_artifacts"))
		}
	}
	env = append(env,
		"AGENTRAG_MODE=worker", "AGENTRAG_DB_MODE="+h.dbMode, "AGENTRAG_EXT_DB="+extPath,
		"AGENTRAG_WEKNORA_URL="+spec.url, "AGENTRAG_WEKNORA_API_KEY="+spec.apiKey,
		"AGENTRAG_TENANT_ID="+spec.tenant, "AGENTRAG_KB_IDS="+spec.kbs,
		"AGENTRAG_CORRECTION_DIR="+filepath.Join(h.dir, "corrections"))
	if h.nativeTags {
		env = append(env, "AGENTRAG_NATIVE_TAG_WRITER_KEY_ID="+spec.writerKeyID,
			"AGENTRAG_NATIVE_TAG_KB_IDS="+spec.tagScope)
	}
	return env
}

func withoutPrefix(env []string, prefix string) []string {
	kept := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			kept = append(kept, kv)
		}
	}
	return kept
}

func runChild(ctx context.Context, cmd *exec.Cmd, started func(context.Context)) error {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer stdin.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		done <- cmd.Wait()
		cancel()
	}()
	started(childCtx)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	_ = stdin.Close()
	select {
	case err := <-done:
		return err
	case <-time.After(12 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		return errors.New("extension Host shutdown deadline exceeded")
	}
}
