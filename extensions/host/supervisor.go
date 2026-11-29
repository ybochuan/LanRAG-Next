package host

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const (
	workerRestartMin = time.Second
	workerRestartMax = 30 * time.Second
	workerStableFor  = 30 * time.Second
)

type hostWorker struct {
	name     string
	critical bool
	run      func(context.Context) error
}

type workerSupervisor struct {
	ready   atomic.Bool
	metrics *hostMetrics
	report  func(string)
	mu      sync.Mutex
	// A zero deadline means the worker is waiting for its next attempt.
	unstableUntil map[string]time.Time
}

func newWorkerSupervisor(metrics *hostMetrics, report func(string)) *workerSupervisor {
	return &workerSupervisor{metrics: metrics, report: report, unstableUntil: make(map[string]time.Time)}
}

func (s *workerSupervisor) degradedWorkers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	now := time.Now()
	for name, until := range s.unstableUntil {
		if until.IsZero() || now.Before(until) {
			names = append(names, name)
		} else {
			delete(s.unstableUntil, name)
		}
	}
	sort.Strings(names)
	return names
}

func (s *workerSupervisor) start(ctx context.Context, workers []hostWorker, stopHTTP func()) (<-chan error, func()) {
	var group sync.WaitGroup
	fatal := make(chan error, 1)
	for _, worker := range workers {
		group.Go(func() { s.run(ctx, worker, stopHTTP, fatal) })
	}
	return fatal, group.Wait
}

func (s *workerSupervisor) run(ctx context.Context, worker hostWorker, stopHTTP func(), fatal chan<- error) {
	delay := workerRestartMin
	for ctx.Err() == nil {
		started := time.Now()
		err := worker.run(ctx)
		if ctx.Err() != nil {
			return
		}
		outcome := "returned"
		if err != nil {
			outcome = "error"
		}
		if worker.critical {
			// Cancel in-flight authorization as soon as a critical loop is lost.
			s.ready.Store(false)
			stopHTTP()
		} else {
			s.mu.Lock()
			s.unstableUntil[worker.name] = time.Time{}
			s.mu.Unlock()
		}
		s.metrics.recordWorker(worker.name, false)
		s.report(fmt.Sprintf("host_worker_exited worker=%s outcome=%s", worker.name, outcome))
		if worker.critical {
			select {
			case fatal <- fmt.Errorf("critical Host worker %s stopped (%s)", worker.name, outcome):
			default:
			}
			return
		}
		if time.Since(started) >= workerStableFor {
			delay = workerRestartMin
		}
		// Jitter between half the delay and the current ceiling.
		pause := delay/2 + time.Duration(rand.Int64N(int64(delay/2)+1))
		timer := time.NewTimer(pause)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		delay = min(delay*2, workerRestartMax)
		s.mu.Lock()
		s.unstableUntil[worker.name] = time.Now().Add(workerStableFor)
		s.mu.Unlock()
		s.metrics.recordWorker(worker.name, true)
		s.report("host_worker_restarted worker=" + worker.name)
	}
}
