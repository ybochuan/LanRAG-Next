package tray

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	createPen      = gdi.NewProc("CreatePen")
	moveTo         = gdi.NewProc("MoveToEx")
	lineTo         = gdi.NewProc("LineTo")
	arc            = gdi.NewProc("Arc")
	invalidate     = user32.NewProc("InvalidateRect")
	gdi            = windows.NewLazySystemDLL("gdi32.dll")
	createFont     = gdi.NewProc("CreateFontW")
	roundRegion    = gdi.NewProc("CreateRoundRectRgn")
	createBrush    = gdi.NewProc("CreateSolidBrush")
	deleteObject   = gdi.NewProc("DeleteObject")
	selectObject   = gdi.NewProc("SelectObject")
	backgroundMode = gdi.NewProc("SetBkMode")
	textColor      = gdi.NewProc("SetTextColor")
	regionFill     = gdi.NewProc("FillRgn")
	beginPaint     = user32.NewProc("BeginPaint")
	endPaint       = user32.NewProc("EndPaint")
	fillRect       = user32.NewProc("FillRect")
	drawText       = user32.NewProc("DrawTextW")
)

type drawItem struct {
	ctlType, ctlID, itemID, action, state uint32
	child, dc                             uintptr
	area                                  rect
	data                                  uintptr
}

func fill(dc uintptr, r rect, color uint32, radius int32) {
	brush, _, _ := createBrush.Call(uintptr(color))
	defer deleteObject.Call(brush)
	if radius > 0 {
		region, _, _ := roundRegion.Call(uintptr(r.left), uintptr(r.top), uintptr(r.right+1), uintptr(r.bottom+1), uintptr(radius*2), uintptr(radius*2))
		regionFill.Call(dc, region, brush)
		deleteObject.Call(region)
	} else {
		fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
	}
}

func (p *popup) label(dc uintptr, r rect, label string, color uint32) {
	original, _, _ := selectObject.Call(dc, p.font)
	bg, _, _ := backgroundMode.Call(dc, 1) // transparent
	old, _, _ := textColor.Call(dc, uintptr(color))
	// DT_VCENTER | SINGLELINE | NOPREFIX | END_ELLIPSIS.
	drawText.Call(dc, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(label))), 0xffffffff, uintptr(unsafe.Pointer(&r)), 0x8824)
	textColor.Call(dc, old)
	backgroundMode.Call(dc, bg)
	selectObject.Call(dc, original)
}

func (p *popup) paint(hwnd uintptr) {
	var ps struct {
		dc              uintptr
		erase           uint32
		area            rect
		restore, update uint32
		buffer          [32]byte
	}
	dc, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if p.palette == nil || dc == 0 {
		return
	}
	p.drawPanel(dc)
}

func (p *popup) drawPanel(dc uintptr) {
	px := func(n int32) int32 { return dip(n, p.dpi) }
	t := p.palette
	fill(dc, rect{0, 0, px(menuWidth), px(menuHeight)}, t.Divider, 0)
	fill(dc, rect{1, 1, px(menuWidth) - 1, px(menuHeight) - 1}, t.Surface, px(t.Radius))
	for _, y := range []int32{menuFirstDivider, menuLastDivider} {
		fill(dc, rect{px(16), px(y), px(menuWidth - 16), px(y) + 1}, t.Divider, 0)
	}
	p.label(dc, rect{px(16), px(menuHeadingTop), px(menuWidth - 16), px(menuHeadingBottom)}, t.Heading, t.Muted)
}

func (p *popup) drawRow(i int, d *drawItem) {
	t := p.palette
	px := func(n int32) int32 { return dip(n, p.dpi) }
	fill(d.dc, d.area, t.Surface, 0)
	const focused = 0x10
	if d.state&(focused|1) != 0 { // ODS_FOCUS | ODS_SELECTED
		r := d.area
		if p.keyboard && d.state&focused != 0 {
			fill(d.dc, r, t.Brand, px(max(2, t.Radius-2)))
			gap := px(1)
			r = rect{r.left + gap, r.top + gap, r.right - gap, r.bottom - gap}
		}
		fill(d.dc, r, t.Hover, px(max(2, t.Radius-2)))
	}
	fg := t.Text
	if i == 4 {
		fg = t.Danger
	}
	if i == 0 || i == 4 || i == p.selected {
		ink := fg
		if i == p.selected {
			ink = t.Brand
		}
		p.drawMark(d.dc, i, ink)
	}
	area := d.area
	area.left += px(menuTextInset)
	area.right -= px(10)
	p.label(d.dc, area, t.Labels[i], fg)
}

// Match the app's 16 px outline controls without depending on installed
// symbol fonts (the power glyph is missing on some Windows editions).
func (p *popup) drawMark(dc uintptr, i int, ink uint32) {
	px := func(n int32) uintptr { return uintptr(dip(n, p.dpi)) }
	pen, _, _ := createPen.Call(0, uintptr(max(1, (p.dpi*3+96)/192)), uintptr(ink))
	if pen == 0 {
		return
	}
	old, _, _ := selectObject.Call(dc, pen)
	defer deleteObject.Call(pen)
	defer selectObject.Call(dc, old)
	start := func(x, y int32) { moveTo.Call(dc, px(9+x), px(7+y), 0) }
	line := func(x, y int32) { lineTo.Call(dc, px(9+x), px(7+y)) }
	switch i {
	case 0:
		start(6, 3)
		line(2, 3)
		line(2, 14)
		line(13, 14)
		line(13, 10)
		start(8, 2)
		line(14, 2)
		line(14, 8)
		start(7, 9)
		line(14, 2)
	case 4:
		arc.Call(dc, px(11), px(9), px(24), px(22), px(13), px(8), px(21), px(8))
		start(8, 1)
		line(8, 8)
	default:
		start(2, 8)
		line(6, 12)
		line(14, 4)
	}
}
