//go:build windows

// The spike measures CPU time with GetProcessTimes: Windows only.

package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/harmony"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestSlow34Save is opt-in (SLOW34_SAVE=1): the save of the 2026-12-04 11:38 report's shape
// (814 Mods, 578 enabled, 599 read again, 682 DLLs, 13,548 Harmony patches) after a first
// save of the same library under older keys, with SLOW34_LOAD naming what another
// connection does meanwhile: none, reader (one read transaction open for the whole save),
// writer (write transactions of SLOW34_HOLD ms back to back, as a second chunked writer),
// small (a one-row write every 50 ms). SLOW34_SCALE multiplies every row count.
func TestSlow34Save(t *testing.T) {
	if os.Getenv("SLOW34_SAVE") == "" {
		t.Skip("SLOW34_SAVE=1")
	}
	scale := envInt("SLOW34_SCALE", 1)
	mods, enabled, read, dlls := envInt("SLOW34_MODS", 814), envInt("SLOW34_ENABLED", 578), envInt("SLOW34_READ", 599), envInt("SLOW34_DLLS", 682)
	defsPer, typesPer, patches, patchFacts, findings := 200*scale, 150*scale, envInt("SLOW34_HPATCHES", 13548)*scale, envInt("SLOW34_PFACTS", 3307)*scale, envInt("SLOW34_FINDINGS", 3000)*scale
	e := testkit.New(t)
	e.MustRun("env", "add", "bench", "--game", e.Game, "--user-data", e.UserData)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	s := e.App.Store
	s.MM = "1.7"
	if p := os.Getenv("SLOW34_PRAGMA"); p != "" {
		if _, err := s.DB.Exec(p); err != nil {
			t.Fatal(err)
		}
	}
	tx, _ := s.DB.Begin()
	tx.Exec(`INSERT INTO source(id,game_id,kind,label,root,status) VALUES('bench-src','','extra','bench',?,'ok')`, e.Root)
	ids := make([]string, mods)
	for i := range ids {
		ids[i] = fmt.Sprintf("synthetic-instance-%08d", i)
		if _, err := tx.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen) VALUES(?,'',?,'bench-src',?,'live',1,1)`, ids[i], ids[i], fmt.Sprintf("mod-%04d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	output := func(round int) *analyze.Output {
		out := &analyze.Output{Content: map[string]*analyze.ContentState{}, NewDefs: map[string][]analyze.DefFact{}}
		for i, id := range ids {
			key := "k0"
			if round == 0 || i < read {
				key = fmt.Sprintf("k%d", round)
			}
			cs := &analyze.ContentState{Key: key, Folders: []string{"/mods/" + id}, DefFiles: 20}
			if i < enabled {
				cs.AssemblyKey = "dll" + key
			}
			out.Content[id] = cs
			if round == 0 || i < read {
				fs := make([]analyze.DefFact, defsPer)
				for j := range fs {
					fs[j] = analyze.DefFact{Type: "ThingDef", DefName: fmt.Sprintf("Def_%d_%d_%d", round, i, j), Name: fmt.Sprintf("N_%d_%d", i, j%7),
						Parent: "BaseThing", File: fmt.Sprintf("1.7/Defs/F%d.xml", j%20), Line: j + 2}
				}
				out.NewDefs[id] = fs
			}
		}
		for d := range dlls {
			if patches/dlls == 0 {
				break
			}
			inst := ids[d%enabled]
			a := &harmony.Assembly{UsesHarm: true, IDs: []string{fmt.Sprintf("syn.harmony.%d", d)}}
			for k := range typesPer {
				a.Types = append(a.Types, fmt.Sprintf("Syn%d.Namespace.Type%d", d, k))
			}
			for k := range patches / dlls {
				a.Patches = append(a.Patches, harmony.Patch{PatchType: fmt.Sprintf("Syn%d.Patches.P%d", d, k), PatchMethod: "Postfix", Kind: "postfix",
					TargetType: fmt.Sprintf("RimWorld.Target%d", (d*31+k)%2000), TargetMethod: fmt.Sprintf("Method%d", k%50)})
			}
			out.Assemblies = append(out.Assemblies, &analyze.AssemblyFacts{Instance: inst, File: fmt.Sprintf("1.7/Assemblies/A%d.dll", d), Assembly: a})
		}
		for k := range patchFacts {
			out.Patches = append(out.Patches, &analyze.PatchFact{Instance: ids[k%enabled], Seq: k, File: "1.7/Patches/P.xml", Line: k, Class: "PatchOperationAdd",
				XPath: fmt.Sprintf(`Defs/ThingDef[defName="Def_%d"]/comps`, k), Desc: "PatchOperationAdd(...)", Result: analyze.ResultOK, Hits: 1, Targets: []string{fmt.Sprintf("ThingDef/Def_%d", k)}})
		}
		for k := range findings {
			out.Findings = append(out.Findings, &finding.Finding{Code: "patch.no-match", Severity: finding.Warning, Layer: "patch", Key: fmt.Sprintf("k%d|%d", round, k),
				Subjects: []string{finding.Inst(ids[k%enabled])}, Claim: fmt.Sprintf("synthetic finding %d", k)})
		}
		return out
	}
	save := func(round int) {
		out := output(round)
		c0 := cpu()
		begin := time.Now()
		if _, err := s.SaveAnalysis(st.Ix.Env.ID, "bench", fmt.Sprintf("bench-%d", round), "1.7", []string{"bench"}, out, e.App.Now(), e.App.Now()); err != nil {
			panic(fmt.Sprintf("%v after %v", err, time.Since(begin).Round(time.Millisecond)))
		}
		wall := time.Since(begin)
		cpuSave := cpu() - c0
		wal := fileSize(s.Path + "-wal")
		t1 := time.Now()
		s.TruncateWAL()
		t.Logf("SAVE round %d: save %v (CPU %v), WAL %d MB before truncate, truncate %v, db %d MB", round, wall.Round(time.Millisecond), cpuSave.Round(time.Millisecond),
			wal>>20, time.Since(t1).Round(time.Millisecond), fileSize(s.Path)>>20)
	}
	save(0)
	load := os.Getenv("SLOW34_LOAD")
	stop := make(chan bool)
	var wg sync.WaitGroup
	var other *sql.DB
	stats := struct {
		sync.Mutex
		n            int
		waited, held time.Duration
		busy         int
	}{}
	if load != "" && load != "none" {
		other, err = sql.Open("sqlite", "file:"+filepath.ToSlash(s.Path)+"?_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_txlock=immediate")
		if err != nil {
			t.Fatal(err)
		}
		other.SetMaxOpenConns(1)
		other.Exec(`CREATE TABLE IF NOT EXISTS slow34_other(x INTEGER)`)
		hold := time.Duration(envInt("SLOW34_HOLD", 500)) * time.Millisecond
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch load {
			case "reader":
				ctx := context.Background()
				c, _ := other.Conn(ctx)
				defer c.Close()
				c.ExecContext(ctx, `BEGIN DEFERRED`)
				var n int
				c.QueryRowContext(ctx, `SELECT count(*) FROM def_fact`).Scan(&n)
				<-stop
				c.ExecContext(ctx, `COMMIT`)
			case "writer", "small":
				for {
					select {
					case <-stop:
						return
					default:
					}
					w0 := time.Now()
					tx, err := other.Begin()
					if err != nil {
						stats.Lock()
						stats.busy++
						stats.Unlock()
						continue
					}
					waited := time.Since(w0)
					tx.Exec(`INSERT INTO slow34_other VALUES(1)`)
					h0 := time.Now()
					if load == "writer" {
						time.Sleep(hold)
					}
					tx.Commit()
					stats.Lock()
					stats.n++
					stats.waited += waited
					stats.held += time.Since(h0)
					stats.Unlock()
					if load == "small" {
						time.Sleep(50 * time.Millisecond)
					} else {
						time.Sleep(time.Duration(envInt("SLOW34_GAP", 1)) * time.Millisecond)
					}
				}
			}
		}()
		time.Sleep(100 * time.Millisecond)
	}
	if err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		save(1)
		return nil
	}(); err != nil {
		t.Log("SAVE round 1 failed:", err)
	}
	close(stop)
	wg.Wait()
	if other != nil {
		other.Close()
		t.Logf("other connection (%s): %d transactions, waited %v, held %v, busy errors %d", load, stats.n, stats.waited.Round(time.Millisecond), stats.held.Round(time.Millisecond), stats.busy)
	}
	var rows [5]int
	for i, tb := range []string{"def_fact", "type_fact", "harmony_fact", "patch_fact", "finding"} {
		s.DB.QueryRow(`SELECT count(*) FROM ` + tb).Scan(&rows[i])
	}
	t.Logf("rows now: def %d, type %d, harmony %d, patch %d, finding %d", rows[0], rows[1], rows[2], rows[3], rows[4])
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}

func fileSize(p string) int64 {
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return fi.Size()
}

// cpu is this process's user + kernel time.
func cpu() time.Duration {
	h, _ := syscall.GetCurrentProcess()
	var c, e, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	return time.Duration((k.Nanoseconds() + u.Nanoseconds()))
}
