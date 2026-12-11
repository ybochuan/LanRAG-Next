package ingest

import (
	"context"
	"database/sql"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/store"
)

// batchScaleObserver adapts the actual LifecycleObserver so the same seeded
// database and the same sweep can exercise both bounded writer sizes.
type batchScaleObserver struct {
	*measuredObserver
	size, batches int
}

func (m *batchScaleObserver) ObserveBatch(ctx context.Context, obs []Observation) error {
	start := time.Now()
	defer func() { m.time += time.Since(start); m.calls += len(obs) }()
	for offset := 0; offset < len(obs); offset += m.size {
		m.batches++
		if err := m.inner.(observationBatchSink).ObserveBatch(ctx, obs[offset:min(offset+m.size, len(obs))]); err != nil {
			return err
		}
	}
	return nil
}

type competingWriterStats struct {
	latencies []time.Duration
	busy      int
	err       error
}

func competingWriter(t *testing.T, path string) func() competingWriterStats {
	t.Helper()
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	writer.SetMaxOpenConns(1)
	if _, err = writer.Exec("PRAGMA busy_timeout=30"); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	stop := make(chan struct{})
	live := make(chan struct{})
	done := make(chan competingWriterStats, 1)
	go func() {
		defer writer.Close()
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		var s competingWriterStats
		close(live)
		for {
			select {
			case <-stop:
				done <- s
				return
			case <-tick.C:
				start := time.Now()
				_, err := writer.Exec("UPDATE fixture_native_ingest SET n=n+1")
				switch {
				case err == nil:
					s.latencies = append(s.latencies, time.Since(start))
				case store.SQLiteBusy(err):
					s.busy++
				default:
					s.err = err
					done <- s
					return
				}
			}
		}
	}()
	<-live
	var once sync.Once
	var result competingWriterStats
	finish := func() competingWriterStats {
		once.Do(func() {
			close(stop)
			result = <-done
			slices.Sort(result.latencies)
		})
		return result
	}
	t.Cleanup(func() { finish() })
	return finish
}
