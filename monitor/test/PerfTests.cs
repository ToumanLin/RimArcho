using System;
using System.Collections.Generic;
using System.Text.Json;
using ArchoMonitor;

// 19 §10: the lag analysis's arithmetic and its perf record, on synthetic numbers.
static class PerfTests
{
    internal static int Run()
    {
        int failed = 0;
        void Check(bool ok, string what)
        {
            if (!ok)
            {
                failed++;
                Console.WriteLine("FAIL perf " + what);
            }
        }

        // Frames: percentiles of the frame times, frames and ticks per second.
        var ms = new List<float>();
        for (int i = 1; i <= 100; i++) ms.Add(i);
        var f = PerfMath.Frames(ms, 600, 10);
        Check(f.Frames == 100 && f.P50Ms == 50 && f.P95Ms == 95 && f.P99Ms == 99 && f.MaxMs == 100, "percentiles");
        Check(Math.Abs(f.Fps - 10) < 1e-9 && Math.Abs(f.Tps - 60) < 1e-9 && Math.Abs(f.MeanMs - 50.5) < 1e-9, "rates");
        Check(PerfMath.Frames(new List<float>(), 0, 0).Frames == 0, "no frames");

        // A run at a steady frame rate, as Perf.Step counts it: when the game counts as ready
        // (-1: not within the 300 s that end the run), and each stage's length and frames.
        (double ready, double stage, int frames) Simulate(double fps)
        {
            double dt = 1 / fps, ready = -1;
            for (int n = 1; (n - 1) * dt < 300; n++)
                if (PerfMath.Ready(n, (n - 1) * dt)) { ready = (n - 1) * dt; break; }
            int w = 1, s = 1;
            while (!PerfMath.WarmedUp(w, w * dt)) w++;
            while (!PerfMath.Sampled(s, s * dt)) s++;
            return (ready, (w + s) * dt, s);
        }
        var fast = Simulate(60);
        Check(fast.ready > 4.9 && fast.ready < 5.1 && fast.stage < 14.1 && fast.frames >= 719, "60 fps: as before, " + fast);
        var slow = Simulate(5);
        Check(slow.ready >= 30 && slow.ready < 31 && slow.stage < 14.5 && slow.frames == 60, "5 fps " + slow);
        var vm = Simulate(0.6);
        Check(vm.ready >= 30 && vm.ready < 33 && vm.frames == 30 && vm.stage < 60, "0.6 fps " + vm);
        // The slowest computer that is measured: nine stages (deep) and the wait stay well
        // within the 30 minutes RimArcho gives the run after the load (lagAfterLoad).
        foreach (var fps in new[] { 0.6, 0.3, 0.1, 0.05 })
        {
            var sim = Simulate(fps);
            Check(sim.ready >= 0 && sim.frames >= 3 && sim.ready + 9 * sim.stage < 30 * 60, fps + " fps " + sim);
        }
        Check(Simulate(0.02).ready < 0, "a game that hardly draws still ends as stuck");

        // ByMod: one owner counts for that Mod, the game's own code for the game, shared or
        // unknown code for nobody; shares are of the whole sampled time.
        var costs = PerfMath.ByMod(new[]
        {
            new MethodCost { Label = "Auto:A.Tick", SelfMs = 30, Calls = 10, Owners = new[] { "a.mod" } },
            new MethodCost { Label = "Auto:A.Patches.Postfix", SelfMs = 10, Calls = 5, Owners = new[] { "a.mod" }, Patch = true },
            new MethodCost { Label = "Auto:B.Draw", SelfMs = 20, Calls = 2, Owners = new[] { "b.mod" } },
            new MethodCost { Label = "Auto:Verse.Pawn.Tick", SelfMs = 25, Owners = new[] { PerfMath.Game } },
            new MethodCost { Label = "Auto:Shared.Util", SelfMs = 5, Owners = new[] { "a.mod", "b.mod" } },
            new MethodCost { Label = "Auto:Lost.Thing", SelfMs = 4, Owners = Array.Empty<string>() },
            new MethodCost { Label = "Auto:Idle", SelfMs = 0, Owners = new[] { "c.mod" } },
        }, 200, 1);
        Check(costs.ModCount == 2 && costs.Mods.Count == 1 && costs.Mods[0].PackageId == "a.mod", "largest Mod first, keep 1");
        var a = costs.Mods[0];
        Check(a.SelfMs == 40 && a.PatchMs == 10 && a.Methods == 2 && a.Calls == 15 && a.TopMethod == "Auto:A.Tick", "a.mod sums");
        Check(Math.Abs(a.Share - 0.2) < 1e-9, "share of total: " + a.Share);
        Check(costs.ModsMs == 60 && costs.GameMs == 25 && costs.UnattributedMs == 9 && costs.MeasuredMs == 94, "split game / Mods / unattributed");
        Check(PerfMath.MethodName("Auto:A.Tick") == "A.Tick" && PerfMath.MethodName("Root_Play") == "Root_Play", "method name");

        // Batches: in order, each under the limit, too-big and empty patterns dropped, at most max.
        var bs = PerfMath.Batches(new[] { "a", "b", "big", "c", "none", "d", "e" }, new[] { 2, 2, 9, 3, 0, 1, 4 }, 5, 3);
        Check(bs.Count == 3 && string.Join(",", bs[0]) == "a,b" && string.Join(",", bs[1]) == "c,d" && string.Join(",", bs[2]) == "e", "batches: " + string.Join(" | ", bs.ConvertAll(b => string.Join(",", b))));
        Check(PerfMath.Batches(new[] { "a", "b", "c" }, new[] { 3, 3, 3 }, 3, 2).Count == 2, "batches capped");

        // Record v2, GC: a hitch is a frame over 50 ms; one whose GC pause is at least half of
        // it counts as the GC's; pauses add up, the longest is kept; allocation per second.
        var gf = PerfMath.Frames(new List<float> { 16, 60, 120, 16, 51 }, 300, 2);
        PerfMath.Gc(ref gf, new List<float> { 16, 60, 120, 16, 51 }, new List<float> { 0, 40, 10, 2, 0 }, 7, 1, 8L << 20);
        Check(gf.Hitches == 3 && gf.GcHitches == 1 && gf.GcCount == 7 && gf.Gen2 == 1, "hitches " + gf.Hitches + " gc " + gf.GcHitches);
        Check(gf.GcPauseMs == 52 && gf.GcMaxPauseMs == 40 && Math.Abs(gf.AllocMBps - 4) < 1e-9, "gc pauses and allocation");

        // Spikes: over 1 ms and over 5x the median of the frames the method ran in.
        Check(PerfMath.Spikes(new List<float> { 0.3f, 0.3f, 0.4f, 1.4f, 2.5f, 0.3f }, out double mx) == 1 && Math.Abs(mx - 2.5) < 1e-6, "spikes: 1.4 under 5x median 0.3=1.5, 2.5 over");
        Check(PerfMath.Spikes(new List<float> { 0.1f, 0.1f, 0.9f }, out _) == 0, "under 1 ms is never a spike");
        Check(PerfMath.Spikes(null, out double none) == 0 && none == 0, "no runs");

        // ByMod v2: spikes add up per Mod with its slowest run and spikiest method; a Mod that
        // spikes stays in the record though its total is small.
        var sc = PerfMath.ByMod(new[]
        {
            new MethodCost { Label = "Auto:Big.Tick", SelfMs = 90, Owners = new[] { "big.mod" }, MaxMs = 2 },
            new MethodCost { Label = "Auto:Rare.A", SelfMs = 3, Owners = new[] { "rare.mod" }, Spikes = 4, MaxMs = 30 },
            new MethodCost { Label = "Auto:Rare.B", SelfMs = 2, Owners = new[] { "rare.mod" }, Spikes = 6, MaxMs = 12 },
            new MethodCost { Label = "Auto:Mid.Tick", SelfMs = 10, Owners = new[] { "mid.mod" } },
        }, 200, 1);
        Check(sc.Mods.Count == 2 && sc.Mods[0].PackageId == "big.mod" && sc.Mods[1].PackageId == "rare.mod", "spiky Mod kept: " + string.Join(",", sc.Mods.ConvertAll(m => m.PackageId)));
        var rare = sc.Mods[1];
        Check(rare.Spikes == 10 && rare.MaxMs == 30 && rare.SpikeMethod == "Auto:Rare.B", "rare sums");

        // Record v3, history: at most points values, each its bucket's slowest frame.
        var hist = PerfMath.History(new List<float> { 16, 17, 90, 16, 18, 16, 17 }, 3, out int hstep);
        Check(hstep == 3 && hist.Length == 3 && hist[0] == 90 && hist[1] == 18 && hist[2] == 17, "history " + hstep + " " + string.Join(",", hist));
        Check(PerfMath.History(new List<float> { 1, 2 }, 240, out int one).Length == 2 && one == 1, "short history kept whole");

        // Record v3, load: each Mod's ticks become ms, costliest first, unknown owner left out.
        double tick = System.Diagnostics.Stopwatch.Frequency / 1000.0;
        var big = new StartupCost { PackageId = "big.mod", XmlTicks = (long)(100 * tick), StaticTicks = (long)(900 * tick) };
        var small = new StartupCost { PackageId = "small.mod", PatchTicks = (long)(50 * tick) };
        var load = PerfMath.StartupByMod(new[] { small, big, new StartupCost { PackageId = "", DefTicks = 999999 } }, 10000, 1);
        Check(load.Count == 1 && load[0].PackageId == "big.mod" && PerfMath.ModCountLoaded == 2 && Math.Abs(load[0].Ms - 1000) < 0.01 && Math.Abs(load[0].Share - 0.1) < 1e-6, "load by Mod");

        // Record v4, target: the multiplier over the sample by time (Smart Speed's 2.5x is 150
        // ticks a second); a change within the sample counts for as long as it lasted.
        Check(PerfMath.TargetTps(new List<float> { 10, 30 }, new List<float> { 2.5f, 2.5f }) == 150, "a Mod's target");
        Check(PerfMath.TargetTps(new List<float> { 30, 10 }, new List<float> { 6, 12 }) == 450, "a target that changed");
        Check(PerfMath.TargetTps(new List<float> { 16 }, new List<float> { 0 }) == 0 && PerfMath.TargetTps(new List<float>(), new List<float>()) == 0, "no target paused or without frames");
        gf.TargetTps = 150;

        // The perf record: versioned context.perf with the stages and the Mods.
        string dir = Rule19WriterTests.Rule19WriterOpen();
        var r = new PerfReport { Deep = true, Complete = true, Save = "Colony 1", Mods = 962, Instrumented = 2999, SetupMs = 812.5, Cost = costs };
        r.Stages.Add(new KeyValuePair<string, FrameStats>("Normal", f));
        gf.History = hist; gf.HistoryStep = hstep;
        r.Stages.Add(new KeyValuePair<string, FrameStats>("Superfast", gf));
        r.Load = new LoadReport { MenuMs = 10000, BeforeMs = 4000, Mods = load };
        r.Load.Add("ApplyPatches()", 1000); r.Load.Add("Static constructor calls", 200); r.Load.Add("ApplyPatches()", 500);
        costs.Mods[0].Spikes = 3; costs.Mods[0].MaxMs = 4.5; costs.Mods[0].SpikeMethod = "Auto:A.Tick";
        Writer.WritePerfStep("stage", "1/3 Paused begins");
        Writer.WritePerf(r);
        string text = Rule19WriterTests.Rule19WriterClose(dir);
        JsonElement perf = default;
        bool found = false, step = false;
        foreach (var line in text.Split('\n', StringSplitOptions.RemoveEmptyEntries))
        {
            var e = JsonDocument.Parse(line).RootElement;
            if (e.TryGetProperty("kind", out var k) && k.GetString() == "perf")
            {
                perf = e.GetProperty("context").GetProperty("perf");
                found = true;
            }
            if (e.TryGetProperty("kind", out var k2) && k2.GetString() == "perf-step")
            {
                var ps = e.GetProperty("context").GetProperty("perfStep");
                step = ps.GetProperty("step").GetString() == "stage" && ps.GetProperty("text").GetString() == "1/3 Paused begins" && !found;
            }
        }
        Check(found, "a perf line");
        Check(step, "a perf-step line before the record, with its step and text");
        if (found)
        {
            Check(perf.GetProperty("v").GetInt32() == PerfReport.Version && perf.GetProperty("deep").GetBoolean() && perf.GetProperty("save").GetString() == "Colony 1", "head");
            var st = perf.GetProperty("stages")[0];
            Check(st.GetProperty("speed").GetString() == "Normal" && st.GetProperty("tps").GetDouble() == 60 && st.GetProperty("p99Ms").GetDouble() == 99, "stage");
            var mod = perf.GetProperty("cost").GetProperty("mods")[0];
            Check(mod.GetProperty("id").GetString() == "a.mod" && mod.GetProperty("share").GetDouble() == 0.2 && mod.GetProperty("top").GetString() == "A.Tick", "mod row");
            Check(perf.GetProperty("cost").GetProperty("unattributedMs").GetDouble() == 9, "unattributed");
            Check(perf.GetProperty("v").GetInt32() == 4, "version 4");
            var ld = perf.GetProperty("load");
            Check(ld.GetProperty("menuMs").GetDouble() == 10000 && ld.GetProperty("beforeMs").GetDouble() == 4000 && ld.GetProperty("modCount").GetInt32() == 2 &&
                ld.GetProperty("steps").GetArrayLength() == 2 && ld.GetProperty("steps")[0].GetProperty("step").GetString() == "ApplyPatches()" && ld.GetProperty("steps")[0].GetProperty("ms").GetDouble() == 1500 && ld.GetProperty("mods")[0].GetProperty("staticMs").GetDouble() == 900, "load");
            var g = perf.GetProperty("stages")[1];
            Check(g.GetProperty("historyStep").GetInt32() == 3 && g.GetProperty("history").GetArrayLength() == 3 && g.GetProperty("history")[0].GetDouble() == 90, "stage history");
            Check(g.GetProperty("target").GetDouble() == 150 && !st.TryGetProperty("target", out _), "stage target, left out when unknown");
            var gc = g.GetProperty("gc");
            Check(g.GetProperty("hitches").GetInt32() == 3 && gc.GetProperty("count").GetInt32() == 7 && gc.GetProperty("gen2").GetInt32() == 1 &&
                gc.GetProperty("pauseMs").GetDouble() == 52 && gc.GetProperty("maxPauseMs").GetDouble() == 40 && gc.GetProperty("hitches").GetInt32() == 1 && gc.GetProperty("allocMBps").GetDouble() == 4, "stage gc");
            Check(mod.GetProperty("spikes").GetInt32() == 3 && mod.GetProperty("maxMs").GetDouble() == 4.5 && mod.GetProperty("spikeTop").GetString() == "A.Tick", "mod spikes");
        }
        return failed;
    }
}
