package tray

import (
	"strings"
	"testing"
)

const testStyle = `{"surface":16777215,"hover":15921906,"divider":14671839,"text":1973790,"muted":6381921,"brand":33830,"danger":4211022,"font":13,"radius":8,"motion":150,"heading":"关闭窗口时","labels":["打开 LanRAG","每次询问","在后台运行","确认后退出","退出 LanRAG…"]}`

func TestMenuThemeValidatedAndCleared(t *testing.T) {
	p := readPalette(testStyle)
	if p == nil || p.Labels[2] != "在后台运行" || p.Motion != 150 {
		t.Fatalf("missing palette %+v", p)
	}
	for _, bad := range []string{"", strings.Repeat("x", 2049), strings.Replace(testStyle, "150,", "990,", 1), strings.Replace(testStyle, "16777215", "16777216", 1), strings.Replace(testStyle, "每次询问", "", 1), strings.Replace(testStyle, "每次询问", `变更\n退出`, 1), strings.Replace(testStyle, "1973790", "16777215", 1)} {
		if readPalette(bad) != nil {
			t.Error("unsafe theme accepted")
		}
	}
	if m := readPalette(strings.Replace(testStyle, "150,", "0,", 1)); m == nil || m.Motion != 0 {
		t.Error("reduced motion")
	}
}

func TestMenuTypefaces(t *testing.T) {
	for label, want := range map[string]string{"关闭窗口时": "Microsoft YaHei UI", "關閉視窗時": "Microsoft JhengHei UI", "ウィンドウを閉じるとき": "Yu Gothic UI", "창을 닫을 때": "Malgun Gothic", "При закрытии окна": "Segoe UI", "When closing the window": "Segoe UI"} {
		if actual := (&palette{Heading: label}).typeface(); actual != want {
			t.Errorf("%q: %q want %q", label, actual, want)
		}
	}
}

func TestMenuPlacementClampsPhysicalPixels(t *testing.T) {
	for _, work := range []rect{{0, 0, 1920, 1040}, {-1920, -1080, 0, -40}, {300, 50, 1300, 760}} {
		for _, dpi := range []int32{96, 120, 144, 192} {
			for _, at := range [][2]int32{{work.left, work.top}, {work.right, work.bottom}, {work.left - 200, work.bottom + 100}, {work.right, work.top}} {
				r, ok := menuBounds(work, at[0], at[1], dpi)
				if !ok || r.left < work.left || r.top < work.top || r.right > work.right || r.bottom > work.bottom || r.right-r.left != dip(232, dpi) || r.bottom-r.top != dip(198, dpi) {
					t.Fatalf("offscreen menu %d %v %v", dpi, at, r)
				}
			}
		}
	}
	if _, ok := menuBounds(rect{0, 0, 160, 90}, 100, 0, 144); ok {
		t.Error("clipped menu instead of fallback")
	}
}

func TestMenuKeysAndSelection(t *testing.T) {
	if nextRow(0, 38, false) != 4 || nextRow(4, 40, false) != 0 || nextRow(4, 36, false) != 0 || nextRow(1, 35, false) != 4 || nextRow(0, 9, true) != 4 || nextRow(4, 9, false) != 0 || nextRow(2, 0x41, false) != -1 {
		t.Error("keyboard navigation")
	}
	if currentRow(ask) != 1 || currentRow(background) != 2 || currentRow(exit) != 3 {
		t.Error("preference selection")
	}
}

func TestCompactMenuRowsAndSeparatorsAtDPI(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144, 168, 192} {
		tops := menuRowTops()
		for i, top := range tops {
			end := dip(top+menuRowHeight, dpi)
			if end >= dip(menuHeight, dpi) || (i < 4 && end > dip(tops[i+1], dpi)) {
				t.Fatalf("row overlap or clipping at %d", dpi)
			}
		}
		if dip(tops[0]+menuRowHeight, dpi) >= dip(menuFirstDivider, dpi) ||
			dip(tops[3]+menuRowHeight, dpi) >= dip(menuLastDivider, dpi) ||
			dip(menuHeadingBottom, dpi) > dip(tops[1], dpi) ||
			dip(menuLastDivider+1, dpi) >= dip(tops[4], dpi) {
			t.Fatalf("divider or heading overlap at %d", dpi)
		}
	}
}
