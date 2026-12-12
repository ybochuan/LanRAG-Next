package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tencent/WeKnora/cmd/desktop/agentrag"
	"github.com/Tencent/WeKnora/cmd/desktop/internal/tray"
	"github.com/joho/godotenv"
	"golang.org/x/sys/windows"
)

// NSIS holds a delete-on-close fence outside the profile for the duration of
// install/uninstall. Unlike desktop.lock this also works for a fresh profile.
func maintenanceActive(local string) bool {
	_, err := os.Lstat(filepath.Join(local, "LanRAG-Lite-maintenance.lock"))
	return !os.IsNotExist(err)
}

func lockDesktopProfile(profile string, args []string) (windows.Handle, error) {
	path, err := windows.UTF16PtrFromString(filepath.Join(profile, "desktop.lock"))
	if err != nil {
		return 0, err
	}
	lock, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if tray.CanWake(err, args) && tray.Wake(profile) {
			return 0, errDesktopActivated
		}
		return 0, fmt.Errorf("LanRAG Lite profile is already open or cannot be locked: %w", err)
	}
	return lock, nil
}

// The installer ships resources beside the executable. Development runs retain
// the original repository working directory and configuration behavior.
func prepareInstalledDesktop(executable string) (*installedDesktop, error) {
	appDir := filepath.Dir(executable)
	resources := filepath.Join(appDir, "resources")
	local, localErr := os.UserCacheDir()
	if localErr == nil && maintenanceActive(local) && strings.EqualFold(filepath.Base(executable), "LanRAG Desktop.exe") {
		return nil, errors.New("LanRAG Lite installation is being updated")
	}
	if _, err := os.Stat(filepath.Join(resources, "REVISION")); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	for _, path := range []string{
		filepath.Join(appDir, "extension-host.exe"),
		filepath.Join(appDir, "model-supervisor.exe"),
		filepath.Join(resources, "llama-runtime", "llama-server.exe"),
		filepath.Join(resources, "config", "config.yaml"),
		filepath.Join(resources, "web", "index.html"),
		filepath.Join(resources, "migrations", "sqlite"),
	} {
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("installed Lite resources are incomplete: %w", err)
		}
	}
	if localErr != nil {
		return nil, localErr
	}
	profile := filepath.Join(local, "LanRAG Lite")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, err
	}
	lock, err := lockDesktopProfile(profile, os.Args[1:])
	if err != nil {
		if tray.CanWake(err, os.Args[1:]) {
			_, _ = windows.MessageBox(0, windows.StringToUTF16Ptr("LanRAG 正在启动、退出或已在其他会话运行。请稍后重试。"), windows.StringToUTF16Ptr("LanRAG Lite"), windows.MB_ICONINFORMATION)
		}
		return nil, err
	}
	// Close the race between the first check and the installer's lock probe.
	if maintenanceActive(local) {
		windows.CloseHandle(lock)
		return nil, errors.New("LanRAG Lite installation is being updated")
	}
	configFile := filepath.Join(profile, ".env.lite")
	hostBinary := filepath.Join(appDir, "extension-host.exe")
	if len(os.Args) == 2 && os.Args[1] == unifyDatabaseFlag {
		defer windows.CloseHandle(lock)
		if err := mergeInstalledDatabase(profile, hostBinary); err != nil {
			return nil, err
		}
		return nil, errDesktopStoragePrepared
	}
	var shell desktopTray
	// The WM_CLOSE automation fixture opts out before .env.lite is read.
	if os.Getenv("LANRAG_DISABLE_TRAY") != "1" {
		if controller, e := tray.New(profile); e == nil {
			shell = controller
		} else {
			fmt.Fprintln(os.Stderr, "LanRAG Lite: local wake unavailable; background mode disabled")
		}
	}
	closeProfile := func() {
		if shell != nil {
			shell.Close()
		}
		_ = windows.CloseHandle(lock)
	}
	dbPath, shared, err := installedDatabase(profile)
	if err != nil {
		closeProfile()
		return nil, err
	}
	if err := configureInstalledDesktop(profile, resources, configFile, dbPath); err != nil {
		closeProfile()
		return nil, err
	}
	host, err := agentrag.New(profile, hostBinary, shared)
	if err != nil {
		closeProfile()
		return nil, err
	}
	supervisor := agentrag.NewModelSupervisor(profile, filepath.Join(appDir, "model-supervisor.exe"))
	return &installedDesktop{profile: profile, webConfig: filepath.Join(resources, "web", "config.js"), host: host, supervisor: supervisor, tray: shell, close: func() {
		_ = os.Remove(filepath.Join(profile, "core.url"))
		closeProfile()
	}}, nil
}

func configureInstalledDesktop(profile, resources, configFile, dbPath string) error {
	if err := godotenv.Load(configFile); err != nil && !os.IsNotExist(err) {
		return errors.New("cannot read the LanRAG Lite profile .env.lite")
	}
	if err := os.Chdir(resources); err != nil {
		return err
	}
	settings := map[string]string{
		"AGENTRAG_BUILTIN_MCP":   "1",
		"DB_DRIVER":              "sqlite",
		"DB_PATH":                filepath.ToSlash(dbPath),
		"RETRIEVE_DRIVER":        "sqlite",
		"STREAM_MANAGER_TYPE":    "memory",
		"STORAGE_TYPE":           "local",
		"LOCAL_STORAGE_BASE_DIR": filepath.Join(profile, "files"),
		"WEKNORA_WEB_DIR":        filepath.Join(resources, "web"),
		"LOG_PATH":               filepath.Join(profile, "core.log"),
		"XDG_CONFIG_HOME":        filepath.Join(profile, "preferences"),
	}
	// The packaged model manager publishes Windows inference endpoints here.
	settings["SSRF_WHITELIST_EXTRA"] = strings.Trim(os.Getenv("SSRF_WHITELIST_EXTRA")+",127.0.0.1", ",")
	if _, configured := os.LookupEnv("DUCKDB_SKIP_EXTENSION_LOAD"); !configured {
		settings["DUCKDB_SKIP_EXTENSION_LOAD"] = "1"
	}
	for key, value := range settings {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}
