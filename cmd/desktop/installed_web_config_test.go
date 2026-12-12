package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalledLiteConfigSetsDesktopModeWithoutPackagedMarker(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.js")
	original := "window.__RUNTIME_CONFIG__ = { API_BASE: '/api/v1' };"
	if err := os.WriteFile(p, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if !serveInstalledLiteConfig(w, httptest.NewRequest(http.MethodGet, "/config.js", nil), p) {
		t.Fatal("installed desktop did not serve config")
	}
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "javascript") || w.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(w.Body.String(), original) || !strings.Contains(w.Body.String(), "LANRAG_LITE_PRODUCT: true") {
		t.Fatalf("bad config response: %v", w.Code)
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != original {
		t.Fatal("shipped config changed")
	}
}
func TestInstalledLiteConfigDoesNotHandleOtherPathsOrMethods(t *testing.T) {
	for _, c := range []struct{ method, path string }{{http.MethodPost, "/config.js"}, {http.MethodGet, "/extensions/models/list"}, {http.MethodGet, "/else/config.js"}} {
		if serveInstalledLiteConfig(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, nil), "") {
			t.Errorf("unexpected route: %s %s", c.method, c.path)
		}
	}
}
