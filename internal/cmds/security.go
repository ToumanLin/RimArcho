package cmds

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/knownbad"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/render"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func init() {
	register(&Command{Name: "security", Args: "[<ref>]", Summary: "what a mod's code and files can do (network, starting programs, fake letters …), read before the game starts", MaxArgs: 1,
		Flags: []Flag{{Name: "scan", Help: "read the mod (or the current list's mods) now: those not read yet, or all of them again with --rescan"},
			{Name: "rescan", Help: "with --scan: read again even when a report is stored"},
			{Name: "all", Help: "without a ref: every mod of the list, not only those with findings"},
			{Name: "update-list", Help: "download the signed known-bad list now (otherwise it comes with the daily update check)"},
			{Name: "library", Help: "with --scan: every installed mod without a report instead of the list's, for at most 60 s, as archo scan does after reading"},
			{Name: "progress", Help: "with --library: progress lines on stderr (mods read of those to read)"},
			{Name: "background", Help: "with --library: below normal priority, a few threads (the window's read after a scan)"}},
		Run: securityCmd})
}

// SecurityNote is the honest line every security output ends with (05 §5.7).
const SecurityNote = "RimArcho reads what a mod's code can do before the game runs it; it is not an antivirus, and \"can\" is not \"did\""

func securityCmd(c *Ctx, a *Args) (*render.Doc, error) {
	if a.Bool("library") {
		if !a.Bool("scan") || len(a.Pos) > 0 {
			return nil, errors.New("--library reads every installed mod: use it with --scan and no mod")
		}
		if a.Bool("background") {
			c.App.SetBackground()
		}
		n, left, err := securityLibrary(c, scanProgress(a.Bool("progress")))
		if err != nil {
			return nil, err
		}
		d, root := render.New("security: installed mods without a report")
		switch {
		case left > 0:
			root.KV("security", fmt.Sprintf("%d mods read for what they can do, %d left for the next scan", n, left))
		case n > 0:
			root.KV("security", fmt.Sprintf("%d mods read for what they can do", n))
		default:
			root.KV("security", "every installed mod has a report")
		}
		root.Add(SecurityNote)
		return d, nil
	}
	st := c.Loadout()
	if st == nil {
		return nil, c.stErr
	}
	ix := st.Ix
	var fetched *app.KnownBadFetch
	var fetchErr error
	if a.Bool("update-list") {
		ctx := c.Context
		if ctx == nil {
			ctx = context.Background()
		}
		f, err := c.App.FetchKnownBad(ctx, true)
		fetched, fetchErr = &f, err
	}
	var mods []*store.Mod
	if len(a.Pos) == 1 {
		m, err := ix.ResolveOne(a.Pos[0])
		if err != nil {
			return nil, err
		}
		mods = []*store.Mod{m}
	} else {
		for _, e := range st.List {
			if m := ix.ByID[e.Instance]; m != nil {
				mods = append(mods, m)
			}
		}
	}
	if a.Bool("scan") {
		t0 := time.Now()
		n, _ := c.App.SecurityScan(ix, mods, a.Bool("rescan"), time.Time{})
		if p := c.progressCtx(); p != nil {
			p(fmt.Sprintf("security: %d mods read in %s", n, time.Since(t0).Round(time.Millisecond)))
		}
	}
	var d *render.Doc
	if len(a.Pos) == 1 {
		d = securityMod(c, ix, mods[0])
	} else {
		d = securityList(c, ix, mods, a.Bool("all"))
	}
	if fetched != nil {
		d.Nodes[0].KV("known-bad download", knownBadFetchLine(*fetched, fetchErr))
		if fetchErr != nil && fetched.State != "older than the list in use" {
			c.ExitCode = 1
		}
	}
	return d, nil
}

// knownBadFetchLine says what --update-list did.
func knownBadFetchLine(f app.KnownBadFetch, err error) string {
	switch {
	case errors.Is(err, knownbad.ErrNoKey):
		return "this RimArcho has no key for the signed list; only your own known-bad.json is used"
	case f.State == "updated" || f.State == "up to date":
		return f.State + " (from " + f.Source + ")"
	case err != nil:
		return f.State + ": " + err.Error()
	}
	return f.State
}

// levelWord is the level as the CLI and MCP say it.
func levelWord(s app.SecuritySummary) string {
	switch {
	case s.KnownBad != "":
		return "known bad"
	case !s.Scanned:
		return "not read yet"
	case s.Level == modsec.High:
		return "high risk"
	case s.Level == modsec.Medium:
		return "medium risk"
	case s.Level == modsec.Unknown:
		return "not fully read"
	case s.Level == modsec.Info:
		return "nothing that combines into a risk"
	}
	return "nothing found"
}

func securityMod(c *Ctx, ix *app.Index, m *store.Mod) *render.Doc {
	s := c.App.Security(m)
	d, root := render.New(fmt.Sprintf("security: %s  %s", modLabel(ix, m.ID), levelWord(s)))
	knownBadErr(c, root)
	if s.KnownBad != "" {
		root.KV("known bad", s.KnownBad)
	}
	if !s.Scanned {
		d.AddNext("archo security " + ix.Ref(m.ID) + " --scan")
		root.Add(SecurityNote)
		return d
	}
	if len(s.Caps) > 0 {
		root.KV("can", strings.Join(s.Caps, ", "))
	}
	for _, h := range s.Hits {
		n := root.Addf("%-6s %s  %s", h.Level, h.Rule, h.Claim)
		for _, e := range h.Evidence {
			n.Add(e)
		}
	}
	for _, w := range s.Incomplete {
		root.KV("not read", w)
	}
	root.Add(SecurityNote)
	if s.Level.AtLeast(modsec.Medium) || s.KnownBad != "" {
		d.AddNext("archo disable " + ix.Ref(m.ID))
	}
	return d
}

func securityList(c *Ctx, ix *app.Index, mods []*store.Mod, all bool) *render.Doc {
	counts := map[string]int{}
	var rows [][]string
	for _, m := range mods {
		s := c.App.Security(m)
		w := levelWord(s)
		counts[w]++
		if all || s.KnownBad != "" || s.Level.AtLeast(modsec.Medium) {
			rule := ""
			if len(s.Hits) > 0 {
				rule = s.Hits[0].Rule + ": " + s.Hits[0].Claim
			}
			rows = append(rows, []string{modLabel(ix, m.ID), w, rule})
		}
	}
	var parts []string
	for _, w := range []string{"known bad", "high risk", "medium risk", "not fully read", "not read yet"} {
		if counts[w] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[w], w))
		}
	}
	title := fmt.Sprintf("security: %d mods in the list", len(mods))
	if len(parts) > 0 {
		title += ": " + strings.Join(parts, ", ")
	}
	d, root := render.New(title)
	knownBadErr(c, root)
	if l := knownBadInUse(c.App.KnownBadLists(), c.App.KnownBadFetchInfo()); l != "" {
		root.KV("known-bad list", l)
	}
	root.AddColumns(rows)
	root.Add(SecurityNote)
	if counts["not read yet"] > 0 {
		d.AddNext("archo security --scan")
	}
	return d
}

// knownBadErr says that known-bad.json is there but unreadable, so it protects nobody.
func knownBadErr(c *Ctx, root *render.Node) {
	if err := c.App.KnownBadError(); err != nil {
		root.KV("known-bad list", "not read, nothing is matched against it: "+err.Error())
	}
}

// knownBadInUse names the lists matched (the signed list's date and size, the player's own)
// and the last download attempt.
func knownBadInUse(u app.KnownBadInUse, f app.KnownBadFetch) string {
	var parts []string
	if !u.Published.IsZero() {
		s := fmt.Sprintf("signed list of %s, %d entries", u.Published.UTC().Format("2006-01-02"), u.Signed)
		if u.From != "" {
			s += ", from " + u.From
		}
		parts = append(parts, s)
	}
	if u.Local > 0 {
		parts = append(parts, fmt.Sprintf("your known-bad.json, %d entries", u.Local))
	}
	if !f.Checked.IsZero() {
		parts = append(parts, "last download "+f.Checked.Local().Format("2006-01-02 15:04")+": "+f.State)
	}
	return strings.Join(parts, "; ")
}

// securityLine is the mod command's (and MCP get_mod's) line: the level, the first rule and
// what the code can do.
func securityLine(s app.SecuritySummary, ref string) string {
	l := levelWord(s)
	if len(s.Hits) > 0 && s.Hits[0].Level.AtLeast(modsec.Medium) {
		l += ": " + s.Hits[0].Claim
	}
	if len(s.Caps) > 0 {
		l += "; can: " + strings.Join(s.Caps, ", ")
	}
	if s.Scanned && (s.Level.AtLeast(modsec.Medium) || s.KnownBad != "") {
		l += " (archo security " + ref + ")"
	}
	return l
}

func init() {
	register(&Command{Name: "security report", Args: "<ref>", Summary: "report a suspicious Workshop mod to RimArcho's author for review: shows what is sent, --send sends it", MinArgs: 1, MaxArgs: 1,
		Flags: []Flag{{Name: "note", Value: "<text>", Help: "a note for the author (one line, at most 500 characters)"},
			{Name: "preview", Value: "<sha256>", Help: "for --send --upload, copy the digest printed by --upload"},
			{Name: "upload", Help: "with --send, also encrypt and upload only the listed warning files (20 MiB total)"},
			{Name: "send", Help: "send it; without, only show what would be sent"}},
		Notes: []string{"The report includes the Workshop ID and update time, app version, scan results, DLL hashes, warning file sizes and hashes, and your note. Only --send --upload with the preview digest includes relative paths and files. Attachments are retained for up to 30 days.",
			"It is reviewed by hand; nothing in RimArcho changes because of a report (16 §4.5)."},
		Run: securityReportCmd})
}

// PlayerSuspectUpload excludes known MCP and agent origins, not unmarked
// external shells. A preview digest binds content; it does not prove identity.
func PlayerSuspectUpload(a *app.App) bool {
	origin := a.Ops.Origin()
	inherited := oplog.OriginFromEnv("")
	return origin != oplog.Agent && origin != oplog.MCP && inherited != oplog.Agent && inherited != oplog.MCP
}

// SuspectTooLarge checks the complete selection against the attachment limit.
// No surface may silently send a subset of the files the player saw.
func SuspectTooLarge(s feedback.Suspect) bool {
	remaining := int64(samplebox.MaxBytes)
	for _, f := range s.Files {
		if f.Size < 0 || f.Size > remaining {
			return true
		}
		remaining -= f.Size
	}
	return false
}

func suspectDigest(s feedback.Suspect) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s.Body())))
}

// securityReportCmd shows the report of a Workshop Mod (16 §4.5) and, with --send, sends it.
func securityReportCmd(c *Ctx, a *Args) (*render.Doc, error) {
	ctx := c.Context
	if ctx == nil {
		ctx = context.Background()
	}
	upload := a.Bool("upload")
	if upload && (IsMCP(ctx) || !PlayerSuspectUpload(c.App)) {
		return nil, errors.New("warning file uploads are disabled for MCP and marked agent sessions")
	}
	st := c.Loadout()
	if st == nil {
		return nil, c.stErr
	}
	m, err := st.Ix.ResolveOne(a.Pos[0])
	if err != nil {
		return nil, err
	}
	s, err := c.App.SuspectFor(m, a.Str("note"))
	if err != nil {
		return nil, err
	}
	ref := st.Ix.Ref(m.ID)
	canUpload := upload && len(s.Files) > 0 && !s.Truncated && !SuspectTooLarge(s) && app.SuspectUploadAvailable()
	if !a.Bool("send") {
		d, root := render.New("report suspicious mod: " + modLabel(st.Ix, m.ID) + " (would send; nothing was sent)")
		root.Add("RimArcho's author reviews it by hand. File contents are sent only with --send --upload.")
		if canUpload {
			root.Add(s.Body())
		} else {
			root.Add(s.Metadata().Body())
		}
		next := "archo security report " + ref + " --send"
		if upload {
			if !canUpload {
				root.Add("File upload unavailable. Only the report can be sent.")
			} else {
				next += " --upload --preview " + suspectDigest(s)
			}
		}
		if s.Note != "" {
			next += " --note " + quoteArg(s.Note)
		}
		d.AddNext(next)
		return d, nil
	}
	if upload {
		if a.Str("preview") != suspectDigest(s) {
			return nil, errors.New("missing or changed preview; run security report with --upload again without --send; nothing sent")
		}
		if !canUpload {
			return nil, errors.New("file upload unavailable; nothing sent")
		}
		err = c.App.UploadSuspect(ctx, m, s, nil)
		// The CLI is about to exit. Resume once here, using only queued ciphertext.
		var interrupted *app.SuspectUploadError
		if errors.As(err, &interrupted) && interrupted.Number > 0 && ctx.Err() == nil {
			lost := errors.Is(err, app.ErrSuspectReceipt)
			err = c.App.RetrySuspectUpload(ctx, interrupted.Number, nil)
			if lost {
				err = errors.Join(err, app.ErrSuspectReceipt)
			}
		}
	} else {
		err = c.App.SendSuspect(ctx, s, m.DisplayName())
	}
	if errors.Is(err, app.ErrSuspectReceipt) {
		var failed *app.SuspectUploadError
		if errors.As(err, &failed) {
			return nil, fmt.Errorf("%w Files were not uploaded.", app.ErrSuspectReceipt)
		}
		if upload {
			return nil, fmt.Errorf("%w Files uploaded.", app.ErrSuspectReceipt)
		}
		return nil, app.ErrSuspectReceipt
	}
	if err != nil {
		var accepted *app.SuspectUploadError
		if errors.As(err, &accepted) {
			return nil, errors.New("report sent, but the files were not uploaded; the CLI cannot resume after exit")
		}

		var re *feedback.RelayError
		if errors.As(err, &re) {
			switch re.Code {
			case "slow_down":
				return nil, errors.New("one report a minute; send it again in a moment")
			case "ip_daily", "daily":
				return nil, errors.New("enough mod reports for today; send it tomorrow")
			case "not_found":
				return nil, errors.New("the feedback relay does not take mod reports yet")
			}
		}
		return nil, fmt.Errorf("could not send the report: %w", err)
	}
	d, root := render.New("report suspicious mod: " + modLabel(st.Ix, m.ID) + ": sent for review")
	if upload {
		root.Add("Encrypted warning files uploaded.")
	}
	root.Add("Nothing in RimArcho changes because of a report: only a confirmed entry on the signed known-bad list does.")
	root.KV("report it to Steam too", feedback.WorkshopItemURL(s.Workshop))
	return d, nil
}
