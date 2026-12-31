package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
)

// item is one error cluster of one log (no answer). Extra items have no cluster: every
// cluster of their log is recorded.
type item struct {
	ID       string `json:"id"`
	Gist     string `json:"gist"`
	Game     string `json:"game"`
	Key      string `json:"key"`
	Template string `json:"template"`
}

// answer is what a run stores per item.
type answer struct {
	Item     string    `json:"item"`
	Found    bool      `json:"found"`
	Fresh    bool      `json:"fresh"` // the kept analysis was current: nothing was analysed again
	MS       int64     `json:"ms"`
	Err      string    `json:"err,omitempty"`
	Cluster  *cluster  `json:"cluster,omitempty"`
	Clusters []cluster `json:"clusters,omitempty"` // extra items
}

type cluster struct {
	Key     string   `json:"key"`
	Tpl     string   `json:"tpl"`
	Class   string   `json:"class"`
	Count   int      `json:"count"`
	Conf    string   `json:"conf"`
	Attr    []named  `json:"attr"`
	Details []string `json:"details,omitempty"`
}

type named struct {
	Pkg      string   `json:"pkg"`
	Role     string   `json:"role"`
	Evidence []string `json:"ev"`
}

func (c *config) slotOf(id string) int {
	h := fnv.New32a()
	h.Write([]byte(id))
	return int(h.Sum32() % uint32(c.Slots))
}

// items reads the items of ids that belong to home k (k < 0: all).
func (c *config) items(ids []string, k int) ([]item, error) {
	extra := map[string]item{}
	if c.Extra != "" {
		b, err := os.ReadFile(c.Extra)
		if err != nil {
			return nil, err
		}
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var it item
			if err := json.Unmarshal([]byte(l), &it); err != nil {
				return nil, err
			}
			extra[it.ID] = it
		}
	}
	var out []item
	for _, id := range ids {
		if k >= 0 && c.slotOf(id) != k {
			continue
		}
		it, ok := extra[id]
		if !ok {
			if err := readJSON(filepath.Join(c.Tasks, id+".json"), &it); err != nil {
				return nil, err
			}
		}
		out = append(out, it)
	}
	return out, nil
}

var modLineRe = regexp.MustCompile(`\(([^()\s]+)\)((?:\[[a-z]+:[^\]]*\])*): (.*)$`)

// loadLog makes a HugsLib upload the home's mod list and Player.log.
func loadLog(c *config, ud string, it item) (string, error) {
	// The weekly job deletes old raw logs from the corpus; the benchmark's were taken from
	// its git history into <root>/raw.
	b, err := os.ReadFile(filepath.Join(c.Root, "raw", it.Gist+".txt"))
	if os.IsNotExist(err) {
		b, err = os.ReadFile(filepath.Join(c.Corpus, "raw", it.Gist+".txt"))
	}
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	head, body, ok := strings.Cut(text, "\nLog file contents:\n")
	if !ok {
		i := strings.Index(text, "\n=== Waylith log ===\n")
		if i < 0 {
			return "", fmt.Errorf("no log section")
		}
		head, body = text[:i], text[i+1:]
	}
	var mods strings.Builder
	_, rest, _ := strings.Cut(head, "Loaded mods:\n")
	for _, l := range strings.Split(rest, "\n") {
		if strings.HasPrefix(l, "Active Harmony patches:") || strings.HasPrefix(l, "Platform information:") {
			break
		}
		if m := modLineRe.FindStringSubmatch(l); m != nil {
			mods.WriteString("    <li>" + strings.ToLower(m[1]) + "</li>\n")
		}
	}
	if mods.Len() == 0 {
		return "", fmt.Errorf("no mod list in the upload")
	}
	cfg := "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<ModsConfigData>\n  <version>" + it.Game + "</version>\n  <activeMods>\n" + mods.String() + "  </activeMods>\n</ModsConfigData>\n"
	if err := os.WriteFile(env.ModsConfigPath(ud), []byte(cfg), 0o644); err != nil {
		return "", err
	}
	path := filepath.Join(ud, "Player.log")
	return path, os.WriteFile(path, []byte(body), 0o644)
}

func openHome(home string) (*app.App, error) {
	os.Setenv("RIMARCHO_HOME", home)
	a, err := app.Open(home)
	if err != nil {
		return nil, err
	}
	a.AnalyzeRunner = app.InProcessAnalyze
	return a, nil
}

const contentCols = `instance_id, game_mm, content_key, folders, def_files, patch_files, parse_errors, def_set_id, dll_set_id`

// snapSchema: hl_base is content_state as it was before the first snapshot, hl_content the
// rows of each item that differ from it (gone: the item has no such row), hl_item the kept
// analysis. The kept sets are pinned by rows of analysis_stage_content on analyses that
// never expire, so that the store's cleanup leaves them.
const snapSchema = `
CREATE TABLE IF NOT EXISTS hl_item(item TEXT PRIMARY KEY, analysis_id INTEGER NOT NULL, game_id TEXT NOT NULL, finished_at INTEGER NOT NULL, ms INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS hl_cur(item TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS hl_content(item TEXT NOT NULL, gone INTEGER NOT NULL, ` + contentCols + `, PRIMARY KEY(item, instance_id, game_mm)) WITHOUT ROWID;
`

const neverExpires = 4000000000

func snap(c *config, k int, ids []string) error {
	its, err := c.items(ids, k)
	if err != nil {
		return err
	}
	a, err := openHome(c.home(k))
	if err != nil {
		return err
	}
	exec := func(q string, args ...any) error { _, err := a.Store.DB.Exec(q, args...); return err }
	if err := exec(snapSchema); err != nil {
		return err
	}
	var based int
	a.Store.DB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name='hl_base'`).Scan(&based)
	if based == 0 {
		// The home's sources first: a new analyzer version writes every content row again.
		if _, err := a.Scan(false); err != nil {
			return err
		}
		if len(its) > 0 {
			if _, err := loadLog(c, c.ud(k), its[0]); err != nil {
				return err
			}
			if _, err := a.EnsureAnalysis(nil); err != nil {
				return err
			}
		}
		for _, q := range []string{
			`CREATE TABLE hl_base AS SELECT ` + contentCols + ` FROM content_state`,
			`CREATE UNIQUE INDEX hl_base_key ON hl_base(instance_id, game_mm)`,
			`INSERT INTO analysis(id,game_id,run_key,game_mm,version,started_at,finished_at,publication) SELECT max(id)+1,'hl:base','hl','',0,0,` + fmt.Sprint(neverExpires) + `,0 FROM analysis`,
			`INSERT INTO analysis_stage_content SELECT (SELECT id FROM analysis WHERE game_id='hl:base'),instance_id,content_key,folders,def_files,patch_files,parse_errors,def_set_id,dll_set_id FROM hl_base GROUP BY instance_id`,
		} {
			if err := exec(q); err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
		}
	}
	a.Close()
	for n, it := range its {
		var have int
		start := time.Now()
		a, err := openHome(c.home(k))
		if err != nil {
			return err
		}
		a.Store.DB.QueryRow(`SELECT count(*) FROM hl_item i JOIN analysis a ON a.id=i.analysis_id WHERE i.item=?`, it.ID).Scan(&have)
		if have > 0 {
			a.Close()
			continue
		}
		// a kept analysis that the store's cleanup took: again
		if err := exec2(a, `DELETE FROM hl_item WHERE item='`+it.ID+`'`, `DELETE FROM hl_content WHERE item='`+it.ID+`'`); err != nil {
			a.Close()
			return err
		}
		err = func() error {
			if _, err := loadLog(c, c.ud(k), it); err != nil {
				return err
			}
			if err := park(a); err != nil {
				return err
			}
			s, err := a.EnsureAnalysis(nil)
			if err != nil {
				return err
			}
			tx, err := a.Store.DB.Begin()
			if err != nil {
				return err
			}
			defer tx.Rollback()
			id := s.Run.ID
			for _, q := range []struct {
				q    string
				args []any
			}{
				{`INSERT INTO hl_item SELECT ?,id,game_id,finished_at,? FROM analysis WHERE id=?`, []any{it.ID, time.Since(start).Milliseconds(), id}},
				{`UPDATE analysis SET game_id=?, publication=0, finished_at=? WHERE id=?`, []any{"hl:" + it.ID, neverExpires, id}},
				{`INSERT INTO hl_content SELECT ?,0,` + contentCols + ` FROM content_state c WHERE NOT EXISTS(SELECT 1 FROM hl_base b WHERE b.instance_id=c.instance_id AND b.game_mm=c.game_mm
				  AND b.content_key=c.content_key AND b.folders=c.folders AND b.def_set_id=c.def_set_id AND b.dll_set_id IS c.dll_set_id AND b.parse_errors=c.parse_errors AND b.patch_files=c.patch_files AND b.def_files=c.def_files)`, []any{it.ID}},
				{`INSERT INTO hl_content SELECT ?,1,` + contentCols + ` FROM hl_base b WHERE NOT EXISTS(SELECT 1 FROM content_state c WHERE b.instance_id=c.instance_id AND b.game_mm=c.game_mm)`, []any{it.ID}},
				{`INSERT OR IGNORE INTO analysis_stage_content SELECT ?,instance_id,content_key,folders,def_files,patch_files,parse_errors,def_set_id,dll_set_id FROM hl_content WHERE item=? AND gone=0`, []any{id, it.ID}},
			} {
				if _, err := tx.Exec(q.q, q.args...); err != nil {
					return fmt.Errorf("%s: %w", q.q, err)
				}
			}
			return tx.Commit()
		}()
		a.Close()
		if err != nil {
			fmt.Printf("%d/%d %s error: %v\n", n+1, len(its), it.ID, err)
			continue
		}
		fmt.Printf("%d/%d %s %s\n", n+1, len(its), it.ID, time.Since(start).Round(time.Millisecond))
	}
	return nil
}

// park pins the current item's analysis again before the home gets other lists' analyses, and
// marks every content row as another list's.
func park(a *app.App) error {
	return exec2(a,
		fmt.Sprintf(`UPDATE analysis SET game_id='hl:'||(SELECT item FROM hl_cur), publication=0, finished_at=%d WHERE id=(SELECT analysis_id FROM hl_item WHERE item=(SELECT item FROM hl_cur))`, neverExpires),
		`DELETE FROM hl_cur`, `INSERT INTO hl_cur VALUES('?')`)
}

func exec2(a *app.App, qs ...string) error {
	for _, q := range qs {
		if _, err := a.Store.DB.Exec(q); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// restore makes it's kept analysis and content rows the home's current ones.
func restore(a *app.App, it item) error {
	tx, err := a.Store.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	do := func(q string, args ...any) {
		if err == nil {
			if _, err = tx.Exec(q, args...); err != nil {
				err = fmt.Errorf("%s: %w", q, err)
			}
		}
	}
	var cur string
	tx.QueryRow(`SELECT item FROM hl_cur`).Scan(&cur)
	if cur == it.ID {
		return nil
	}
	if cur == "" || cur == "?" { // after snap: every row may be another list's
		do(`DELETE FROM content_state`)
		do(`INSERT INTO content_state(` + contentCols + `) SELECT ` + contentCols + ` FROM hl_base`)
	} else {
		do(`DELETE FROM content_state WHERE (instance_id,game_mm) IN (SELECT instance_id,game_mm FROM hl_content WHERE item=?)`, cur)
		do(`INSERT INTO content_state(`+contentCols+`) SELECT `+contentCols+` FROM hl_base WHERE (instance_id,game_mm) IN (SELECT instance_id,game_mm FROM hl_content WHERE item=?)`, cur)
	}
	do(`DELETE FROM content_state WHERE (instance_id,game_mm) IN (SELECT instance_id,game_mm FROM hl_content WHERE item=?)`, it.ID)
	do(`INSERT INTO content_state(`+contentCols+`) SELECT `+contentCols+` FROM hl_content WHERE item=? AND gone=0`, it.ID)
	do(`UPDATE analysis SET game_id='hl:'||?, publication=0, finished_at=? WHERE id=(SELECT analysis_id FROM hl_item WHERE item=?)`, cur, neverExpires, cur)
	do(`UPDATE analysis SET game_id=(SELECT game_id FROM hl_item WHERE item=?1), finished_at=(SELECT finished_at FROM hl_item WHERE item=?1), publication=1
	    WHERE id=(SELECT analysis_id FROM hl_item WHERE item=?1)`, it.ID)
	do(`DELETE FROM hl_cur`)
	do(`INSERT INTO hl_cur VALUES(?)`, it.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func attr(c *config, k int, run string, ids []string) error {
	its, err := c.items(ids, k)
	if err != nil {
		return err
	}
	dir := filepath.Join(c.Root, "runs", run)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, it := range its {
		start := time.Now()
		r := &answer{Item: it.ID}
		if err := attrOne(c, k, it, r); err != nil {
			r.Err = err.Error()
		}
		r.MS = time.Since(start).Milliseconds()
		b, _ := json.MarshalIndent(r, "", " ")
		if err := os.WriteFile(filepath.Join(dir, it.ID+".json"), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// fresh attributes the items of home k on a new analysis each, which the home then drops as it
// drops any old one. The build old, when given, answers each item right after, on the same
// analysis. hl_cur "?" makes the next attr put every content row back.
func fresh(c *config, k int, run, old, set string, ids []string) error {
	its, err := c.items(ids, k)
	if err != nil {
		return err
	}
	dir := filepath.Join(c.Root, "runs", run)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for n, it := range its {
		out := filepath.Join(dir, it.ID+".json")
		if _, err := os.Stat(out); err == nil {
			continue
		}
		start := time.Now()
		r := &answer{Item: it.ID}
		if err := func() error {
			a, err := openHome(c.home(k))
			if err != nil {
				return err
			}
			defer a.Close()
			if err := exec2(a, snapSchema); err != nil {
				return err
			}
			if err := park(a); err != nil {
				return err
			}
			path, err := loadLog(c, c.ud(k), it)
			if err != nil {
				return err
			}
			if _, err := a.EnsureAnalysis(nil); err != nil {
				return err
			}
			t := time.Now()
			err = attrLog(a, path, it, r)
			r.MS = time.Since(t).Milliseconds()
			return err
		}(); err != nil {
			r.Err = err.Error()
		}
		if old != "" && r.Err == "" {
			args := []string{"fresh", "-slot", fmt.Sprint(k), "-slots", fmt.Sprint(c.Slots), "-root", c.base, "-bench", c.bench, "-set", set, "-extra", c.Extra, "-run", run + "-old", "-ids", it.ID}
			if set == "heldout" { // main refused it already unless -final was given
				args = append(args, "-final")
			}
			cmd := exec.Command(old, args...)
			if b, err := cmd.CombinedOutput(); err != nil {
				r.Err = "old build: " + err.Error() + ": " + tail(string(b), 300)
			}
		}
		b, _ := json.MarshalIndent(r, "", " ")
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return err
		}
		if old != "" {
			fmt.Printf("%d/%d %s %s %s\n", n+1, len(its), it.ID, time.Since(start).Round(time.Millisecond), r.Err)
		}
	}
	return nil
}

func attrOne(c *config, k int, it item, r *answer) error {
	a, err := openHome(c.home(k))
	if err != nil {
		return err
	}
	defer a.Close()
	path, err := loadLog(c, c.ud(k), it)
	if err != nil {
		return err
	}
	if err := restore(a, it); err != nil {
		return err
	}
	return attrLog(a, path, it, r)
}

// attrLog reads the log at path with a's current analysis into r.
func attrLog(a *app.App, path string, it item, r *answer) error {
	if err := exec2(a, `DELETE FROM log_cache`); err != nil {
		return err
	}
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	s, err := a.Analysis(st)
	if err != nil {
		return err
	}
	if r.Fresh = s.Fresh; !r.Fresh {
		return fmt.Errorf("the kept analysis is not current")
	}
	rep, err := a.AnalyzeLog(path)
	if err != nil {
		return err
	}
	conv := func(lc *app.LogCluster) cluster {
		x := cluster{Key: lc.Key, Tpl: lc.Template, Class: lc.Class, Count: lc.Count, Conf: lc.Confidence, Details: lc.Details}
		for _, at := range lc.Attr {
			n := named{Pkg: at.Instance, Role: at.Role, Evidence: at.Evidence}
			if m := st.Ix.ByID[at.Instance]; m != nil {
				n.Pkg = strings.ToLower(m.PackageID)
			}
			x.Attr = append(x.Attr, n)
		}
		return x
	}
	if it.Key == "" {
		r.Found = true
		for _, lc := range rep.Clusters {
			r.Clusters = append(r.Clusters, conv(lc))
		}
		return nil
	}
	if lc := findCluster(rep, it); lc != nil {
		x := conv(lc)
		r.Found, r.Cluster = true, &x
	}
	return nil
}

// findCluster: same key (the stored key may be clipped), else the same template with the
// most occurrences (as agenteval).
func findCluster(rep *app.LogReport, it item) *app.LogCluster {
	key := strings.TrimSuffix(it.Key, "…")
	for _, lc := range rep.Clusters {
		if lc.Key == it.Key || len(key) >= 200 && strings.HasPrefix(lc.Key, key) {
			return lc
		}
	}
	var best *app.LogCluster
	for _, lc := range rep.Clusters {
		if lc.Template == it.Template && (best == nil || lc.Count > best.Count) {
			best = lc
		}
	}
	return best
}
