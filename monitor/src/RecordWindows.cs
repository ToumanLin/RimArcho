using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using HarmonyLib;
using RimWorld;
using Verse;

namespace ArchoMonitor
{
    // RecordWindows opens every Mod's settings window once (19 §2): in a game RimArcho started
    // for it alone (-archosettings), at the main menu, one after another the way the options
    // list does, until SettingsWindow has written each; then the game quits. Without the switch
    // nothing is patched and nothing runs (19 §3). A line before each window names it, so a
    // window that hangs or crashes the game is known, and the next game can leave it out.
    internal static class RecordWindows
    {
        internal const string Switch = "-archosettings";
        // SkipFile in the data root lists what not to open: packageId, tab, class per line.
        internal const string SkipFile = "ArchoMonitor-skip.txt";
        const int ReadyFrames = 60; // at the menu, before the first window
        const long WindowMs = 10000; // one window's most, when it never gets to draw
        const long GoneMs = 1000;    // closed by itself, nothing in its place

        static readonly List<Mod> todo = new List<Mod>();
        static readonly Stopwatch clock = Stopwatch.StartNew();
        static int at = -1, ready;
        static bool done;
        static long since, gone;

        internal static bool Requested(string[] args)
        {
            foreach (var a in args ?? Array.Empty<string>())
                if (string.Equals(a, Switch, StringComparison.OrdinalIgnoreCase)) return true;
            return false;
        }

        // Skips reads the skip file's lines into keys (Key); lines of another shape are ignored.
        internal static HashSet<string> Skips(IEnumerable<string> lines)
        {
            var keys = new HashSet<string>(StringComparer.Ordinal);
            foreach (var l in lines)
            {
                var p = (l ?? "").Trim('\r', '\n', ' ', '\ufeff').Split('\t');
                if (p.Length == 2 && p[0].Length > 0 && p[1].Length > 0) keys.Add(Key(p[0], p[1]));
            }
            return keys;
        }

        internal static string Key(string packageId, string cls) => (packageId ?? "").ToLowerInvariant() + "\t" + (cls ?? "");

        internal static void Install(Harmony h)
        {
            if (!Requested(Environment.GetCommandLineArgs())) return;
            SettingsWindow.OpeningOnly = true;
            Patch(h, AccessTools.Method(typeof(UIRoot_Entry), "UIRootUpdate"), postfix: nameof(Frame));
            // a Mod that restarts the game for a changed setting would start it over
            Patch(h, AccessTools.Method(typeof(GenCommandLine), "Restart"), prefix: nameof(NoRestart));
        }

        static void Patch(Harmony h, System.Reflection.MethodBase target, string prefix = null, string postfix = null)
        {
            if (target == null) { Monitor.Skipped.Add("record " + (prefix ?? postfix)); return; }
            try
            {
                h.Patch(target, prefix: prefix == null ? null : new HarmonyMethod(typeof(RecordWindows), prefix),
                    postfix: postfix == null ? null : new HarmonyMethod(typeof(RecordWindows), postfix));
            }
            catch (Exception e) { Monitor.Skipped.Add("record " + e.GetType().Name); }
        }

        static bool NoRestart()
        {
            Writer.WriteRecordStep("restart", at + 1, todo.Count, null, "a restart was not made");
            return false;
        }

        static void Frame()
        {
            if (done) return;
            try { Step(); }
            catch (Exception e)
            {
                Writer.Failure(e);
                if (at < 0) End("failed: " + e.GetType().Name);
                else Skip(e);
            }
        }

        static void Step()
        {
            if (Current.ProgramState != ProgramState.Entry || LongEventHandler.AnyEventNowOrWaiting || Find.WindowStack == null) return;
            if (at < 0)
            {
                if (++ready < ReadyFrames) return;
                List();
                Next();
                return;
            }
            long now = clock.ElapsedMilliseconds;
            if (!SettingsWindow.IsWritten)
            {
                if (SettingsWindow.IsOpen) gone = now;
                if (now - since < WindowMs && now - gone < GoneMs) return;
            }
            Close();
            if (!SettingsWindow.IsWritten) Writer.WriteRecordStep("skip", at + 1, todo.Count, SettingsRecord.Describe(todo[at]), "nothing drawn");
            Next();
        }

        static void List()
        {
            var skips = new HashSet<string>();
            string path = Path.Combine(Paths.DataRoot(), SkipFile);
            if (File.Exists(path)) skips = Skips(File.ReadAllLines(path));
            foreach (Mod m in LoadedModManager.ModHandles)
            {
                // the options list's own condition; Describe is null without a Mod folder
                var f = SettingsRecord.Describe(m);
                if (f.HasValue && f.Value.Title.Length > 0 && !skips.Contains(Key(f.Value.PackageId, f.Value.Class))) todo.Add(m);
            }
            Writer.WriteRecordStep("begin", 0, todo.Count, null, "");
        }

        static void Next()
        {
            Close(); // what opened by itself since (news, a restart note)
            if (++at >= todo.Count) { End(""); return; }
            Writer.WriteRecordStep("window", at + 1, todo.Count, SettingsRecord.Describe(todo[at]), "");
            since = gone = clock.ElapsedMilliseconds;
            SettingsWindow.Open(todo[at]);
        }

        static void Skip(Exception e)
        {
            try
            {
                e = e is System.Reflection.TargetInvocationException && e.InnerException != null ? e.InnerException : e;
                Writer.WriteRecordStep("skip", at + 1, todo.Count, SettingsRecord.Describe(todo[at]), e.GetType().Name + ": " + e.Message);
            }
            catch (Exception x) { Writer.Failure(x); }
            SettingsWindow.IsWritten = true; // nothing more to wait for: Step goes on
        }

        // Close closes the settings window and whatever it opened; the main menu is no window.
        static void Close()
        {
            foreach (var w in new List<Window>(Find.WindowStack.Windows))
            {
                if (w is ImmediateWindow || w is MainTabWindow || w.layer == WindowLayer.GameUI && !(w is Dialog_ModSettings) && !SettingsWindow.Follows(w)) continue;
                try { Find.WindowStack.TryRemove(w, false); }
                catch (Exception e) { Writer.Failure(e); }
            }
        }

        static void End(string text)
        {
            done = true;
            Writer.WriteRecordStep("done", Math.Max(at, 0), todo.Count, null, text);
            Writer.Close();
            UnityEngine.Application.Quit();
        }
    }
}
