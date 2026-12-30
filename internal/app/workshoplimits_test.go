package app

import (
	"bufio"
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17WorkshopReadLimits: 17 §2.2. Bound anonymous login retries,
// pace public reads independently and keep user transfers out of this gate.
func TestRule17WorkshopReadLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l workshopLimits
		ctx := t.Context()
		for _, d := range []time.Duration{2, 4, 8, 16, 32, 60, 60} {
			l.result(ctx, true, errSessionLost)
			if time.Until(l.login) != d*time.Second || !errors.Is(l.admit(ctx, "prewarm", true), errReadHeld) {
				t.Fatal(l)
			}
			time.Sleep(d * time.Second)
		}
		l.result(ctx, true, nil)
		if l.failures != 0 || l.admit(ctx, "prewarm", true) != nil {
			t.Fatal(l)
		}
		start := time.Now()
		if l.admit(ctx, "details", false) != nil || l.admit(ctx, "history", false) != nil || time.Since(start) != 250*time.Millisecond {
			t.Fatal(l)
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if !errors.Is(l.admit(canceled, "history", false), context.Canceled) {
			t.Fatal("ignored cancellation")
		}
		l.result(ctx, false, errReadThrottle)
		if !errors.Is(l.admit(ctx, "details", false), errReadHeld) || l.admit(ctx, "download", false) != nil {
			t.Fatal(l)
		}
		time.Sleep(time.Minute)
		if l.admit(ctx, "details", false) != nil {
			t.Fatal(l)
		}
		l.result(ctx, true, errCMThrottle)
		if !errors.Is(l.admit(ctx, "details", true), errReadHeld) || time.Until(l.login) != time.Minute {
			t.Fatal(l)
		}
	})
}

func TestWorkshopLimitWire(t *testing.T) {
	for _, tc := range []struct {
		stage, op, limit string
		want             error
	}{
		{"cm-limit", "prewarm", "cm", errCMThrottle}, {"read-limit", "history", "api", errReadThrottle}, {"read-limit", "details", "api", errReadThrottle},
	} {
		s := anonymousSession{out: bufio.NewScanner(strings.NewReader(`{"stage":"` + tc.stage + `"}`))}
		err := warmReceipt(&s, warmJob{Op: tc.op}, nil, func() {})
		if !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		f := new(readFacts)
		ctx := context.WithValue(t.Context(), readKey{}, f)
		var l workshopLimits
		l.result(ctx, true, err)
		if got := readSummary(f.flags.Load(), "rsc"); got != "none/off/"+tc.limit {
			t.Fatal(got)
		}
	}
}

func TestWorkshopNativeStreak(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := new(App)
		rememberWorkshopWin(a, "language", false)
		if workshopDelay(a, "language") != 950*time.Millisecond {
			t.Fatal("first native win")
		}
		rememberWorkshopWin(a, "notes", true)
		for range 2 {
			rememberWorkshopWin(a, "notes", false)
		}
		if workshopDelay(a, "notes") != 1800*time.Millisecond || workshopDelay(a, "details") != 350*time.Millisecond {
			t.Fatal("not role scoped")
		}
		rememberWorkshopWin(a, "notes", true)
		if workshopDelay(a, "notes") >= time.Second {
			t.Fatal("still waiting after loss")
		}
		time.Sleep(3 * time.Minute)
		if workshopDelay(a, "notes") != 350*time.Millisecond {
			t.Fatal("stale")
		}
	})
}

func TestWorkshopRaceStats(t *testing.T) {
	m := beginWorkshopRead(t.Context(), "notes")
	a := new(App)
	web := make(chan struct{})
	got, err := hedgeWorkshop(t.Context(), a, m, func(ctx context.Context, leg *workshopMeter) (string, error) {
		leg.rsc()
		observeRead(ctx, readReuse)
		<-web
		return "ok", nil
	}, func(ctx context.Context, leg *workshopMeter) (string, error) {
		observeRead(ctx, readPage)
		close(web)
		<-ctx.Done()
		return "", ctx.Err()
	}, func(s string) bool { return s != "" }, nil)
	p, ok := m.sample(1, 1, time.Now())
	if err != nil || got != "ok" || !ok || p.ReadStats != "reused/unused/clear" {
		t.Fatal(got, err, p)
	}
}

func TestWorkshopDeadlineBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l workshopLimits
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		time.Sleep(2 * time.Second)
		l.result(ctx, true, errSessionLost)
		if l.failures != 1 {
			t.Fatal("timed out login not counted")
		}
		stop, done := context.WithCancel(t.Context())
		done()
		l.result(stop, true, errSessionLost)
		if l.failures != 1 {
			t.Fatal("user cancellation counted as login failure")
		}
		l.result(stop, false, errReadThrottle)
		if time.Until(l.read) != time.Minute {
			t.Fatal("late limit ignored")
		}
	})
}

// A failed prewarm used to send the following foreground request straight
// to a stalled page, long after the local login pause had expired.
func TestWorkshopResumeAfterFailedPrewarm(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		var l workshopLimits
		l.result(ctx, true, errSessionLost)
		attempts := 0
		run := func() error { attempts++; return l.admit(ctx, "history", true) }
		start := time.Now()
		if err := resumePublicRead(ctx, run); err != nil || attempts != 2 || time.Since(start) != 2*time.Second {
			t.Fatal(err, attempts)
		}
		l.result(ctx, true, errSessionLost)
		q, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if err := resumePublicRead(q, run); !errors.Is(err, context.DeadlineExceeded) || attempts != 3 {
			t.Fatal(err, attempts)
		}
		l.result(ctx, true, errCMThrottle)
		start = time.Now()
		if err := resumePublicRead(ctx, run); !errors.Is(err, errReadHeld) || attempts != 4 || time.Since(start) != 0 {
			t.Fatal(err, attempts)
		}
		time.Sleep(time.Minute)
		l.result(ctx, true, errSessionLost)
		if err := resumePublicRead(ctx, run); !errors.Is(err, errReadHeld) || attempts != 5 {
			t.Fatal(err, attempts)
		}
	})
}
