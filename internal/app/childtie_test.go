//go:build windows || linux

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 05 §5.4: a decompiler run ends with RimArcho, also when it is killed (an AI client that
// closes archo mcp): nothing goes on using the processor.
func TestHelperEndsWithKilledParent(t *testing.T) {
	const role = "RIMARCHO_TEST_TIE"
	file := os.Getenv(role + "_FILE")
	child := func(as, file string) *exec.Cmd {
		cmd := hide.Cmd(exec.Command(os.Args[0], "-test.run=^TestHelperEndsWithKilledParent$"))
		cmd.Env = append(os.Environ(), role+"="+as, role+"_FILE="+file)
		return cmd
	}
	switch os.Getenv(role) {
	case "parent":
		c := child("helper", file)
		if startTied(c) == nil {
			os.WriteFile(file+".tied", nil, 0o600)
			_ = c.Wait()
		}
		return
	case "helper":
		os.WriteFile(file+".tmp", []byte(strconv.Itoa(os.Getpid())), 0o600)
		os.Rename(file+".tmp", file)
		for i := 0; i < 600; i++ { // a beat the test can watch
			os.WriteFile(file+".beat", []byte(fmt.Sprint(i)), 0o600)
			time.Sleep(50 * time.Millisecond)
		}
		return
	}
	file = filepath.Join(t.TempDir(), "pid")
	parent := child("parent", file)
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		_, beats := os.Stat(file + ".beat")
		if _, tied := os.Stat(file + ".tied"); beats == nil && tied == nil {
			break
		}
		if time.Now().After(deadline) {
			parent.Process.Kill()
			t.Fatal("the helper did not start")
		}
	}
	parent.Process.Kill()
	parent.Wait()
	beat := func() string { b, _ := os.ReadFile(file + ".beat"); return string(b) }
	for deadline := time.Now().Add(10 * time.Second); ; {
		was := beat()
		time.Sleep(400 * time.Millisecond)
		if was != "" && beat() == was {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the helper outlived its killed parent")
		}
	}
}
