package app

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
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
	for _, op := range []string{"account-login", "account-download", "collection-create", "collection-add", "collection-remove", "details"} {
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
