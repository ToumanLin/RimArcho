using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using System.Reflection.Emit;
using HarmonyLib;
using Verse;

namespace ArchoMonitor
{
    // SettingsFields finds the settings field behind a control of a settings window, and the
    // name the Mod stores it under, so RimArcho can change the value in the settings file
    // (16 §2.9). It only reads: the Mod's ExposeData is read as instructions, never run, and a
    // field is recognised by its address (a control drawn with a reference to it) or, failing
    // that, by being the only field with the control's value.
    internal static class SettingsFields
    {
        const int MaxFields = 400;

        internal sealed class Cand
        {
            internal FieldInfo F;
            internal string Name;     // the field's name
            internal string Type;     // bool, int, float, string
            internal string Key, Def; // the Scribe label and default ExposeData names; null unknown
            internal bool Static, Bad, Taken;
            internal string Value;    // tests only: the value ByValue reads when F is null
            internal AccessTools.FieldRef<object, bool> IB;
            internal AccessTools.FieldRef<bool> SB;
            internal AccessTools.FieldRef<object, int> II;
            internal AccessTools.FieldRef<int> SI;
            internal AccessTools.FieldRef<object, float> IF;
            internal AccessTools.FieldRef<float> SF;
        }

        static readonly Dictionary<Type, List<Cand>> cache = new Dictionary<Type, List<Cand>>();
        static List<Cand> cands;
        static object target;

        // Prepare sets the settings object whose fields the next frame's controls may be; null
        // for none.
        internal static void Prepare(object settings)
        {
            cands = null;
            target = settings;
            if (settings == null) return;
            var t = settings.GetType();
            if (!cache.TryGetValue(t, out cands))
            {
                try { cands = Build(t); }
                catch (Exception e) { cands = new List<Cand>(); Writer.Failure(e); }
                cache[t] = cands;
            }
            foreach (var c in cands) c.Taken = false;
        }

        // Use sets the candidates directly; for tests.
        internal static void Use(List<Cand> list)
        {
            cands = list;
            target = null;
            if (list != null) foreach (var c in list) c.Taken = false;
        }

        static List<Cand> Build(Type t)
        {
            var list = new List<Cand>();
            var keys = new Dictionary<FieldInfo, KeyValuePair<string, string>>();
            const BindingFlags own = BindingFlags.Instance | BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.DeclaredOnly;
            for (var c = t; c != null && c != typeof(object) && c.FullName != "Verse.ModSettings"; c = c.BaseType)
            {
                var m = c.GetMethod("ExposeData", own, null, Type.EmptyTypes, null);
                if (m != null)
                {
                    try { Scan(PatchProcessor.GetOriginalInstructions(m), keys); }
                    catch { }
                }
                foreach (var f in c.GetFields(own)) Consider(list, f);
            }
            // a static field of another class that ExposeData stores is a setting too
            foreach (var kv in keys)
            {
                if (kv.Key.IsStatic && !list.Exists(o => o.F == kv.Key)) Consider(list, kv.Key);
            }
            foreach (var c in list)
            {
                if (keys.TryGetValue(c.F, out var k)) { c.Key = k.Key; c.Def = k.Value; }
            }
            return list;
        }

        static void Consider(List<Cand> list, FieldInfo f)
        {
            if (list.Count >= MaxFields || f.IsLiteral || f.IsInitOnly) return;
            string type = TypeName(f.FieldType);
            if (type != null) list.Add(new Cand { F = f, Name = f.Name, Type = type, Static = f.IsStatic });
        }

        internal static string TypeName(Type t)
        {
            if (t == typeof(bool)) return "bool";
            if (t == typeof(int)) return "int";
            if (t == typeof(float)) return "float";
            if (t == typeof(string)) return "string";
            return null;
        }

        // Scan reads ExposeData's instructions for Scribe_Values.Look(ref field, "label",
        // default, forceSave) and notes each field's label and, when it is a constant, default.
        // Only this exact shape counts: the field's address, the label, at most two more
        // instructions, the call.
        internal static void Scan(List<CodeInstruction> ins, Dictionary<FieldInfo, KeyValuePair<string, string>> keys)
        {
            for (int i = 0; i + 2 < ins.Count; i++)
            {
                var op = ins[i].opcode;
                if ((op != OpCodes.Ldflda && op != OpCodes.Ldsflda) || !(ins[i].operand is FieldInfo f)) continue;
                if (ins[i + 1].opcode != OpCodes.Ldstr || !(ins[i + 1].operand is string label) || label.Length == 0) continue;
                int call = -1;
                for (int j = i + 2; j < ins.Count && j <= i + 4; j++)
                {
                    if (IsLook(ins[j])) { call = j; break; }
                    if (ins[j].opcode == OpCodes.Ldflda || ins[j].opcode == OpCodes.Ldsflda) break;
                }
                if (call < 0) continue;
                string def = null;
                if (call == i + 4) def = Constant(ins[i + 2], f.FieldType); // default, then forceSave
                keys[f] = new KeyValuePair<string, string>(label, def);
            }
        }

        static bool IsLook(CodeInstruction c)
        {
            return (c.opcode == OpCodes.Call || c.opcode == OpCodes.Callvirt) && c.operand is MethodInfo m && m.Name == "Look" && m.DeclaringType != null && m.DeclaringType.Name == "Scribe_Values";
        }

        // Constant is a default the instruction loads, as the settings file would store it;
        // null when it is not a constant of the field's type.
        internal static string Constant(CodeInstruction c, Type type)
        {
            var op = c.opcode;
            long? n = null;
            if (op == OpCodes.Ldc_I4_0) n = 0;
            else if (op == OpCodes.Ldc_I4_1) n = 1;
            else if (op == OpCodes.Ldc_I4_2) n = 2;
            else if (op == OpCodes.Ldc_I4_3) n = 3;
            else if (op == OpCodes.Ldc_I4_4) n = 4;
            else if (op == OpCodes.Ldc_I4_5) n = 5;
            else if (op == OpCodes.Ldc_I4_6) n = 6;
            else if (op == OpCodes.Ldc_I4_7) n = 7;
            else if (op == OpCodes.Ldc_I4_8) n = 8;
            else if (op == OpCodes.Ldc_I4_M1) n = -1;
            else if ((op == OpCodes.Ldc_I4 || op == OpCodes.Ldc_I4_S) && c.operand != null) n = Convert.ToInt64(c.operand, CultureInfo.InvariantCulture);
            if (n.HasValue)
            {
                if (type == typeof(bool)) return n.Value != 0 ? "True" : "False";
                if (type == typeof(int)) return n.Value.ToString(CultureInfo.InvariantCulture);
                return null;
            }
            if (op == OpCodes.Ldc_R4 && type == typeof(float) && c.operand is float r) return Float(r);
            if (op == OpCodes.Ldstr && type == typeof(string) && c.operand is string s) return s;
            return null;
        }

        internal static string Float(float f) => f.ToString("0.#######", CultureInfo.InvariantCulture);

        // Find is the index of the candidate whose field v is, or -1. It compares addresses
        // and writes nothing.
        internal static unsafe int Find(ref bool v)
        {
            if (cands == null) return -1;
            fixed (bool* p = &v)
            {
                for (int i = 0; i < cands.Count; i++)
                {
                    var c = cands[i];
                    if (c.Bad || c.F == null || c.Type != "bool") continue;
                    try
                    {
                        if (c.Static)
                        {
                            if (c.SB == null) c.SB = AccessTools.StaticFieldRefAccess<bool>(c.F);
                            fixed (bool* q = &c.SB()) if (q == p) return i;
                        }
                        else
                        {
                            if (c.IB == null) c.IB = AccessTools.FieldRefAccess<object, bool>(c.F);
                            fixed (bool* q = &c.IB(target)) if (q == p) return i;
                        }
                    }
                    catch { c.Bad = true; }
                }
            }
            return -1;
        }

        internal static unsafe int Find(ref int v)
        {
            if (cands == null) return -1;
            fixed (int* p = &v)
            {
                for (int i = 0; i < cands.Count; i++)
                {
                    var c = cands[i];
                    if (c.Bad || c.F == null || c.Type != "int") continue;
                    try
                    {
                        if (c.Static)
                        {
                            if (c.SI == null) c.SI = AccessTools.StaticFieldRefAccess<int>(c.F);
                            fixed (int* q = &c.SI()) if (q == p) return i;
                        }
                        else
                        {
                            if (c.II == null) c.II = AccessTools.FieldRefAccess<object, int>(c.F);
                            fixed (int* q = &c.II(target)) if (q == p) return i;
                        }
                    }
                    catch { c.Bad = true; }
                }
            }
            return -1;
        }

        internal static unsafe int Find(ref float v)
        {
            if (cands == null) return -1;
            fixed (float* p = &v)
            {
                for (int i = 0; i < cands.Count; i++)
                {
                    var c = cands[i];
                    if (c.Bad || c.F == null || c.Type != "float") continue;
                    try
                    {
                        if (c.Static)
                        {
                            if (c.SF == null) c.SF = AccessTools.StaticFieldRefAccess<float>(c.F);
                            fixed (float* q = &c.SF()) if (q == p) return i;
                        }
                        else
                        {
                            if (c.IF == null) c.IF = AccessTools.FieldRefAccess<object, float>(c.F);
                            fixed (float* q = &c.IF(target)) if (q == p) return i;
                        }
                    }
                    catch { c.Bad = true; }
                }
            }
            return -1;
        }

        // Name writes candidate i into the control.
        internal static void Name(ref SettingsControl c, int i, bool byValue = false)
        {
            if (cands == null || i < 0 || i >= cands.Count) return;
            var f = cands[i];
            f.Taken = true;
            c.Field = f.Name;
            c.Type = f.Type;
            c.Key = f.Key ?? "";
            c.Default = f.Def ?? "";
            c.ByValue = byValue;
        }

        static bool Valued(string kind) => kind == "slider" || kind == "number" || kind == "text";

        // ByValue gives each slider, number and text field that has no field yet the one field
        // whose value it shows: only when no other field has that value and no other such
        // control shows it.
        internal static void ByValue(List<SettingsControl> items)
        {
            if (cands == null || cands.Count == 0) return;
            Shown[] values = null;
            var shown = new List<Shown>(); // of each such control: a long list has thousands
            var at = new int[items.Count];
            for (int i = 0; i < items.Count; i++)
            {
                if (!Valued(items[i].Kind)) continue;
                at[i] = shown.Count;
                shown.Add(new Shown(items[i].Value));
            }
            for (int i = 0; i < items.Count; i++)
            {
                var c = items[i];
                if (!string.IsNullOrEmpty(c.Field) || string.IsNullOrEmpty(c.Value) || !Valued(c.Kind)) continue;
                bool shared = false;
                var v = shown[at[i]];
                for (int k = 0; k < shown.Count && !shared; k++) shared = k != at[i] && shown[k].Same(v);
                if (shared) continue;
                if (values == null) values = Array.ConvertAll(Values(), x => new Shown(x));
                bool text = c.Kind == "text" && !v.Number;
                int found = -1, n = 0;
                for (int k = 0; k < cands.Count; k++)
                {
                    if (values[k].Text == null || (cands[k].Type == "string") != text) continue;
                    if (values[k].Same(v)) { found = k; n++; }
                }
                if (n != 1 || cands[found].Taken) continue;
                Name(ref c, found, true);
                items[i] = c;
            }
        }

        static string[] Values()
        {
            var vs = new string[cands.Count];
            for (int k = 0; k < cands.Count; k++)
            {
                var c = cands[k];
                if (c.Bad || c.Type == "bool") continue;
                if (c.F == null) { vs[k] = c.Value; continue; }
                try
                {
                    object v = c.F.GetValue(c.Static ? null : target);
                    if (v is int n) vs[k] = n.ToString(CultureInfo.InvariantCulture);
                    else if (v is float f) vs[k] = SettingsWindow.Num(f);
                    else if (v is string s && s.Length > 0) vs[k] = s;
                }
                catch { c.Bad = true; }
            }
            return vs;
        }

        internal static bool Same(string a, string b) => new Shown(a).Same(new Shown(b));

        // Shown is a value as a control or a field has it, read once. Same: equal texts, or
        // numbers equal to four decimal places.
        internal readonly struct Shown
        {
            internal readonly string Text;
            internal readonly bool Number;
            readonly double number;

            internal Shown(string text)
            {
                Text = text;
                Number = double.TryParse(text, NumberStyles.Float, CultureInfo.InvariantCulture, out number);
            }

            internal bool Same(in Shown o) => Text == o.Text
                || Number && o.Number && Math.Abs(number - o.number) <= 0.00005 * Math.Max(1.0, Math.Abs(o.number));
        }
    }
}
