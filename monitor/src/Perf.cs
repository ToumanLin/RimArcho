#if RW_WAYLITH
using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.Linq;
using System.Reflection;
using HarmonyLib;
using RimWorld;
using Verse;
using Waylith.Profiling;
using Waylith.Profiling.Instrumentation;

namespace ArchoMonitor
{
    // Perf is the lag analysis on 1.7 (19 §10): in a game RimArcho started for it alone
    // (-archoperf, -archoperf=deep), it samples the loaded save paused, at 1x and at 3x with
    // Waylith's frame profiler, with deep also times the Mods' methods, writes one perf record
    // and quits. Without the switch nothing is patched and nothing runs: the overhead rule
    // (19 §3) holds for every ordinary session.
    internal static class Perf
    {
        internal const string Switch = "-archoperf";
        // HistoryPoints: a stage's frame history holds at most this many values (record v3).
        const int HistoryPoints = 240;
        const int CandidateLimit = 3000;
        const double MenuWaitS = 20;
        // StuckS: with the map loaded, waiting this long for the game to settle ends the
        // run with the reason, so a lag run that cannot start sampling still writes a record.
        const double StuckS = 300;
        static readonly TimeSpeed[] Speeds = { TimeSpeed.Paused, TimeSpeed.Normal, TimeSpeed.Superfast };
        // The stages: the three speeds without method timing, then with deep one Superfast
        // stage per batch of at most CandidateLimit methods (a big list has more patches).
        static readonly List<(TimeSpeed speed, int batch)> plan = new List<(TimeSpeed, int)>();
        static List<string[]> batches = new List<string[]>();
        static double batchTotalMs, refTotalMs;
        static readonly List<MethodCost> costs = new List<MethodCost>();

        static bool deep;
        static int stage = -1, readyFrames, warmFrames;
        static long readyAt, stageStart, last, menuAt, waitSince, mapAt;
        static int waitLines;
        const int MaxWaitLines = 40;
        static string waiting; // what Step waits for now, written once per change (PerfStep)
        static bool sampling, done, loadAsked;
        static int tickStart, ordinalStart;
        static readonly List<float> frames = new List<float>(4096);
        static readonly Dictionary<ProfilerLabelId, (double self, long calls)> labels = new Dictionary<ProfilerLabelId, (double, long)>();
        // perFrame: each label's self time in each frame it ran in (ms), for its spikes;
        // frameSelf the current frame's while a snapshot is read.
        static readonly Dictionary<ProfilerLabelId, List<float>> perFrame = new Dictionary<ProfilerLabelId, List<float>>();
        static readonly Dictionary<ProfilerLabelId, float> frameSelf = new Dictionary<ProfilerLabelId, float>();
        // GC during a speed stage's sample (record v2): each frame's pause, and the runtime's
        // counters when the sample began.
        static readonly List<float> pauses = new List<float>(4096);
        static TimeSpan lastPause;
        static int gcStart, gen2Start;
        // rates: the game's TickRateMultiplier at each sampled frame (record v4).
        static readonly List<float> rates = new List<float>(4096);
        static long allocStart;
        const int MaxBatches = 6;
        static PerfReport report;
        static HashSet<MethodBase> patchMethods;
        static readonly double TicksToMs = 1000.0 / Stopwatch.Frequency;

        // Requested reads the switch: null without it, else "" or "deep".
        internal static string Requested(string[] args)
        {
            foreach (var a in args ?? Array.Empty<string>())
            {
                if (a == null || !a.StartsWith(Switch, StringComparison.OrdinalIgnoreCase)) continue;
                string rest = a.Substring(Switch.Length);
                if (rest.Length == 0) return "";
                if (rest[0] == '=' || rest[0] == ':') return rest.Substring(1).Trim().ToLowerInvariant();
            }
            return null;
        }

        internal static void Install(Harmony h)
        {
            string mode = Requested(Environment.GetCommandLineArgs());
            if (mode == null) return;
            deep = mode == "deep";
            report = new PerfReport { Deep = deep, Load = Startup.Report };
            Patch(h, AccessTools.Method(typeof(Root_Play), "Update"), postfix: nameof(Frame));
            Patch(h, AccessTools.Method(typeof(UIRoot_Entry), "UIRootUpdate"), postfix: nameof(MenuFrame));
            // A measured game is never saved and never slowed down by threats.
            Patch(h, AccessTools.Method(typeof(Autosaver), "AutosaverTick"), prefix: nameof(Skip));
            Patch(h, AccessTools.PropertyGetter(typeof(TimeSlower), "ForcedNormalSpeed"), postfix: nameof(NotSlowed));
        }

        static void Patch(Harmony h, MethodBase target, string prefix = null, string postfix = null)
        {
            if (target == null) { Monitor.Skipped.Add("perf " + (prefix ?? postfix)); return; }
            try
            {
                h.Patch(target, prefix: prefix == null ? null : new HarmonyMethod(typeof(Perf), prefix),
                    postfix: postfix == null ? null : new HarmonyMethod(typeof(Perf), postfix));
            }
            catch (Exception e) { Monitor.Skipped.Add("perf " + e.GetType().Name); }
        }

        static bool Skip() => false;
        static void NotSlowed(ref bool __result) { __result = false; }

        // The test run copies the save as autostart.rws; when the main menu stays up (a Mod's
        // menu code can fail before dev mode's autostart), load it directly.
        static void MenuFrame()
        {
            try
            {
                if (loadAsked || LongEventHandler.AnyEventNowOrWaiting) return;
                long now = Stopwatch.GetTimestamp();
                if (menuAt == 0) { menuAt = now; return; }
                if ((now - menuAt) * TicksToMs < MenuWaitS * 1000) return;
                loadAsked = true;
                if (System.IO.File.Exists(GenFilePaths.FilePathForSavedGame("autostart")))
                {
                    Writer.WritePerfStep("menu", "the main menu stayed up " + MenuWaitS + " s: loading autostart");
                    GameDataSaveLoader.LoadGame("autostart");
                }
                else End("no save to load");
            }
            catch (Exception e) { Writer.Failure(e); End("load failed"); }
        }

        static void Frame()
        {
            if (done) return;
            try { Step(); }
            catch (Exception e) { Writer.Failure(e); End("analysis failed: " + e.GetType().Name); }
        }

        static void Step()
        {
            long now = Stopwatch.GetTimestamp();
            string wait = Find.CurrentMap == null ? "map" : LongEventHandler.AnyEventNowOrWaiting ? "long event" : null;
            if (wait != null)
            {
                readyFrames = 0;
                Waiting(wait, now);
                return;
            }
            DismissPausing();
            if (stage < 0)
            {
                if (readyFrames++ == 0) readyAt = now;
                if (!PerfMath.Ready(readyFrames, (now - readyAt) * TicksToMs / 1000)) { Waiting("ready frames", now); return; }
                Waiting(null, now);
                Begin();
                stage = 0;
                StartStage(now);
                return;
            }
            var tm = Find.TickManager;
            if (tm.CurTimeSpeed != plan[stage].speed) tm.CurTimeSpeed = plan[stage].speed;
            double elapsed = (now - stageStart) * TicksToMs / 1000;
            if (!sampling)
            {
                if (PerfMath.WarmedUp(++warmFrames, elapsed))
                {
                    sampling = true;
                    stageStart = now;
                    tickStart = tm.TicksGame;
                    frames.Clear();
                    pauses.Clear();
                    rates.Clear();
                    lastPause = GC.GetTotalPauseDuration();
                    gcStart = GC.CollectionCount(0);
                    gen2Start = GC.CollectionCount(2);
                    allocStart = GC.GetTotalAllocatedBytes(false);
                    ordinalStart = FrameProfiler.CompletedFrameCount + 1;
                }
            }
            else
            {
                frames.Add((float)((now - last) * TicksToMs));
                var pause = GC.GetTotalPauseDuration();
                pauses.Add((float)(pause - lastPause).TotalMilliseconds);
                lastPause = pause;
                // through the getter, so a Mod that patches it (Smart Speed) counts
                rates.Add(tm.TickRateMultiplier);
                if (PerfMath.Sampled(frames.Count, elapsed))
                {
                    EndStage(now);
                    if (++stage >= plan.Count) { Finish(); return; }
                    StartStage(Stopwatch.GetTimestamp());
                    now = Stopwatch.GetTimestamp();
                }
            }
            last = now;
        }

        // Waiting writes what Step waits for when it changes (null: it waits no longer), and
        // ends the run once it has waited StuckS with the map loaded (the 12-14 Linux VM's
        // lag run timed out with nothing between the play phase and the end).
        static void Waiting(string what, long now)
        {
            if (what != null && what != "map" && mapAt == 0) mapAt = now;
            if (what != waiting)
            {
                // a long event flickering on and off must not fill the log
                if (++waitLines <= MaxWaitLines)
                {
                    if (what == null) Writer.WritePerfStep("ready", "waited " + Seconds(now - waitSince) + " s for " + waiting);
                    else Writer.WritePerfStep("wait", what);
                }
                waiting = what;
                waitSince = now;
            }
            if (what != null && stage < 0 && mapAt != 0 && (now - mapAt) * TicksToMs >= StuckS * 1000)
                End("stuck waiting for " + what + " " + StuckS + " s after the map loaded");
        }

        static string Seconds(long ticks) => ((ticks) * TicksToMs / 1000).ToString("0.0", System.Globalization.CultureInfo.InvariantCulture);

        static string StageName(int i) => plan[i].speed + (plan[i].batch >= 0 ? " batch " + (plan[i].batch + 1) + "/" + batches.Count : "");

        static void StartStage(long now)
        {
            Writer.WritePerfStep("stage", (stage + 1) + "/" + plan.Count + " " + StageName(stage) + " begins");
            int batch = plan[stage].batch;
            if (batch >= 0)
            {
                // Rewriting the methods takes a moment (19 §10): before the warm-up, never in a sample.
                var sw = Stopwatch.StartNew();
                if (ProfilerInstrumentation.IsEnabled) ProfilerInstrumentation.SetEnabled(false);
                ProfilerInstrumentation.SetTargets(batches[batch]);
                ProfilerInstrumentation.SetEnabled(true);
                report.Instrumented += ProfilerInstrumentation.InstrumentedMethodCount;
                report.SetupMs += sw.Elapsed.TotalMilliseconds;
                now = Stopwatch.GetTimestamp();
            }
            stageStart = now;
            last = now;
            sampling = false;
            warmFrames = 0;
            Find.TickManager.CurTimeSpeed = plan[stage].speed;
        }

        static void Begin()
        {
            report.Mods = LoadedModManager.RunningModsListForReading.Count;
            report.Save = Phases.LastSave;
            FrameProfiler.SetHistoryCapacity(10000);
            FrameProfiler.SetMainThreadOnly(true);
            FrameProfiler.SetAllocationTracking(false);
            FrameProfiler.AutoMuteTrivialLabels = !deep;
            FrameProfiler.SetEnabled(true);
            plan.Clear();
            foreach (var sp in Speeds) plan.Add((sp, -1));
            if (deep)
            {
                batches = Batches(Targets(), CandidateLimit, MaxBatches);
                for (int b = 0; b < batches.Count; b++) plan.Add((TimeSpeed.Superfast, b));
            }
        }

        static void EndStage(long now)
        {
            double secs = (now - stageStart) * TicksToMs / 1000;
            Writer.WritePerfStep("stage", (stage + 1) + "/" + plan.Count + " " + StageName(stage) + " ends: " + frames.Count + " frames in " + Seconds(now - stageStart) + " s");
            if (plan[stage].batch < 0)
            {
                var fs = PerfMath.Frames(frames, Find.TickManager.TicksGame - tickStart, secs);
                // CollectionCount(0) counts every collection (a gen 2 one collects gen 0 too)
                PerfMath.Gc(ref fs, frames, pauses, GC.CollectionCount(0) - gcStart, GC.CollectionCount(2) - gen2Start, GC.GetTotalAllocatedBytes(false) - allocStart);
                fs.TargetTps = PerfMath.TargetTps(frames, rates);
                fs.History = PerfMath.History(frames, HistoryPoints, out fs.HistoryStep);
                report.Stages.Add(new KeyValuePair<string, FrameStats>(plan[stage].speed.ToString(), fs));
                return;
            }
            labels.Clear();
            perFrame.Clear();
            batchTotalMs = 0;
            var table = ProfilerPathTable.Entries;
            using (FrameProfiler.BeginRead())
            {
                int count = FrameProfiler.HistoryCount;
                for (int off = 0; off < count; off++)
                {
                    if (!FrameProfiler.TryGetHistorySnapshot(off, out var s) || s.captureOrdinal < ordinalStart) break;
                    batchTotalMs += s.totalMs;
                    frameSelf.Clear();
                    for (int i = 0; i < s.pathEntryCount; i++)
                    {
                        var e = s.pathEntries[i];
                        if ((uint)e.pathId >= (uint)table.Length || e.pathId <= ProfilerPathTable.Overflow) continue;
                        var lab = table[e.pathId].labelId;
                        labels.TryGetValue(lab, out var t);
                        labels[lab] = (t.self + e.selfMicroseconds, t.calls + e.calls);
                        frameSelf.TryGetValue(lab, out var f);
                        frameSelf[lab] = f + (float)(e.selfMicroseconds / 1000.0);
                    }
                    foreach (var kv in frameSelf)
                    {
                        if (!perFrame.TryGetValue(kv.Key, out var list)) perFrame[kv.Key] = list = new List<float>();
                        list.Add(kv.Value);
                    }
                }
            }
            // Each batch is a sample of its own: scale its times to the first batch's length,
            // so the Mods' shares add up across batches.
            if (refTotalMs <= 0) refTotalMs = batchTotalMs;
            double scale = batchTotalMs > 0 ? refTotalMs / batchTotalMs : 0;
            foreach (var m in Methods())
            {
                var c = m;
                c.SelfMs *= scale;
                costs.Add(c);
            }
            ProfilerInstrumentation.SetEnabled(false);
        }

        static void Finish()
        {
            report.Complete = true;
            if (deep) report.Cost = PerfMath.ByMod(costs, refTotalMs, 40);
            End(null);
        }

        static void End(string reason)
        {
            if (done) return;
            done = true;
            try
            {
                if (ProfilerInstrumentation.IsEnabled) ProfilerInstrumentation.SetEnabled(false);
                if (FrameProfiler.Enabled) FrameProfiler.SetEnabled(false);
            }
            catch (Exception e) { Writer.Failure(e); }
            if (reason != null) report.Reason = reason;
            Writer.WritePerf(report);
            Writer.Close();
            UnityEngine.Application.Quit();
        }

        // Windows that pause the game (letters, update notes) would stop the clock.
        static void DismissPausing()
        {
            var stack = Find.WindowStack;
            if (stack == null) return;
            foreach (var w in stack.Windows.ToArray())
                if (w.forcePause || w is LudeonTK.EditWindow_Log) stack.TryRemove(w, false);
        }

        // Targets: every Harmony prefix, postfix and finalizer a Mod added, then the Mods' own
        // tick, update, draw and GUI methods, as long as the total stays under CandidateLimit.
        static string[] Targets()
        {
            var unique = AppDomain.CurrentDomain.GetAssemblies().GroupBy(a => a.GetName().Name, StringComparer.OrdinalIgnoreCase)
                .Where(g => g.Count() == 1).Select(g => g.Key).ToHashSet(StringComparer.OrdinalIgnoreCase);
            patchMethods = new HashSet<MethodBase>();
            var patterns = new List<string>();
            var seen = new HashSet<string>(StringComparer.Ordinal);
            foreach (var orig in Harmony.GetAllPatchedMethods())
            {
                var info = Harmony.GetPatchInfo(orig);
                if (info == null) continue;
                foreach (var p in info.Prefixes.Concat(info.Postfixes).Concat(info.Finalizers))
                {
                    var pm = p.PatchMethod;
                    var t = pm?.DeclaringType;
                    string an = t?.Assembly.GetName().Name;
                    if (an == null || !unique.Contains(an) || Mods.OfAssembly(t.Assembly) == null || t.FullName.IndexOf('<') >= 0) continue;
                    patchMethods.Add(pm);
                    string pat = an + "!" + t.FullName.Replace('+', '.') + "::" + pm.Name;
                    if (seen.Add(pat)) patterns.Add(pat);
                }
            }
            var mods = AppDomain.CurrentDomain.GetAssemblies().Where(a => !a.IsDynamic && unique.Contains(a.GetName().Name) && Mods.OfAssembly(a) != null)
                .Select(a => a.GetName().Name).Where(n => n.IndexOfAny(new[] { '*', '?', '!', ':' }) < 0).OrderBy(n => n, StringComparer.OrdinalIgnoreCase);
            foreach (var m in new[] { "*Tick*", "*Update*", "*Draw*", "*OnGUI*" })
                foreach (var n in mods) patterns.Add(n + "!*::" + m);
            return patterns.ToArray();
        }

        // Batches splits the patterns into groups of at most limit methods each, in order, and
        // keeps at most max groups; a pattern matching more than limit methods alone is left out.
        static List<string[]> Batches(string[] patterns, int limit, int max)
        {
            var counts = ProfilerInstrumentation.CountMatches(patterns, out _);
            return PerfMath.Batches(patterns, counts, limit, max);
        }

        // Methods resolves each sampled "Auto:" label to its methods through Waylith's table of
        // instrumented methods (no public lookup exists in 1.7.5028), then to their Mods.
        static IEnumerable<MethodCost> Methods()
        {
            var byLabel = new Dictionary<ProfilerLabelId, List<MethodBase>>();
            var field = AccessTools.Field(typeof(ProfilerInstrumentation), "instrumentedMethods");
            if (field?.GetValue(null) is IDictionary entries)
            {
                foreach (DictionaryEntry item in entries)
                {
                    var entry = item.Value;
                    var et = entry.GetType();
                    if (!(et.GetField("Label")?.GetValue(entry) is ProfilerLabelId label)) continue;
                    var match = et.GetField("Match")?.GetValue(entry);
                    if (!(match?.GetType().GetField("Module")?.GetValue(match) is Module module) ||
                        !(match.GetType().GetField("Token")?.GetValue(match) is int token)) continue;
                    MethodBase m;
                    try { m = module.ResolveMethod(token); }
                    catch (Exception) { continue; }
                    if (m == null) continue;
                    if (!byLabel.TryGetValue(label, out var list)) byLabel[label] = list = new List<MethodBase>();
                    list.Add(m);
                }
            }
            var game = typeof(TickManager).Assembly;
            foreach (var kv in labels)
            {
                string name = FrameProfiler.GetLabel(kv.Key);
                if (name == null || !name.StartsWith("Auto:", StringComparison.Ordinal)) continue;
                string[] owners = Array.Empty<string>();
                bool patch = false;
                if (byLabel.TryGetValue(kv.Key, out var ms))
                {
                    owners = ms.Select(m => m.Module.Assembly == game ? PerfMath.Game : Mods.OfAssembly(m.Module.Assembly))
                        .Where(o => o != null).Distinct().ToArray();
                    patch = patchMethods != null && ms.Any(patchMethods.Contains);
                }
                perFrame.TryGetValue(kv.Key, out var runs);
                int spikes = PerfMath.Spikes(runs, out double maxMs);
                yield return new MethodCost { Label = name, SelfMs = kv.Value.self / 1000, Calls = kv.Value.calls, Owners = owners, Patch = patch, Spikes = spikes, MaxMs = maxMs };
            }
        }
    }
}
#endif
