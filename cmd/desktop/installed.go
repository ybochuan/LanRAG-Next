package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Tencent/WeKnora/cmd/desktop/agentrag"
)

const unifyDatabaseFlag = "--unify-database"

var errDesktopStoragePrepared = errors.New("desktop database migration completed")
var errDesktopActivated = errors.New("activated existing desktop")

// Kept out of Wails bindings. Non-Windows and development builds have no tray.
type desktopTray interface {
	Start(show, hide, quit func(), send func(string, string))
	DialogReply(id, action string, remember bool)
	MenuTheme(raw string)
	Intercept(explicit bool) bool
	Close()
}

type installedDesktop struct {
	profile    string
	webConfig  string
	host       *agentrag.Host
	supervisor *agentrag.ModelSupervisor
	tray       desktopTray
	close      func()
}

func (d *installedDesktop) writeCoreAddress(address string) error {
	return os.WriteFile(filepath.Join(d.profile, "core.url"), []byte(address+"\n"), 0o600)
}
