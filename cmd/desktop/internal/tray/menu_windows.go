package tray

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	createMenu  = user32.NewProc("CreatePopupMenu")
	destroyMenu = user32.NewProc("DestroyMenu")
	appendMenu  = user32.NewProc("AppendMenuW")
	trackMenu   = user32.NewProc("TrackPopupMenu")
	foreground  = user32.NewProc("SetForegroundWindow")
	postMessage = user32.NewProc("PostMessageW")
)

const (
	open = 1 + iota
	alwaysAsk
	stay
	leave
	quit
)

// Reuse validated display text when falling back for contrast/placement. Keep
// command IDs and accelerator keys native; translated ampersands are literal.
func fallbackLabels(theme *palette) [5]string {
	labels := [5]string{"打开 LanRAG", "关闭窗口时询问", "关闭窗口后后台运行", "关闭窗口时确认退出", "退出 LanRAG…"}
	if theme != nil {
		labels = theme.Labels
		for i := 1; i <= 3; i++ {
			labels[i] = theme.Heading + ": " + labels[i]
		}
	}
	for i, key := range [...]string{"O", "A", "B", "C", "X"} {
		labels[i] = strings.ReplaceAll(labels[i], "&", "&&") + " (&" + key + ")"
	}
	return labels
}

func (s *shell) menu(cx, cy int16) {
	if s.awaiting {
		s.request(false)
		return
	}
	x, y := s.anchor(cx, cy)
	var theme *palette
	if s.theme != nil {
		theme = s.theme()
	}
	if theme != nil && s.panel.present(s, x, y, theme) {
		return
	}
	// Native fallback: cold startup, high contrast or a failed popup.
	h, _, _ := createMenu.Call()
	if h == 0 {
		s.open()
		return
	}
	s.inMenu = true
	defer func() { s.inMenu = false; destroyMenu.Call(h) }()
	add := func(id uintptr, label string, checked bool) {
		var flags uintptr
		if id == 0 {
			flags = 0x800
		} // MF_SEPARATOR
		if checked {
			flags |= 8
		} // MF_CHECKED
		appendMenu.Call(h, flags, id, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(label))))
	}
	labels := fallbackLabels(theme)
	add(open, labels[0], false)
	add(0, "", false)
	add(alwaysAsk, labels[1], s.mode == ask)
	add(stay, labels[2], s.mode == background)
	add(leave, labels[3], s.mode == exit)
	add(0, "", false)
	add(quit, labels[4], false)
	foreground.Call(s.window)
	// TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON: only the native menu's
	// return value can select an action, never a posted WM_COMMAND.
	command, _, _ := trackMenu.Call(h, 0x182, uintptr(x), uintptr(y), 0, s.window, 0)
	postMessage.Call(s.window, 0, 0, 0)
	s.menuAction(command)
}

func (s *shell) menuAction(command uintptr) {
	if !s.available || s.busy || s.awaiting || s.quitting {
		return
	}
	switch command {
	case open:
		s.open()
	case alwaysAsk:
		s.remember(ask)
	case stay:
		s.remember(background)
	case leave:
		s.remember(exit)
	case quit:
		s.request(true)
	default:
		s.notify(nimSetFocus)
	}
}

func (s *shell) dialog(text string, flags uint32) int32 {
	result, _ := windows.MessageBox(windows.HWND(s.window), windows.StringToUTF16Ptr(text),
		windows.StringToUTF16Ptr("LanRAG Lite"), flags|windows.MB_SETFOREGROUND)
	return result
}

func (s *shell) alert(text string) { s.dialog(text, windows.MB_ICONINFORMATION) }

func (s *shell) choice() mode {
	const text = "关闭窗口后是否继续在后台运行？\n\n是：收起窗口，问答和文档处理可继续，模型仍可能占用显存。\n否：转到“退出 LanRAG”确认。\n取消：保持原样。\n\n仅本次生效。右击托盘图标可调整关闭方式。"
	switch s.dialog(text, windows.MB_YESNOCANCEL|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON3) {
	case 6:
		return background
	case 7:
		return exit
	default:
		return ask
	}
}

func (s *shell) confirmExit(available bool) bool {
	text := "是否退出 LanRAG？\n\n本机服务和托管模型将停止，问答、下载或解析可能中断。选“否”继续运行。"
	if !available {
		text = "托盘暂时不可用，无法隐藏窗口。\n\n" + text
	}
	return s.dialog(text, windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == 6
}
