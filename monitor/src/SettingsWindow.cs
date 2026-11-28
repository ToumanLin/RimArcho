using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Text;
using System.Text.RegularExpressions;
using HarmonyLib;
using UnityEngine;
using Verse;

namespace ArchoMonitor
{
    // SettingsControl is one thing a settings window draws: a label, or a control with its
    // current value and, for a slider, its range (19 §2). Since 0.14.0 also where it was drawn
    // (window content coordinates), its tooltip, and the settings field its value is.
    internal struct SettingsControl
    {
        internal string Kind;  // label, checkbox, radio, slider, range, text, number, button, tab
        internal string Label; // "" when the control has none
        internal string Value; // "" for a label or a button
        internal string Min, Max;
        internal bool HasRect, HasLabelRect;
        internal int X, Y, W, H;     // the control's rect
        internal int LX, LY, LW, LH; // the rect of the label it took (a field drawn after its label)
        internal int In;             // 1 + the index of the scroll box it was drawn in; 0 none
        internal string Font;        // a label's font: "m" medium, "t" tiny, "" small
        internal bool Dim;           // drawn in a dark or transparent color (greyed text)
        internal string Tip;         // its tooltip, "" none
        internal string Field, Key, Type, Default; // SettingsFields: the field behind the value
        internal bool ByValue;       // Field was found by its value, not by its address
    }

    // SettingsBox is a part of a window's layout that is not a control: a section's frame, a
    // separator line, or a scroll view (its visible rect; what it holds is drawn as if scrolled
    // to the top).
    internal struct SettingsBox
    {
        internal string Kind; // section, line, scroll
        internal int X, Y, W, H;
        internal int In; // as SettingsControl.In
    }

    // SettingsFrame is one recorded frame of a settings window.
    internal sealed class SettingsFrame
    {
        internal List<SettingsControl> Controls = new List<SettingsControl>();
        internal List<SettingsBox> Boxes = new List<SettingsBox>();
        internal int W, H;   // the window's content size; 0 unknown
        internal bool Close; // recorded after the player's last input, written as the window closed
    }

    // SettingsWindow records what a Mod's settings window draws in the first frame of each
    // opening: its labels and each control's kind, current value, range and place. When the
    // player changes something, the frame after their last input is recorded too and written as
    // the window closes, so RimArcho shows the window as the player left it (16 §2.9). The
    // control patches go in when a settings window first opens; until then nothing is patched,
    // and after it each one only checks a flag. Only what the game draws through Widgets is
    // seen; what a Mod draws by hand is missed.
    internal static class SettingsWindow
    {
        internal const int MaxControls = 300;
        internal const int MaxBoxes = 100;
        const int MaxText = 200;
        const int MaxTip = 400;
        const long RerecordMs = 250;
        static readonly Regex Tags = new Regex("<[^>]*>", RegexOptions.Compiled);

        static bool tried, recording, lastLabel, again, dirty, noInput, noGeometry;
        static int depth;
        static object recorded; // the window whose opening was recorded
        static SettingsFrame frame, latest;
        static SettingsFile file;
        static string firstSig;
        static FieldInfo modField;
        static readonly System.Diagnostics.Stopwatch clock = System.Diagnostics.Stopwatch.StartNew();
        static long lastRecord;

        // the frame's geometry: the window content's origin on screen, the scroll views open
        // now, and the rect of the control being added
        static float ox, oy, scale = 1f, scrollX, scrollY;
        static readonly List<float> scrolls = new List<float>(); // box index, x, y per open scroll view
        static bool pend, pdim;
        static int px, py, pw, ph;
        static string pfont = "";
        static int pfield = -1;
        static readonly List<SettingsBox> tips = new List<SettingsBox>(); // Kind is the tip's text

        // Install patches the settings window itself (Hooks.Install).
        internal static void Install(Harmony h)
        {
            var t = AccessTools.TypeByName("RimWorld.Dialog_ModSettings");
            modField = t == null ? null : AccessTools.Field(t, "mod");
            var draw = t == null ? null : AccessTools.Method(t, "DoWindowContents", new[] { typeof(Rect) });
            if (draw == null || modField == null)
            {
                Monitor.Skipped.Add("Dialog_ModSettings.DoWindowContents");
                return;
            }
            try
            {
                h.Patch(draw, prefix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(Begin))),
                    finalizer: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(End))));
            }
            catch (Exception e) { Monitor.Skipped.Add("Dialog_ModSettings.DoWindowContents (" + e.GetType().Name + ")"); return; }
            // the window as the player left it; without this patch only the first frame is kept
            var close = AccessTools.Method(t, "PreClose", Type.EmptyTypes);
            if (close == null) return;
            try { h.Patch(close, postfix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(Closed)))); }
            catch (Exception e) { Monitor.Skipped.Add("Dialog_ModSettings.PreClose (" + e.GetType().Name + ")"); }
        }

        // Controls patches Widgets the first time a settings window opens; false when it cannot.
        static bool Controls()
        {
            if (tried) return true;
            tried = true;
            try
            {
                var h = new Harmony(Monitor.PackageId + ".settings");
                var w = typeof(Widgets);
                Control(h, AccessTools.Method(w, "Label", new[] { typeof(Rect), typeof(string) }), nameof(LabelText), nameof(LabelTextAt));
                Control(h, AccessTools.Method(w, "Label", new[] { typeof(Rect), typeof(TaggedString) }), nameof(LabelTagged), nameof(LabelTaggedAt));
                foreach (var m in AccessTools.GetDeclaredMethods(w))
                {
                    var ps = m.GetParameters();
                    switch (m.Name)
                    {
                        case "CheckboxLabeled" when Has(ps, "label", typeof(string)) && Has(ps, "checkOn", typeof(bool).MakeByRefType()):
                            Control(h, m, nameof(Checkbox), nameof(CheckboxAt)); break;
                        case "Checkbox" when Has(ps, "checkOn", typeof(bool).MakeByRefType()):
                            if (Has(ps, "topLeft", typeof(Vector2)) && Has(ps, "size", typeof(float))) Control(h, m, nameof(CheckboxPlain), nameof(CheckboxCorner), "topLeft");
                            else if (Has(ps, "x", typeof(float)) && Has(ps, "y", typeof(float)) && Has(ps, "size", typeof(float))) Control(h, m, nameof(CheckboxPlain), nameof(CheckboxXY), "x");
                            else Control(h, m, nameof(CheckboxPlain), null);
                            break;
                        case "RadioButtonLabeled" when Has(ps, "labelText", typeof(string)) && Has(ps, "chosen", typeof(bool)):
                            Control(h, m, nameof(Radio), nameof(RadioAt)); break;
                        case "ButtonText" when Has(ps, "label", typeof(string)):
                            Control(h, m, nameof(Button), nameof(ButtonAt)); break;
                        case "TextField" when Has(ps, "text", typeof(string)):
                        case "TextArea" when Has(ps, "text", typeof(string)):
                            Control(h, m, nameof(Text), nameof(TextAt)); break;
                        case "HorizontalSlider" when Has(ps, "value", typeof(float)) && Has(ps, "min", typeof(float)) && Has(ps, "max", typeof(float)) && Has(ps, "label", typeof(string)):
                            Control(h, m, nameof(Slider), nameof(SliderAt)); break;
                        case "HorizontalSlider" when Has(ps, "value", typeof(float).MakeByRefType()) && Has(ps, "range", typeof(FloatRange)) && Has(ps, "label", typeof(string)):
                            Control(h, m, nameof(SliderRange), nameof(SliderRangeAt)); break;
                        case "IntEntry" when Has(ps, "value", typeof(int).MakeByRefType()):
                            Control(h, m, nameof(Number), nameof(NumberAt)); break;
                        case "FloatRange" when Has(ps, "rect", typeof(Rect)) && Has(ps, "range", typeof(FloatRange).MakeByRefType()) && Has(ps, "min", typeof(float)) && Has(ps, "max", typeof(float)):
                            Control(h, m, null, nameof(RangeFloat)); break;
                        case "IntRange" when Has(ps, "rect", typeof(Rect)) && Has(ps, "range", typeof(IntRange).MakeByRefType()) && Has(ps, "min", typeof(int)) && Has(ps, "max", typeof(int)):
                            Control(h, m, null, nameof(RangeInt)); break;
                        // layout, not controls: no Leave, so what they hold is still recorded
                        case "DrawMenuSection" when ps.Length == 1 && Has(ps, "rect", typeof(Rect)):
                            Layout(h, m, nameof(Section)); break;
                        case "DrawLineHorizontal" when Has(ps, "x", typeof(float)) && Has(ps, "y", typeof(float)) && Has(ps, "length", typeof(float)):
                            Layout(h, m, nameof(Line)); break;
                        case "BeginScrollView" when Has(ps, "outRect", typeof(Rect)) && Has(ps, "scrollPosition", typeof(Vector2).MakeByRefType()) && Has(ps, "viewRect", typeof(Rect)):
                            Layout(h, m, nameof(ScrollBegin)); break;
                        case "EndScrollView" when ps.Length == 0:
                            Layout(h, m, nameof(ScrollEnd)); break;
                    }
                }
                var tab = AccessTools.Method(typeof(TabRecord), "Draw", new[] { typeof(Rect) });
                if (tab != null && Has(tab.GetParameters(), "rect", typeof(Rect))) Control(h, tab, null, nameof(Tab));
                foreach (var m in AccessTools.GetDeclaredMethods(typeof(TooltipHandler)))
                {
                    var ps = m.GetParameters();
                    if (m.Name == "TipRegion" && ps.Length == 2 && Has(ps, "rect", typeof(Rect)) && Has(ps, "tip", typeof(TipSignal))) Layout(h, m, nameof(Tip));
                }
                return true;
            }
            catch (Exception e)
            {
                Writer.Failure(e);
                return false;
            }
        }

        static bool Has(ParameterInfo[] ps, string name, Type type)
        {
            foreach (var p in ps) if (p.Name == name && p.ParameterType == type) return true;
            return false;
        }

        // Control patches m with the prefix that takes its rect when m has that parameter
        // (rectParam, "rect" unless named), else with the plain one.
        static void Control(Harmony h, MethodInfo m, string plain, string placed, string rectParam = "rect")
        {
            if (m == null || m.IsGenericMethodDefinition) return;
            string prefix = plain;
            if (placed != null)
            {
                foreach (var p in m.GetParameters()) if (p.Name == rectParam) prefix = placed;
            }
            if (prefix == null) return;
            try
            {
                h.Patch(m, prefix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), prefix)),
                    postfix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(Leave))));
            }
            catch (Exception e) { Monitor.Skipped.Add("Widgets." + m.Name + " (" + e.GetType().Name + ")"); }
        }

        static void Layout(Harmony h, MethodInfo m, string prefix)
        {
            if (m == null || m.IsGenericMethodDefinition) return;
            try { h.Patch(m, prefix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), prefix))); }
            catch (Exception e) { Monitor.Skipped.Add(m.DeclaringType.Name + "." + m.Name + " (" + e.GetType().Name + ")"); }
        }

        // Begin: Dialog_ModSettings.DoWindowContents prefix. The first frame of an opening
        // records; later, the first repaint after the player's input does (at most every
        // RerecordMs).
        internal static void Begin(object __instance, Rect __0)
        {
            if (recording || !Writer.Ready) return;
            bool first = !ReferenceEquals(__instance, recorded);
            if (first)
            {
                recorded = __instance;
                latest = null;
                firstSig = null;
                dirty = false;
                if (!Controls()) return;
            }
            else
            {
                if (noInput || firstSig == null) return;
                int ev;
                try { ev = Input(); }
                catch { noInput = true; return; }
                if (ev == 1) { dirty = true; return; }
                if (ev != 2 || !dirty || clock.ElapsedMilliseconds - lastRecord < RerecordMs) return;
                dirty = false;
            }
            lastRecord = clock.ElapsedMilliseconds;
            Start();
            again = !first;
            if (!noGeometry)
            {
                try { Origin(__0); }
                catch { noGeometry = true; }
            }
            try { SettingsFields.Prepare(SettingsRecord.Settings(modField.GetValue(__instance) as Mod)); }
            catch (Exception e) { SettingsFields.Prepare(null); Writer.Failure(e); }
            recording = true;
        }

        static void Start()
        {
            frame = new SettingsFrame();
            depth = 0;
            lastLabel = false;
            pend = false;
            pfield = -1;
            scrolls.Clear();
            scrollX = scrollY = 0f;
            tips.Clear();
        }

        // Input: 1 the player did something this event, 2 a repaint, 0 neither.
        [MethodImpl(MethodImplOptions.NoInlining)]
        static int Input()
        {
            var e = Event.current;
            if (e == null) return 0;
            switch (e.type)
            {
                case EventType.Repaint: return 2;
                case EventType.Layout: return 0;
                default: return 1;
            }
        }

        [MethodImpl(MethodImplOptions.NoInlining)]
        static void Origin(Rect inRect)
        {
            var o = GUIUtility.GUIToScreenPoint(new Vector2(inRect.x, inRect.y));
            var u = GUIUtility.GUIToScreenPoint(new Vector2(inRect.x + 100f, inRect.y));
            scale = (u.x - o.x) / 100f;
            if (!(scale > 0.01f)) scale = 1f;
            ox = o.x;
            oy = o.y;
            frame.W = Round(inRect.width);
            frame.H = Round(inRect.height);
        }

        static int Round(float f) => float.IsNaN(f) || float.IsInfinity(f) ? 0 : (int)Math.Round(Math.Max(-100000f, Math.Min(100000f, f)));

        // Place turns a rect of the group being drawn into window content coordinates, as if
        // every scroll view were at its top; false when the engine cannot say.
        [MethodImpl(MethodImplOptions.NoInlining)]
        static bool Place(float rx, float ry, float rw, float rh, out int x, out int y, out int w, out int h)
        {
            x = y = w = h = 0;
            if (noGeometry) return false;
            try
            {
                var p = GUIUtility.GUIToScreenPoint(new Vector2(rx, ry));
                x = Round((p.x - ox) / scale + scrollX);
                y = Round((p.y - oy) / scale + scrollY);
                w = Round(rw);
                h = Round(rh);
                return true;
            }
            catch
            {
                noGeometry = true;
                return false;
            }
        }

        // At notes where the control about to be added is drawn, and how.
        static void At(Rect r) { At(r.x, r.y, r.width, r.height); }

        static void At(float x, float y, float w, float h)
        {
            if (!recording || depth > 0) return;
            pend = Place(x, y, w, h, out px, out py, out pw, out ph);
            if (!pend) return;
            try { Look(); }
            catch { pfont = ""; pdim = false; }
        }

        [MethodImpl(MethodImplOptions.NoInlining)]
        static void Look()
        {
            var f = Verse.Text.Font;
            pfont = f == GameFont.Medium ? "m" : f == GameFont.Tiny ? "t" : "";
            var c = GUI.color;
            pdim = c.a < 0.7f || Math.Max(c.r, Math.Max(c.g, c.b)) < 0.7f;
        }

        // End: its finalizer, so a Mod's drawing that throws still ends the record.
        internal static void End(object __instance)
        {
            if (!recording) return;
            recording = false;
            var fr = frame;
            frame = null;
            try
            {
                if (fr == null) return;
                if (!again)
                {
                    var f = SettingsRecord.Describe(modField.GetValue(__instance) as Mod);
                    if (!f.HasValue) return;
                    file = f.Value;
                    file.Hash = FileHash(file.Path);
                }
                Finish(fr, Clean(file.Title));
                if (again)
                {
                    fr.Close = true;
                    latest = fr;
                    return;
                }
                firstSig = Signature(fr);
                Writer.WriteSettingsWindow(file, fr);
            }
            catch (Exception e) { Writer.Failure(e); }
        }

        // Closed: Dialog_ModSettings.PreClose postfix, after the game wrote the settings file.
        // Writes the window as the player left it when it differs from the first frame.
        internal static void Closed(object __instance)
        {
            var fr = latest;
            latest = null;
            if (fr == null || !ReferenceEquals(__instance, recorded) || !Writer.Ready) return;
            try
            {
                if (Signature(fr) == firstSig) return;
                var f = file;
                f.Hash = FileHash(f.Path);
                Writer.WriteSettingsWindow(f, fr);
            }
            catch (Exception e) { Writer.Failure(e); }
        }

        // Finish completes a recorded frame: the dialog's own heading goes, each tooltip goes to
        // the control it covers, and fields not found by address are looked for by value.
        internal static void Finish(SettingsFrame fr, string title)
        {
            var items = fr.Controls;
            // the dialog's own heading is the window's title
            if (items.Count > 0 && items[0].Kind == "label" && items[0].Label == title) items.RemoveAt(0);
            foreach (var t in tips)
            {
                int best = -1;
                long area = 0;
                for (int i = 0; i < items.Count; i++)
                {
                    var c = items[i];
                    long a = 0;
                    if (c.HasRect) a = Overlap(t, c.X, c.Y, c.W, c.H);
                    if (c.HasLabelRect) a = Math.Max(a, Overlap(t, c.LX, c.LY, c.LW, c.LH));
                    if (a > area) { area = a; best = i; }
                }
                if (best < 0 || !string.IsNullOrEmpty(items[best].Tip)) continue;
                var b = items[best];
                b.Tip = t.Kind;
                items[best] = b;
            }
            tips.Clear();
            try { SettingsFields.ByValue(items); }
            catch (Exception e) { Writer.Failure(e); }
        }

        static long Overlap(SettingsBox t, int x, int y, int w, int h)
        {
            long ow = Math.Min(t.X + t.W, x + w) - Math.Max(t.X, x);
            long oh = Math.Min(t.Y + t.H, y + h) - Math.Max(t.Y, y);
            return ow > 0 && oh > 0 ? ow * oh : 0;
        }

        // Signature is what a frame shows, to tell whether the player changed anything.
        static string Signature(SettingsFrame fr)
        {
            var sb = new StringBuilder();
            foreach (var c in fr.Controls) sb.Append(c.Kind).Append('\x1').Append(c.Label).Append('\x1').Append(c.Value).Append('\x2');
            return sb.ToString();
        }

        // Each control's prefix records it unless it is drawn inside another control (the label a
        // checkbox draws); Leave is its postfix. A control that throws skips Leave, which only
        // hides what that frame draws after it.
        internal static void Leave() { if (recording) depth--; }

        // Recorded runs draw as one frame of a window and returns what it recorded (null when
        // the record was dropped); for tests, which have no game to open a window.
        internal static List<SettingsControl> Recorded(Action draw)
        {
            var fr = RecordedFrame(draw, "");
            return fr?.Controls;
        }

        internal static SettingsFrame RecordedFrame(Action draw, string title)
        {
            Start();
            noGeometry = true;
            recording = true;
            try { draw(); }
            finally { recording = false; }
            var got = frame;
            frame = null;
            if (got != null) Finish(got, title);
            return got;
        }

        // Put is At for tests: the next control's rect, already in window coordinates.
        internal static void Put(int x, int y, int w, int h, string font = "")
        {
            if (!recording || depth > 0) return;
            pend = true; px = x; py = y; pw = w; ph = h; pfont = font; pdim = false;
        }

        // PutTip and PutBox are Tip and the layout prefixes for tests.
        internal static void PutTip(int x, int y, int w, int h, string text)
        {
            if (recording) tips.Add(new SettingsBox { Kind = Clean(text, MaxTip), X = x, Y = y, W = w, H = h });
        }

        internal static void PutBox(string kind, int x, int y, int w, int h)
        {
            if (recording && frame != null && frame.Boxes.Count < MaxBoxes) frame.Boxes.Add(new SettingsBox { Kind = kind, X = x, Y = y, W = w, H = h, In = CurrentScroll() });
        }

        static void LabelText(string label) { Add("label", label, ""); }
        static void LabelTagged(TaggedString label) { Add("label", label.RawText, ""); }
        static void Checkbox(string label, ref bool checkOn) { pfield = Field(ref checkOn); Add("checkbox", label, checkOn ? "True" : "False"); }
        static void CheckboxPlain(ref bool checkOn) { pfield = Field(ref checkOn); Add("checkbox", "", checkOn ? "True" : "False"); }
        static void Radio(string labelText, bool chosen) { Add("radio", labelText, chosen ? "True" : "False"); }
        static void Button(string label) { Add("button", label, ""); }
        static void Text(string text) { Add("text", "", text); }
        static void Number(ref int value) { pfield = Field(ref value); Add("number", "", value.ToString(CultureInfo.InvariantCulture)); }
        static void Slider(float value, float min, float max, string label) { Add("slider", label, Num(value), Num(min), Num(max)); }
        static void SliderRange(ref float value, FloatRange range, string label) { pfield = Field(ref value); Add("slider", label, Num(value), Num(range.min), Num(range.max)); }

        // Field is the settings field v is, looked for only while a frame records.
        static int Field(ref bool v) => recording && depth == 0 ? SettingsFields.Find(ref v) : -1;
        static int Field(ref int v) => recording && depth == 0 ? SettingsFields.Find(ref v) : -1;
        static int Field(ref float v) => recording && depth == 0 ? SettingsFields.Find(ref v) : -1;

        // the same, for methods that say where they draw
        static void LabelTextAt(Rect rect, string label) { At(rect); LabelText(label); }
        static void LabelTaggedAt(Rect rect, TaggedString label) { At(rect); LabelTagged(label); }
        static void CheckboxAt(Rect rect, string label, ref bool checkOn) { At(rect); Checkbox(label, ref checkOn); }
        static void CheckboxCorner(Vector2 topLeft, ref bool checkOn, float size) { At(topLeft.x, topLeft.y, size, size); CheckboxPlain(ref checkOn); }
        static void CheckboxXY(float x, float y, ref bool checkOn, float size) { At(x, y, size, size); CheckboxPlain(ref checkOn); }
        static void RadioAt(Rect rect, string labelText, bool chosen) { At(rect); Radio(labelText, chosen); }
        static void ButtonAt(Rect rect, string label) { At(rect); Button(label); }
        static void TextAt(Rect rect, string text) { At(rect); Text(text); }
        static void NumberAt(Rect rect, ref int value) { At(rect); Number(ref value); }
        static void SliderAt(Rect rect, float value, float min, float max, string label) { At(rect); Slider(value, min, max, label); }
        static void SliderRangeAt(Rect rect, ref float value, FloatRange range, string label) { At(rect); SliderRange(ref value, range, label); }
        static void RangeFloat(Rect rect, ref FloatRange range, float min, float max) { At(rect); Add("range", "", Num(range.min) + "~" + Num(range.max), Num(min), Num(max)); }
        static void RangeInt(Rect rect, ref IntRange range, int min, int max) { At(rect); Add("range", "", range.min.ToString(CultureInfo.InvariantCulture) + "~" + range.max.ToString(CultureInfo.InvariantCulture), min.ToString(CultureInfo.InvariantCulture), max.ToString(CultureInfo.InvariantCulture)); }

        static void Tab(TabRecord __instance, Rect rect)
        {
            if (!recording) return;
            string label = "";
            bool on = false;
            try { label = __instance.label; on = __instance.Selected; }
            catch { }
            At(rect);
            Add("tab", label, on ? "True" : "False");
        }

        // Layout prefixes. They never throw into the window: a failure only loses the box.
        static void Section(Rect rect) { Box("section", rect.x, rect.y, rect.width, rect.height); }
        static void Line(float x, float y, float length) { Box("line", x, y, length, 1f); }

        static void Box(string kind, float rx, float ry, float rw, float rh)
        {
            if (!recording || depth > 0 || frame == null) return;
            try
            {
                if (frame.Boxes.Count >= MaxBoxes || !Place(rx, ry, rw, rh, out int x, out int y, out int w, out int h)) return;
                var bs = frame.Boxes;
                if (bs.Count > 0 && bs[bs.Count - 1].Kind == kind && bs[bs.Count - 1].X == x && bs[bs.Count - 1].Y == y && bs[bs.Count - 1].W == w) return; // an overload calling another
                bs.Add(new SettingsBox { Kind = kind, X = x, Y = y, W = w, H = h, In = CurrentScroll() });
            }
            catch { }
        }

        static int CurrentScroll() => scrolls.Count >= 3 ? (int)scrolls[scrolls.Count - 3] + 1 : 0;

        static void ScrollBegin(Rect outRect, ref Vector2 scrollPosition, Rect viewRect)
        {
            if (!recording || frame == null) return;
            try
            {
                int index = -1;
                if (depth == 0 && frame.Boxes.Count < MaxBoxes && Place(outRect.x, outRect.y, outRect.width, outRect.height, out int x, out int y, out int w, out int h))
                {
                    index = frame.Boxes.Count;
                    frame.Boxes.Add(new SettingsBox { Kind = "scroll", X = x, Y = y, W = w, H = h, In = CurrentScroll() });
                }
                // every Begin has its End, recorded or not
                scrolls.Add(index >= 0 ? index : (scrolls.Count >= 3 ? scrolls[scrolls.Count - 3] : -1));
                scrolls.Add(scrollPosition.x);
                scrolls.Add(scrollPosition.y);
                scrollX += scrollPosition.x;
                scrollY += scrollPosition.y;
            }
            catch { }
        }

        static void ScrollEnd()
        {
            if (!recording || scrolls.Count < 3) return;
            scrollY -= scrolls[scrolls.Count - 1];
            scrollX -= scrolls[scrolls.Count - 2];
            scrolls.RemoveRange(scrolls.Count - 3, 3);
        }

        static void Tip(Rect rect, TipSignal tip)
        {
            if (!recording || tips.Count >= MaxControls) return;
            try
            {
                string text = Clean(tip.text, MaxTip);
                if (text.Length == 0 || !Place(rect.x, rect.y, rect.width, rect.height, out int x, out int y, out int w, out int h)) return;
                tips.Add(new SettingsBox { Kind = text, X = x, Y = y, W = w, H = h });
            }
            catch { }
        }

        internal static string Num(float f) => f.ToString("0.####", CultureInfo.InvariantCulture);

        // Add records one control. It never throws into the Mod's window: a failure ends this
        // record (nothing is written for the opening) and is logged as Monitor's own.
        internal static void Add(string kind, string label, string value, string min = "", string max = "")
        {
            if (!recording) return;
            try { Record(kind, label, value ?? "", min ?? "", max ?? ""); }
            catch (Exception e)
            {
                recording = false;
                frame = null;
                Writer.Failure(e);
            }
            pend = false;
            pfield = -1;
        }

        static void Record(string kind, string label, string value, string min, string max)
        {
            var items = frame.Controls;
            if (depth++ > 0 || items.Count >= MaxControls) return;
            label = Clean(label);
            bool wasLabel = lastLabel;
            lastLabel = false;
            var c = new SettingsControl { Kind = kind, Label = label, Min = min, Max = max, In = CurrentScroll() };
            if (pend) { c.HasRect = true; c.X = px; c.Y = py; c.W = pw; c.H = ph; c.Dim = pdim; }
            if (kind == "label")
            {
                if (label.Length == 0) return;
                lastLabel = true;
                if (pend) c.Font = pfont;
            }
            else if (label.Length == 0 && wasLabel && kind != "button" && kind != "tab")
            {
                // a field drawn after its own label (Listing_Standard's labeled entries and sliders)
                var l = items[items.Count - 1];
                c.Label = l.Label;
                if (l.HasRect) { c.HasLabelRect = true; c.LX = l.X; c.LY = l.Y; c.LW = l.W; c.LH = l.H; }
                items.RemoveAt(items.Count - 1);
            }
            if (value.Length > MaxText) value = value.Substring(0, MaxText);
            c.Value = value;
            SettingsFields.Name(ref c, pfield);
            items.Add(c);
        }

        // FileHash is the settings file as the window opened, before closing it writes the file
        // again (Dialog_ModSettings.PreClose → Mod.WriteSettings): "sha256:<hex>", "none" when
        // there is no file, null when the path is unknown or the file cannot be read. RimArcho
        // compares it with the file now to tell whether a value changed since (16 §2.9). The
        // record written as the window closes has the file as that closing wrote it.
        internal static string FileHash(string path)
        {
            if (string.IsNullOrEmpty(path)) return null;
            try
            {
                if (!System.IO.File.Exists(path)) return "none";
                using (var sha = System.Security.Cryptography.SHA256.Create())
                {
                    var sum = sha.ComputeHash(System.IO.File.ReadAllBytes(path));
                    var sb = new System.Text.StringBuilder("sha256:", 7 + 64);
                    foreach (var b in sum) sb.Append(b.ToString("x2", CultureInfo.InvariantCulture));
                    return sb.ToString();
                }
            }
            catch { return null; }
        }

        internal static string Clean(string s, int max = MaxText)
        {
            if (string.IsNullOrEmpty(s)) return "";
            s = Tags.Replace(s, "").Trim();
            return s.Length > max ? s.Substring(0, max) : s;
        }
    }
}
