using System;
using System.Collections.Generic;
using System.Globalization;

namespace ArchoMonitor
{
    // PerfMath is the arithmetic of the lag analysis (19 §10): frame statistics of one sampled
    // stage and the time each Mod's own code took. No game or Waylith type is used, so the
    // tests run it without the game; Perf.cs feeds it from Waylith's profiler on 1.7.
    internal static class PerfMath
    {
        internal const string Game = "ludeon.rimworld";

        // Frames summarises one stage: the frame times in ms, the ticks played and the seconds.
        internal static FrameStats Frames(IList<float> ms, long ticks, double seconds)
        {
            var s = new FrameStats { Frames = ms.Count, Ticks = ticks, Seconds = seconds };
            if (ms.Count == 0 || seconds <= 0) return s;
            var sorted = new float[ms.Count];
            ms.CopyTo(sorted, 0);
            Array.Sort(sorted);
            double sum = 0;
            foreach (var x in sorted) sum += x;
            s.MeanMs = sum / sorted.Length;
            s.P50Ms = At(sorted, 0.50);
            s.P95Ms = At(sorted, 0.95);
            s.P99Ms = At(sorted, 0.99);
            s.MaxMs = sorted[sorted.Length - 1];
            s.Fps = sorted.Length / seconds;
            s.Tps = ticks / seconds;
            return s;
        }

        static double At(float[] sorted, double q) => sorted[Math.Min(sorted.Length - 1, Math.Max(0, (int)Math.Ceiling(sorted.Length * q) - 1))];

        // ByMod adds up the self time of the instrumented methods by the Mod they belong to.
        // A method with exactly one owner counts for it; the game's own methods count as the
        // game; a method whose code two Mods share, or whose owner is unknown, counts as
        // unattributed. Shares are of total, the sampled main-thread time.
        internal static ModCosts ByMod(IEnumerable<MethodCost> methods, double totalMs, int keep)
        {
            var r = new ModCosts { TotalMs = totalMs };
            var by = new Dictionary<string, ModCost>(StringComparer.Ordinal);
            foreach (var m in methods)
            {
                if (m.SelfMs <= 0) continue;
                r.MeasuredMs += m.SelfMs;
                if (m.Owners == null || m.Owners.Length != 1 || string.IsNullOrEmpty(m.Owners[0]))
                {
                    r.UnattributedMs += m.SelfMs;
                    continue;
                }
                string id = m.Owners[0];
                if (id == Game)
                {
                    r.GameMs += m.SelfMs;
                    continue;
                }
                if (!by.TryGetValue(id, out var c)) by[id] = c = new ModCost { PackageId = id };
                c.SelfMs += m.SelfMs;
                c.Calls += m.Calls;
                c.Methods++;
                if (m.Patch) c.PatchMs += m.SelfMs;
                if (c.TopMethod == null || m.SelfMs > c.TopMethodMs)
                {
                    c.TopMethod = m.Label;
                    c.TopMethodMs = m.SelfMs;
                }
            }
            var list = new List<ModCost>(by.Values);
            list.Sort((a, b) => b.SelfMs != a.SelfMs ? b.SelfMs.CompareTo(a.SelfMs) : string.CompareOrdinal(a.PackageId, b.PackageId));
            foreach (var c in list) r.ModsMs += c.SelfMs;
            r.ModCount = list.Count;
            if (list.Count > keep) list.RemoveRange(keep, list.Count - keep);
            foreach (var c in list) c.Share = totalMs > 0 ? c.SelfMs / totalMs : 0;
            r.Mods = list;
            return r;
        }

        // Batches packs patterns, in order, into groups whose method counts add up to at most
        // limit; patterns matching nothing or more than limit are dropped; at most max groups.
        internal static List<string[]> Batches(IList<string> patterns, IList<int> counts, int limit, int max)
        {
            var all = new List<string[]>();
            var cur = new List<string>();
            int left = limit;
            for (int i = 0; i < patterns.Count; i++)
            {
                int n = counts[i];
                if (n <= 0 || n > limit) continue;
                if (n > left)
                {
                    all.Add(cur.ToArray());
                    if (all.Count >= max) return all;
                    cur.Clear();
                    left = limit;
                }
                cur.Add(patterns[i]);
                left -= n;
            }
            if (cur.Count > 0 && all.Count < max) all.Add(cur.ToArray());
            return all;
        }

        // Label is the method name Waylith gives an instrumented method: "Auto:Type.Method".
        internal static string MethodName(string label)
        {
            if (label == null) return "";
            return label.StartsWith("Auto:", StringComparison.Ordinal) ? label.Substring(5) : label;
        }

        internal static string Ms(double v) => v.ToString("0.###", CultureInfo.InvariantCulture);
    }

    // PerfReport is one perf record (19 §10): how the game ran in each sampled stage and, with
    // method timing, which Mods' code took the time. Version 1.
    internal sealed class PerfReport
    {
        internal const int Version = 1;
        internal string Mode = "analysis"; // analysis: a game started for it; sample: a session's own sample
        internal string Save = "", Reason = "";
        internal bool Deep, Complete;
        internal int Mods, Instrumented;
        internal double SetupMs;
        internal readonly List<KeyValuePair<string, FrameStats>> Stages = new List<KeyValuePair<string, FrameStats>>();
        internal ModCosts Cost;

        internal void Write(Json j)
        {
            j.Raw("context").Open().Raw("perf").Open()
                .Num("v", Version).Str("mode", Mode).Bool("deep", Deep).Bool("complete", Complete).Str("save", Save)
                .Num("mods", Mods);
            if (Reason.Length > 0) j.Str("reason", Reason);
            if (Deep) j.Num("instrumented", Instrumented).Raw("setupMs").Plain(PerfMath.Ms(SetupMs));
            j.Raw("stages").Arr();
            foreach (var kv in Stages)
            {
                var f = kv.Value;
                j.Next().Open().Str("speed", kv.Key).Num("frames", f.Frames).Num("ticks", f.Ticks)
                    .Raw("seconds").Plain(PerfMath.Ms(f.Seconds)).Raw("fps").Plain(PerfMath.Ms(f.Fps)).Raw("tps").Plain(PerfMath.Ms(f.Tps))
                    .Raw("meanMs").Plain(PerfMath.Ms(f.MeanMs)).Raw("p50Ms").Plain(PerfMath.Ms(f.P50Ms)).Raw("p95Ms").Plain(PerfMath.Ms(f.P95Ms))
                    .Raw("p99Ms").Plain(PerfMath.Ms(f.P99Ms)).Raw("maxMs").Plain(PerfMath.Ms(f.MaxMs)).Close();
            }
            j.EndArr();
            if (Cost != null)
            {
                var c = Cost;
                j.Raw("cost").Open().Raw("totalMs").Plain(PerfMath.Ms(c.TotalMs)).Raw("measuredMs").Plain(PerfMath.Ms(c.MeasuredMs))
                    .Raw("modsMs").Plain(PerfMath.Ms(c.ModsMs)).Raw("gameMs").Plain(PerfMath.Ms(c.GameMs))
                    .Raw("unattributedMs").Plain(PerfMath.Ms(c.UnattributedMs)).Num("modCount", c.ModCount);
                j.Raw("mods").Arr();
                foreach (var m in c.Mods)
                {
                    j.Next().Open().Str("id", m.PackageId).Raw("ms").Plain(PerfMath.Ms(m.SelfMs)).Raw("share").Plain(m.Share.ToString("0.#####", CultureInfo.InvariantCulture))
                        .Raw("patchMs").Plain(PerfMath.Ms(m.PatchMs)).Num("calls", m.Calls).Num("methods", m.Methods).Str("top", PerfMath.MethodName(m.TopMethod)).Close();
                }
                j.EndArr().Close();
            }
            j.Close().Close();
        }
    }

    internal struct FrameStats
    {
        internal int Frames;
        internal long Ticks;
        internal double Seconds, MeanMs, P50Ms, P95Ms, P99Ms, MaxMs, Fps, Tps;
    }

    // MethodCost is one instrumented method's sampled self time and the Mods that own it.
    internal struct MethodCost
    {
        internal string Label;
        internal double SelfMs;
        internal long Calls;
        internal string[] Owners;
        internal bool Patch; // a Harmony prefix, postfix or finalizer
    }

    internal sealed class ModCost
    {
        internal string PackageId, TopMethod;
        internal double SelfMs, PatchMs, TopMethodMs, Share;
        internal long Calls;
        internal int Methods;
    }

    internal sealed class ModCosts
    {
        internal double TotalMs, MeasuredMs, ModsMs, GameMs, UnattributedMs;
        internal int ModCount;
        internal List<ModCost> Mods = new List<ModCost>();
    }
}
