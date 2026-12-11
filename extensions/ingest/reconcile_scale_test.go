package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
	"github.com/ybochuan/LanRAG-Next/extensions/weknora"
)

type measuredSource struct {
	inner Source
	time  time.Duration
}

func (m *measuredSource) List(ctx context.Context, s Scope, p int) (Page, error) {
	start := time.Now()
	defer func() { m.time += time.Since(start) }()
	return m.inner.List(ctx, s, p)
}

type measuredObserver struct {
	inner Observer
	time  time.Duration
	calls int
}

func (m *measuredObserver) Observe(ctx context.Context, o Observation) error {
	start := time.Now()
	defer func() { m.time += time.Since(start); m.calls++ }()
	return m.inner.Observe(ctx, o)
}

// The small contract test runs in normal CI; explicit opt-in also measures
// realistic row counts without turning estimates into CI timing gates.
func TestReconciliationScale(t *testing.T) {
	sizes, repeats := []int{120}, 1
	if os.Getenv("LANRAG_RECONCILE_SCALE") == "1" {
		sizes, repeats = []int{1000, 10000}, 3
	}
	for _, n := range sizes {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			testReconciliationScale(t, n, repeats)
		})
	}
}

func testReconciliationScale(t *testing.T, n, repeats int) {
	const size = 50 // current Host source page size
	const kb = "scale-kb"
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "weknora.db")
	core, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	core.SetMaxOpenConns(1)
	if _, err := core.ExecContext(ctx, `
		PRAGMA journal_mode=WAL;
		CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
		CREATE TABLE knowledge_bases(id TEXT PRIMARY KEY);
		CREATE TABLE knowledges(id TEXT PRIMARY KEY, title TEXT);
		CREATE TABLE chunks(id TEXT PRIMARY KEY);
		CREATE TABLE fixture_native_ingest(n INTEGER NOT NULL);
		INSERT INTO fixture_native_ingest VALUES(0);
		INSERT INTO knowledges VALUES('fixture-native', 'native-sentinel');`); err != nil {
		t.Fatal(err)
	}
	host, err := store.OpenSharedDurable(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()

	type row struct {
		ID      string    `json:"id"`
		KB      string    `json:"knowledge_base_id"`
		Tenant  uint64    `json:"tenant_id"`
		Status  string    `json:"parse_status"`
		Updated time.Time `json:"updated_at"`
	}
	stamp := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	rows := make([]row, n)
	for i := range rows {
		rows[i] = row{fmt.Sprintf("doc-%06d", i+1), kb, 7, "completed", stamp}
	}
	pages := make([][]byte, (n+size-1)/size)
	encode := func(page int) []byte {
		t.Helper()
		start := (page - 1) * size
		b, err := json.Marshal(map[string]any{"success": true, "page": page, "page_size": size, "total": n, "data": rows[start:min(start+size, n)]})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for i := range pages {
		pages[i] = encode(i + 1)
	}
	// The mixed pass changes exactly one native source timestamp on the tail.
	rows[n-1].Updated = stamp.Add(time.Second)
	mixedTail := encode(len(pages))
	var mixed atomic.Bool
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, err := strconv.Atoi(q.Get("page"))
		if err != nil || page < 1 || page > len(pages) || q.Get("page_size") != "50" ||
			r.Method != http.MethodGet || r.URL.Path != "/api/v1/knowledge-bases/"+kb+"/knowledge" ||
			r.Header.Get("X-Tenant-ID") != "7" {
			http.Error(w, "unexpected fixture request", http.StatusBadRequest)
			return
		}
		requests.Add(1)
		if page == len(pages) && mixed.Load() {
			_, _ = w.Write(mixedTail)
			return
		}
		_, _ = w.Write(pages[page-1])
	}))
	defer srv.Close()
	client, err := weknora.NewClient(srv.URL, "fixture", 7)
	if err != nil {
		t.Fatal(err)
	}
	source, err := NewHTTPSource(client, size)
	if err != nil {
		t.Fatal(err)
	}
	ms := &measuredSource{inner: source}
	mo := &measuredObserver{inner: NewLifecycleObserver(host, time.Now)}
	r := Reconciler{Source: ms, Sink: mo}
	// Keep the opt-in scale test's original serial reference, but exercise
	// real restricted Shared fast-path and fallback in the small CI run.
	if n == 120 {
		r.Sink = &batchScaleObserver{measuredObserver: mo, size: observationBatchSize}
	}

	type counts struct {
		sightings, observations, events, active, outbox int
		lastSeen                                        int64
	}
	snapshot := func(newer int64) counts {
		t.Helper()
		var c counts
		err := core.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM ext_ingest_current WHERE last_seen_at>?),
			(SELECT count(*) FROM ext_ingest_observations),
			(SELECT count(*) FROM ext_lifecycle_events),
			(SELECT count(*) FROM ext_lifecycle_current WHERE state='active'),
			(SELECT count(*) FROM ext_projection_outbox),
			COALESCE((SELECT MAX(last_seen_at) FROM ext_ingest_current),0)`, newer).
			Scan(&c.sightings, &c.observations, &c.events, &c.active, &c.outbox, &c.lastSeen)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	type timing struct{ total, list, observe time.Duration }
	run := func(before counts) (counts, timing) {
		t.Helper()
		// Avoid counting equal millisecond stamps as unchanged sightings.
		for time.Now().UnixMilli() <= before.lastSeen {
			time.Sleep(time.Millisecond)
		}
		requests.Store(0)
		ms.time, mo.time, mo.calls = 0, 0, 0
		start := time.Now()
		if err := r.Sweep(ctx, Scope{TenantID: 7, KnowledgeBaseID: kb}); err != nil {
			t.Fatal(err)
		}
		tm := timing{time.Since(start), ms.time, mo.time}
		after := snapshot(before.lastSeen)
		if got := requests.Load(); got != int64(len(pages)) || mo.calls != n || after.sightings != n || after.active != n {
			t.Fatalf("pages=%d calls=%d counts=%+v; want pages=%d documents=%d", got, mo.calls, after, len(pages), n)
		}
		return after, tm
	}
	cold, tm := run(counts{})
	if cold.observations != n || cold.events == 0 || cold.outbox != cold.events {
		t.Fatalf("cold facts: %+v", cold)
	}
	t.Logf("cold rows=%d pages=%d sightings=%d new_observations=%d events=%d outbox=%d total=%s list=%s observe=%s",
		n, len(pages), cold.sightings, cold.observations, cold.events, cold.outbox, tm.total, tm.list, tm.observe)
	current := cold
	var totals, lists, writes []time.Duration
	for i := 0; i < repeats; i++ {
		current, tm = run(current)
		if current.observations != cold.observations || current.events != cold.events || current.outbox != cold.outbox {
			t.Fatalf("steady scan changed business facts: before=%+v after=%+v", cold, current)
		}
		totals = append(totals, tm.total)
		lists = append(lists, tm.list)
		writes = append(writes, tm.observe)
	}
	slices.Sort(totals)
	slices.Sort(lists)
	slices.Sort(writes)
	i := len(totals) / 2
	t.Logf("steady rows=%d pages=%d sightings=%d new_observations=0 new_events=0 new_outbox=0 repetitions=%d median_total=%s median_list=%s median_observe=%s",
		n, len(pages), current.sightings, repeats, totals[i], lists[i], writes[i])
	mixed.Store(true)
	after, tm := run(current)
	if after.observations != current.observations+1 || after.events != cold.events || after.outbox != cold.outbox {
		t.Fatalf("single source update not isolated: %+v", after)
	}
	t.Logf("mixed rows=%d pages=%d sightings=%d new_observations=1 new_events=0 new_outbox=0 total=%s list=%s observe=%s",
		n, len(pages), after.sightings, tm.total, tm.list, tm.observe)
	if os.Getenv("LANRAG_RECONCILE_BATCH") == "1" {
		// On a fully unchanged source, all batches should match on their first
		// attempt. Alternate modes on the same seeded database.
		for _, competing := range []bool{false, true} {
			type result struct {
				times, latency         []time.Duration
				busy, commits, batches int
			}
			results := make(map[int]*result)
			for _, size := range []int{1, 64, 128} {
				results[size] = &result{}
			}
			for pass := range repeats {
				modes := []int{1, 64, 128}
				if pass%2 != 0 {
					slices.Reverse(modes)
				}
				for _, size := range modes {
					res := results[size]
					adapter := &batchScaleObserver{measuredObserver: mo, size: size}
					r.Sink = mo
					if size > 1 {
						r.Sink = adapter
					}
					var stop func() competingWriterStats
					if competing {
						stop = competingWriter(t, path)
					}
					next, sample := run(after)
					res.times = append(res.times, sample.total)
					res.batches = adapter.batches
					if stop != nil {
						writer := stop()
						if writer.err != nil {
							t.Fatal(writer.err)
						}
						res.busy += writer.busy
						res.commits += len(writer.latencies)
						res.latency = append(res.latency, writer.latencies...)
					}
					if next.observations != after.observations || next.events != after.events || next.outbox != after.outbox {
						t.Fatalf("batch changed business facts: before=%+v after=%+v", after, next)
					}
					after = next
				}
			}
			for _, size := range []int{1, 64, 128} {
				res := results[size]
				slices.Sort(res.times)
				slices.Sort(res.latency)
				p95 := time.Duration(0)
				if n := len(res.latency); n > 0 {
					p95 = res.latency[(95*n+99)/100-1]
				}
				t.Logf("batch size=%d competing=%t repeats=%d median_total=%s batches=%d native_writes=%d native_busy=%d native_p95=%s",
					size, competing, repeats, res.times[len(res.times)/2], res.batches, res.commits, res.busy, p95)
			}
		}
		r.Sink = mo
	}
	if repeats > 1 {
		// This diagnostic control is never a candidate implementation: bypassing
		// lifecycle decisions would lose crash recovery and policy evaluation.
		mo.inner = NewObserver(host)
		totals, lists, writes = nil, nil, nil
		for range repeats {
			next, sample := run(after)
			if next.observations != after.observations || next.events != after.events || next.outbox != after.outbox {
				t.Fatalf("observation-only control changed facts: before=%+v after=%+v", after, next)
			}
			after = next
			totals, lists, writes = append(totals, sample.total), append(lists, sample.list), append(writes, sample.observe)
		}
		slices.Sort(totals)
		slices.Sort(lists)
		slices.Sort(writes)
		t.Logf("observation-only control rows=%d pages=%d sightings=%d repetitions=%d median_total=%s median_list=%s median_observe=%s",
			n, len(pages), after.sightings, repeats, totals[i], lists[i], writes[i])
	}
	var title string
	if err := core.QueryRowContext(ctx, "SELECT title FROM knowledges WHERE id='fixture-native'").Scan(&title); err != nil || title != "native-sentinel" {
		t.Fatalf("native fixture changed: %q %v", title, err)
	}
}
