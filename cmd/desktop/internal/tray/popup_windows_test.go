package tray

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// No taskbar registration or visible window. Exercise the real class, system
// button labels, draw routines and focus-loss path on the tray thread.
func TestHiddenMenuRendersAndDoesNotActivate(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var inst windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &inst); err != nil {
		t.Fatal(err)
	}
	s := &shell{class: windowClass{instance: uintptr(inst)}}
	p := &s.panel
	if !p.init(s) {
		t.Fatal("create hidden tool window")
	}
	defer p.destroy()
	theme := readPalette(testStyle)
	if !p.layout(theme, rect{-1920, 0, 0, 1080}, -40, 1040, 144, background) {
		t.Fatal("layout")
	}
	var label [64]uint16
	user32.NewProc("GetWindowTextW").Call(p.rows[2], uintptr(unsafe.Pointer(&label[0])), 64)
	if got := windows.UTF16ToString(label[:]); got != "✓ 在后台运行" {
		t.Fatalf("button text %q", got)
	}
	if v, _, _ := user32.NewProc("IsWindowVisible").Call(p.window); v != 0 {
		t.Fatal("visible test popup")
	}

	// Independent 32-bit DIB; never sample screen content.
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(0)
	defer gdi.NewProc("DeleteDC").Call(dc)
	info := [11]uint32{40, 420, 380, (32 << 16) | 1}
	var bits uintptr
	bitmap, _, _ := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dc == 0 || bitmap == 0 {
		t.Fatal("memory bitmap")
	}
	defer deleteObject.Call(bitmap)
	prev, _, _ := selectObject.Call(dc, bitmap)
	defer selectObject.Call(dc, prev)
	pixel := gdi.NewProc("GetPixel")
	check := func(x, y uintptr, want uint32) {
		if got, _, _ := pixel.Call(dc, x, y); uint32(got) != want {
			t.Fatalf("pixel %d/%d=%x want %x", x, y, got, want)
		}
	}
	for _, bg := range []uint32{0xffffff, 0x242424} {
		theme.Surface = bg
		p.drawPanel(dc)
		check(120, 20, bg)
		check(100, uintptr(dip(menuFirstDivider, 144)), theme.Divider)
		item := drawItem{child: p.rows[0], dc: dc, area: rect{0, 0, dip(menuWidth-2*menuInset, 144), dip(menuRowHeight, 144)}, state: 0x10}
		user32.NewProc("SendMessageW").Call(p.window, 0x2b, 1, uintptr(unsafe.Pointer(&item)))
		check(240, 18, theme.Hover)
		p.keyboard = true
		p.drawRow(2, &item)
		check(240, 0, theme.Brand)
		check(uintptr(dip(15, 144)), uintptr(dip(19, 144)), theme.Brand)
		p.drawRow(4, &item)
		check(uintptr(dip(17, 144)), uintptr(dip(11, 144)), theme.Danger)
		p.keyboard = false
	}
	p.visible = true
	p.proc(p.window, 0x111, 5, 0) // not a button activation
	if !p.visible || s.quitting {
		t.Fatal("invalid command was accepted")
	}
	p.proc(p.window, 6, 0, 0)
	if p.visible || s.quitting {
		t.Fatal("focus loss must dismiss without quitting")
	}
}

func TestMenuUsesExistingPolicy(t *testing.T) {
	opened, hidden, exited := 0, 0, 0
	s := &shell{}
	s.available = true
	s.file = t.TempDir() + "/mode"
	s.show = func() { opened++ }
	s.hide = func() { hidden++ }
	s.quit = func() { exited++ }
	s.confirm = func(bool) bool { return false }
	s.saveFailed = func() { t.Fatal("preference write") }
	s.menuAction(stay)
	if loadMode(s.file) != background || hidden != 0 {
		t.Fatal("settings must not hide the window")
	}
	s.menuAction(alwaysAsk)
	if loadMode(s.file) != ask {
		t.Fatal("ask")
	}
	s.menuAction(leave)
	if loadMode(s.file) != exit {
		t.Fatal("exit preference")
	}
	s.menuAction(quit)
	if exited != 0 {
		t.Fatal("quit without confirmation")
	}
	s.menuAction(open)
	if opened != 1 || hidden != 0 {
		t.Fatal("open")
	}
}
