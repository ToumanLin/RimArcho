using System;
using System.Collections.Generic;
using System.Reflection;
using System.Reflection.Emit;
using HarmonyLib;
using Verse;

namespace ArchoMonitor
{
    // ToggleMethods finds the methods with which a Mod draws a checkbox of its own, so the
    // settings window's record has its on or off (19 §2). A picture says neither, and which of two
    // pictures is "on" would be a guess. The method itself says it: it takes the value by
    // reference, turns it over when an invisible button is clicked, and then plays the game's
    // checkbox-on sound when the value is true and the off sound when it is false. All of that
    // must stand in its code. Without the sounds it may be a section that folds, and its value may
    // mean the opposite; such a one stays a text. Nothing is run or changed: the code is read, and
    // the method gets a prefix and a postfix that note the value.
    internal static class ToggleMethods
    {
        const int MaxMethods = 200;
        static readonly HashSet<Assembly> read = new HashSet<Assembly>();
        static Dictionary<string, Assembly> mods; // the running Mods' assemblies by name
        static int patched;

        // Install reads the assemblies of m's Mod and those of other Mods they use, each once.
        internal static void Install(Harmony h, Mod m)
        {
            if (h == null || m == null) return;
            try
            {
                if (mods == null)
                {
                    mods = new Dictionary<string, Assembly>();
                    foreach (var c in LoadedModManager.RunningMods)
                        foreach (var a in c.assemblies.loadedAssemblies) mods[a.GetName().Name] = a;
                }
                var todo = new Queue<Assembly>();
                todo.Enqueue(m.GetType().Assembly);
                if (m.Content != null) foreach (var a in m.Content.assemblies.loadedAssemblies) todo.Enqueue(a);
                while (todo.Count > 0)
                {
                    var a = todo.Dequeue();
                    if (a == typeof(Harmony).Assembly || a == typeof(ToggleMethods).Assembly || !read.Add(a)) continue;
                    foreach (var n in a.GetReferencedAssemblies()) if (mods.TryGetValue(n.Name, out var o)) todo.Enqueue(o);
                    foreach (var t in Types(a)) Patch(h, t);
                }
            }
            catch (Exception e) { Writer.Failure(e); }
        }

        static Type[] Types(Assembly a)
        {
            try { return a.GetTypes(); }
            catch (ReflectionTypeLoadException e) { return Array.FindAll(e.Types, t => t != null); }
        }

        static void Patch(Harmony h, Type t)
        {
            if (t.IsInterface || t.ContainsGenericParameters) return;
            MethodInfo[] ms;
            try { ms = t.GetMethods(BindingFlags.Instance | BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.DeclaredOnly); }
            catch { return; } // a type of a Mod that is not there
            foreach (var m in ms)
            {
                try
                {
                    int at = Param(m);
                    if (at < 0 || patched >= MaxMethods || !Proves(PatchProcessor.GetOriginalInstructions(m), at + (m.IsStatic ? 0 : 1))) continue;
                    h.Patch(m, prefix: new HarmonyMethod(AccessTools.Method(typeof(ToggleMethods), "Begin" + at)),
                        postfix: new HarmonyMethod(AccessTools.Method(typeof(ToggleMethods), "End" + at)));
                    patched++;
                }
                catch { }
            }
        }

        // Param is the index of m's only bool by reference among the first ten, -1 none.
        internal static int Param(MethodInfo m)
        {
            if (m.IsAbstract || m.ContainsGenericParameters) return -1;
            var ps = m.GetParameters();
            int at = -1;
            for (int i = 0; i < ps.Length; i++)
            {
                if (ps[i].ParameterType != typeof(bool).MakeByRefType() || ps[i].IsOut) continue;
                if (at >= 0) return -1;
                at = i;
            }
            return at < 10 ? at : -1;
        }

        // Proves: the code turns argument arg over, asks for a click on an invisible button, and
        // picks the checkbox sounds by it, on for true.
        internal static bool Proves(List<CodeInstruction> ins, int arg)
        {
            bool flips = false, clicks = false, sounds = false;
            for (int i = 0; i < ins.Count; i++)
            {
                if (ins[i].operand is MethodInfo f && f.DeclaringType?.Name == "Widgets" && f.Name.StartsWith("ButtonInvisible", StringComparison.Ordinal)) clicks = true;
                if (i + 3 >= ins.Count || Arg(ins[i]) != arg) continue;
                if (i + 5 < ins.Count && Arg(ins[i + 1]) == arg && ins[i + 2].opcode == OpCodes.Ldind_U1 && ins[i + 3].opcode == OpCodes.Ldc_I4_0
                    && ins[i + 4].opcode == OpCodes.Ceq && ins[i + 5].opcode == OpCodes.Stind_I1) flips = true;
                if (ins[i + 1].opcode != OpCodes.Ldind_U1) continue;
                var b = ins[i + 2].opcode;
                bool ifTrue = b == OpCodes.Brtrue || b == OpCodes.Brtrue_S;
                if (!ifTrue && b != OpCodes.Brfalse && b != OpCodes.Brfalse_S || !(ins[i + 2].operand is Label to)) continue;
                string next = Sound(ins[i + 3]), jump = Sound(ins.Find(o => o.labels.Contains(to)));
                string on = ifTrue ? jump : next, off = ifTrue ? next : jump;
                if (on == null || off == null) continue;
                if (on != "Checkbox_TurnedOn" || off != "Checkbox_TurnedOff") return false;
                sounds = true;
            }
            return flips && clicks && sounds;
        }

        static string Sound(CodeInstruction c) =>
            c != null && c.opcode == OpCodes.Ldsfld && c.operand is FieldInfo f && f.DeclaringType?.Name == "SoundDefOf" ? f.Name : null;

        static int Arg(CodeInstruction c)
        {
            var op = c.opcode;
            if (op == OpCodes.Ldarg_0) return 0;
            if (op == OpCodes.Ldarg_1) return 1;
            if (op == OpCodes.Ldarg_2) return 2;
            if (op == OpCodes.Ldarg_3) return 3;
            if (op != OpCodes.Ldarg_S && op != OpCodes.Ldarg) return -1;
            if (c.operand is ParameterInfo p) return p.Position + (p.Member is MethodBase m && !m.IsStatic ? 1 : 0);
            try { return Convert.ToInt32(c.operand, System.Globalization.CultureInfo.InvariantCulture); }
            catch { return -1; }
        }

        // One pair for each place the value can have among the arguments.
        static void Begin0(ref bool __0, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __0); }
        static void End0(ref bool __0, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __0); }
        static void Begin1(ref bool __1, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __1); }
        static void End1(ref bool __1, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __1); }
        static void Begin2(ref bool __2, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __2); }
        static void End2(ref bool __2, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __2); }
        static void Begin3(ref bool __3, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __3); }
        static void End3(ref bool __3, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __3); }
        static void Begin4(ref bool __4, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __4); }
        static void End4(ref bool __4, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __4); }
        static void Begin5(ref bool __5, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __5); }
        static void End5(ref bool __5, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __5); }
        static void Begin6(ref bool __6, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __6); }
        static void End6(ref bool __6, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __6); }
        static void Begin7(ref bool __7, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __7); }
        static void End7(ref bool __7, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __7); }
        static void Begin8(ref bool __8, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __8); }
        static void End8(ref bool __8, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __8); }
        static void Begin9(ref bool __9, out SettingsWindow.Mark __state) { __state = SettingsWindow.ToggleBegins(ref __9); }
        static void End9(ref bool __9, SettingsWindow.Mark __state) { SettingsWindow.ToggleEnds(__state, __9); }
    }
}
