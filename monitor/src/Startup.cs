#if RW_WAYLITH
using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Xml;
using HarmonyLib;
using RimWorld;
using Verse;

namespace ArchoMonitor
{
    // Startup times the game's load in a lag analysis game (19 §10, record v3): only with
    // -archoperf, so every ordinary session loads untouched (19 §3). Monitor's own code runs
    // once the Mod classes are made, so what came before (the engine, assemblies and content)
    // is one figure; after it, every step the game marks for its DeepProfiler (on the main
    // thread, outermost only) is timed by its label whether or not the profiler is on, and
    // each Mod's share of four of them: reading its Def XML, its XML patches, parsing its
    // Defs, its static constructors. The record holds what was measured by the menu.
    internal static class Startup
    {
        static readonly long t0 = Stopwatch.GetTimestamp();
        static readonly double TicksToMs = 1000.0 / Stopwatch.Frequency;
        internal static readonly LoadReport Report = new LoadReport();
        static readonly ConcurrentDictionary<string, StartupCost> mods = new ConcurrentDictionary<string, StartupCost>(StringComparer.Ordinal);
                [ThreadStatic] static int opDepth, defDepth;
        [ThreadStatic] static long opStart, defStart;
        [ThreadStatic] static string defMod;
        static bool on;

        internal static void Install(Harmony h)
        {
            if (Perf.Requested(Environment.GetCommandLineArgs()) == null) return;
            on = true;
            try { Hook(h); }
            catch (Exception e) { Monitor.Skipped.Add("startup " + e.GetType().Name); }
        }

        static void Hook(Harmony h)
        {
            try { Report.BeforeMs = (DateTime.Now - Process.GetCurrentProcess().StartTime).TotalMilliseconds; }
            catch (Exception) { Report.BeforeMs = -1; }
            main = System.Threading.Thread.CurrentThread.ManagedThreadId;
            Patch(h, AccessTools.Method(typeof(DeepProfiler), "Start", new[] { typeof(string) }), nameof(SectionStart), null);
            Patch(h, AccessTools.Method(typeof(DeepProfiler), "End"), nameof(SectionEnd), null);
            var loadDefs = AccessTools.GetDeclaredMethods(typeof(ModContentPack)).Find(m => m.Name == "LoadDefs" && !m.IsStatic);
            if (loadDefs == null) Monitor.Skipped.Add("startup LoadDefs");
            else h.Patch(loadDefs, postfix: new HarmonyMethod(typeof(Startup), nameof(ReadPostfix)));
            Patch(h, AccessTools.Method(typeof(PatchOperation), "Apply", new[] { typeof(XmlDocument) }), nameof(OpPrefix), nameof(OpFinalizer));
            Patch(h, AccessTools.Method(typeof(DirectXmlLoader), "DefFromNode"), nameof(DefPrefix), nameof(DefFinalizer));
            var newLoader = AccessTools.TypeByName("Verse.DirectXmlToObjectNew");
            if (newLoader != null) Patch(h, AccessTools.Method(newLoader, "DefFromNodeNew"), nameof(DefPrefix), nameof(DefFinalizer));
            Patch(h, AccessTools.Method(typeof(StaticConstructorOnStartupUtility), "CallAll"), nameof(StaticPrefix), null);
        }

        // Menu: the main menu is up: the load is over (Phases.Menu).
        internal static void Menu()
        {
            if (!on || Report.MenuMs > 0) return;
            Report.MenuMs = Report.BeforeMs + Since(t0);
            Report.Mods = PerfMath.StartupByMod(mods.Values, Report.MenuMs, 40);
        }

        static double Since(long t) => (Stopwatch.GetTimestamp() - t) * TicksToMs;

        static void Patch(Harmony h, MethodBase target, string prefix, string finalizer)
        {
            if (target == null) { Monitor.Skipped.Add("startup " + prefix); return; }
            try
            {
                h.Patch(target, prefix: new HarmonyMethod(typeof(Startup), prefix),
                    finalizer: finalizer == null ? null : new HarmonyMethod(typeof(Startup), finalizer));
            }
            catch (Exception e) { Monitor.Skipped.Add("startup " + e.GetType().Name); }
        }

        // --- the game's DeepProfiler sections, by label: the outermost on the thread that
        // loads the Mods (where Monitor is installed) and on Unity's main thread (where the
        // static constructors and atlas baking run once the load's long event ends); not the
        // worker threads, whose sections overlap them. An End whose Start came before Monitor
        // was installed is ignored. "Loading <type> mod class", one per Mod's main class, is
        // summed as one step and counted to the Mod that owns the type. ---
        static int main;

        // A wrapper section only runs the game's queued steps (ExecuteToExecuteWhenFinished,
        // and each queued action, labelled "Type -> method"): it is seen through, so the steps
        // inside count as outermost, and its own time outside them is kept under its label.
        static bool Through(string label) => label == "ExecuteToExecuteWhenFinished()" || label.Contains(" -> ");

        sealed class Section { internal string Label; internal long Start, Inner; }
        [ThreadStatic] static List<Section> open;

        static bool Watched() =>
            Report.MenuMs <= 0 && (System.Threading.Thread.CurrentThread.ManagedThreadId == main || UnityData.IsInMainThread);

        static void SectionStart(string label)
        {
            if (!Watched()) return;
            (open ??= new List<Section>()).Add(new Section { Label = label ?? "", Start = Stopwatch.GetTimestamp() });
        }

        static void SectionEnd()
        {
            if (open == null || open.Count == 0 || !Watched()) return;
            var top = open[open.Count - 1];
            open.RemoveAt(open.Count - 1);
            if (open.Exists(x => !Through(x.Label))) return; // inside a step already counted
            long ticks = Stopwatch.GetTimestamp() - top.Start;
            // its wrapper learns that this time is counted, in full
            if (open.Count > 0) open[open.Count - 1].Inner += ticks;
            if (Through(top.Label)) ticks -= top.Inner;
            if (ticks <= 0) return;
            string label = top.Label;
            const string pre = "Loading ", post = " mod class";
            if (label.StartsWith(pre, StringComparison.Ordinal) && label.EndsWith(post, StringComparison.Ordinal))
            {
                try
                {
                    var t = AccessTools.TypeByName(label.Substring(pre.Length, label.Length - pre.Length - post.Length));
                    string id = t == null ? null : Mods.OfAssembly(t.Assembly);
                    if (id != null) { var c = Of(id); c.Add(ref c.ClassTicks, ticks); }
                }
                catch (Exception) { }
                label = "Loading mod classes";
            }
            if (label == "ExecuteToExecuteWhenFinished()") label = "Queued steps";
            Report.Add(label, ticks * TicksToMs);
        }

        static StartupCost Of(string id) => mods.GetOrAdd(id ?? "", k => new StartupCost { PackageId = k });

        // --- reading a Mod's Def XML ---
        // LoadDefs returns a lazy sequence: the reading happens as the game walks it, so the
        // walk is what is timed.
        static void ReadPostfix(ModContentPack __instance, ref IEnumerable<LoadableXmlAsset> __result)
        {
            if (__result == null) return;
            try { __result = Timed(__result, Of(Mods.Id(__instance))); } catch (Exception) { }
        }

        static IEnumerable<LoadableXmlAsset> Timed(IEnumerable<LoadableXmlAsset> src, StartupCost c)
        {
            using (var e = src.GetEnumerator())
            {
                while (true)
                {
                    long t = Stopwatch.GetTimestamp();
                    bool more = e.MoveNext();
                    c.Add(ref c.XmlTicks, Stopwatch.GetTimestamp() - t);
                    if (!more) yield break;
                    yield return e.Current;
                }
            }
        }

        // --- its XML patches: the outermost operation's time, to the Mod that owns it ---
        static void OpPrefix()
        {
            if (opDepth++ == 0) opStart = Stopwatch.GetTimestamp();
        }
        static Exception OpFinalizer(Exception __exception, PatchOperation __instance)
        {
            if (opDepth > 0 && --opDepth == 0)
            {
                try { var c = Of(XmlTracker.ModOf(__instance)); c.Add(ref c.PatchTicks, Stopwatch.GetTimestamp() - opStart); } catch (Exception) { }
            }
            return __exception;
        }

        // --- parsing its Defs: the outermost DefFromNode, to the asset's Mod ---
        static void DefPrefix(LoadableXmlAsset loadingAsset)
        {
            if (defDepth++ != 0) return;
            defStart = Stopwatch.GetTimestamp();
            try { defMod = loadingAsset?.mod == null ? null : Mods.Id(loadingAsset.mod); } catch (Exception) { defMod = null; }
        }
        static Exception DefFinalizer(Exception __exception)
        {
            if (defDepth > 0 && --defDepth == 0 && defMod != null)
            {
                var c = Of(defMod);
                c.Add(ref c.DefTicks, Stopwatch.GetTimestamp() - defStart);
            }
            return __exception;
        }

        // --- static constructors: each type's, run here in the game's own order and timed;
        // the game's CallAll then finds them run (a static constructor runs once). One that
        // throws is left to CallAll, which logs it as it always does.
        static void StaticPrefix()
        {
            try
            {
                foreach (var t in GenTypes.AllTypesWithAttribute<StaticConstructorOnStartup>())
                {
                    long s = Stopwatch.GetTimestamp();
                    try { RuntimeHelpers.RunClassConstructor(t.TypeHandle); }
                    catch (Exception) { }
                    string id = Mods.OfAssembly(t.Assembly) ?? (t.Assembly == typeof(Pawn).Assembly ? PerfMath.Game : null);
                    if (id == null) continue;
                    var c = Of(id);
                    c.Add(ref c.StaticTicks, Stopwatch.GetTimestamp() - s);
                }
            }
            catch (Exception e) { Writer.Failure(e); }
        }
    }
}
#endif
