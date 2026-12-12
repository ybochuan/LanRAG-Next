package tray

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Wails v2 owns one main window. The tray must not unhide or move it just to
// show a menu. This is a native, app-painted tool window on the existing
// notification thread, with standard button children for keyboard and UIA.
var (
	getCursor     = user32.NewProc("GetCursorPos")
	getIconRect   = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconGetRect")
	monitorAt     = user32.NewProc("MonitorFromPoint")
	monitorInfo   = user32.NewProc("GetMonitorInfoW")
	windowDPI     = user32.NewProc("GetDpiForWindow")
	systemParams  = user32.NewProc("SystemParametersInfoW")
	loadCursor    = user32.NewProc("LoadCursorW")
	moveWindow    = user32.NewProc("SetWindowPos")
	setRegion     = user32.NewProc("SetWindowRgn")
	showWindow    = user32.NewProc("ShowWindow")
	getForeground = user32.NewProc("GetForegroundWindow")
	setFocus      = user32.NewProc("SetFocus")
	keyState      = user32.NewProc("GetKeyState")
	setOpacity    = user32.NewProc("SetLayeredWindowAttributes")
)

type popup struct {
	class    windowClass
	window   uintptr
	rows     [5]uintptr
	palette  *palette
	dpi      int32
	selected int
	font     uintptr
	visible  bool
	keyboard bool
	started  time.Time
	owner    *shell
}

// Version 4 reports signed screen coordinates. Keyboard invocation may not
// have a pointer location. Prefer the icon's monitor to the keyboard cursor.
func (s *shell) anchor(x, y int16) (int32, int32) {
	if x != -1 || y != -1 {
		return int32(x), int32(y)
	}
	id := struct {
		size   uint32
		window uintptr
		icon   uint32
		guid   windows.GUID
	}{window: s.window, icon: iconID}
	id.size = uint32(unsafe.Sizeof(id))
	var r rect
	if getIconRect.Find() == nil {
		if hr, _, _ := getIconRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&r))); hr == 0 {
			return (r.left + r.right) / 2, r.top
		}
	}
	var pt [2]int32
	getCursor.Call(uintptr(unsafe.Pointer(&pt)))
	return pt[0], pt[1]
}

func (p *popup) init(s *shell) bool {
	if p.window != 0 {
		return true
	}
	p.owner = s
	if p.class.proc == 0 {
		cursor, _, _ := loadCursor.Call(0, 32512)
		p.class = windowClass{size: uint32(unsafe.Sizeof(windowClass{})), instance: s.class.instance,
			style: 0x20000, // CS_DROPSHADOW, follows the system preference
			name:  windows.StringToUTF16Ptr("LanRAG.Lite.TrayMenu"), cursor: cursor, proc: windows.NewCallback(p.proc)}
	}
	atom, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&p.class)))
	if atom == 0 {
		return false
	}
	// WS_EX_LAYERED | TOOLWINDOW | TOPMOST, WS_POPUP | CLIPCHILDREN.
	p.window, _, _ = createWindow.Call(0x80088, atom, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("LanRAG Lite"))), 0x82000000, 0, 0, 1, 1, s.window, 0, p.class.instance, 0)
	if p.window == 0 {
		p.destroy()
		return false
	}
	return true
}

func (p *popup) destroy() {
	if p.class.proc == 0 {
		return
	}
	p.hide()
	if p.window != 0 {
		destroyWindow.Call(p.window)
		p.window = 0
	}
	if p.font != 0 {
		deleteObject.Call(p.font)
		p.font = 0
	}
	unregisterClass.Call(uintptr(unsafe.Pointer(p.class.name)), p.class.instance)
}

func (p *popup) hide() {
	if p.visible {
		p.visible = false
		killTimer.Call(p.window, timerID)
		showWindow.Call(p.window, 0)
	}
}

func (p *popup) present(s *shell, x, y int32, theme *palette) bool {
	p.hide()
	if theme == nil || windowDPI.Find() != nil {
		return false
	}
	var contrast struct {
		size, flags uint32
		scheme      uintptr
	}
	contrast.size = uint32(unsafe.Sizeof(contrast))
	ok, _, _ := systemParams.Call(0x42, uintptr(contrast.size), uintptr(unsafe.Pointer(&contrast)), 0) // SPI_GETHIGHCONTRAST
	if ok == 0 || contrast.flags&1 != 0 {
		return false
	}
	pt := uint64(uint32(x)) | uint64(uint32(y))<<32
	h, _, _ := monitorAt.Call(uintptr(pt), 2) // amd64, MONITOR_DEFAULTTONEAREST
	var mi struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}
	mi.size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := monitorInfo.Call(h, uintptr(unsafe.Pointer(&mi))); ok == 0 || !p.init(s) {
		return false
	}
	// Resolve physical scaling on the destination screen before measuring.
	moveWindow.Call(p.window, 0, uintptr(x), uintptr(y), 1, 1, 0x14) // no activate, no Z-order change
	dpi, _, _ := windowDPI.Call(p.window)
	if dpi == 0 || !p.layout(theme, mi.work, x, y, int32(dpi), s.mode) {
		return false
	}
	var animate uint32
	systemParams.Call(0x1042, 0, uintptr(unsafe.Pointer(&animate)), 0) // SPI_GETCLIENTAREAANIMATION
	fade := animate != 0 && theme.Motion > 0
	alpha := uintptr(255)
	if fade {
		alpha = 48
	}
	if ok, _, _ := setOpacity.Call(p.window, 0, alpha, 2); ok == 0 {
		return false
	}
	p.keyboard = false
	p.visible = true
	showWindow.Call(p.window, 5)
	foreground.Call(p.window)
	if fg, _, _ := getForeground.Call(); fg != p.window || !p.visible {
		p.hide()
		return false
	}
	setFocus.Call(p.rows[0])
	if fade {
		p.started = time.Now()
		if timer, _, _ := setTimer.Call(p.window, timerID, 15, 0); timer == 0 {
			setOpacity.Call(p.window, 0, 255, 2)
		}
	}
	return true
}

func (p *popup) layout(theme *palette, work rect, x, y, dpi int32, m mode) bool {
	r, ok := menuBounds(work, x, y, dpi)
	if !ok {
		return false
	}
	p.palette, p.dpi, p.selected = theme, dpi, currentRow(m)
	px := func(n int32) uintptr { return uintptr(dip(n, dpi)) }
	w, h := uintptr(r.right-r.left), uintptr(r.bottom-r.top)
	if moved, _, _ := moveWindow.Call(p.window, 0, uintptr(r.left), uintptr(r.top), w, h, 0x14); moved == 0 {
		return false
	}
	radius := px(theme.Radius * 2)
	region, _, _ := roundRegion.Call(0, 0, w+1, h+1, radius, radius)
	if region == 0 {
		return false
	}
	if ok, _, _ := setRegion.Call(p.window, region, 0); ok == 0 {
		deleteObject.Call(region)
		return false
	}
	if p.font != 0 {
		deleteObject.Call(p.font)
	}
	p.font, _, _ = createFont.Call(uintptr(-dip(theme.Font, dpi)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(theme.typeface()))))
	if p.font == 0 {
		return false
	}
	cls := windows.StringToUTF16Ptr("BUTTON")
	for i, top := range menuRowTops() {
		if p.rows[i] != 0 {
			destroyWindow.Call(p.rows[i])
		}
		label := theme.Labels[i]
		if p.selected == i {
			label = "✓ " + label
		}
		// WS_VISIBLE | WS_CHILD | WS_TABSTOP | BS_OWNERDRAW.
		p.rows[i], _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(label))),
			0x5001000b, px(menuInset), px(top), w-2*px(menuInset), px(top+menuRowHeight)-px(top), p.window, uintptr(i+1), p.class.instance, 0)
		if p.rows[i] == 0 {
			return false
		}
	}
	return true
}

func (p *popup) selectRow(i int) {
	if !p.visible {
		return
	}
	p.hide()
	p.owner.menuAction(uintptr(i + 1))
}

// Only handle keys and pointer movement delivered to our own buttons.
func (p *popup) input(m message) bool {
	if !p.visible || (m.id != 0x100 && m.id != 0x200) {
		return false
	}
	for i, hwnd := range p.rows {
		if m.window != hwnd {
			continue
		}
		if m.id == 0x200 {
			if p.keyboard {
				p.keyboard = false
				invalidate.Call(hwnd, 0, 0)
			}
			setFocus.Call(hwnd)
			return false
		}
		switch m.w {
		case 27:
			p.hide()
			p.owner.notify(nimSetFocus)
		case 13, 32:
			p.selectRow(i)
		default:
			shift, _, _ := keyState.Call(16)
			pos := nextRow(i, m.w, shift&0x8000 != 0)
			if pos < 0 {
				return false
			}
			p.keyboard = true
			setFocus.Call(p.rows[pos])
			invalidate.Call(p.rows[pos], 0, 0)
		}
		return true
	}
	return false
}

func (p *popup) proc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 6: // WM_ACTIVATE, including click outside
		if uint16(w) == 0 {
			p.hide()
		}
	case 0x10, 0x1f, 0x7e, 0x2e0: // close, cancel, display/DPI changed
		p.hide()
		return 0
	case 0x113: // WM_TIMER; no idle timer
		if w == timerID && p.visible && p.palette.Motion > 0 {
			age := time.Since(p.started).Milliseconds()
			duration := int64(p.palette.Motion)
			if age >= duration {
				killTimer.Call(p.window, timerID)
				age = duration
			}
			setOpacity.Call(p.window, 0, uintptr(255-207*(duration-age)*(duration-age)/(duration*duration)), 2)
		}
		return 0
	case 0x111: // Only BN_CLICKED on the corresponding real button.
		if p.visible && w >= 1 && w <= 5 && l == p.rows[w-1] {
			p.selectRow(int(w) - 1)
		}
		return 0
	case 0x14:
		return 1 // WM_ERASEBKGND
	case 0x0f: // WM_PAINT
		p.paint(hwnd)
		return 0
	case 0x2b: // WM_DRAWITEM
		// DRAWITEMSTRUCT is owned by USER32 for the duration of this callback.
		item := *(**drawItem)(unsafe.Pointer(&l))
		if w >= 1 && w <= 5 && item != nil && item.child == p.rows[w-1] && p.palette != nil {
			p.drawRow(int(w)-1, item)
			return 1
		}
	}
	result, _, _ := defaultProc.Call(hwnd, uintptr(msg), w, l)
	return result
}
