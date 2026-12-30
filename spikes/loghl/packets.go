package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// packets writes <dir>/items/<id>/packet.md for every line of <dir>/sample.jsonl: the cluster
// as the (redacted) log shows it, and the entries around it. It parses the log only: no
// research home is opened and no attribution runs, so a labeller cannot see RimArcho's answer.
func packets(dir string) error {
	f, err := os.Open(filepath.Join(dir, "sample.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	done, rekeyed := 0, 0
	var lost []string
	for sc.Scan() {
		var it struct {
			item
			Class   string `json:"class"`
			Created string `json:"created"`
		}
		if err := json.Unmarshal(sc.Bytes(), &it); err != nil {
			return err
		}
		out := filepath.Join(dir, "items", it.ID)
		b, err := os.ReadFile(filepath.Join(out, "log.txt"))
		if err != nil {
			return err
		}
		head, body, ok := strings.Cut(string(b), "\nLog file contents:\n")
		if !ok {
			i := strings.Index(string(b), "\n=== Waylith log ===\n")
			if i < 0 {
				return fmt.Errorf("%s: no log section", it.ID)
			}
			head, body = string(b[:i]), string(b[i+1:])
		}
		lf, err := logs.Parse(strings.NewReader(body))
		if err != nil {
			return err
		}
		var c, byTpl *logs.Cluster
		for _, x := range logs.Clusters(lf) {
			if x.Key == it.Key {
				c = x
				break
			}
			if x.Template == it.Template && (byTpl == nil || x.Count > byTpl.Count) {
				byTpl = x
			}
		}
		if c == nil {
			if c = byTpl; c == nil {
				lost = append(lost, it.ID)
				continue
			}
			rekeyed++
		}
		off := strings.Count(head, "\n") + 1 // body line → log.txt line
		if err := os.WriteFile(filepath.Join(out, "packet.md"), []byte(packetText(it.ID, it.Class, it.Game, it.Created, c, lf, off)), 0o644); err != nil {
			return err
		}
		done++
	}
	fmt.Printf("%d packets, %d matched by template, lost %v\n", done, rekeyed, lost)
	return sc.Err()
}

func packetText(id, class, game, created string, c *logs.Cluster, lf *logs.File, off int) string {
	var b strings.Builder
	e := c.First
	fmt.Fprintf(&b, "# %s\n\nclass %s · game %s · uploaded %s · occurs %d times · first at line %d of log.txt\n\n## Message\n\n%s\n", id, class, game, created, c.Count, e.Line+off, cut(e.Message, 4000))
	if len(e.Extra) > 0 {
		b.WriteString("\n## Lines that follow it\n\n")
		for i, x := range e.Extra {
			if i == 40 {
				fmt.Fprintf(&b, "… %d more\n", len(e.Extra)-i)
				break
			}
			b.WriteString(cut(x, 600) + "\n")
		}
	}
	if len(e.Frames) > 0 {
		b.WriteString("\n## Stack, innermost first (Harmony patches of a frame's method indented)\n\n")
		for i, fr := range e.Frames {
			if i == 45 {
				fmt.Fprintf(&b, "… %d more\n", len(e.Frames)-i)
				break
			}
			mark := ""
			if fr.Caller {
				mark = "   [the call that wrote the message, not the exception]"
			}
			b.WriteString(cut(fr.Text, 300) + mark + "\n")
			for j, p := range fr.Harmony {
				if j == 14 {
					fmt.Fprintf(&b, "      … %d more\n", len(fr.Harmony)-j)
					break
				}
				b.WriteString("      " + cut(strings.TrimSpace(p.Text), 260) + "\n")
			}
		}
	}
	at := -1
	for i, x := range lf.Entries {
		if x == e {
			at = i
		}
	}
	if at >= 0 {
		b.WriteString("\n## Log entries around it\n\n")
		for i := max(0, at-12); i <= min(len(lf.Entries)-1, at+8); i++ {
			x := lf.Entries[i]
			mark := "  "
			if i == at {
				mark = "=>"
			}
			fmt.Fprintf(&b, "%s %d: %s\n", mark, x.Line+off, cut(strings.ReplaceAll(x.Message, "\n", " "), 260))
		}
	}
	return b.String()
}

func cut(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
