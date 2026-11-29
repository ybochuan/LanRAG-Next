package host

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
	"github.com/ybochuan/LanRAG-Next/extensions/contract"
	"github.com/ybochuan/LanRAG-Next/extensions/lifecycle"
	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

func newSupervisionFixture(t *testing.T, report func(string)) (*hostApplication, *workerSupervisor) {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/knowledge/batch" {
			t.Errorf("unexpected native request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"success":true,"data":[{"id":"doc-a","tenant_id":7,"knowledge_base_id":"kb-a","parse_status":"completed"}]}`)
	}))
	t.Cleanup(api.Close)
	env := workerEnv()
	env["AGENTRAG_EXT_DB"] = filepath.Join(t.TempDir(), "agentrag_ext.db")
	env["AGENTRAG_WEKNORA_URL"] = api.URL
	cfg, err := LoadConfig(envReader(env))
	if err != nil {
		t.Fatal(err)
	}
	supervisor := newWorkerSupervisor(newHostMetrics(), report)
	app, err := buildApplication(t.Context(), cfg, supervisor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.close() })
	return app, supervisor
}

func startSupervisionFixture(t *testing.T, app *hostApplication, supervisor *workerSupervisor) (string, context.CancelFunc, func() error) {
	t.Helper()
	l := listener(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var result error
	go func() {
		result = app.serve(ctx, l, "worker", 2*time.Second, supervisor)
		close(done)
	}()
	wait := func() error {
		waitForWorkerSignal(t, done)
		return result
	}
	t.Cleanup(func() { cancel(); _ = wait() })
	return "http://" + l.Addr().String(), cancel, wait
}

func waitForWorkerSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for worker lifecycle signal")
	}
}

func supervisionRequest(t *testing.T, method, url, payload string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(bridge.VersionHeader, bridge.Version)
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

const supervisionScope = `{"request_id":"worker-test","session_id":"s","mode":"rag","tenant_id":7,"knowledge_base_ids":["kb-a"],"knowledge_ids":["doc-a","unknown"]}`

func TestOptionalWorkerExitKeepsScopedRetrievalAndReportsRestart(t *testing.T) {
	codes := make(chan string, 12)
	app, supervisor := newSupervisionFixture(t, func(event string) { codes <- event })
	_, err := lifecycle.NewStore(app.db).Append(t.Context(), lifecycle.Event{
		EventID: "observed-a", TenantID: 7, KnowledgeBaseID: "kb-a", DocumentID: "doc-a", ToState: "active",
		Reason: "fixture", OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	attempt := 0
	app.workers = []hostWorker{{name: "review_scan", run: func(ctx context.Context) error {
		attempt++
		if attempt == 1 {
			return errors.New("private failure detail")
		}
		<-ctx.Done()
		return ctx.Err()
	}}}
	url, cancel, wait := startSupervisionFixture(t, app, supervisor)
	waitCode(t, codes, "host_worker_exited worker=review_scan outcome=error")
	status, body := supervisionRequest(t, http.MethodGet, url+"/readyz", "")
	if status != 200 || !strings.Contains(string(body), `"status":"ready","scope":"local","degraded_workers":["review_scan"]`) {
		t.Fatalf("optional worker changed readiness contract: HTTP %d %s", status, body)
	}
	status, body = supervisionRequest(t, http.MethodPost, url+"/bridge/before-retrieve", supervisionScope)
	var selection contract.BeforeRetrieveResponse
	if err := json.Unmarshal(body, &selection); err != nil || status != 200 || selection.DenyAll ||
		!slices.Equal(selection.KnowledgeIDs, []string{"doc-a"}) || !slices.Equal(selection.ExcludedDocumentIDs, []string{"unknown"}) {
		t.Fatalf("governance decision changed: HTTP %d %s (%v)", status, body, err)
	}
	waitCode(t, codes, "host_worker_restarted worker=review_scan")
	status, body = supervisionRequest(t, http.MethodGet, url+"/metrics", "")
	if status != 200 || !strings.Contains(string(body), `host_worker_exits_total{worker="review_scan"} 1`) ||
		!strings.Contains(string(body), `host_worker_restarts_total{worker="review_scan"} 1`) || strings.Contains(string(body), "private failure detail") {
		t.Fatalf("invalid worker metrics: HTTP %d %s", status, body)
	}
	cancel()
	if err := wait(); err != nil {
		t.Fatal(err)
	}
}

func TestCriticalWorkerExitFailsClosedAndJoinsWorkersBeforeClosingDatabase(t *testing.T) {
	failed, allowReport, fail := make(chan struct{}), make(chan struct{}), make(chan struct{})
	draining, allowExit := make(chan struct{}), make(chan struct{})
	retrievalStarted := make(chan struct{})
	releaseReport := sync.OnceFunc(func() { close(allowReport) })
	releaseWorker := sync.OnceFunc(func() { close(allowExit) })
	defer releaseReport()
	defer releaseWorker()
	app, supervisor := newSupervisionFixture(t, func(event string) {
		if event == "host_worker_exited worker=reconciliation outcome=returned" {
			close(failed)
			<-allowReport
		}
	})
	original := app.server.Handler
	var firstRetrieve sync.Once
	app.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bridge/before-retrieve" {
			firstRetrieve.Do(func() {
				close(retrievalStarted)
				<-r.Context().Done()
			})
		}
		original.ServeHTTP(w, r)
	})
	app.workers = []hostWorker{
		{name: "reconciliation", critical: true, run: func(ctx context.Context) error {
			select {
			case <-fail:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}},
		{name: "review_scan", run: func(ctx context.Context) error {
			<-ctx.Done()
			close(draining)
			<-allowExit
			return ctx.Err()
		}},
	}
	url, _, wait := startSupervisionFixture(t, app, supervisor)
	status, _ := supervisionRequest(t, http.MethodGet, url+"/readyz", "")
	if status != 200 {
		t.Fatalf("initial readiness HTTP %d", status)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+"/bridge/before-retrieve", strings.NewReader(supervisionScope))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set(bridge.VersionHeader, bridge.Version)
	inFlightResult := make(chan int, 1)
	go func() {
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
		if err != nil {
			inFlightResult <- 0
			return
		}
		defer response.Body.Close()
		inFlightResult <- response.StatusCode
	}()
	waitForWorkerSignal(t, retrievalStarted)
	close(fail)
	waitForWorkerSignal(t, failed)
	select {
	case status = <-inFlightResult:
		if status != 503 {
			t.Fatalf("in-flight retrieval HTTP %d", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("critical failure did not cancel the in-flight retrieval")
	}
	status, _ = supervisionRequest(t, http.MethodGet, url+"/readyz", "")
	if status != 503 {
		t.Fatalf("critical failure readiness HTTP %d", status)
	}
	status, _ = supervisionRequest(t, http.MethodPost, url+"/bridge/before-retrieve", supervisionScope)
	if status != 503 {
		t.Fatalf("critical failure retrieval HTTP %d", status)
	}
	releaseReport()
	waitForWorkerSignal(t, draining)
	read := func(*sql.Tx) error { return nil }
	if err := app.db.View(t.Context(), read); err != nil {
		t.Fatalf("database closed before worker exit: %v", err)
	}
	releaseWorker()
	if err := wait(); err == nil || err.Error() != "critical Host worker reconciliation stopped (returned)" {
		t.Fatalf("critical worker result: %v", err)
	}
	if err := app.db.View(t.Context(), read); !errors.Is(err, store.ErrClosed) {
		t.Fatalf("database still available after exit: %v", err)
	}
}

func TestOptionalWorkerLeavesDegradedStateAfterStableRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		supervisor := newWorkerSupervisor(newHostMetrics(), func(string) {})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		attempt := 0
		fatal, wait := supervisor.start(ctx, []hostWorker{{name: "review_scan", run: func(ctx context.Context) error {
			attempt++
			if attempt == 1 {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}}}, func() { t.Error("optional worker canceled HTTP") })
		synctest.Wait()
		if !slices.Equal(supervisor.degradedWorkers(), []string{"review_scan"}) {
			t.Fatal("worker did not enter degraded state during backoff")
		}
		time.Sleep(workerRestartMin)
		synctest.Wait()
		if attempt != 2 || len(supervisor.degradedWorkers()) != 1 {
			t.Fatal("worker did not enter restart probation")
		}
		time.Sleep(workerStableFor)
		if len(supervisor.degradedWorkers()) != 0 {
			t.Fatal("stable worker remained degraded")
		}
		cancel()
		wait()
		select {
		case err := <-fatal:
			t.Fatalf("optional worker reported fatal shutdown: %v", err)
		default:
		}
	})
}
