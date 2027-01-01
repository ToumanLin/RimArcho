package view

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A performance report for other people (19 §10.1): one web page with nothing to load and no
// script, or a plain text. Both are made from app.SharedPerf's copy, so neither can hold what
// that took out.

// PerfExportFormats are the forms of an export and the ends of their file names.
var PerfExportFormats = map[string]string{"html": ".html", "data": app.PerfFileExt, "text": ".txt"}

// PerfExport is report r in format html, data or text. st as in PerfPageOf.
func PerfExport(a *app.App, st *app.LoadoutState, r *app.PerfReport, format string) ([]byte, error) {
	switch format {
	case "data":
		return a.PerfData(r)
	case "html", "text":
		p := perfSharedPage(a, st, r)
		if format == "text" {
			return []byte(perfText(p, a.SharedPerf(r))), nil
		}
		return perfHTML(p)
	}
	return nil, fmt.Errorf("unknown export format %q: html, data or text", format)
}

func perfSharedPage(a *app.App, st *app.LoadoutState, r *app.PerfReport) *PerfPage {
	shared := a.SharedPerf(r)
	names := perfNames(nil, shared)
	if st != nil && !r.Opened {
		clean := a.PerfClean()
		for id, n := range lagNames(st) {
			if names[id] == "" {
				names[clean(id)] = clean(n)
			}
		}
	}
	p := &PerfPage{Kind: shared.Kind, Name: shared.Title(), Lead: perfWhen(a, shared.At)}
	mod := ""
	if len(shared.Sides) > 0 {
		mod = perfSpeedMod(shared.Sides[0])
	}
	p.fill(a, shared, names, mod)
	return p
}

// perfText is the report as text for a forum, a Mod's author or an AI: what ran, what came
// out, then the figures.
func perfText(p *PerfPage, r *app.PerfReport) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(strings.TrimRight(s, " ") + "\n") }
	line(p.Name)
	line(T("RimWorld performance report") + ", " + p.Lead + " (RimArcho)")
	line("")
	for i, f := range p.allFindings() {
		line("- " + f.Text)
		if f.Note != "" {
			line("  " + f.Note)
		}
		if i == 0 && p.Compare != nil {
			for _, x := range p.Compare.Cost {
				line("  " + x.Label + ": " + x.Text)
			}
		}
	}
	head := func(s string) { line(""); line(s) }
	switch {
	case p.Compare != nil:
		c := p.Compare
		for i, s := range []PerfSideView{c.A, c.B} {
			head(perfTag(r.Kind, i) + ":")
			for _, f := range s.Facts {
				line("  " + f.K + ": " + f.V)
			}
		}
		head(T("Speed") + " (" + T("ticks/s") + "):")
		for _, s := range c.Speeds {
			line("  " + s.Tip + ": " + s.Result)
		}
		if len(c.Mods) > 0 {
			head(T("Mods whose time changed most") + " (" + T("ms per tick") + "):")
			for _, m := range c.Mods {
				line("  " + m.Delta + "  " + strings.ReplaceAll(m.Tip, "\n", "; "))
			}
		}
		if len(c.Errors) > 0 {
			head(T("Errors only one side has") + ":")
			for _, e := range c.Errors {
				line("  " + e.Tag + "  " + joinFacts(e.Mods, e.Text, "("+e.Runs+")"))
			}
		}
	case len(p.Growth) > 0:
		head(T("Speed 3") + " (" + T("ticks/s") + "):")
		for _, g := range p.Growth {
			line("  " + g.Tip)
		}
	case p.One != nil:
		perfOneText(p.One, line, head)
		perfErrorsText(r, line, head)
	}
	perfListText(r, line, head)
	return b.String()
}

func perfOneText(o *PerfReport, line, head func(string)) {
	head(T("Analysis") + ":")
	for _, f := range o.Facts {
		line("  " + f.K + ": " + f.V)
	}
	head(T("Speed") + ":")
	for _, s := range o.Stages {
		line("  " + strings.ReplaceAll(s.Tip, "\n", "; "))
	}
	if len(o.Split) > 0 {
		head(T("Main thread time") + ":")
		for _, s := range o.Split {
			line("  " + s.Tip)
		}
		if len(o.Mods) > 0 {
			line("  " + o.ModsTip)
		}
		for _, m := range o.Mods {
			line("  " + strings.ReplaceAll(m.Tip, "\n", "; "))
		}
	}
}

// perfErrorsText lists a single run's kinds of error.
func perfErrorsText(r *app.PerfReport, line, head func(string)) {
	if len(r.Runs) == 0 || len(r.Runs[0].Errors) == 0 {
		return
	}
	head(T("Errors") + ":")
	for _, e := range r.Runs[0].Errors {
		line("  " + joinFacts(strings.Join(e.Mods, ", "), e.Message, fmt.Sprintf("(×%d)", e.Count)))
	}
}

// perfListText gives the Mod list, which whoever reads the report asks for first: side A's in
// full (what B's differs in is among the findings).
func perfListText(r *app.PerfReport, line, head func(string)) {
	if len(r.Sides) == 0 || len(r.Sides[0].Mods) == 0 {
		return
	}
	title := T("Mod list")
	if r.Kind == app.PerfCompare {
		title += " A"
	}
	head(title + ":")
	for i, m := range r.Sides[0].Mods {
		n := m.Name
		if n == "" {
			n = m.ID
		}
		line(fmt.Sprintf("  %d. %s", i+1, strings.TrimSpace(n+" ["+m.ID+"] "+m.Version)))
	}
}

// allFindings are the page's sentences, a single run's conclusions among them.
func (p *PerfPage) allFindings() []PerfFinding {
	var out []PerfFinding
	if p.One != nil {
		if p.One.Incomplete != "" {
			out = append(out, PerfFinding{"warn", p.One.Incomplete, ""})
		}
		for _, c := range p.One.Conclusions {
			out = append(out, PerfFinding{c.Level, c.Text, ""})
		}
		if p.One.Steam != "" {
			out = append(out, PerfFinding{"info", p.One.Steam, ""})
		}
	}
	return append(out, p.Findings...)
}

// perfDoc is what the page's template draws.
type perfDoc struct {
	*PerfPage
	Findings []PerfFinding
	// Line is the growth line: the points of its path, in a 700 × 180 box.
	Line []perfDocPoint
	Path string
	T    map[string]string
}

type perfDocPoint struct {
	PerfGrowthPoint
	X, Y, LabelY float64
}

func perfHTML(p *PerfPage) ([]byte, error) {
	d := perfDoc{PerfPage: p, Findings: p.allFindings(), T: map[string]string{
		"lang": Lang(), "report": T("RimWorld performance report"), "speed": T("Speed reached"), "ticks": T("ticks/s"), "fps": T("fps"),
		"speeds": T("Speed"), "dot": T("ticks/s, a dot for each run"), "mods": T("Mods whose time changed most"), "tick": T("ms per tick"),
		"time": T("Main thread time"), "share": T("Share of time"), "errors": T("Errors only one side has"), "speed3": T("Speed 3"),
		"private": T("No user name, file paths or save contents are in this file."),
	}}
	n := len(p.Growth)
	for i, g := range p.Growth {
		x := 60.0
		if n > 1 {
			x += float64(i) * 600 / float64(n-1)
		}
		q := perfDocPoint{PerfGrowthPoint: g, X: x, Y: 150 - g.At*115}
		q.LabelY = q.Y - 12
		d.Line = append(d.Line, q)
		if g.TPS > 0 {
			op := "L"
			if d.Path == "" {
				op = "M"
			}
			d.Path += fmt.Sprintf("%s%.1f %.1f", op, q.X, q.Y)
		}
	}
	var b bytes.Buffer
	err := perfTemplate.Execute(&b, d)
	return b.Bytes(), err
}

var perfTemplate = template.Must(template.New("perf").Funcs(template.FuncMap{
	"pct":  func(x float64) string { return fmt.Sprintf("%.1f%%", 100*min(1, max(0, x))) },
	"num":  perfNum,
	"mark": func(l string) string { return map[string]string{"ok": "✓", "warn": "!", "bad": "✕"}[l] },
	"text": pctText,
}).Parse(`<!DOCTYPE html>
<html lang="{{.T.lang}}"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Name}}</title>
<style>
:root{color-scheme:light dark;--bg:#f6f6f8;--card:#fff;--line:#e2e2e8;--fg:#1d1d22;--muted:#6b6b76;--a:#9a9aa6;--b:#5b5bd6;--ok:#1f7a4d;--warn:#9a5b00;--bad:#c62f2f}
@media(prefers-color-scheme:dark){:root{--bg:#1b1b1f;--card:#232327;--line:#35353c;--fg:#ededf0;--muted:#a0a0ab;--a:#b4b4bd;--b:#a9aeff;--ok:#6fd39b;--warn:#f0b04f;--bad:#ff8a80}}
body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 system-ui,"Segoe UI","Microsoft YaHei",sans-serif}
main{max-width:920px;margin:0 auto;padding:28px 16px}h1{font-size:22px;margin:0;overflow-wrap:anywhere}h2{font-size:15px;margin:0 0 10px}h2 small{font-weight:400;color:var(--muted);margin-left:8px}
.m,small{color:var(--muted)}.c{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:16px;margin-top:12px;overflow-wrap:anywhere}
.f{display:flex;gap:10px;margin:8px 0}.f i{font-style:normal;font-weight:700;width:14px;flex:none;text-align:center}.f small{display:block}
.ok{color:var(--ok)}.warn{color:var(--warn)}.bad{color:var(--bad)}
.s{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:12px}.big{font-size:26px;font-weight:600}
.r{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.6fr) 110px;gap:12px;align-items:center;padding:6px 0;border-top:1px solid var(--line)}.r>:last-child{text-align:right}
.w{display:block;height:7px;border-radius:4px;background:var(--a);margin:2px 0;min-width:2px}.w.b{background:var(--b)}
.d{position:relative;height:26px}.d:before{content:"";position:absolute;left:0;right:0;top:12px;border-top:1px solid var(--line)}
.d b{position:absolute;width:10px;height:10px;margin-left:-5px;border-radius:50%;background:var(--a);top:1px}.d b.b{background:var(--b);top:14px}
.k b{display:inline-block;width:10px;height:10px;border-radius:50%;background:var(--a);margin:0 6px 0 0}.k b.b{background:var(--b)}.k span{margin-right:18px}
svg{width:100%;height:auto}svg text{font-size:12px;fill:var(--fg)}svg .m{fill:var(--muted)}
</style></head><body><main>
<h1>{{.Name}}</h1><div class="m">{{.T.report}} · {{.Lead}}</div>
<section class="c">{{range .Findings}}<div class="f"><i class="{{.Level}}">{{mark .Level}}</i><div>{{.Text}}{{if .Note}}<small>{{.Note}}</small>{{end}}</div></div>{{end}}{{with .Compare}}{{range .Cost}}<div class="r" title="{{.Tip}}"><div>{{.Label}}</div><div><span class="w{{if .B}} b{{end}}" style="width:{{pct .Frac}}"></span></div><div>{{.Text}}</div></div>{{end}}{{end}}</section>
{{with .Compare}}
<section class="c s">{{range $i, $s := $.Sides}}<div><div class="k"><span><b{{if $i}} class="b"{{end}}></b>{{if $i}}B{{else}}A{{end}} {{$s.Label}}</span></div>{{range $s.Facts}}<div><small>{{.K}}</small> {{.V}}</div>{{end}}</div>{{end}}</section>
<section class="c"><h2>{{$.T.speeds}}<small>{{$.T.dot}}</small></h2>{{range .Speeds}}<div class="r" title="{{.Tip}}"><div>{{.Label}}<br><small>{{.Tip}}</small></div><div class="d">{{range .A}}<b style="left:{{pct .At}}" title="{{.Tip}}"></b>{{end}}{{range .B}}<b class="b" style="left:{{pct .At}}" title="{{.Tip}}"></b>{{end}}</div><div class="{{.Level}}">{{.Result}}</div></div>{{end}}</section>
{{if .Mods}}<section class="c"><h2>{{$.T.mods}}<small>{{$.T.tick}}</small></h2>{{range .Mods}}<div class="r" title="{{.Tip}}"><div>{{.Name}}</div><div><span class="w" style="width:{{pct .FracA}}"></span><span class="w b" style="width:{{pct .FracB}}"></span></div><div class="{{.Level}}">{{.Delta}}</div></div>{{end}}</section>{{end}}
{{if .Errors}}<section class="c"><h2>{{$.T.errors}}</h2>{{range .Errors}}<div class="f"><i>{{.Tag}}</i><div>{{.Text}}<small>{{.Mods}} {{.Runs}}</small></div></div>{{end}}</section>{{end}}
{{end}}
{{if .Line}}<section class="c"><h2>{{.T.speed3}}<small>{{.T.ticks}}</small></h2><svg viewBox="0 0 720 190" role="img"><path d="{{.Path}}" fill="none" stroke="var(--b)" stroke-width="2"/>{{range .Line}}{{if .TPS}}<circle cx="{{.X}}" cy="{{.Y}}" r="5" fill="var(--b)"><title>{{.Tip}}</title></circle><text x="{{.X}}" y="{{.LabelY}}" text-anchor="middle">{{num .TPS}}</text>{{end}}<text class="m" x="{{.X}}" y="182" text-anchor="middle">{{.Label}}</text>{{end}}</svg></section>{{end}}
{{with .One}}
<section class="c"><h2>{{$.T.speed}}</h2><div class="s">{{range .Stages}}<div title="{{.Tip}}"><small>{{.Label}}</small><div class="big">{{if eq .Key "paused"}}{{num .FPS}} <small>{{$.T.fps}}</small>{{else}}{{num .TPS}} <small>{{if .Target}}/ {{num .Target}} {{end}}{{$.T.ticks}}</small>{{end}}</div><span class="w b" style="width:{{pct .Frac}}"></span></div>{{end}}</div><p class="m">{{range .Facts}}{{.K}} {{.V}} &nbsp; {{end}}</p></section>
{{if .Mods}}<section class="c"><h2>{{$.T.time}}<small>{{$.T.share}}</small></h2>{{range .Split}}<div><small>{{.Tip}}</small></div>{{end}}<p class="m">{{.ModsTip}}</p>{{range .Mods}}<div class="r" title="{{.Tip}}"><div>{{.Name}}</div><div><span class="w b" style="width:{{pct .Share}}"></span></div><div>{{text .Share}}</div></div>{{end}}</section>{{end}}
{{end}}
<p class="m">{{.T.private}}</p>
</main></body></html>
`))

// Sides are a comparison's two sides, for the template.
func (d perfDoc) Sides() []PerfSideView { return []PerfSideView{d.Compare.A, d.Compare.B} }
