package tray

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A presentation-only snapshot from Vue. The native shell alone chooses the
// command IDs, checks preferences and handles the user's actual activation.
type palette struct {
	Surface, Hover, Divider, Text, Muted, Brand, Danger uint32
	Font, Radius, Motion                                int32
	Heading                                             string
	Labels                                              [5]string
}

func readPalette(raw string) *palette {
	var p palette
	if len(raw) > 2048 || json.Unmarshal([]byte(raw), &p) != nil ||
		p.Font < 11 || p.Font > 17 || p.Radius < 0 || p.Radius > 16 ||
		p.Motion < 0 || p.Motion > 250 || p.Surface == p.Text || p.Surface == p.Hover ||
		(p.Surface|p.Hover|p.Divider|p.Text|p.Muted|p.Brand|p.Danger) > 0xffffff {
		return nil
	}
	for _, s := range append(p.Labels[:], p.Heading) {
		if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > 48 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return nil
		}
	}
	return &p
}

// Use a native UI face for the rendered locale rather than GDI's legacy
// serif fallback for CJK. A theme cannot select an arbitrary font.
func (p *palette) typeface() string {
	heading := p.Heading
	switch {
	case strings.IndexFunc(heading, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }) >= 0:
		return "Yu Gothic UI"
	case strings.IndexFunc(heading, func(r rune) bool { return unicode.Is(unicode.Hangul, r) }) >= 0:
		return "Malgun Gothic"
	case strings.ContainsRune(heading, '關'):
		return "Microsoft JhengHei UI"
	case strings.IndexFunc(heading, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0:
		return "Microsoft YaHei UI"
	default:
		return "Segoe UI"
	}
}

const (
	menuWidth         int32 = 232
	menuHeight        int32 = 198
	menuRowHeight     int32 = 30
	menuInset         int32 = 8
	menuFirstDivider  int32 = 43
	menuLastDivider   int32 = 155
	menuHeadingTop    int32 = 44
	menuHeadingBottom int32 = 60
	menuTextInset     int32 = 32
)

func menuRowTops() [5]int32 { return [5]int32{6, 60, 90, 120, 161} }

type rect struct{ left, top, right, bottom int32 }

func dip(n, dpi int32) int32 { return (n*dpi + 48) / 96 }

func menuBounds(work rect, x, y, dpi int32) (rect, bool) {
	w, h, pad := dip(menuWidth, dpi), dip(menuHeight, dpi), dip(6, dpi)
	if work.right-work.left < w+2*pad || work.bottom-work.top < h+2*pad {
		return rect{}, false
	}
	if y-h-pad >= work.top {
		y -= h + pad
	} else {
		y += pad
	}
	x = max(work.left+pad, min(x, work.right-w-pad))
	y = max(work.top+pad, min(y, work.bottom-h-pad))
	return rect{x, y, x + w, y + h}, true
}

func nextRow(i int, key uintptr, shift bool) int {
	switch key {
	case 36:
		return 0 // Home
	case 35:
		return 4 // End
	case 38:
		return (i + 4) % 5
	case 9:
		if shift {
			return (i + 4) % 5
		}
		fallthrough
	case 40:
		return (i + 1) % 5
	}
	return -1
}

func currentRow(m mode) int {
	switch m {
	case background:
		return 2
	case exit:
		return 3
	}
	return 1
}
