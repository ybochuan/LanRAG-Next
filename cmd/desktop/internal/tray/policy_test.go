package tray

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativeFallbackHidesOnceAndRestoresTheOriginalWindow(t *testing.T) {
	var calls string
	path := filepath.Join(t.TempDir(), "preferences", "close")
	p := policy{file: path, available: true, show: func() { calls += "S" }, hide: func() { calls += "H" }, quit: func() { calls += "Q" },
		choose: func() mode { calls += "?"; return background }, confirm: func(bool) bool { calls += "!"; return false }}
	p.request(false)
	p.open()
	p.request(false)
	if calls != "?HS?H" || loadMode(path) != ask {
		t.Fatalf("calls=%s, remembered=%q", calls, loadMode(path))
	}
	p.request(true)
	if calls != "?HS?H!" {
		t.Fatal("a canceled explicit quit must not close the app", calls)
	}
	p.confirm = func(bool) bool { return true }
	p.request(true)
	p.open()
	p.request(true)
	p.availability(false)
	if calls != "?HS?H!Q" {
		t.Fatalf("exit was reversed or requested twice: %s", calls)
	}
}

func TestRegistrationFailureCannotHideWindowEvenWhenAlreadyRemembered(t *testing.T) {
	var calls string
	p := policy{file: filepath.Join(t.TempDir(), "pref"), mode: background, available: false,
		show: func() { calls += "S" }, hide: func() { calls += "H" }, quit: func() { calls += "Q" },
		choose: func() mode { t.Fatal("no background choice without icon"); return ask },
		confirm: func(available bool) bool {
			if available {
				t.Fatal("registration unavailable")
			}
			calls += "!"
			return false
		}}
	p.request(false)
	if calls != "!" {
		t.Fatalf("unexpected %q", calls)
	}
	p.availability(true)
	p.request(false)
	p.availability(false)
	p.availability(false)
	if calls != "!HS" {
		t.Fatalf("loss of tray must reopen hidden window once, got %s", calls)
	}
}

func TestCancelAndLostIconWhileAskingNeverHideOrPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences", "close")
	p := policy{file: path, available: true, choose: func() mode { return ask }}
	p.request(false)
	p.choose = func() mode { p.availability(false); return background }
	p.request(false)
	if p.mode != ask {
		t.Fatalf("invalid persistence %q", p.mode)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cancel persisted: %v", err)
	}
}

func TestChoiceToQuitExitsNowAndConfirmsLater(t *testing.T) {
	n := 0
	f := filepath.Join(t.TempDir(), "preferences", "close")
	p := policy{file: f, available: true, quit: func() { n++ }}
	p.apply(exit, true)
	if n != 1 || loadMode(f) != exit {
		t.Fatal(n, loadMode(f))
	}
	restored := policy{file: f, available: true, mode: loadMode(f), confirm: func(bool) bool { return false }, quit: func() { n++ }}
	restored.request(false)
	if n != 1 {
		t.Fatal("saved exit preference must still protect active work")
	}
	restored.remember(ask)
	if loadMode(f) != ask {
		t.Fatal("unable to reset preference")
	}
}

func TestBrokenPreferenceAndPersistenceFailureDoNotImplyExit(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("unknown"), 0600); err != nil {
		t.Fatal(err)
	}
	if loadMode(f) != ask {
		t.Fatal("unexpected value became exit")
	}
	p := policy{file: filepath.Join(f, "no-dir"), saveFailed: func() {}}
	p.remember(exit)
	if p.mode != ask {
		t.Fatal("failure changed the remembered preference")
	}
}

func TestRetryIsBoundedAndResetsAfterRecovery(t *testing.T) {
	var r retry
	for i, v := range []uint32{1000, 2000, 4000, 8000, 0, 0} {
		if got := r.next(); got != v {
			t.Fatalf("retry %d = %d", i, got)
		}
	}
	r.reset()
	if r.next() != 1000 {
		t.Fatal("new Explorer must get a new budget")
	}
}
