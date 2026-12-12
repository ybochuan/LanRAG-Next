package tray

import (
	"crypto/rand"
	"sync"
	"time"
)

// closeDialog bridges the WebView and the single native message pump. Only
// the pump evaluates the user's choice or touches a window. No listeners,
// timers or other work run in the background between prompts.
type closeDialog struct {
	mu      sync.Mutex
	send    func(id, kind string)
	wake    func()
	timeout time.Duration
	timer   *time.Timer
	id      string
	answer  dialogAnswer
}

type dialogAnswer struct {
	kind, action string
	remember     bool
}

func (d *closeDialog) bind(send func(string, string), wake func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.send, d.wake = send, wake
	if d.timeout == 0 {
		d.timeout = 2 * time.Second
	}
}

// A second close before paint is coalesced. After paint, a fresh ticket can
// refocus an existing dialog or recover if the renderer was lost or reloaded.
func (d *closeDialog) present(kind string, show func()) {
	d.mu.Lock()
	if d.send == nil || d.timer != nil || d.answer.action != "" {
		d.mu.Unlock()
		return
	}
	id, send := rand.Text(), d.send
	d.id, d.answer = id, dialogAnswer{kind: kind}
	d.timer = time.AfterFunc(d.timeout, func() { d.expire(id) })
	d.mu.Unlock()
	show()
	send(id, kind)
}

func (d *closeDialog) expire(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id == d.id && d.timer != nil && d.answer.action == "" {
		d.answer.action = "fallback"
		d.wake()
	}
}

func (d *closeDialog) reply(id, action string, remember bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id == "" || id != d.id || d.answer.action != "" {
		return
	}
	switch action {
	case "opened", "cancel", "exit":
	case "background":
		if d.answer.kind != "choose" {
			return
		}
	default:
		return // a web event cannot ask for a native dialog
	}
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if action != "opened" {
		d.answer.action = action
		d.answer.remember = remember && action != "cancel" && d.answer.kind == "choose"
		d.wake()
	}
}

func (d *closeDialog) take() dialogAnswer {
	d.mu.Lock()
	if d.answer.action == "" {
		d.mu.Unlock()
		return dialogAnswer{}
	}
	a, id, send := d.answer, d.id, d.send
	d.clear()
	d.mu.Unlock()
	if a.action == "fallback" {
		send(id, "dismiss")
	}
	return a
}

func (d *closeDialog) clear() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.id, d.answer = "", dialogAnswer{}
}

func (d *closeDialog) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.clear()
	d.send, d.wake = nil, nil
}
