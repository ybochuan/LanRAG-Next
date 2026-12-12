package tray

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsLiteABI(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("Windows Lite installer is x64")
	}
	if unsafe.Sizeof(windowClass{}) != 80 || unsafe.Sizeof(message{}) != 48 || unsafe.Sizeof(iconData{}) != 976 {
		t.Fatal("Win32 layout", unsafe.Sizeof(windowClass{}), unsafe.Sizeof(message{}), unsafe.Sizeof(iconData{}))
	}
}

func TestNotifyCallbacksRequireOurIconAndSupportedActions(t *testing.T) {
	calls := ""
	s := shell{policy: policy{available: true, show: func() { calls += "+" }}}
	s.proc(0, trayCallback, 0, 0x20000|0x400)
	s.proc(0, trayCallback, 0, 0x10000|0x203)
	s.proc(0, trayCallback, 0, 0x10000|0x400)
	s.proc(0, trayCallback, 0, 0x10000|0x401)
	s.policy.quitting = true
	s.proc(0, trayCallback, 0, 0x10000|0x400)
	if calls != "++" {
		t.Fatalf("only NIN_SELECT and NIN_KEYSELECT should reopen, got %q", calls)
	}
}

func TestWailsCloseQueuesOnceAndDoesNotStartDesktop(t *testing.T) {
	h, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &Controller{action: h}
	defer c.Close()
	if !c.Intercept(false) || !c.Intercept(false) {
		t.Fatal("native close was not intercepted")
	}
	if n, e := windows.WaitForSingleObject(h, 300); e != nil || n != windows.WAIT_OBJECT_0 {
		t.Fatal(n, e)
	}
	if c.pending.Load() != requestClose {
		t.Fatal("wrong close disposition")
	}
	if !c.Intercept(true) {
		t.Fatal("duplicate request fell through to quit")
	}
	if n, e := windows.WaitForSingleObject(h, 0); e != nil || n != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal(n, e)
	}
	c.pending.Store(0)
	if !c.Intercept(true) || c.pending.Load() != requestExit {
		t.Fatal("menu quit was not distinguishable")
	}
	c.approved.Store(true)
	if c.Intercept(false) {
		t.Fatal("approved quit would be intercepted again")
	}
	c.Close()
}

// Exercise the actual Win32 wait loop, without a window, tray or application.
func TestCloseWakeQuitSequence(t *testing.T) {
	event := func() windows.Handle {
		h, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	c := &Controller{action: event(), wake: event(), done: make(chan struct{})}
	defer c.Close()
	results := make(chan string, 6)
	s := &shell{policy: policy{mode: background, available: true,
		hide: func() { results <- "hide" }, show: func() { results <- "show" },
		confirm: func(bool) bool { return true }, quit: func() { results <- "quit" }}}
	go func() {
		defer close(c.done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		c.loop(s)
	}()
	wait := func(want string) {
		t.Helper()
		select {
		case got := <-results:
			if want != got {
				t.Fatalf("got %s want %s", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timeout: %s", want)
		}
	}
	c.Intercept(false)
	wait("hide")
	if err := windows.SetEvent(c.wake); err != nil {
		t.Fatal(err)
	}
	wait("show")
	c.Intercept(true)
	wait("quit")
}
