//go:build windows || cgo

package gui

import (
	"context"
	"crypto/rand"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// ConnectorPrompt is a window-only snapshot. The event bus carries just an
// invalidation, never the QR image, account name or requested action.
type ConnectorPrompt struct {
	ID, Stage, Purpose, Account, Image string
	Setup, CanRemember                 bool
}

type connectorDialog struct {
	mu      sync.Mutex
	owner   <-chan struct{}
	current *ConnectorPrompt
	answer  chan string
	cancel  context.CancelFunc
	stopped bool
}

// SteamPrompt returns a copy; the bound service never exposes the cancel function.
func (s *API) SteamPrompt() *ConnectorPrompt {
	d := &s.connectorDialog
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.current == nil {
		return nil
	}
	v := *d.current
	return &v
}

func (s *API) AnswerSteamPrompt(id, choice string) bool {
	d := &s.connectorDialog
	d.mu.Lock()
	v := d.current
	select {
	case <-d.owner:
		d.mu.Unlock()
		return false
	default:
	}
	if v == nil || id != v.ID || !v.accepts(choice) {
		d.mu.Unlock()
		return false
	}
	wait, cancel := d.answer, d.cancel
	d.current, d.answer = nil, nil
	d.mu.Unlock()
	if choice == "cancel" && cancel != nil {
		cancel()
	}
	if wait != nil {
		wait <- choice
	}
	s.send("steam-prompt", nil)
	return true
}

func (v ConnectorPrompt) accepts(choice string) bool {
	if choice == "cancel" {
		return true
	}
	if v.Stage != "approval" {
		return false
	}
	if v.Account != "" && !v.Setup {
		return choice == "saved" || choice == "forget"
	}
	return choice == "once" && !v.Setup || choice == "remember" && v.CanRemember
}

func (s *API) promptConnector(ctx context.Context, p app.SteamPrompt) string {
	d := &s.connectorDialog
	d.mu.Lock()
	if d.stopped || d.owner != nil && d.owner != ctx.Done() {
		d.mu.Unlock()
		return "cancel"
	}
	if p.Stage == "closed" || p.Stage == "qr-end" {
		visible := d.current != nil
		d.current, d.answer, d.cancel, d.owner = nil, nil, nil, nil
		d.mu.Unlock()
		if visible {
			s.send("steam-prompt", nil)
		}
		return "ok"
	}
	if ctx.Err() != nil || ctx.Done() == nil || (p.Stage != "approval" && p.Stage != "qr") {
		d.mu.Unlock()
		return "cancel"
	}
	var wait chan string
	if p.Stage == "approval" {
		if d.owner != nil {
			d.mu.Unlock()
			return "cancel"
		}
		wait = make(chan string, 1)
	}
	d.owner, d.cancel, d.answer = ctx.Done(), p.Cancel, wait
	d.current = &ConnectorPrompt{ID: rand.Text(), Stage: p.Stage, Purpose: p.Purpose, Account: p.Account, Image: p.Image, Setup: p.Setup, CanRemember: p.CanRemember}
	d.mu.Unlock()
	s.send("steam-prompt", nil)
	if wait == nil {
		return "ok"
	}
	select {
	case choice := <-wait:
		return choice
	case <-ctx.Done():
		// Withdraw immediately, even if the helper is still disconnecting.
		s.promptConnector(ctx, app.SteamPrompt{Stage: "closed"})
		return "cancel"
	}
}

func (d *connectorDialog) stop() {
	d.mu.Lock()
	cancel, wait := d.cancel, d.answer
	d.stopped = true
	d.current, d.answer, d.cancel, d.owner = nil, nil, nil, nil
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if wait != nil {
		wait <- "cancel"
	}
}
