package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// 11 §3 "Password prompt" on Linux: the CLI reads the SteamCMD password from its terminal with
// echo off, hands it to SteamCMD's password prompt once, and leaves a Steam Guard code to the
// player. A synthetic pseudo-terminal stands in for the player's.
func TestRule11LinuxCLIReadsPasswordWithoutEcho(t *testing.T) {
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skip("no pseudo-terminals:", err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	defer master.Close()
	unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0)
	n, _ := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer slave.Close()
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = slave, slave
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
	p := newCLIPrompter()
	if p == nil {
		t.Fatal("no prompter on a terminal")
	}
	echoed := make(chan string, 1)
	go func() {
		var all strings.Builder
		buf := make([]byte, 256)
		master.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			k, err := master.Read(buf)
			all.Write(buf[:k])
			if err != nil || strings.Contains(all.String(), "\n") {
				echoed <- all.String()
				return
			}
		}
	}()
	asked := false
	go func() {
		time.Sleep(100 * time.Millisecond)
		master.Write([]byte("synthetic-pässwort\n"))
	}()
	p.ask(func() { asked = true })
	if !asked {
		t.Fatal("the prompt was not shown")
	}
	if out := <-echoed; strings.Contains(out, "pässwort") {
		t.Fatalf("the password was echoed: %q", out)
	}
	if s := p.Secret(context.Background(), "guard"); s != nil {
		t.Fatal("a Steam Guard code is the player's to type")
	}
	s := p.Secret(context.Background(), "password")
	if s.Empty() {
		t.Fatal("the password read was not handed to SteamCMD's prompt")
	}
	s.Wipe()
	if again := p.Secret(context.Background(), "password"); again != nil {
		t.Fatal("the password was handed over twice")
	}
	if tm, _ := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS); tm.Lflag&unix.ECHO == 0 {
		t.Fatal("echo stayed off after the read")
	}
}
