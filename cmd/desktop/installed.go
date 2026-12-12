package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Tencent/WeKnora/cmd/desktop/agentrag"
)

const unifyDatabaseFlag = "--unify-database"

var errDesktopStoragePrepared = errors.New("desktop database migration completed")

type installedDesktop struct {
	profile    string
	webConfig  string
	host       *agentrag.Host
	supervisor *agentrag.ModelSupervisor
	close      func()
}

func (d *installedDesktop) writeCoreAddress(address string) error {
	return os.WriteFile(filepath.Join(d.profile, "core.url"), []byte(address+"\n"), 0o600)
}
