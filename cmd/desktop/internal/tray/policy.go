// Package tray implements the installed Windows Lite shell. Its policy is
// serialized on the notification window's thread, including modal callbacks.
package tray

import (
	"os"
	"path/filepath"
)

type mode string

const (
	ask        mode = ""
	background mode = "background"
	exit       mode = "exit"
)

type policy struct {
	file                                        string
	mode                                        mode
	available, hidden, quitting, busy, awaiting bool
	dialog                                      *closeDialog
	show, hide, quit, saveFailed                func()
	choose                                      func() mode
	confirm                                     func(available bool) bool
}

func loadMode(file string) mode {
	b, err := os.ReadFile(file)
	if err == nil && (mode(b) == background || mode(b) == exit) {
		return mode(b)
	}
	return ask
}

func storeMode(file string, m mode) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tray-mode-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(string(m))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

func (p *policy) remember(m mode) {
	// Do not rewrite desktop-prefs.json while the HTTP settings are edited.
	// Missing, partial or invalid preferences always mean "ask".
	if storeMode(p.file, m) != nil {
		p.saveFailed()
		return
	}
	p.mode = m
}

func (p *policy) open() {
	if !p.quitting {
		p.hidden = false
		p.show()
	}
}

func (p *policy) availability(ok bool) {
	p.available = ok
	if !ok && p.hidden {
		p.open()
	}
}

func (p *policy) request(explicit bool) {
	if p.busy || p.quitting {
		return
	}
	if !explicit && p.available && p.mode == background && !p.awaiting {
		p.apply(background, false)
		return
	}
	kind := "choose"
	if !p.available {
		kind = "unavailable"
	} else if explicit || p.mode == exit {
		kind = "quit"
	}
	if p.dialog != nil {
		p.awaiting = true
		p.dialog.present(kind, p.open)
		return
	}
	p.fallback(kind)
}

func (p *policy) drain() {
	if p.dialog == nil || p.quitting {
		return
	}
	a := p.dialog.take()
	if a.action == "" {
		return
	}
	p.awaiting = false
	if a.action == "fallback" {
		p.fallback(a.kind)
		return
	}
	p.apply(mode(a.action), a.remember)
}

// A WebView that is absent or never displayed the dialog is not consent.
// A native fallback can only decide this operation; it has no remember box.
func (p *policy) fallback(kind string) {
	p.busy = true
	defer func() { p.busy = false }()
	if kind == "choose" && p.available {
		if choice := p.choose(); choice != exit {
			p.apply(choice, false)
			return
		}
	}
	// A negative answer to “continue in background?” is not consent to exit.
	if p.confirm(p.available) {
		p.finish()
	}
}

func (p *policy) apply(choice mode, remember bool) {
	if p.quitting {
		return
	}
	switch choice {
	case exit:
		if remember && p.available {
			p.remember(exit)
		}
		p.finish()
	case background:
		if !p.available || p.hidden {
			return
		}
		p.hidden = true
		p.hide()
		// The hide callback re-checks the live Shell_NotifyIcon. An Explorer
		// restart can invalidate it even after the user has clicked.
		if remember && p.hidden && p.available {
			p.remember(background)
		}
	}
}

func (p *policy) finish() {
	if !p.quitting {
		p.quitting = true
		p.quit()
	}
}

type retry uint8

func (r *retry) next() uint32 {
	if *r >= 4 {
		return 0
	}
	d := uint32(1000) << *r
	*r++
	return d
}
func (r *retry) reset() { *r = 0 }
