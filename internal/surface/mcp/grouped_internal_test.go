package mcp

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// readCommands are the commands a call may run through run_read, by first words. Each of
// them writes nothing but RimArcho's own caches and index. Add one only after reading it.
var readCommands = []string{
	"changes", "collection", "def", "describe", "feedback", "files search", "find", "guide", "harmony", "identity list", "identity why",
	"lag", "library", "links check", "list", "loadout export", "loadout log", "log", "looks", "mod", "mod-settings", "ops", "pack check",
	"pack list", "pattern", "patches", "plan cost", "plan list", "plan versions", "problems", "problems ignored", "rule list", "saves list",
	"saves review", "saves show", "source", "status", "subscribe list", "test query", "test session list", "textures cache",
	"textures status", "translations", "uninstall --dry-run", "why", "workshop state", jobControl + " status", jobControl + " list",
}

// writingFlags make a reading command write: none may appear in a call run_read takes.
var writingFlags = []string{"--out", "--import", "--yes", "--set", "--clear", "--delete", "--trim", "--versions"}

// readCalls are calls of t that run_read takes: every reading action, alone and with each
// other argument set.
func readCalls(t tool) []reflect.Value {
	var bases []reflect.Value
	if len(t.readRule) == 0 {
		bases = append(bases, reflect.New(t.in).Elem())
	}
	for _, r := range t.readRule {
		for _, v := range r.values {
			in := reflect.New(t.in).Elem()
			if v != "" {
				setArg(in, r.param, v)
			}
			bases = append(bases, in)
		}
	}
	out := slices.Clone(bases)
	for _, b := range bases {
		for i := 0; i < t.in.NumField(); i++ {
			in := reflect.New(t.in).Elem()
			in.Set(b)
			if n, _, _ := strings.Cut(t.in.Field(i).Tag.Get("json"), ","); argText(in, n) == "" {
				setArg(in, n, "x")
				out = append(out, in)
			}
		}
	}
	return slices.DeleteFunc(out, func(v reflect.Value) bool { return !t.onlyReads(v.Interface()) })
}

func setArg(in reflect.Value, name, value string) {
	for i := 0; i < in.NumField(); i++ {
		if n, _, _ := strings.Cut(in.Type().Field(i).Tag.Get("json"), ","); n != name {
			continue
		}
		switch f := in.Field(i); f.Kind() {
		case reflect.String:
			f.SetString(value)
		case reflect.Bool:
			f.SetBool(true)
		case reflect.Int:
			f.SetInt(7)
		case reflect.Slice:
			f.Set(reflect.MakeSlice(f.Type(), 1, 1))
			f.Index(0).SetString(value)
		case reflect.Map:
			f.Set(reflect.MakeMap(f.Type()))
			f.SetMapIndex(reflect.ValueOf(value).Convert(f.Type().Key()), reflect.ValueOf(value).Convert(f.Type().Elem()))
		}
	}
}

// 14 §3: run_read runs only calls that read. A tool that also changes things reads only with
// the actions its row names, whatever else is in the call; run_read's calls run reading
// commands and carry no flag that writes.
func TestRule14RunReadOnlyReads(t *testing.T) {
	for _, tl := range Tools() {
		for _, in := range readCalls(tl) {
			argv := tl.argvFor(in.Interface())
			if len(argv) == 1 && strings.ContainsRune(argv[0], ' ') { // refused before it runs
				continue
			}
			line := strings.Join(argv, " ")
			if !slices.ContainsFunc(readCommands, func(c string) bool { return line == c || strings.HasPrefix(line, c+" ") }) {
				t.Errorf("%s: run_read would run %q, which is not a known reading command", tl.name, line)
			}
			for _, w := range writingFlags {
				if slices.Contains(argv, w) {
					t.Errorf("%s: run_read would run %q", tl.name, line)
				}
			}
			if argv[0] == "lag" && !slices.Contains(argv, "--last") {
				t.Errorf("%s: run_read would start a measurement: %q", tl.name, line)
			}
			if tl.destructive && len(tl.readRule) == 0 {
				t.Errorf("%s is destructive and read-only", tl.name)
			}
		}
		// An action nobody classified is a change.
		if slices.ContainsFunc(tl.readRule, func(r readRule) bool { return r.param == "action" }) || !tl.readOnly {
			in := reflect.New(tl.in).Elem()
			setArg(in, "action", "brand_new")
			if tl.onlyReads(in.Interface()) {
				t.Errorf("%s: an unknown action passes as a read", tl.name)
			}
		}
	}
	// Changes that sit next to a reading action, or in a tool annotated read-only.
	for name, calls := range map[string][]string{
		"job":                  {`{"action":"cancel","job_id":"j1"}`},
		"test_session":         {`{"action":"start"}`, `{"action":"stop"}`},
		"manage_plans":         {`{"action":"versions","name":"A","versions":"v1"}`, `{"action":"new","name":"A"}`, `{"action":"remove","name":"A"}`},
		"exchange_list":        {`{"action":"export","out":"C:\\a.xml"}`, `{"action":"import","from":"a"}`, `{"action":"collection","from":"1","import":true}`},
		"ignore_problem":       {`{"ref":"p:1"}`, `{"undo":true,"ref":"all"}`},
		"manage_subscriptions": {`{"action":"check"}`, `{"action":"add","refs":["1"]}`},
		"manage_library":       {`{"action":"unsubscribe","refs":["#a"]}`},
		"manage_textures":      {`{"action":"clean"}`, `{"action":"cache_clean"}`},
		"manage_packs":         {`{"action":"build","name":"A"}`},
		"resolve_identity":     {`{"action":"merge"}`},
		"analyze_lag":          {`{}`},
		"edit_loadout":         {`{"action":"sort","dry_run":true}`},
		"set_mod_settings":     {`{"action":"record"}`},
	} {
		tl, err := findTool(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range calls {
			in, err := tl.decode([]byte(c))
			if err != nil {
				t.Errorf("%s %s: %v", name, c, err)
			} else if tl.onlyReads(in) {
				t.Errorf("%s %s passes as a read", name, c)
			}
		}
	}
}

// 14 §3: the catalog lists every tool once, in a group that exists and is not empty, with
// what it does: read, change or both.
func TestRule14EveryToolHasAGroup(t *testing.T) {
	count := map[section]int{}
	for _, s := range sections {
		count[s.name] = 0
		if s.what == "" {
			t.Errorf("group %s says nothing about itself", s.name)
		}
	}
	listed := map[string]int{}
	for _, l := range strings.Split(strings.TrimSpace(catalogIndex()), "\n")[1:] {
		_, names, _ := strings.Cut(l, " — ")
		for _, n := range strings.Split(names, ", ") {
			listed[n]++
		}
	}
	for _, tl := range Tools() {
		if _, ok := count[tl.sec]; !ok {
			t.Errorf("%s: group %q; give its row a .section", tl.name, tl.sec)
		}
		count[tl.sec]++
		if n := listed[tl.name]; n != 1 {
			t.Errorf("the index lists %s %d times", tl.name, n)
		}
		if k := tl.kind(); !strings.Contains(k, "read") && !strings.Contains(k, "change") {
			t.Errorf("%s: class %q", tl.name, k)
		}
		page, err := tl.page()
		if err != nil {
			t.Errorf("%s: %v", tl.name, err)
		} else if !strings.Contains(page, tl.desc) || !strings.Contains(page, "args schema: {") {
			t.Errorf("%s: its page lacks the description or schema:\n%s", tl.name, page)
		}
		for _, r := range tl.readRule {
			sc, err := tl.schema()
			if err != nil {
				t.Fatal(err)
			}
			if sc.Properties[r.param] == nil || r.without != "" && sc.Properties[r.without] == nil {
				t.Errorf("%s: its reading calls name an argument it does not have: %+v", tl.name, r)
			}
		}
	}
	for s, n := range count {
		if n == 0 {
			t.Errorf("group %s is empty", s)
		}
	}
}
