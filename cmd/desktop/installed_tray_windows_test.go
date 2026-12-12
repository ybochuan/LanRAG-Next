package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/cmd/desktop/internal/tray"
	"golang.org/x/sys/windows"
)

func TestLiteMaintenanceExcludesNormalLaunchAndMigration(t *testing.T) {
	local := t.TempDir()
	marker := filepath.Join(local, "LanRAG-Lite-maintenance.lock")
	// Use the same open disposition as NSIS. A static file is not a
	// substitute for a live, exclusive delete-on-close handle.
	fence, err := windows.CreateFile(windows.StringToUTF16Ptr(marker), windows.GENERIC_READ|windows.DELETE,
		0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if fence != 0 {
			windows.CloseHandle(fence)
		}
	})
	if !maintenanceActive(local) {
		t.Fatal("missing installer fence")
	}
	if maintenanceActive(filepath.Join(local, "unrelated")) {
		t.Fatal("checked wrong profile")
	}
	t.Setenv("LOCALAPPDATA", local)
	old := os.Args
	defer func() { os.Args = old }()
	exe := filepath.Join(local, "LanRAG Desktop.exe")
	for _, args := range [][]string{{exe}, {exe, unifyDatabaseFlag}} {
		os.Args = args
		if _, err := prepareInstalledDesktop(exe); err == nil {
			t.Fatalf("maintenance allowed %v", args)
		}
	}
	if err := windows.CloseHandle(fence); err != nil {
		t.Fatal(err)
	}
	fence = 0
	if maintenanceActive(local) {
		t.Fatal("fence outlived installer")
	}
}

func TestLiteSecondLaunchDoesNotBypassProfileLock(t *testing.T) {
	// No WebView, database, real profile or server. Use the real exclusive file
	// lock and Windows session-local event on a private temporary path.
	profile := t.TempDir()
	lock, err := lockDesktopProfile(profile, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(lock)
	tc, err := tray.New(profile)
	if err != nil {
		t.Fatal(err)
	}
	defer tc.Close()
	if _, err := lockDesktopProfile(profile, nil); !errors.Is(err, errDesktopActivated) {
		t.Fatalf("normal shortcut: %v", err)
	}
	if _, err := lockDesktopProfile(profile, []string{unifyDatabaseFlag}); err == nil || errors.Is(err, errDesktopActivated) {
		t.Fatalf("migration: %v", err)
	}
	if _, err := os.Stat(filepath.Join(profile, "weknora.db")); !os.IsNotExist(err) {
		t.Fatal("lock path opened storage")
	}
}
