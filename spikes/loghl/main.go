// Command loghl scores RimArcho's own log attribution (no agent) on given items of the
// labelled benchmark (spikes/corpuslabel, corpuslabel/3) in about a minute, in parallel, so
// that attribution rules can be tried round after round
// (docs/research/2026-12-30_log-attribution-hl.md).
//
//	split  draw tune and select from the dev items (seeded, class-stratified, linked items together)
//	snap   per research home: analyse each item's mod list once and keep that analysis
//	run    all homes in parallel: attribute every item's log with this build, then score
//	attr   one home's part of run (started by run)
//	packets evidence for labellers of new items (no attribution runs)
//	cmp    two runs: items gained and lost, in total and per class
//	fresh  one home: analyse each unlabelled log's list, attribute, keep no analysis; with -old
//	       the other build answers the same log on the same analysis (run "<run>-old")
//
// The Def/Patch/Harmony analysis of a list takes seconds and does not depend on the
// attribution rules, so snap keeps it: the analysis row, and the content_state rows that
// differ from the home's first ones. attr puts an item's rows back and runs AnalyzeLog on a
// new App, which then finds a fresh analysis. A build that changes internal/analyze needs
// new snapshots.
//
// -bench 17 scores the RimWorld 1.7 set instead: the same files under <root>/v17 (tasks/,
// tasks.jsonl, heldout.txt, split.json), where "tune" is its learn side, "heldout" its closed
// side, and share.json holds each class's share of all clusters for a weighted total.
//
// Closed sets stay closed: per-item lines are printed for tune only, and held-out items are
// refused without -final.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type config struct {
	Root   string // work folder: h<k>/{home,ud}, runs/<run>/<item>.json, split.json
	Corpus string // hugslogs folder (raw/<gist>.txt)
	Tasks  string // agenteval task files (no answers)
	Gold   string // tasks.jsonl
	Held   string // heldout.txt
	Extra  string // optional JSON lines of unlabelled items {"id","gist","game"}
	Slots  int
	base   string // -root as given
	bench  string // "" = v3 (1.6), "17" = the RimWorld 1.7 set
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: loghl split|snap|run|attr|fresh|cmp|packets [flags]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	kb := fs.String("kb", `D:\Game\RimModManager_Upgrade`, "folder of corpus-kb, agenteval and RimArcho-corpus")
	var c config
	fs.StringVar(&c.Root, "root", `D:\RimArcho-test\hl-logs`, "work folder")
	fs.StringVar(&c.Extra, "extra", "", "JSON lines of unlabelled items (set extra)")
	fs.IntVar(&c.Slots, "slots", 8, "research homes")
	set := fs.String("set", "tune", "tune, select, dev, heldout or extra")
	name := fs.String("run", "", "run name")
	vs := fs.String("vs", "", "cmp: the earlier run")
	slot := fs.Int("slot", 0, "snap, attr: home number")
	old := fs.String("old", "", "fresh: the other build of loghl")
	final := fs.Bool("final", false, "allow the held-out set")
	items := fs.Bool("items", false, "run, cmp: one line per item (tune only)")
	noRun := fs.Bool("score", false, "run: score the stored answers again without attributing")
	seed := fs.Uint64("seed", 20261230, "split: seed")
	only := fs.String("ids", "", "comma-separated item ids")
	fs.StringVar(&c.bench, "bench", "", `"17": the RimWorld 1.7 set under <root>/v17`)
	fs.Parse(os.Args[2:])
	c.base = c.Root
	c.Corpus = filepath.Join(*kb, "RimArcho-corpus", "hugslogs")
	c.Tasks = filepath.Join(*kb, "agenteval", "tasks-v3")
	c.Gold = filepath.Join(*kb, "corpus-kb", "labels", "v3", "tasks.jsonl")
	c.Held = filepath.Join(*kb, "corpus-kb", "labels", "v3", "heldout.txt")
	if c.bench != "" {
		c.Root = filepath.Join(c.Root, "v"+c.bench)
		given := false
		fs.Visit(func(f *flag.Flag) { given = given || f.Name == "slots" })
		if !given {
			c.Slots = 4
		}
		c.Tasks, c.Gold, c.Held = filepath.Join(c.Root, "tasks"), filepath.Join(c.Root, "tasks.jsonl"), filepath.Join(c.Root, "heldout.txt")
	}
	err := func() error {
		if *set == "heldout" && !*final {
			return fmt.Errorf("the held-out set is closed (-final opens it, once)")
		}
		if *items && *set != "tune" {
			return fmt.Errorf("-items only for the tune set")
		}
		switch os.Args[1] {
		case "packets":
			return packets(filepath.Join(c.base, *name))
		case "split":
			return split(&c, *seed)
		case "snap", "attr", "fresh":
			ids, err := c.ids(*set)
			if err != nil {
				return err
			}
			if *only != "" {
				keep := strings.Split(*only, ",")
				ids = slices.DeleteFunc(ids, func(id string) bool { return !slices.Contains(keep, id) })
			}
			if os.Args[1] == "snap" {
				return snap(&c, *slot, ids)
			}
			if os.Args[1] == "fresh" {
				return fresh(&c, *slot, *name, *old, *set, ids)
			}
			return attr(&c, *slot, *name, ids)
		case "run":
			if !*noRun {
				t := time.Now()
				if err := runAll(&c, *set, *name, *only, *final); err != nil {
					return err
				}
				fmt.Printf("attributed in %s\n", time.Since(t).Round(time.Second))
			}
			if *set == "extra" {
				return nil
			}
			return score(&c, *set, *name, *items)
		case "cmp":
			return compare(&c, *set, *vs, *name, *items)
		}
		return fmt.Errorf("unknown command %q", os.Args[1])
	}()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// runAll starts one attr child per home.
func runAll(c *config, set, name, only string, final bool) error {
	if name == "" || strings.ContainsAny(name, `/\.`) {
		return fmt.Errorf("bad -run %q", name)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	errs := make([]error, c.Slots)
	var wg sync.WaitGroup
	for k := range c.Slots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			args := []string{"attr", "-slot", fmt.Sprint(k), "-slots", fmt.Sprint(c.Slots), "-root", c.base, "-bench", c.bench, "-set", set, "-run", name, "-ids", only, "-extra", c.Extra}
			if final {
				args = append(args, "-final")
			}
			cmd := exec.Command(exe, args...)
			cmd.Env = append(os.Environ(), "RIMARCHO_HOME="+c.home(k))
			if out, err := cmd.CombinedOutput(); err != nil {
				errs[k] = fmt.Errorf("home %d: %v: %s", k, err, tail(string(out), 600))
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func tail(s string, n int) string {
	if len(s) > n {
		s = "…" + s[len(s)-n:]
	}
	return s
}

func (c *config) home(k int) string { return filepath.Join(c.Root, fmt.Sprintf("h%d", k), "home") }
func (c *config) ud(k int) string   { return filepath.Join(c.Root, fmt.Sprintf("h%d", k), "ud") }

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
