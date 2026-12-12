package tray

import (
	"path/filepath"
	"testing"
	"time"
)

func TestWebChoiceIsScopedNonblockingAndOptIn(t *testing.T) {
	var calls, id, kind string
	d := &closeDialog{}
	d.bind(func(i, k string) { id, kind = i, k }, func() { calls += "!" })
	defer d.stop()
	f := filepath.Join(t.TempDir(), "pref")
	p := policy{available: true, file: f, dialog: d, show: func() { calls += "S" }, hide: func() { calls += "H" }, quit: func() { calls += "Q" }}
	p.request(false)
	first := id
	if first == "" || kind != "choose" || calls != "S" {
		t.Fatal("expected visible question", kind, calls)
	}
	p.request(false)
	if id != first || calls != "S" {
		t.Fatal("duplicate close repeated pending presentation")
	}
	d.reply("other", "exit", true)
	d.reply(id, "invalid", true)
	d.reply(id, "opened", false)
	d.reply(id, "background", false)
	d.reply(id, "exit", true)
	p.drain()
	if calls != "S!H" || !p.hidden || p.mode != ask || loadMode(f) != ask {
		t.Fatal("wrong one-shot action", calls)
	}
	p.open()
	p.request(false)
	if id == first || kind != "choose" {
		t.Fatal("replayed token")
	}
	d.reply(first, "exit", true)
	d.reply(id, "cancel", true)
	p.drain()
	if p.hidden || p.quitting || p.mode != ask || loadMode(f) != ask {
		t.Fatal("cancel changed app")
	}
	p.request(false)
	d.reply(id, "background", true)
	p.drain()
	if !p.hidden || loadMode(f) != background {
		t.Fatal("explicit remember ignored")
	}
	p.request(true)
	if kind != "quit" || p.hidden {
		t.Fatal("hidden explicit quit was not presented")
	}
	d.reply(id, "background", true)
	p.drain()
	if p.hidden || p.quitting || loadMode(f) != background {
		t.Fatal("forbidden action changed app")
	}
	d.reply(id, "exit", true)
	p.drain()
	if !p.quitting || loadMode(f) != background {
		t.Fatal("explicit exit changed preferred mode")
	}
}

func TestWebChoiceLosesTrayOrRenderer(t *testing.T) {
	var id, kind string
	native, quit := 0, 0
	d := &closeDialog{}
	d.bind(func(i, k string) { id, kind = i, k }, func() {})
	defer d.stop()
	p := policy{available: true, dialog: d, show: func() {}, hide: func() { t.Fatal("hidden without tray") }, quit: func() { quit++ },
		choose: func() mode { native++; return ask }, confirm: func(bool) bool { native++; return false }}
	p.request(false)
	d.reply(id, "opened", false)
	p.availability(false)
	d.reply(id, "background", true)
	p.drain()
	if p.hidden || p.mode != ask || p.quitting {
		t.Fatal("stale action accepted")
	}
	p.request(false)
	if kind != "unavailable" {
		t.Fatal("unavailable icon offered hide", kind)
	}
	d.reply(id, "cancel", true)
	p.drain()
	p.availability(true)
	p.request(false)
	expired := id
	d.expire(expired)
	p.drain()
	if kind != "dismiss" || native != 1 || p.quitting {
		t.Fatal("failed to fall back", kind, native)
	}
	p.request(false)
	d.reply(expired, "exit", true)
	d.reply(id, "opened", false)
	d.expire(id)
	p.drain()
	if native != 1 || quit != 0 {
		t.Fatal("late reply/timeout was not ignored")
	}
	// A new OS close after an acknowledged but subsequently lost renderer
	// re-offers the same decision, giving the shell a fresh fallback deadline.
	old := id
	p.request(false)
	if id == old || kind != "choose" {
		t.Fatal("could not recover a lost renderer")
	}
	d.reply(old, "exit", true)
	d.reply(id, "cancel", true)
	p.drain()
	if quit != 0 || native != 1 {
		t.Fatal("expired reply resolved a newer request")
	}
}

func TestWebDeadlineDoesNotChooseForUserOrRaceShutdown(t *testing.T) {
	wake := make(chan struct{}, 1)
	d := &closeDialog{timeout: 10 * time.Millisecond}
	var id string
	d.bind(func(i, k string) { id = i }, func() { wake <- struct{}{} })
	p := policy{dialog: d, available: true, show: func() {}, mode: exit,
		confirm: func(bool) bool { return false }, quit: func() { t.Fatal("deadline chose exit") }}
	p.request(false)
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("no native fallback")
	}
	p.drain()
	p.request(false)
	d.stop()
	d.reply(id, "exit", true)
	select {
	case <-wake:
		t.Fatal("late signal after stop")
	case <-time.After(35 * time.Millisecond):
	}
}
