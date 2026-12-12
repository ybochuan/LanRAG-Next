package tray

import "testing"

func TestFallbackNegativeChoiceNeedsExplicitExitConfirmation(t *testing.T) {
	for _, approve := range []bool{false, true} {
		checks, exits := 0, 0
		p := policy{
			available: true,
			choose:    func() mode { return exit },
			confirm: func(available bool) bool {
				checks++
				return approve && available
			},
			quit: func() { exits++ },
		}
		p.fallback("choose")
		if checks != 1 || exits > 1 || (exits == 1) != approve || p.mode != ask {
			t.Fatalf("approve=%t checks=%d exits=%d mode=%s", approve, checks, exits, p.mode)
		}
	}
}

func TestNativeMenuLocalizationDoesNotAddAccelerators(t *testing.T) {
	p := &palette{Heading: "On close", Labels: [5]string{"Open & restore", "Ask", "Background", "Confirm", "Quit…"}}
	labels := fallbackLabels(p)
	if labels[0] != "Open && restore (&O)" || labels[3] != "On close: Confirm (&C)" || labels[4] != "Quit… (&X)" {
		t.Fatal(labels)
	}
	if cold := fallbackLabels(nil); cold[2] != "关闭窗口后后台运行 (&B)" {
		t.Fatal(cold)
	}
}
