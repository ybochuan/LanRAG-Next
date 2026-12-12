package main

import (
	"errors"
	"io"
	"net/http"
	"os"
)

const installedLiteModeJS = "\nwindow.__RUNTIME_CONFIG__ = { ...window.__RUNTIME_CONFIG__, LANRAG_LITE_PRODUCT: true };\n"

// Only the installed Wails handler calls this. The Core/LAN handler does not
// gain the desktop identity or access to the model-supervisor bridge.
func serveInstalledLiteConfig(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.Method != http.MethodGet || r.URL.Path != "/config.js" {
		return false
	}
	config, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		http.Error(w, "desktop runtime configuration unavailable", http.StatusInternalServerError)
		return true
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(config)
	_, _ = io.WriteString(w, installedLiteModeJS)
	return true
}
