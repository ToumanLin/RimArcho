// Spike: time the slowest patch operations of a list of real Mod folders, in load order,
// without a store (#52: one operation of a CE patch Mod took 9.9 s). Read-only.
//
//	go run ./spikes/op52 -mm 1.7 <mod dir> <mod dir> …
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/scan"
)

func main() {
	mm := flag.String("mm", "1.7", "game version")
	runs := flag.Int("runs", 3, "runs")
	flag.Parse()
	var mods []*analyze.Mod
	for i, d := range flag.Args() {
		official := strings.Contains(strings.ToLower(d), `\data\`)
		decl := scan.ReadDecl(d, official)
		pkg := strings.TrimSuffix(strings.ToLower(decl.PackageID), "_steam")
		mods = append(mods, &analyze.Mod{Instance: fmt.Sprint("m", i), Dir: d, Pkg: pkg, Name: filepath.Base(d), Decl: decl, Pos: i + 1, SnapHash: []byte(d)})
	}
	for r := 0; r < *runs; r++ {
		t0 := time.Now()
		out, err := analyze.Run(analyze.Input{Mods: mods, MM: *mm, Workers: 8})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		s := out.Stats
		fmt.Printf("run %d: %v, patches %d ms (sim %d), ops %d, failed %d, slow ops %d\n", r, time.Since(t0).Round(time.Millisecond), s.PatchMs, s.PatchSimMs, len(out.Patches), s.Failed, s.SlowOps)
		for _, o := range s.SlowestOps[:min(5, len(s.SlowestOps))] {
			fmt.Printf("  %6d ms  %s %s ops %d slow %v %.140s\n", o.Dur.Milliseconds(), o.Pkg, o.File, o.Ops, o.SlowDur.Round(time.Millisecond), o.SlowXPath)
		}
	}
}
