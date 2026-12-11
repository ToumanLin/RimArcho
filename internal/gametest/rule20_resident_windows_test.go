package gametest

import (
	"bufio"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 20 §2 "Resident sessions": a test game dies with the archo process that started it, however
// that process ends: killed here, a test game is gone at once (a job object kills it), so no
// game outlives its owner.
func TestRule20GameDiesWithItsOwner(t *testing.T) {
	if os.Getenv("ARCHO_OWNER_HELPER") == "owner" {
		game := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule20GameDiesWithItsOwner$"))
		game.Env = append(os.Environ(), "ARCHO_OWNER_HELPER=game")
		if game.Start() != nil || tieToOwner(game.Process.Pid) != nil {
			os.Exit(3)
		}
		os.Stdout.WriteString(strconv.Itoa(game.Process.Pid) + "\n")
		time.Sleep(time.Minute)
		return
	}
	if os.Getenv("ARCHO_OWNER_HELPER") == "game" {
		time.Sleep(time.Minute)
		return
	}
	t.Parallel()
	owner := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule20GameDiesWithItsOwner$"))
	owner.Env = append(os.Environ(), "ARCHO_OWNER_HELPER=owner")
	out, _ := owner.StdoutPipe()
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	pid, convErr := strconv.Atoi(trimLine(line))
	if err != nil || convErr != nil {
		owner.Process.Kill()
		t.Fatalf("the owner did not start its game: %q %v", line, err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	owner.Process.Kill()
	owner.Wait()
	if ev, _ := windows.WaitForSingleObject(h, 10_000); ev != windows.WAIT_OBJECT_0 {
		t.Fatalf("game %d still runs after its owner was killed", pid)
	}
}

func trimLine(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
