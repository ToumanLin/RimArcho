//go:build windows || cgo

package gui

import (
	"context"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule11ConnectorPrompt: 11 §1. One window action owns approval and
// rotating QR images. Only its current prompt may decide or cancel the action.
func TestRule11ConnectorPrompt(t *testing.T) {
	s := &API{}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	seen := make(chan struct{}, 10)
	s.setEmit(func(name string, data any) {
		if name != "steam-prompt" || data != nil {
			t.Error("sensitive event")
		}
		seen <- struct{}{}
	})
	answer := make(chan string, 1)
	go func() {
		answer <- s.promptConnector(ctx, app.SteamPrompt{Stage: "approval", Purpose: "test", Setup: true, Account: "replacing", CanRemember: true, Cancel: cancel})
	}()
	select {
	case <-seen:
	case <-ctx.Done():
		t.Fatal("missing approval")
	}
	p := s.SteamPrompt()
	if p == nil || p.Purpose != "test" || s.AnswerSteamPrompt(p.ID, "once") || s.AnswerSteamPrompt(p.ID, "saved") || s.AnswerSteamPrompt("old", "remember") {
		t.Fatal("wrong approval")
	}
	if !s.AnswerSteamPrompt(p.ID, "remember") || <-answer != "remember" || s.SteamPrompt() != nil {
		t.Fatal("lost answer")
	}
	qr := app.SteamPrompt{Stage: "qr", Image: "fixture", Cancel: cancel}
	s.promptConnector(ctx, qr)
	first := s.SteamPrompt()
	other, stop := context.WithCancel(context.Background())
	defer stop()
	if s.promptConnector(other, qr) != "cancel" {
		t.Fatal("concurrent prompt")
	}
	s.promptConnector(other, app.SteamPrompt{Stage: "closed"})
	if s.SteamPrompt() == nil {
		t.Fatal("unrelated close")
	}
	qr.Image = "next"
	s.promptConnector(ctx, qr)
	next := s.SteamPrompt()
	if next == nil || first == nil || next.Image != "next" || s.AnswerSteamPrompt(first.ID, "cancel") || s.AnswerSteamPrompt(next.ID, "saved") {
		t.Fatal("stale reply")
	}
	if !s.AnswerSteamPrompt(next.ID, "cancel") || s.SteamPrompt() != nil || ctx.Err() == nil {
		t.Fatal("QR cancellation")
	}
}

// TestRule11ApprovalWithdrawal: when the helper ends approval, withdraw its
// prompt and release the window before process cleanup completes (11 §1).
func TestRule11ApprovalWithdrawal(t *testing.T) {
	s := &API{}
	shown := make(chan struct{}, 4)
	s.setEmit(func(string, any) { shown <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	answer := make(chan string, 1)
	go func() {
		answer <- s.promptConnector(ctx, app.SteamPrompt{Stage: "approval", Account: "fixture"})
	}()
	select {
	case <-shown:
	case <-time.After(3 * time.Second):
		t.Fatal("missing prompt")
	}
	old := s.SteamPrompt()
	cancel()
	if old == nil || s.AnswerSteamPrompt(old.ID, "saved") {
		t.Fatal("expired approval accepted")
	}
	select {
	case choice := <-answer:
		if choice != "cancel" || s.SteamPrompt() != nil || len(shown) != 1 {
			t.Fatal("approval not withdrawn")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("approval still waiting")
	}
	next, stop := context.WithCancel(context.Background())
	defer stop()
	if s.promptConnector(next, app.SteamPrompt{Stage: "qr"}) != "ok" {
		t.Fatal("window still occupied")
	}
	s.promptConnector(ctx, app.SteamPrompt{Stage: "closed"})
	if s.SteamPrompt() == nil {
		t.Fatal("late cleanup closed next operation")
	}
}

func TestConnectorWindowShutdown(t *testing.T) {
	s := &API{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.promptConnector(ctx, app.SteamPrompt{Stage: "qr", Image: "fixture", Cancel: cancel})
	s.connectorDialog.stop()
	if ctx.Err() == nil || s.SteamPrompt() != nil {
		t.Fatal("retained challenge")
	}
}
