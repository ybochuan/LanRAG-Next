package host

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/ybochuan/LanRAG-Next/extensions/bridge"
)

// Run binds the fixed IPv4 loopback before opening a DB or starting work.
// A second instance cannot start another projection writer.
func Run(ctx context.Context, cfg Config, report func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	l, err := net.Listen("tcp4", bridge.Address)
	if err != nil {
		return errors.New("extension host loopback listener unavailable")
	}
	return Serve(ctx, cfg, l, report)
}

// Serve owns the listener and component lifetimes. Only IPv4 loopback is
// allowed. The reporter receives safe events concurrently and must return
// promptly. HTTP drains within ShutdownTimeout, then all workers are joined.
func Serve(ctx context.Context, cfg Config, l net.Listener, report func(string)) error {
	if l == nil {
		return errors.New("host listener required")
	}
	defer l.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) || addr.IP.To4() == nil {
		return errors.New("host requires IPv4 127.0.0.1 listener")
	}
	if report == nil {
		return errors.New("host event reporter required")
	}
	metrics := newHostMetrics()
	supervisor := newWorkerSupervisor(metrics, func(event string) {
		metrics.record(event)
		report(event)
	})
	app, err := buildApplication(ctx, cfg, supervisor)
	if err != nil {
		return err
	}
	return app.serve(ctx, l, cfg.Mode, cfg.ShutdownTimeout, supervisor)
}

func (a *hostApplication) serve(ctx context.Context, l net.Listener, mode string, shutdownTimeout time.Duration, supervisor *workerSupervisor) (result error) {
	defer func() {
		result = errors.Join(result, a.close())
		supervisor.report("host_stopped")
	}()
	workerCtx, cancelWorkers := context.WithCancel(ctx)
	defer cancelWorkers()
	// Routine shutdown drains existing requests. Critical failure cancels their
	// contexts so an in-flight authorization cannot complete using stale state.
	httpCtx, cancelHTTP := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelHTTP()
	a.server.BaseContext = func(net.Listener) context.Context { return httpCtx }
	supervisor.ready.Store(mode == "worker")
	fatal, waitWorkers := supervisor.start(workerCtx, a.workers, cancelHTTP)
	serveResult := make(chan error, 1)
	go func() { serveResult <- a.server.Serve(l) }()
	if mode == "worker" {
		supervisor.report("host_workers_started")
	} else {
		supervisor.report("host_probe_started")
	}
	serverReturned := false
	select {
	case <-ctx.Done():
	case <-serveResult:
		serverReturned = true
		if ctx.Err() == nil {
			result = errors.New("extension HTTP server stopped unexpectedly")
		}
	case err := <-fatal:
		if ctx.Err() == nil {
			result = err
		}
	}
	supervisor.ready.Store(false)
	cancelWorkers()
	drainCtx, stopDrain := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer stopDrain()
	if err := a.server.Shutdown(drainCtx); err != nil {
		_ = a.server.Close()
		result = errors.Join(result, errors.New("extension HTTP shutdown deadline exceeded"))
	}
	if !serverReturned {
		<-serveResult
	}
	waitWorkers()
	return result
}
