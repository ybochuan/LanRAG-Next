package tray

import (
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	requestClose = 1
	requestExit  = 2
)

// Controller owns no server or worker. The only public kernel object is the
// wake event; close requests are process-local and never Windows commands.
type Controller struct {
	file         string
	dialog       closeDialog
	theme        atomic.Pointer[palette]
	action, wake windows.Handle
	mu           sync.Mutex
	done         chan struct{}
	closed       bool
	pending      atomic.Uint32
	approved     atomic.Bool
	stopping     atomic.Bool
}

// New is called only by the holder of desktop.lock, before opening SQLite.
func New(profile string) (*Controller, error) {
	wake, err := ownWake(profile)
	if err != nil {
		return nil, err
	}
	// Creating an object need not imply a second process can open it
	// (notably under restricted access tokens). Never hide in that case.
	if err := checkWake(profile, false); err != nil {
		windows.CloseHandle(wake)
		return nil, err
	}
	action, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		windows.CloseHandle(wake)
		return nil, err
	}
	return &Controller{wake: wake, action: action, file: filepath.Join(profile, "preferences", "tray-close-mode")}, nil
}

func (c *Controller) Start(show, hide, quit func(), send func(string, string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.done != nil {
		return
	}
	c.done = make(chan struct{})
	c.dialog.bind(send, func() { _ = windows.SetEvent(c.action) })
	go func() {
		defer close(c.done)
		defer func() {
			// New launches during shutdown must not signal a dead window.
			_ = windows.CloseHandle(c.wake)
			c.wake = 0
		}()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		s := &shell{theme: c.theme.Load}
		s.policy = policy{
			file: c.file, mode: loadMode(c.file), show: show, dialog: &c.dialog,
			hide: func() {
				// Explorer may have restarted before TaskbarCreated arrived.
				if !s.notify(nimModify) {
					s.availability(false)
					s.register()
					s.alert("托盘暂时不可用，已保留窗口。")
					return
				}
				hide()
			},
			quit:   func() { c.approved.Store(true); quit() },
			choose: s.choice, confirm: s.confirmExit,
			saveFailed: func() { s.alert("未能保存设置。这次选择仅对本次操作生效。") },
		}
		// Even without a working taskbar, wake and explicit exit still work.
		if s.create() {
			defer s.destroy()
			s.register()
		}
		c.loop(s)
		if !c.stopping.Load() && !s.quitting {
			// If the message queue fails, never strand a hidden WebView.
			s.availability(false)
			c.approved.Store(true)
		}
	}()
}

// Intercept runs on the Wails callback path. Never wait for a window or
// prompt here: hide/show have to dispatch back to that same UI thread.
func (c *Controller) Intercept(explicit bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.approved.Load() {
		return false
	}
	request := uint32(requestClose)
	if explicit {
		request = requestExit
	}
	if c.pending.CompareAndSwap(0, request) {
		if windows.SetEvent(c.action) != nil {
			c.pending.Store(0)
			return false
		}
	}
	return true
}

// DialogReply only accepts a decision for the current process-local request.
func (c *Controller) DialogReply(id, action string, remember bool) {
	c.dialog.reply(id, action, remember)
}

func (c *Controller) MenuTheme(raw string) { c.theme.Store(readPalette(raw)) }

func (c *Controller) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	done := c.done
	c.mu.Unlock()
	if done != nil {
		c.stopping.Store(true)
		_ = windows.SetEvent(c.action)
		<-done
	}
	c.dialog.stop()
	_ = windows.CloseHandle(c.action)
	if c.wake != 0 {
		_ = windows.CloseHandle(c.wake)
	}
}

// A single message pump handles wake, local close and Explorer notifications.
// No ticker, IPC listener or network request is needed while idle.
func (c *Controller) loop(s *shell) {
	handles := [2]windows.Handle{c.action, c.wake}
	for !c.stopping.Load() && !s.quitting {
		result, _, _ := waitMessages.Call(2, uintptr(unsafe.Pointer(&handles[0])), windows.INFINITE, 0x04ff, 4) // QS_ALLINPUT, MWMO_INPUTAVAILABLE
		switch result {
		case 0:
			if c.stopping.Load() {
				return
			}
			if n := c.pending.Load(); n != 0 {
				s.panel.hide()
				s.request(n == requestExit)
				c.pending.Store(0)
			}
			s.drain()
		case 1:
			s.panel.hide()
			s.open()
		case 2:
			var msg message
			for !c.stopping.Load() && !s.quitting {
				found, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) // PM_REMOVE
				if found == 0 {
					break
				}
				if msg.id == 0x12 { // WM_QUIT
					return
				}
				if s.panel.input(msg) {
					continue
				}
				translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
				dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
			}
		default:
			return
		}
	}
}
