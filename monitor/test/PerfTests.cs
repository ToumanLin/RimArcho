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

        // The perf record: versioned context.perf with the stages and the Mods.
        string dir = Rule19WriterTests.Rule19WriterOpen();
        var r = new PerfReport { Deep = true, Complete = true, Save = "Colony 1", Mods = 962, Instrumented = 2999, SetupMs = 812.5, Cost = costs };
        r.Stages.Add(new KeyValuePair<string, FrameStats>("Normal", f));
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
        }
        return failed;
    }
}
