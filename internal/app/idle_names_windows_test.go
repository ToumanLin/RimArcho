package app

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func BenchmarkIdleProcessNames(b *testing.B) {
	names := make([][]uint16, 512)
	for i := range names {
		names[i], _ = windows.UTF16FromString([]string{"System", "SyntheticWorker.exe", "Example Helper.exe", "RenderingHost.exe"}[i%4])
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, name := range names {
			if isGameExe(name) {
				b.Fatal("unexpected game")
			}
		}
	}
}

func TestIdleGamePrefix(t *testing.T) {
	for _, s := range []string{"", "rimworl", "RimWorld", "RIMworldWin64.exe", "RimWorld-\u30b2.exe", "R\u0130mWorld.exe", "RimWord.exe", "äimworld.exe", "\uff32imWorld.exe", "OtherRimWorld.exe"} {
		name, err := windows.UTF16FromString(s)
		if err != nil {
			t.Fatal(err)
		}
		if isGameExe(name) != strings.HasPrefix(strings.ToLower(s), "rimworld") {
			t.Errorf("wrong prefix match for %q", s)
		}
	}
}
