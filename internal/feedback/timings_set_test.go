package feedback

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The fields sent, for TimingsSet. When this test fails, decide whether the change sends a
// new kind of data: if so, raise TimingsSet, so players who chose "Always send" are asked
// again; then update the list (16 §2.14 "Slow checks").
func TestTimingsSetFields(t *testing.T) {
	want := strings.Fields(`
		version os game active_mods total_mods automatic priority wall_ms phases run.cold run.first
		run.list run.mods_read run.mods_cached run.workers run.readers run.gc_ms run.peak_heap_mb
		run.mem_limit_mb run.cpu_ms run.slept_ms run.slept_outside_ms run.faults run.hard_faults run.ran_pct
		run.normal_ms run.threads run.game_at_start run.game_seen defs.ms
		defs.steps_ms.folders defs.steps_ms.dlls defs.steps_ms.list defs.steps_ms.files
		defs.steps_ms.waited
		defs.steps_ms.cached defs.steps_ms.disabled_list defs.steps_ms.disabled_files
		defs.steps_ms.other defs.cpu_ms defs.lookups defs.enabled.dirs defs.enabled.files defs.enabled.packed
		defs.enabled.failed defs.enabled.bytes defs.enabled.wait_ms defs.enabled.build_ms
		defs.enabled.sum_open_ms defs.enabled.sum_read_ms defs.enabled.sum_parse_ms
		defs.enabled.longest_ms defs.enabled.longest_bytes defs.enabled.over_100ms
		defs.enabled.over_1s defs.disabled.dirs defs.disabled.files defs.disabled.packed defs.disabled.failed
		defs.disabled.bytes defs.disabled.wait_ms defs.disabled.build_ms defs.disabled.sum_open_ms
		defs.disabled.sum_read_ms defs.disabled.sum_parse_ms defs.disabled.longest_ms
		defs.disabled.longest_bytes defs.disabled.over_100ms defs.disabled.over_1s patches.ops
		patches.nodes patches.too_slow patches.parse_ms patches.sim_ms patches.facts_ms
		patches.slowest.ms patches.slowest.pkg patches.slowest.ws patches.slowest.class
		patches.slowest.xpath patches.slowest.file patches.slowest.too_slow
		patches.slowest.inner_ms patches.slowest.ops patches.slowest.slow_xpath
		patches.slowest.slow_ms harmony.dlls harmony.cached harmony.patches harmony.methods
		harmony.slowest.ms harmony.slowest.pkg harmony.slowest.ws harmony.slowest.file
		harmony.slowest.cached save.write_ms save.lock_ms save.pause_ms
		save.clean_ms save.wal_ms index.ms index.cpu_ms index.files index.read cpu cpu_threads ram_gb disk`)
	var got []string
	var walk func(prefix string, typ reflect.Type)
	walk = func(prefix string, typ reflect.Type) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || typ == reflect.TypeFor[TimingPhase]() {
			got = append(got, prefix)
			return
		}
		for i := range typ.NumField() {
			if !typ.Field(i).IsExported() {
				continue
			}
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			if name == "" {
				name = typ.Field(i).Name
			}
			if name != "-" {
				walk(strings.TrimPrefix(prefix+"."+name, "."), typ.Field(i).Type)
			}
		}
	}
	walk("", reflect.TypeFor[Timings]())
	if TimingsSet != 2 || !slices.Equal(got, want) {
		t.Errorf("the fields sent or TimingsSet (%d) changed:\n%s", TimingsSet, strings.Join(got, "\n"))
	}
}
