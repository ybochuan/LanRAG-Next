package tray

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	registerClass    = user32.NewProc("RegisterClassExW")
	unregisterClass  = user32.NewProc("UnregisterClassW")
	createWindow     = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	defaultProc      = user32.NewProc("DefWindowProcW")
	registerMessage  = user32.NewProc("RegisterWindowMessageW")
	waitMessages     = user32.NewProc("MsgWaitForMultipleObjectsEx")
	peekMessage      = user32.NewProc("PeekMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	metrics          = user32.NewProc("GetSystemMetrics")
	loadImage        = user32.NewProc("LoadImageW")
	setTimer         = user32.NewProc("SetTimer")
	killTimer        = user32.NewProc("KillTimer")
	notifyIcon       = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
)

const (
	iconID        = 1
	timerID       = 1
	trayCallback  = 0x8000 + 1 // WM_APP+1
	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetFocus   = 3
	nimSetVersion = 4
)

type windowClass struct { // WNDCLASSEXW
	size, style                        uint32
	proc                               uintptr
	extraClass, extraWindow            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type message struct { // MSG
	window  uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

type iconData struct { // NOTIFYICONDATAW
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	version             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloonIcon         uintptr
}

type shell struct {
	policy
	panel          popup
	theme          func() *palette
	class          windowClass
	window, icon   uintptr
	taskbarCreated uint32
	retry          retry
	inMenu         bool
}

func (s *shell) create() bool {
	var instance windows.Handle
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		return false
	}
	s.class = windowClass{
		size: uint32(unsafe.Sizeof(windowClass{})), instance: uintptr(instance),
		name: windows.StringToUTF16Ptr("LanRAG.Lite.Notification"), proc: windows.NewCallback(s.proc),
	}
	msg, _, _ := registerMessage.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	if msg == 0 {
		return false
	}
	s.taskbarCreated = uint32(msg)
	atom, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&s.class)))
	if atom == 0 {
		return false
	}
	// A hidden top-level tool window (not HWND_MESSAGE) receives Explorer's
	// broadcast, with no second taskbar button or Alt+Tab entry.
	s.window, _, _ = createWindow.Call(0x80, atom, 0, 0x80000000, 0, 0, 0, 0, 0, 0, s.class.instance, 0)
	if s.window == 0 {
		s.destroy()
		return false
	}
	return true
}

func (s *shell) destroy() {
	s.panel.destroy()
	if s.window != 0 {
		killTimer.Call(s.window, timerID)
		s.notify(nimDelete)
		destroyWindow.Call(s.window)
		s.window = 0
	}
	unregisterClass.Call(uintptr(unsafe.Pointer(s.class.name)), s.class.instance)
}

func (s *shell) notify(action uintptr) bool {
	n := iconData{size: uint32(unsafe.Sizeof(iconData{})), window: s.window, id: iconID, version: 4}
	if action == nimAdd || action == nimModify {
		// NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_SHOWTIP (version 4).
		n.flags, n.callback, n.icon = 0x87, trayCallback, s.icon
		copy(n.tip[:], windows.StringToUTF16("LanRAG Lite · 打开原窗口"))
	}
	ok, _, _ := notifyIcon.Call(action, uintptr(unsafe.Pointer(&n)))
	return ok != 0
}

func (s *shell) register() {
	killTimer.Call(s.window, timerID)
	if s.quitting {
		return
	}
	cx, _, _ := metrics.Call(49) // SM_CXSMICON
	cy, _, _ := metrics.Call(50) // SM_CYSMICON
	// The Windows Lite build embeds group 3. LR_SHARED owns the selected frame.
	s.icon, _, _ = loadImage.Call(s.class.instance, 3, 1, cx, cy, 0x8000)
	if s.icon != 0 && (s.notify(nimAdd) || s.notify(nimModify)) {
		if s.notify(nimSetVersion) {
			s.retry.reset()
			s.availability(true)
			return
		}
		s.notify(nimDelete)
	}
	s.availability(false)
	if delay := s.retry.next(); delay != 0 {
		setTimer.Call(s.window, timerID, uintptr(delay), 0)
	}
}

func (s *shell) proc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	if msg == s.taskbarCreated && msg != 0 && s.window != 0 && !s.quitting {
		s.panel.hide()
		s.retry.reset()
		s.register()
		return 0
	}
	switch msg {
	case trayCallback:
		if uint16(l>>16) != iconID || !s.available || s.busy || s.quitting || s.inMenu {
			return 0
		}
		switch uint16(l) {
		case 0x400, 0x401: // NIN_SELECT, NIN_KEYSELECT
			s.panel.hide()
			s.open()
		case 0x7b: // WM_CONTEXTMENU, coordinates from NOTIFYICON_VERSION_4
			s.menu(int16(w), int16(w>>16))
		}
		return 0
	case 0x113: // WM_TIMER
		if w == timerID && s.window != 0 && !s.available {
			s.register()
		}
		return 0
	case 0x10: // WM_CLOSE is not an IPC quit command.
		return 0
	case 0x11: // WM_QUERYENDSESSION
		return 1
	case 0x16: // WM_ENDSESSION: never prompt during actual Windows shutdown.
		if shuttingDown, _, _ := metrics.Call(0x2000); w != 0 && shuttingDown != 0 {
			s.finish()
		}
		return 0
	}
	result, _, _ := defaultProc.Call(hwnd, uintptr(msg), w, l)
	return result
}
