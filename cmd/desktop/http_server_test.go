package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDesktopHTTPServerTimeoutPolicyKeepsStreamingHandler(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: continued\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	})
	server := newDesktopHTTPServer(handler)
	if server.ReadHeaderTimeout != 10*time.Second || server.IdleTimeout != 120*time.Second {
		t.Fatalf("unexpected HTTP header/idle budgets: %s / %s", server.ReadHeaderTimeout, server.IdleTimeout)
	}
	if server.ReadTimeout != 0 || server.WriteTimeout != 0 {
		t.Fatalf("must not introduce a body or response deadline: %s / %s", server.ReadTimeout, server.WriteTimeout)
	}
	out := httptest.NewRecorder()
	server.Handler.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/fixture-stream", nil))
	if !out.Flushed || out.Body.String() != "data: continued\n\n" {
		t.Fatalf("desktop server did not preserve the original stream handler")
	}
}
