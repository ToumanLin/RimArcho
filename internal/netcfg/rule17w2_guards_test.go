package netcfg

import (
	"context"
	"testing"
	"time"
)

// 17 §2.2 "GitHub fallback diagnostics": at most two sends run at once per process, a
// destination class sends at most once per 30 seconds, and turning the setting off
// cancels the sends still pending in this process.
func TestRule17DiagnosticSendLimits(t *testing.T) {
	if got := cap(fallbackReports.sender.slots); got != 2 {
		t.Errorf("%d concurrent diagnostic sends, want 2", got)
	}
	Configure(Settings{Proxy: "off", Fallback: FallbackOn})
	t.Cleanup(func() { Configure(Settings{}) })
	settings := cur.Load()
	// Sends find their context already cancelled, so nothing leaves this process.
	fallbackReports.Lock()
	live := fallbackReports.ctx
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	fallbackReports.ctx = dead
	fallbackReports.Unlock()

	s := &diagnosticSender{slots: make(chan struct{}, 2)}
	idle := func() {
		for deadline := time.Now().Add(2 * time.Second); len(s.slots) > 0 && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
	}
	s.submit(settings, fallbackDiagnostic{Target: "api"})
	first, ok := s.last["api"]
	if !ok {
		t.Fatal("the first diagnostic of a class was not sent")
	}
	idle()
	s.submit(settings, fallbackDiagnostic{Target: "api"})
	if s.last["api"] != first {
		t.Error("a second diagnostic of the same class was sent within 30 seconds")
	}
	s.last["api"] = first.Add(-31 * time.Second)
	s.submit(settings, fallbackDiagnostic{Target: "api"})
	if !s.last["api"].After(first) {
		t.Error("a class could not send again after 30 seconds")
	}
	idle()
	s.slots <- struct{}{}
	s.slots <- struct{}{}
	s.submit(settings, fallbackDiagnostic{Target: "raw"})
	if _, ok := s.last["raw"]; ok {
		t.Error("a third diagnostic started while two were sending")
	}
	<-s.slots
	<-s.slots

	fallbackReports.Lock()
	fallbackReports.ctx = live
	fallbackReports.Unlock()
	Configure(Settings{Proxy: "off", Fallback: "off"})
	if live.Err() == nil {
		t.Error("turning fallback off left pending diagnostic sends running")
	}
	s.submit(cur.Load(), fallbackDiagnostic{Target: "web"})
	if _, ok := s.last["web"]; ok {
		t.Error("a diagnostic was sent with fallback off")
	}
}
