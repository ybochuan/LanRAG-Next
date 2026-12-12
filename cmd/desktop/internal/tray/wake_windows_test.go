package tray

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWakeIsLocalScopedAndAutoResets(t *testing.T) {
	profile := t.TempDir()
	h, err := ownWake(profile)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := checkWake(profile, false); err != nil {
		t.Fatal(err)
	}
	if n, e := windows.WaitForSingleObject(h, 0); e != nil || n != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("probe must not activate window", n, e)
	}
	if err := checkWake(filepath.Join(profile, "other"), true); !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		t.Fatalf("woke another profile: %v", err)
	}
	if err := checkWake(strings.ToUpper(profile), true); err != nil {
		t.Fatal(err)
	}
	if n, e := windows.WaitForSingleObject(h, 400); e != nil || n != windows.WAIT_OBJECT_0 {
		t.Fatalf("wake: %d %v", n, e)
	}
	if n, e := windows.WaitForSingleObject(h, 0); e != nil || n != uint32(windows.WAIT_TIMEOUT) {
		t.Fatalf("event stuck: %d %v", n, e)
	}
	if second, e := ownWake(profile); e == nil || second != 0 {
		t.Fatalf("second owner accepted: %v %v", second, e)
	}
}

func TestWakeRejectsInvalidUserAndOnlyHandlesNormalSecondLaunch(t *testing.T) {
	a := wakeName("C:\\test", "S-1-5-21-99")
	b := wakeName("C:\\test", "S-1-5-21-100")
	if !strings.HasPrefix(a, "Local\\") || a == b || strings.Contains(a, "test") {
		t.Fatal("wake identity must be session local and opaque")
	}
	for _, tc := range []struct {
		e    error
		args []string
		want bool
	}{
		{windows.ERROR_SHARING_VIOLATION, nil, true},
		{windows.ERROR_ACCESS_DENIED, nil, false},
		{windows.ERROR_SHARING_VIOLATION, []string{"--unify-database"}, false},
		{windows.ERROR_SHARING_VIOLATION, []string{"--no-tray"}, false},
		{windows.ERROR_SHARING_VIOLATION, []string{"untrusted"}, false},
	} {
		if CanWake(tc.e, tc.args) != tc.want {
			t.Errorf("error=%v args=%v", tc.e, tc.args)
		}
	}
}
