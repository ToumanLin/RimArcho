package app

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

func TestSteamPromptChild(t *testing.T) {
	if flag.Arg(0) != "prompt-fixture" {
		return
	}
	in := bufio.NewScanner(os.Stdin)
	var request struct {
		Op       string
		Embedded bool
	}
	if !in.Scan() || json.Unmarshal(in.Bytes(), &request) != nil || request.Op != flag.Arg(1) {
		os.Exit(2)
	}
	if request.Op == "details" {
		if request.Embedded || in.Scan() {
			os.Exit(3)
		}
	} else {
		if !request.Embedded || os.Getenv("RSC_LOGIN_FILE") != flag.Arg(2) {
			os.Exit(4)
		}
		if mode := flag.Arg(3); mode != "" {
			fmt.Println(`{"stage":"approval","account":"fixture"}`)
			if mode == "forgotten" {
				if !in.Scan() || in.Text() != "forget" {
					os.Exit(5)
				}
				fmt.Println(`{"stage":"account-error","phase":"forgotten"}`)
				os.Exit(3)
			}
			wait := func(name string) {
				for {
					if _, err := os.Stat(name); err == nil {
						return
					}
					time.Sleep(5 * time.Millisecond)
				}
			}
			wait("shown")
			if mode == "approval" {
				fmt.Println(`{"stage":"account-error","phase":"approval"}`)
				wait("withdrawn") // The child has not yet closed stdout.
			}
			os.Exit(3)
		}
		fmt.Println(`{"stage":"approval","purpose":"fixture","account":"","setup":true,"canRemember":true}`)
		if !in.Scan() || in.Text() != "remember" {
			os.Exit(5)
		}
		fmt.Printf("{\"stage\":\"qr\",\"image\":\"%s\"}\n", strings.Repeat("A", 70000))
		if request.Op == "account-download" {
			in.Scan() // Wait for the parent to stop this helper.
			os.Exit(6)
		}
		fmt.Println(`{"stage":"qr-end"}`)
	}
	fmt.Println(`{"stage":"login"}`)
	os.Exit(0)
}

// TestRule11ApprovalEnd: a helper deadline or EOF withdraws an unanswered
// approval without waiting for the silence watchdog. Forget stops the action
// with its own result, never a login receipt or an approval timeout (11 §1).
func TestRule11ApprovalEnd(t *testing.T) {
	for _, mode := range []string{"approval", "eof", "forgotten"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var stages []string
			login := playerLogin{path: filepath.Join(dir, "fixture"), prompt: func(pctx context.Context, p SteamPrompt) string {
				stages = append(stages, p.Stage)
				if p.Stage == "approval" {
					if mode == "forgotten" {
						return "forget"
					}
					mark := func(name string) {
						if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
							t.Error(err)
						}
					}
					mark("shown")
					<-pctx.Done()
					mark("withdrawn")
					return "cancel"
				}
				return "ok"
			}}
			ctx = context.WithValue(ctx, playerLoginKey{}, login)
			const op = "account-download"
			cmd := testhide.Cmd(exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSteamPromptChild$", "--", "prompt-fixture", op, login.path, mode))
			cmd.Dir = dir
			err := runConnector(ctx, cancel, cmd, op, map[string]any{"op": op}, func(e connectorEvent) {
				t.Errorf("unexpected receipt %s", e.Stage)
			})
			if err == nil || ctx.Err() != nil || strings.Join(stages, " ") != "approval closed" {
				t.Fatalf("stages %v, error %v, context %v", stages, err, ctx.Err())
			}
			if mode != "eof" && err.Error() != connectorAccountError(mode).Error() {
				t.Fatal(err)
			}
		})
	}
}

// TestRule11LoginMutationLock: offline forget shares the helper's credential
// lock, fails closed during replacement and remains idempotent (11 §1).
func TestRule11LoginMutationLock(t *testing.T) {
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.LockBase = t.TempDir()
	if err := os.MkdirAll(a.AccountsDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.workshopLoginPath(), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	unlock, ok := lockUpdate(a.AccountsDir() + ".rsc-login.lock")
	if !ok {
		t.Fatal("lock unavailable")
	}
	err = a.ForgetWorkshopLogin()
	unlock()
	if err == nil || !a.WorkshopLoginSaved() {
		t.Fatal("forgot while replacement held the lock")
	}
	if a.ForgetWorkshopLogin() != nil || a.WorkshopLoginSaved() || a.ForgetWorkshopLogin() != nil {
		t.Fatal("offline forget failed")
	}
	seen := map[string]bool{}
	for _, phase := range []string{"approval", "forgotten", "changed", "forget", "expired", "unknown"} {
		msg := connectorAccountError(phase).Error()
		if seen[msg] {
			t.Fatalf("ambiguous result for %s", phase)
		}
		seen[msg] = true
	}
}

// Reader snapshots inherit the window's prompt for every player operation.
// QR cancellation stops just the child. Only normal receipts reach observers.
func TestSteamPromptSession(t *testing.T) {
	root, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	root.LockBase = t.TempDir()
	var stages []string
	var cancelQR bool
	root.SteamPrompt = func(ctx context.Context, p SteamPrompt) string {
		stages = append(stages, p.Stage)
		if p.Cancel == nil {
			t.Error("missing child cancellation")
			return "cancel"
		}
		switch p.Stage {
		case "approval":
			if p.Purpose != "fixture" || p.Account != "" || !p.Setup || !p.CanRemember {
				t.Error("approval fields lost")
			}
			return "remember"
		case "qr":
			if len(p.Image) != 70000 {
				t.Error("incomplete image")
			}
			if cancelQR {
				p.Cancel()
			}
		case "closed":
			if p.Image != "" || p.Account != "" {
				t.Error("closed retained private data")
			}
		}
		return "ok"
	}
	snapshot := &App{Store: root.Store}
	snapshot.ReadOptions(root)
	reader, err := snapshot.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, op := range []string{"game-install", "account-login", "account-download", "collection-create", "collection-add", "collection-remove", "details"} {
		t.Run(op, func(t *testing.T) {
			cancelQR = op == "account-download"
			stages = nil
			parent := reader.playerContext(context.Background())
			ctx, cancel := context.WithTimeout(parent, 30*time.Second)
			defer cancel()
			cmd := testhide.Cmd(exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSteamPromptChild$", "--", "prompt-fixture", op, reader.workshopLoginPath()))
			cmd.Dir = t.TempDir()
			err := runConnector(ctx, cancel, cmd, op, map[string]any{"op": op}, func(e connectorEvent) {
				if e.Stage != "login" {
					t.Error("private event reached observer")
				}
				stages = append(stages, "receipt")
			})
			want := "approval qr qr-end receipt closed"
			var wantErr error
			if cancelQR {
				want, wantErr = "approval qr closed", context.Canceled
			} else if op == "details" {
				want = "receipt"
			}
			if err != wantErr || strings.Join(stages, " ") != want || parent.Err() != nil {
				t.Errorf("stages %v, error %v", stages, err)
			}
		})
	}
}

// Only literal choices can cross stdin. QR notifications never write a line.
func TestSteamPromptReplies(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, reply := range []string{"once", "remember", "saved", "forget", "cancel", "saved\nonce", " once", "OK", "", "ok"} {
		login := playerLogin{prompt: func(context.Context, SteamPrompt) string { return reply }}
		var out strings.Builder
		want := reply
		switch reply {
		case "saved\nonce", " once", "OK", "", "ok":
			want = "cancel"
		}
		if !login.handle(ctx, cancel, &out, []byte(`{"stage":"approval","account":"fixture"}`)) || out.String() != want+"\n" {
			t.Error("expected one literal choice")
		}
		out.Reset()
		for _, line := range []string{`{"stage":"qr"}`, `{"stage":"qr-end"}`} {
			if login.handle(ctx, cancel, &out, []byte(line)) != (reply == "ok") || out.Len() != 0 {
				t.Error("unexpected QR acknowledgement")
			}
		}
	}
	data, err := json.Marshal(SteamPrompt{Stage: "approval", Cancel: cancel})
	if err != nil || !strings.Contains(string(data), `"Stage":"approval"`) || strings.Contains(string(data), "Cancel") {
		t.Error("unexpected GUI prompt encoding")
	}
}
