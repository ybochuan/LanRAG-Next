package main

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Tencent/WeKnora/internal/logger"
)

// App holds Wails-bound state for the desktop shell.
type App struct {
	ctx                context.Context
	setupToken         string
	backendURL         string
	apiLanBaseURL      string
	listenPublic       bool
	shutdownCh         chan struct{}
	shutdownDone       chan struct{}
	pickingDir         atomic.Bool
	installed          *installedDesktop
	forgetTrayListener func()

	downloadMu        sync.Mutex
	downloadSessions  map[string]*businessDownloadSession
	downloadRecordsMu sync.Mutex
	pickingDownload   atomic.Bool
}

// NewApp creates a new App application struct.
func NewApp() *App {
	return &App{
		shutdownCh:       make(chan struct{}, 1),
		shutdownDone:     make(chan struct{}),
		downloadSessions: make(map[string]*businessDownloadSession),
	}
}

// startup is called when the application starts.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.installed != nil {
		a.installed.supervisor.Start()
		a.installed.host.Start(a.backendURL, a.setupToken, func(event string) { logger.Infof(ctx, "%s", event) })
		if shell := a.installed.tray; shell != nil {
			// The existing Wails event channel keeps this out of the HTTP API
			// and the public JS binding surface. The tray validates every reply.
			forgetReply := wailsruntime.EventsOn(ctx, "lanrag:close:reply", func(args ...interface{}) {
				if len(args) != 3 {
					return
				}
				id, okID := args[0].(string)
				action, okAction := args[1].(string)
				remember, okRemember := args[2].(bool)
				if okID && okAction && okRemember {
					shell.DialogReply(id, action, remember)
				}
			})
			forgetTheme := wailsruntime.EventsOn(ctx, "lanrag:tray:theme", func(args ...interface{}) {
				if len(args) == 1 {
					if raw, ok := args[0].(string); ok {
						shell.MenuTheme(raw)
					}
				}
			})
			a.forgetTrayListener = func() { forgetReply(); forgetTheme() }
			shell.Start(
				func() { wailsruntime.WindowShow(ctx) },
				func() { wailsruntime.WindowHide(ctx) },
				func() { wailsruntime.Quit(ctx) },
				func(id, kind string) { wailsruntime.EventsEmit(ctx, "lanrag:close:request", id, kind) },
			)
		}
	}
}

func (a *App) interceptClose(explicit bool) bool {
	return a.installed != nil && a.installed.tray != nil && a.installed.tray.Intercept(explicit)
}

func (a *App) shutdown(ctx context.Context) {
	if a.forgetTrayListener != nil {
		a.forgetTrayListener()
	}
	if a.installed != nil {
		a.installed.supervisor.Stop()
		a.installed.host.Stop()
	}
	select {
	case a.shutdownCh <- struct{}{}:
	default:
	}
	<-a.shutdownDone
}

// GetAPIBaseURL returns the local HTTP base URL for REST API calls (e.g. http://127.0.0.1:PORT/api/v1).
// The desktop shell proxies the webview to this address; window.location.origin is not the API host.
func (a *App) GetAPIBaseURL() string {
	if a.backendURL == "" {
		return ""
	}
	return strings.TrimRight(a.backendURL, "/") + "/api/v1"
}

// GetDesktopHTTPPortSetting returns the saved local API port (0 = random port each launch).
func (a *App) GetDesktopHTTPPortSetting() int {
	return LoadDesktopPrefsHTTPPort()
}

// SetDesktopHTTPPortSetting saves the preferred local API port to application support. Restart the app for it to take effect unless it matches the current listener.
func (a *App) SetDesktopHTTPPortSetting(port int) error {
	return SaveDesktopHTTPPortPreference(port)
}

// GetDesktopHTTPBindPublicSetting returns whether API listens on all interfaces (0.0.0.0).
func (a *App) GetDesktopHTTPBindPublicSetting() bool {
	return LoadDesktopHTTPBindPublic()
}

// SetDesktopHTTPBindPublicSetting saves LAN/public listen preference. Restart the app for it to take effect.
func (a *App) SetDesktopHTTPBindPublicSetting(v bool) error {
	return SaveDesktopHTTPBindPublicPreference(v)
}

// GetAPILanBaseURL returns a suggested base URL for other devices on the LAN (…/api/v1), or empty if not in bind-public mode or IP detection failed.
func (a *App) GetAPILanBaseURL() string {
	return a.apiLanBaseURL
}

// GetDesktopListenPublicActive is true when this session’s API server is listening on all interfaces (runtime), not the saved preference.
func (a *App) GetDesktopListenPublicActive() bool {
	return a.listenPublic
}

// CheckForUpdates manually triggers the update check from the frontend.
func (a *App) CheckForUpdates() {
	if a.ctx != nil {
		if a.installed != nil {
			_, _ = wailsruntime.MessageDialog(a.ctx, wailsruntime.MessageDialogOptions{
				Type: wailsruntime.InfoDialog, Title: "LanRAG Lite", Message: "Update using the LanRAG Lite installer for your release.",
			})
			return
		}
		checkUpdate(a.ctx, desktopAboutVersion(), true, false)
	}
}

// AutoCheckForUpdates silently checks for updates and downloads them.
func (a *App) AutoCheckForUpdates() {
	if a.ctx != nil && a.installed == nil {
		checkUpdate(a.ctx, desktopAboutVersion(), false, true)
	}
}

// GetAutoSetupToken exposes the per-process capability only through the native bridge.
func (a *App) GetAutoSetupToken() string { return a.setupToken }

// GetApprovalMode returns the machine-local sandbox approval mode.
func (a *App) GetApprovalMode() string {
	return LoadApprovalMode()
}

// SetApprovalMode persists the approval mode. Unshipped modes ("ask", "full")
// are rejected; currently only "auto" can be stored.
func (a *App) SetApprovalMode(mode string) error {
	return SaveApprovalMode(mode)
}

// GetProjectDirs returns the user-approved project directories.
func (a *App) GetProjectDirs() []string {
	return LoadProjectDirs()
}

// RemoveProjectDir drops one approved directory. The only way to add a
// directory is PickProjectDir; typed replacement of the whole list is not
// an authorization path.
func (a *App) RemoveProjectDir(dir string) error {
	return removeApprovedProjectDir(dir)
}

// PickModelFile opens the Windows file picker for the packaged model manager.
func (a *App) PickModelFile() (string, error) {
	if a.installed == nil || a.ctx == nil {
		return "", fmt.Errorf("model picker requires the installed desktop")
	}
	if !a.pickingDir.CompareAndSwap(false, true) {
		return "", fmt.Errorf("a file picker is already open")
	}
	defer a.pickingDir.Store(false)
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:   "选择 GGUF 模型文件",
		Filters: []wailsruntime.FileFilter{{DisplayName: "GGUF 模型", Pattern: "*.gguf"}},
	})
}

// PickProjectDir opens the system directory picker and appends the result to
// the approved list. Users must pick a folder this way; typed paths are not
// an authorization path.
func (a *App) PickProjectDir() (string, error) {
	if !a.pickingDir.CompareAndSwap(false, true) {
		return "", fmt.Errorf("a folder picker is already open")
	}
	defer a.pickingDir.Store(false)

	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:                "Select Project Directory",
		CanCreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	return appendApprovedProjectDir(dir)
}
