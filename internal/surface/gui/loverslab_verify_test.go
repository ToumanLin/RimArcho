//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// A LoversLab check the site did not answer after a sign-in is asked again; an answer,
// good or bad, decides at once (player report 2026-12-15: the site took about 20 s after
// the sign-in, the 10 s check failed it, and the next login window was already signed in).
func TestVerifyAfterLoginWaitsForSlowSite(t *testing.T) {
	unanswered := &subscribe.AuthError{State: "browser verification required", Reason: "Session request did not complete. Try again later."}
	if !subscribe.Unanswered(unanswered) {
		t.Fatal("a request that got no answer must read as unanswered")
	}
	refused := &subscribe.AuthError{State: "login required", Reason: "Session expired"}
	if subscribe.Unanswered(refused) || subscribe.Unanswered(nil) || subscribe.Unanswered(errors.New("x")) {
		t.Fatal("only a missing answer is unanswered")
	}
	run := func(answers ...error) (int, error) {
		calls := 0
		err := verifyAfterLogin(func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("each check needs its own deadline")
			}
			calls++
			return answers[calls-1]
		}, time.Second)
		return calls, err
	}
	if n, err := run(unanswered, nil); err != nil || n != 2 {
		t.Fatalf("slow then signed in: err %v after %d checks, want nil after 2", err, n)
	}
	if n, err := run(refused); err != refused || n != 1 {
		t.Fatalf("a refusal is final: err %v after %d checks", err, n)
	}
	if n, err := run(unanswered, unanswered, unanswered); !subscribe.Unanswered(err) || n != 3 {
		t.Fatalf("never answered: err %v after %d checks, want unanswered after 3", err, n)
	}
}

// After a sign-in the login window saw, a check that got no answer or met a browser check
// fails nothing and is not repeated; the site's own "not signed in" still does (GitHub #108).
func TestCheckSignInTakesTheWindowsWord(t *testing.T) {
	calls, in := 0, true
	check := func(answer error, after bool) error {
		calls, in = 0, true
		return checkSignIn(func(context.Context) error { calls++; in = after; return answer }, func() bool { return in }, time.Second)
	}
	for _, reason := range []string{"Session request did not complete. Try again later.", "LoversLab could not confirm your session. Finish browser verification and try again."} {
		if err := check(&subscribe.AuthError{State: "browser verification required", Reason: reason}, true); err != nil || calls != 1 {
			t.Errorf("%s: err %v after %d checks, want a sign-in after 1", reason, err, calls)
		}
	}
	if err := check(&subscribe.AuthError{State: "login required", Reason: "x"}, false); err == nil {
		t.Error("the site said not signed in, and the sign-in passed")
	}
}
