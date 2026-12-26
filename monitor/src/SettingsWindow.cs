using System;
using System.Collections.Generic;
using System.Globalization;
using System.Reflection;
using System.Reflection.Emit;
using System.Runtime.CompilerServices;
using System.Text;
using System.Text.RegularExpressions;
using HarmonyLib;
using RimWorld;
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
        internal string Align;       // a label's text in its rect: "c" centred, "r" at the right, "" left
        internal bool Dim;           // drawn in a dark or transparent color (greyed text)
        internal string Tip;         // its tooltip, "" none
        internal string Field, Key, Type, Default; // SettingsFields: the field behind the value
        internal bool ByValue;       // Field was found by its value, not by its address
        internal string Note;        // a slider's text at its right end ("20%"), "" none
        internal int Wait;           // a checkbox without its text yet: 1 none before it, 2 the text before it is not on its line (Pair)
    }

    // SettingsBox is a part of a window's layout that is not a control: a section's frame, a
    // separator line, or a scroll view (its visible rect; what it holds is drawn as if scrolled
    // to the top).
    internal struct SettingsBox
    {
        internal string Kind; // section, line, scroll
        internal int X, Y, W, H;
        internal int In; // as SettingsControl.In
        internal bool Wide; // a scroll view that scrolls sideways too
    }

    // SettingsFrame is one recorded frame of a settings window.
    internal sealed class SettingsFrame
    {
        internal List<SettingsControl> Controls = new List<SettingsControl>();
        internal List<SettingsBox> Boxes = new List<SettingsBox>();
        internal int W, H;   // the window's content size; 0 unknown
        internal bool Cut;   // it drew more than is kept
        internal bool Close; // recorded after the player's last input, written as the window closed
    }

    // SettingsWindow records what a Mod's settings window draws as it opens: its labels and
    // each control's kind, current value, range and place. The frame written is the first one
    // laid out as the one before it: in the very first, many windows have not measured their
    // content yet (each line then starts a column of its own), have no tab chosen, or draw
    // nothing. A settings window that only opens a window of the Mod's own is recorded from
    // that one. When the player changes
    // something, the frame after their last input is recorded too and written as the window
    // closes, so RimArcho shows the window as the player left it (16 §2.9). The control patches
    // go in when a settings window first opens; until then nothing is patched, and after it
    // each one only checks a flag. Only what is drawn through Widgets, or as GUI's own texts,
    // fields and buttons, is seen; what a Mod draws as pictures is missed, but for the game's own
    // pictures of a checkbox or radio button, and checkboxes a method of the Mod's proves to be
    // one (ToggleMethods).
    internal static class SettingsWindow
    {
        internal const int MaxControls = 4000; // a list with a row for each item has thousands
        internal const int MaxBoxes = 1000;
        const int MaxTips = 1000;    // tooltips, and invisible buttons
        const int MaxText = 200;     // every text keeps at least this much
        internal const int MaxLong = 4000;       // one text
        internal const int MaxLongTotal = 40000; // what a window's texts have past MaxText, together
        const int MaxTip = 1000;
        internal const int Settled = 3;       // the first repaint that may be written: once it is laid out as the one before
        const int ScrollBar = 17;                // a scroll view's bar and the pixel beside it
        internal const int SettledMost = 60;  // written then in any case (a window that never stands still)
        const int BesideGap = 40;    // how far right of a checkbox its text may start
        const long RerecordMs = 250;
        static readonly Regex Tags = new Regex("<[^>]*>", RegexOptions.Compiled);

        static bool tried, recording, lastLabel, again, dirty, noInput, noGeometry;
        static int depth, textLeft;
        static object owner;  // the settings window opened last
        static object mod;    // the Mod whose it is
        static bool held;     // drawn, and only what the Mod's own patches still add is recorded
        static object child;  // the window its Mod opened in its place, null none
        static bool described, written, ownerClosed;
        static bool childLost; // child closed before its first repaint
        internal static int repaints; // drawn so far, until the record is written
        static SettingsFrame frame, latest;
        internal static SettingsFrame early; // the newest frame before the one written
        static readonly HashSet<object> before = new HashSet<object>(); // the windows open as owner opened
        static readonly HashSet<MethodBase> childPatches = new HashSet<MethodBase>();
        static Harmony harmony;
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
        static string pfont = "", palign = "";
        static int pfield = -1;
        static string pleft = "", pright = ""; // the texts at a slider's ends
        static readonly List<SettingsBox> tips = new List<SettingsBox>(); // Kind is the tip's text
        static readonly List<SettingsBox> clicks = new List<SettingsBox>(); // invisible buttons
        // The game's own pictures, only compared with. Not typed Texture: the game would then warn at
        // startup that this class may load assets off the main thread.
        static object boxOn, boxOff, radioOn, radioOff;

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
                h.Patch(draw, prefix: Outermost(nameof(Begin)), postfix: Outermost(nameof(Hold)),
                    finalizer: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(End))));
                dialogDraw = draw;
            }
            catch (Exception e) { Monitor.Skipped.Add("Dialog_ModSettings.DoWindowContents (" + e.GetType().Name + ")"); return; }
            var list = AccessTools.Method(AccessTools.TypeByName("RimWorld.Dialog_Options"), "DoModOptions");
            if (list == null) Monitor.Skipped.Add("Dialog_Options.DoModOptions");
            else
            {
                // after every other Mod's, which change what the list opens
                try { h.Patch(list, transpiler: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(OptionsList))) { priority = int.MinValue }); }
                catch (Exception e) { Monitor.Skipped.Add("Dialog_Options.DoModOptions (" + e.GetType().Name + ")"); }
            }
            // the window as the player left it; without this patch only the first frame is kept
            var close = AccessTools.Method(t, "PreClose", Type.EmptyTypes);
            if (close == null) return;
            try { h.Patch(close, postfix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(Closed)))); }
            catch (Exception e) { Monitor.Skipped.Add("Dialog_ModSettings.PreClose (" + e.GetType().Name + ")"); }
        }

        // Outermost is a patch that runs before every other Mod's of its kind. As a prefix it sees
        // a window that another Mod's prefix draws in place of the original (UI Rethemed). As a
        // postfix it ends the record before other Mods add their own buttons to every settings
        // window (Share Settings' Copy and Paste), which are not the Mod's settings.
        internal static HarmonyMethod Outermost(string name) =>
            new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), name)) { priority = int.MaxValue };

        // OptionsList is a transpiler of the options list: the Mod a click chose and the window made
        // for it pass through Chosen and Made on their way to WindowStack.Add. A library may have
        // put its own window there, which never goes through Dialog_ModSettings (NightmareCore's
        // SmartMod). Code that makes the window in another way stays as it is.
        static IEnumerable<CodeInstruction> OptionsList(IEnumerable<CodeInstruction> instructions)
        {
            MethodBase last = null;
            return Through(new List<CodeInstruction>(instructions), m => { last = m; return MakesWindow(m); }, m =>
                {
                    if (m.Name != "Add" || m.DeclaringType != typeof(WindowStack)) return false;
                    maker = last;
                    return true;
                },
                AccessTools.Method(typeof(SettingsWindow), nameof(Chosen)), AccessTools.Method(typeof(SettingsWindow), nameof(Made)));
        }

        static MethodBase maker; // what the options list calls to make a Mod's window

        // OpeningOnly: a window is recorded once, as it opens (RecordWindows).
        internal static bool OpeningOnly;
        // IsWritten: the window opened last is recorded, or cannot be. IsOpen: it, or the one
        // its Mod opened in its place, is open.
        internal static bool IsWritten { get => written; set => written = value; }
        internal static bool IsOpen
        {
            get
            {
                foreach (var w in Find.WindowStack.Windows) if (Follows(w) || w is Dialog_ModSettings) return true;
                return false;
            }
        }
        internal static bool Follows(object w) => w != null && (ReferenceEquals(w, owner) || ReferenceEquals(w, child));

        // Open opens m's settings window as a click in the options list does.
        internal static void Open(Mod m)
        {
            Opened(null);
            Window w = null;
            Chosen(m);
            if (maker is ConstructorInfo c) w = c.Invoke(new object[] { m }) as Window;
            else if (maker != null && maker.IsStatic) w = maker.Invoke(null, new object[] { m }) as Window;
            Find.WindowStack.Add(Made(w ?? new Dialog_ModSettings(m)));
        }

        // Through calls before and after around each call makes accepts whose result goes straight
        // to one takes accepts.
        internal static List<CodeInstruction> Through(List<CodeInstruction> code, Func<MethodBase, bool> makes, Func<MethodBase, bool> takes, MethodInfo before, MethodInfo after)
        {
            for (int i = 0; i + 1 < code.Count; i++)
            {
                if (!(code[i].operand is MethodBase make) || !makes(make) || !(code[i + 1].operand is MethodBase take) || !takes(take)) continue;
                // what jumps to the call jumps to the one before it
                var first = new CodeInstruction(OpCodes.Call, before);
                first.labels.AddRange(code[i].labels);
                code[i].labels.Clear();
                first.blocks.AddRange(code[i].blocks);
                code[i].blocks.Clear();
                code.Insert(i + 1, new CodeInstruction(OpCodes.Call, after));
                code.Insert(i, first);
                i += 2;
            }
            return code;
        }

        // MakesWindow: m takes one Mod and gives a window.
        static bool MakesWindow(MethodBase m)
        {
            var ps = m.GetParameters();
            if (ps.Length != 1 || ps[0].ParameterType != typeof(Mod)) return false;
            return typeof(Window).IsAssignableFrom(m is MethodInfo f ? f.ReturnType : m.DeclaringType);
        }

        static Mod chosen;
        static Mod Chosen(Mod m) => chosen = m;

        // Made follows a window the options list opens for a Mod in place of the game's. A Mod that
        // is only an entry of a library's own list has no settings file (HugsLib's, which
        // HugsLibRecord writes whole).
        static Window Made(Window w)
        {
            var m = chosen;
            chosen = null;
            try
            {
                if (w == null || m == null || !Writer.Ready || recording || modField.DeclaringType.IsInstanceOfType(w)) return w;
                bool known = false;
                foreach (var o in LoadedModManager.ModHandles) known |= ReferenceEquals(o, m);
                if (!known || !Controls()) return w;
                Opened(w);
                mod = m;
                ToggleMethods.Install(harmony, m);
                Take(w);
            }
            catch (Exception e) { Writer.Failure(e); }
            return w;
        }

        // Controls patches Widgets the first time a settings window opens; false when it cannot.
        static bool Controls()
        {
            if (tried) return true;
            tried = true;
            try
            {
                var h = harmony = new Harmony(Monitor.PackageId + ".settings");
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
                        case "CheckboxDraw" when Has(ps, "x", typeof(float)) && Has(ps, "y", typeof(float)) && Has(ps, "active", typeof(bool)) && Has(ps, "size", typeof(float)):
                            Control(h, m, null, nameof(CheckboxDrawn), "x"); break;
                        case "CheckboxMulti" when Has(ps, "rect", typeof(Rect)) && Has(ps, "state", typeof(MultiCheckboxState)):
                            Control(h, m, null, nameof(CheckboxMulti)); break;
                        case "RadioButton" when Has(ps, "chosen", typeof(bool)):
                            if (Has(ps, "topLeft", typeof(Vector2))) Control(h, m, null, nameof(RadioCorner), "topLeft");
                            else if (Has(ps, "x", typeof(float)) && Has(ps, "y", typeof(float))) Control(h, m, null, nameof(RadioXY), "x");
                            break;
                        // a checkbox drawn by hand: the game's own pictures of one
                        case "DrawTextureFitted" when Has(ps, "outerRect", typeof(Rect)) && Has(ps, "tex", typeof(Texture)):
                            Layout(h, m, nameof(PictureFitted)); break;
                        case "ButtonImage" when Has(ps, "butRect", typeof(Rect)) && Has(ps, "tex", typeof(Texture2D)):
                        case "ButtonImageFitted" when Has(ps, "butRect", typeof(Rect)) && Has(ps, "tex", typeof(Texture2D)):
                            Layout(h, m, nameof(PictureButton)); break;
                        case "ButtonInvisible" when Has(ps, "butRect", typeof(Rect)):
                        case "ButtonInvisibleDraggable" when Has(ps, "butRect", typeof(Rect)):
                            Layout(h, m, nameof(Click)); break;
                        case "RadioButtonLabeled" when Has(ps, "labelText", typeof(string)) && Has(ps, "chosen", typeof(bool)):
                            Control(h, m, nameof(Radio), nameof(RadioAt)); break;
                        case "ButtonText" when Has(ps, "label", typeof(string)):
                            Control(h, m, nameof(Button), nameof(ButtonAt)); break;
                        case "TextField" when Has(ps, "text", typeof(string)):
                        case "TextArea" when Has(ps, "text", typeof(string)):
                            Control(h, m, nameof(Text), nameof(TextAt)); break;
                        case "HorizontalSlider" when Has(ps, "value", typeof(float)) && Has(ps, "min", typeof(float)) && Has(ps, "max", typeof(float)) && Has(ps, "label", typeof(string)):
                            Control(h, m, nameof(Slider), Has(ps, "leftAlignedLabel", typeof(string)) && Has(ps, "rightAlignedLabel", typeof(string)) ? nameof(SliderEndsAt) : nameof(SliderAt)); break;
                        case "HorizontalSlider" when Has(ps, "value", typeof(float).MakeByRefType()) && Has(ps, "range", typeof(FloatRange)) && Has(ps, "label", typeof(string)):
                            Control(h, m, nameof(SliderRange), nameof(SliderRangeAt)); break;
                        case "IntEntry" when Has(ps, "value", typeof(int).MakeByRefType()):
                            Control(h, m, nameof(Number), nameof(NumberAt)); break;
                        case "FloatRange" when Has(ps, "rect", typeof(Rect)) && Has(ps, "range", typeof(FloatRange).MakeByRefType()) && Has(ps, "min", typeof(float)) && Has(ps, "max", typeof(float)):
                            Control(h, m, null, Has(ps, "labelKey", typeof(string)) && Has(ps, "valueStyle", typeof(ToStringStyle)) ? nameof(RangeFloatNamed) : nameof(RangeFloat)); break;
                        case "IntRange" when Has(ps, "rect", typeof(Rect)) && Has(ps, "range", typeof(IntRange).MakeByRefType()) && Has(ps, "min", typeof(int)) && Has(ps, "max", typeof(int)):
                            Control(h, m, null, Has(ps, "labelKey", typeof(string)) ? nameof(RangeIntNamed) : nameof(RangeInt)); break;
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
                Direct(h);
                boxOn = Widgets.CheckboxOnTex;
                boxOff = Widgets.CheckboxOffTex;
                radioOn = Picture("RadioButOnTex");
                radioOff = Picture("RadioButOffTex");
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

        // Direct patches what Mods draw without Widgets: GUI's texts, fields, sliders and
        // buttons. The game's Widgets draw through the same methods, inside their own record.
        static void Direct(Harmony h)
        {
            foreach (var m in AccessTools.GetDeclaredMethods(typeof(GUI)))
            {
                var ps = m.GetParameters();
                if (!Has(ps, "position", typeof(Rect))) continue;
                bool text = Has(ps, "text", typeof(string)), content = Has(ps, "content", typeof(GUIContent));
                switch (m.Name)
                {
                    case "Label" when text: Control(h, m, null, nameof(GuiLabel), "position"); break;
                    case "Label" when content: Control(h, m, null, nameof(GuiLabelContent), "position"); break;
                    case "Button" when text: Control(h, m, null, nameof(GuiButton), "position"); break;
                    case "Button" when content: Control(h, m, null, nameof(GuiButtonContent), "position"); break;
                    case "TextField" when text:
                    case "TextArea" when text: Control(h, m, null, nameof(GuiText), "position"); break;
                    // a checkbox drawn by hand, as in Widgets above
                    case "DrawTexture" when Has(ps, "image", typeof(Texture)): Layout(h, m, nameof(PictureDrawn)); break;
                    case "Toggle" when text && Has(ps, "value", typeof(bool)): Control(h, m, null, nameof(GuiToggle), "position"); break;
                    case "HorizontalSlider" when Has(ps, "value", typeof(float)) && Has(ps, "leftValue", typeof(float)) && Has(ps, "rightValue", typeof(float)):
                        Control(h, m, null, nameof(GuiSlider), "position"); break;
                }
            }
        }

        static Texture Picture(string field)
        {
            try { return AccessTools.Field(typeof(Widgets), field)?.GetValue(null) as Texture; }
            catch { return null; }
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

        // Begin: Dialog_ModSettings.DoWindowContents prefix.
        internal static void Begin(object __instance, Rect __0)
        {
            if (recording || !Writer.Ready) return;
            if (!ReferenceEquals(__instance, owner))
            {
                Opened(__instance);
                mod = modField.GetValue(__instance) as Mod;
                if (!Controls()) written = true;
                try { Windows(null); OwnPatches(); ToggleMethods.Install(harmony, mod as Mod); }
                catch (Exception e) { Writer.Failure(e); }
            }
            if (child == null) Frame(__0);
        }

        // ChildBegin: the same for the window a Mod opened in place of its settings window.
        internal static void ChildBegin(object __instance, Rect __0)
        {
            if (child != null && !recording && ReferenceEquals(__instance, child) && Writer.Ready) Frame(__0);
        }

        internal static void ChildEnd(object __instance)
        {
            if (recording && ReferenceEquals(__instance, child)) End();
        }

        // Hold: Dialog_ModSettings.DoWindowContents postfix, the first of all: the window is drawn.
        // What other Mods' postfixes add is not recorded, but for those of the window's own Mod.
        internal static void Hold()
        {
            if (!recording || child != null) { End(); return; }
            recording = false;
            held = true;
        }

        static MethodBase dialogDraw;
        static readonly HashSet<MethodBase> ownPatches = new HashSet<MethodBase>();

        // OwnPatches finds the postfixes the window's Mod itself has on every settings window (Mod
        // Settings Framework draws its Reset button and restart note there).
        static void OwnPatches()
        {
            if (mod == null || dialogDraw == null) return;
            var info = Harmony.GetPatchInfo(dialogDraw);
            if (info == null) return;
            foreach (var p in info.Postfixes)
            {
                var m = p.PatchMethod;
                if (m?.DeclaringType == null || m.DeclaringType.Assembly != mod.GetType().Assembly || !ownPatches.Add(m)) continue;
                try
                {
                    harmony.Patch(m, prefix: Outermost(nameof(OwnBegin)), finalizer: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(OwnEnd))));
                }
                catch (Exception e) { Monitor.Skipped.Add(m.DeclaringType.Name + "." + m.Name + " (" + e.GetType().Name + ")"); }
            }
        }

        static void OwnBegin(MethodBase __originalMethod)
        {
            if (!held || __originalMethod?.DeclaringType?.Assembly != mod?.GetType().Assembly) return;
            lastLabel = false;
            depth = 0;
            recording = true;
        }

        static void OwnEnd() { if (held) recording = false; }

        internal static void Opened(object window)
        {
            owner = window;
            mod = null;
            held = false;
            child = null;
            early = latest = null;
            firstSig = null;
            described = written = ownerClosed = childLost = dirty = false;
            repaints = 0;
        }

        // Frame starts recording this event's drawing when it is one to record: until the
        // record is written the first event (a window closed at once keeps that) and every
        // repaint; later the first repaint after the player's input, at most every RerecordMs.
        static void Frame(Rect inRect)
        {
            int ev = 2;
            if (!noInput)
            {
                try { ev = Input(); }
                catch { noInput = true; }
            }
            if (!Records(ev)) return;
            Start();
            again = written;
            if (!noGeometry)
            {
                try { Origin(inRect); }
                catch { noGeometry = true; }
            }
            try { SettingsFields.Prepare(SettingsRecord.Settings(mod as Mod)); }
            catch (Exception e) { SettingsFields.Prepare(null); Writer.Failure(e); }
            recording = true;
        }

        // Records: whether the drawing of event ev (Input) is recorded.
        internal static bool Records(int ev)
        {
            if (!written)
            {
                if (ev == 1) dirty = true;
                if (ev == 2) repaints++;
                return ev == 2 || early == null;
            }
            if (OpeningOnly || noInput || firstSig == null) return false;
            if (ev == 1) { dirty = true; return false; }
            if (ev != 2 || !dirty || clock.ElapsedMilliseconds - lastRecord < RerecordMs) return false;
            dirty = false;
            lastRecord = clock.ElapsedMilliseconds;
            return true;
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
            clicks.Clear();
            pleft = pright = "";
            textLeft = MaxLongTotal;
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
            catch { pfont = palign = ""; pdim = false; }
        }

        [MethodImpl(MethodImplOptions.NoInlining)]
        static void Look()
        {
            var f = Verse.Text.Font;
            pfont = f == GameFont.Medium ? "m" : f == GameFont.Tiny ? "t" : "";
            var a = Verse.Text.Anchor;
            palign = a == TextAnchor.UpperCenter || a == TextAnchor.MiddleCenter || a == TextAnchor.LowerCenter ? "c"
                : a == TextAnchor.UpperRight || a == TextAnchor.MiddleRight || a == TextAnchor.LowerRight ? "r" : "";
            var c = GUI.color;
            pdim = c.a < 0.7f || Math.Max(c.r, Math.Max(c.g, c.b)) < 0.7f;
        }

        // End: its postfix, and its finalizer, so a Mod's drawing that throws still ends the
        // record. The second call finds nothing recording.
        internal static void End()
        {
            if (held) { held = false; recording = frame != null; }
            if (!recording)
            {
                // the settings window drew again and opened its Mod's window anew: the game keeps
                // one window of a type, so the one followed has closed
                if (!childLost) return;
                childLost = false;
                try { Follow(); }
                catch (Exception e) { Writer.Failure(e); }
                return;
            }
            recording = false;
            var fr = frame;
            frame = null;
            try
            {
                if (fr == null) return;
                if (!described)
                {
                    described = true;
                    var f = SettingsRecord.Describe(mod as Mod);
                    if (!f.HasValue) { written = true; return; }
                    file = f.Value;
                    file.Hash = FileHash(file.Path);
                    file.Code = CodeStamp(mod as Mod);
                }
                Finish(fr, Clean(file.Title));
                if (again)
                {
                    fr.Close = true;
                    latest = fr;
                    return;
                }
                bool still = SameLayout(early, fr);
                early = fr;
                // a settings window that draws nothing and opened another: that one is the Mod's
                if (child == null && fr.Controls.Count == 0 && Follow()) return;
                if (Written(still) || ownerClosed) WriteEarly();
            }
            catch (Exception e) { Writer.Failure(e); }
        }

        // CodeStamp is the module version ID of the assembly m's class is in: a new build of the
        // code has another one, a changed texture or Def none (19 §2). Null when several Mods
        // have this assembly loaded, since then the file in m's folder may be another build.
        static string CodeStamp(Mod m)
        {
            try
            {
                var a = m.GetType().Assembly;
                int have = 0;
                foreach (var c in LoadedModManager.RunningModsListForReading)
                    if (c.assemblies != null && c.assemblies.loadedAssemblies.Contains(a)) have++;
                return have == 1 ? a.ManifestModule.ModuleVersionId.ToString() : null;
            }
            catch { return null; }
        }

        internal static bool Written(bool still) => repaints >= Settled && (still || repaints >= SettledMost);

        // SameLayout: two frames draw the same kinds of controls at the same places. A Mod that
        // measures its sections one after the other needs a frame for each (Small Furniture).
        internal static bool SameLayout(SettingsFrame a, SettingsFrame b)
        {
            if (a == null || b == null || a.Controls.Count != b.Controls.Count) return false;
            for (int i = 0; i < b.Controls.Count; i++)
            {
                SettingsControl p = a.Controls[i], q = b.Controls[i];
                if (p.Kind != q.Kind || p.X != q.X || p.Y != q.Y || p.W != q.W || p.H != q.H) return false;
            }
            return true;
        }

        static void WriteEarly()
        {
            var fr = early;
            early = null;
            written = true;
            if (fr == null) return;
            firstSig = Signature(fr);
            Writer.WriteSettingsWindow(file, fr);
        }

        // Follow finds the window opened while the settings window drew, and records that one
        // from now on: its DoWindowContents and PreClose are patched, nothing else.
        static bool Follow()
        {
            var w = Windows(before);
            return w != null && Take(w);
        }

        static bool Take(object w)
        {
            var t = w.GetType();
            var draw = Declared(t, "DoWindowContents", typeof(Rect));
            if (draw == null || draw.IsAbstract) return false;
            if (childPatches.Add(draw))
                harmony.Patch(draw, prefix: Outermost(nameof(ChildBegin)), postfix: Outermost(nameof(ChildEnd)),
                    finalizer: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(ChildEnd))));
            var close = Declared(t, "PreClose");
            if (close != null && childPatches.Add(close))
                harmony.Patch(close, postfix: new HarmonyMethod(AccessTools.Method(typeof(SettingsWindow), nameof(ChildClosed))));
            child = w;
            early = null;
            repaints = 0;
            ownerClosed = false;
            return true;
        }

        // Declared is t's method, or the one it inherits as its own type declares it: Harmony
        // refuses an inherited one. A window without a PreClose has Window's.
        internal static MethodInfo Declared(Type t, string name, params Type[] args)
        {
            const BindingFlags any = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
            var m = t.GetMethod(name, any, null, args, null);
            return m == null || m.DeclaringType == t ? m : m.DeclaringType.GetMethod(name, any | BindingFlags.DeclaredOnly, null, args, null);
        }

        // Windows without known notes the windows open now in before; with it, picks the one
        // opened since (Pick; null none), menus aside.
        [MethodImpl(MethodImplOptions.NoInlining)]
        static object Windows(HashSet<object> known)
        {
            var ws = Find.WindowStack.Windows;
            if (known == null)
            {
                before.Clear();
                foreach (var w in ws) before.Add(w);
                return null;
            }
            var opened = new List<object>();
            for (int i = ws.Count - 1; i >= 0; i--)
                if (!known.Contains(ws[i]) && !ReferenceEquals(ws[i], owner) && !(ws[i] is FloatMenu) && !(ws[i] is ImmediateWindow)) opened.Add(ws[i]);
            return Pick(opened, mod?.GetType().Assembly);
        }

        // Pick is the window a Mod opened in place of its settings window, of those opened since
        // (topmost first): the topmost of its own assembly, as another Mod's news may have opened
        // over it, else the topmost (a Mod may use a library's window).
        internal static object Pick(List<object> opened, Assembly own)
        {
            foreach (var w in opened) if (w.GetType().Assembly == own) return w;
            return opened.Count > 0 ? opened[0] : null;
        }

        // Closed: Dialog_ModSettings.PreClose postfix, after the game wrote the settings file.
        // Writes the opening when that has not happened yet, and the window as the player left
        // it when it differs. A Mod may close the window while it draws, to open its own.
        internal static void Closed(object __instance)
        {
            if (!ReferenceEquals(__instance, owner) || child != null) return;
            if (recording) { ownerClosed = true; return; }
            Left();
        }

        internal static void ChildClosed(object __instance)
        {
            if (child == null || recording || !ReferenceEquals(__instance, child)) return;
            if (!written && repaints == 0) childLost = true;
            else Left();
        }

        static void Left()
        {
            var fr = latest;
            latest = null;
            if (!Writer.Ready) return;
            try
            {
                if (!written && described) WriteEarly();
                if (fr == null || Signature(fr) == firstSig) return;
                var f = file;
                f.Hash = FileHash(f.Path);
                Writer.WriteSettingsWindow(f, fr);
            }
            catch (Exception e) { Writer.Failure(e); }
        }

        // Finish completes a recorded frame: the dialog's own heading goes, each tooltip goes to
        // the control it covers, and fields not found by address are looked for by value, and secrets go (Secrets).
        internal static void Finish(SettingsFrame fr, string title)
        {
            var items = fr.Controls;
            // the dialog's own heading is the window's title
            if (items.Count > 0 && items[0].Kind == "label" && items[0].Label == title) items.RemoveAt(0);
            Once(items);
            Pair(items);
            Clickable(items, fr.W);
            Unseen(fr);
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
            Secrets.Clear(items);
        }

        // Once drops what was drawn again at the same place with the same text and value: some Mods
        // draw their whole window twice (NightmareCore).
        static void Once(List<SettingsControl> items)
        {
            var seen = new HashSet<(string, string, string, int, int, int, int, int)>();
            items.RemoveAll(c => c.HasRect && !seen.Add((c.Kind, c.Label, c.Value, c.X, c.Y, c.W, c.H, c.In)));
        }

        // ScrollAt is the index of a scroll view already drawn at this place in the same one, -1 none.
        static int ScrollAt(List<SettingsBox> boxes, int x, int y, int w, int h, int inside)
        {
            for (int i = 0; i < boxes.Count; i++)
            {
                var b = boxes[i];
                if (b.Kind == "scroll" && b.X == x && b.Y == y && b.W == w && b.H == h && b.In == inside) return i;
            }
            return -1;
        }

        // Level: a text is on a checkbox's line, left of it or starting just right of it.
        static bool Level(in SettingsControl l, in SettingsControl c)
        {
            if (!l.HasRect || !c.HasRect || l.In != c.In) return false;
            int lm = l.Y + l.H / 2, cm = c.Y + c.H / 2;
            if (!(cm > l.Y && cm < l.Y + l.H || lm > c.Y && lm < c.Y + c.H)) return false;
            return l.X < c.X || Right(l, c);
        }

        static bool Right(in SettingsControl l, in SettingsControl c) => l.X >= c.X && l.X - (c.X + c.W) <= BesideGap;

        // Above: a text ends just above a control.
        static bool Above(in SettingsControl l, in SettingsControl c)
        {
            int gap = c.Y - (l.Y + l.H);
            return l.HasRect && gap >= -2 && gap <= 8 && l.X < c.X + c.W && l.X + l.W > c.X;
        }

        // Under: a text starts below where the control ends. It names another one: a Mod draws a
        // column of names first and the controls after (Realistic Rooms).
        static bool Under(in SettingsControl l, in SettingsControl c) => l.HasRect && c.HasRect && l.In == c.In && l.Y >= c.Y + c.H;

        // RangeEnds: the last two texts are the slider's minimum and maximum, on its line.
        static bool RangeEnds(List<SettingsControl> items, in SettingsControl c)
        {
            int n = items.Count;
            if (n < 2 || items[n - 2].Kind != "label" || c.Min.Length == 0) return false;
            SettingsControl a = items[n - 2], b = items[n - 1];
            bool ends = a.Label == c.Min && b.Label == c.Max || a.Label == c.Max && b.Label == c.Min;
            return ends && a.HasRect && b.HasRect && Overlap(new SettingsBox { X = c.X, Y = c.Y, W = c.W, H = c.H }, c.X, a.Y, 1, a.H) > 0
                && Overlap(new SettingsBox { X = c.X, Y = c.Y, W = c.W, H = c.H }, c.X, b.Y, 1, b.H) > 0;
        }

        // Unseen drops the texts and buttons wholly right of what their window or scroll view shows: a list
        // that ran out of height goes on in a column the player never sees (ReGrowth). Controls
        // stay, they are settings; a text that names one went with it (Pair).
        internal static void Unseen(SettingsFrame fr)
        {
            for (int i = fr.Controls.Count - 1; i >= 0; i--)
            {
                var c = fr.Controls[i];
                if (c.Kind != "label" && c.Kind != "button" || !c.HasRect || fr.W <= 0) continue;
                int edge = fr.W;
                if (c.In > 0 && c.In <= fr.Boxes.Count)
                {
                    var b = fr.Boxes[c.In - 1];
                    if (b.Wide) continue;
                    edge = Math.Min(edge, b.X + b.W - ScrollBar);
                }
                if (c.X >= edge) fr.Controls.RemoveAt(i);
            }
        }

        static void Take(ref SettingsControl c, in SettingsControl l)
        {
            c.Label = l.Label;
            c.Wait = 0;
            if (l.HasRect) { c.HasLabelRect = true; c.LX = l.X; c.LY = l.Y; c.LW = l.W; c.LH = l.H; }
        }

        // Pair gives each checkbox still without a text the one drawn right after it when that
        // is on its line, else the one drawn before it, just above.
        static void Pair(List<SettingsControl> items)
        {
            for (int i = 0; i < items.Count; i++)
            {
                var c = items[i];
                if (c.Wait == 0) continue;
                int at = -1;
                if (i + 1 < items.Count && items[i + 1].Kind == "label" && Level(items[i + 1], c)) at = i + 1;
                else if (c.Wait == 2 && i > 0 && items[i - 1].Kind == "label" && items[i - 1].In == c.In)
                {
                    if (Above(items[i - 1], c)) at = i - 1;
                }
                if (at < 0) continue;
                Take(ref c, items[at]);
                items[i] = c;
                items.RemoveAt(at);
                if (at < i) i--;
            }
        }

        // Clickable makes the texts inside an invisible button one button: a dropdown a Mod
        // draws by hand ("Classic ▼"). Not without the arrow (a list's rows can be clicked too, and
        // stay texts), not when it also holds a control (a checkbox's whole line can be clicked),
        // and not a wide area or a heading.
        static void Clickable(List<SettingsControl> items, int width)
        {
            foreach (var b in clicks)
            {
                if (b.H > 60 || width > 0 && b.W > width / 2) continue;
                int first = -1;
                bool only = true, arrow = false;
                for (int i = 0; i < items.Count && only; i++)
                {
                    if (!Inside(items[i], b)) continue;
                    only = items[i].Kind == "label" && items[i].Font != "m";
                    arrow |= items[i].Label.IndexOfAny(Arrows) >= 0;
                    if (first < 0) first = i;
                }
                if (!only || !arrow) continue;
                var c = items[first];
                for (int i = first + 1; i < items.Count; i++)
                {
                    if (!Inside(items[i], b)) continue;
                    c.Label += " " + items[i].Label;
                    items.RemoveAt(i--);
                }
                c.Kind = "button";
                c.Font = c.Align = "";
                c.X = b.X; c.Y = b.Y; c.W = b.W; c.H = b.H;
                items[first] = c;
            }
            clicks.Clear();
        }

        static readonly char[] Arrows = { '\u25bc', '\u25be', '\u25bd', '\u23f7' };

        static bool Inside(in SettingsControl c, in SettingsBox b)
        {
            int x = c.X + c.W / 2, y = c.Y + c.H / 2;
            return c.HasRect && c.In == b.In && c.X >= b.X - 2 && x >= b.X && x <= b.X + b.W && y >= b.Y && y <= b.Y + b.H;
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
        internal static void Put(int x, int y, int w, int h, string font = "", string align = "")
        {
            if (!recording || depth > 0) return;
            pend = true; px = x; py = y; pw = w; ph = h; pfont = font; palign = align; pdim = false;
        }

        // PutTip and PutBox are Tip and the layout prefixes for tests.
        internal static void PutTip(int x, int y, int w, int h, string text)
        {
            if (recording) tips.Add(new SettingsBox { Kind = Long(text, MaxTip), X = x, Y = y, W = w, H = h });
        }

        internal static void PutClick(int x, int y, int w, int h)
        {
            if (recording) clicks.Add(new SettingsBox { X = x, Y = y, W = w, H = h, In = CurrentScroll() });
        }

        internal static void PutEnds(string left, string right) { pleft = left; pright = right; }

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

        static void SliderEndsAt(Rect rect, float value, float min, float max, string label, string leftAlignedLabel, string rightAlignedLabel)
        {
            if (!recording) return;
            pleft = leftAlignedLabel;
            pright = rightAlignedLabel;
            SliderAt(rect, value, min, max, label);
        }
        static void CheckboxDrawn(float x, float y, bool active, float size) { At(x, y, size, size); Add("checkbox", "", active ? "True" : "False"); }
        static void CheckboxMulti(Rect rect, MultiCheckboxState state)
        {
            // partly on is neither: only its text is kept
            if (state == MultiCheckboxState.Partial) { if (recording) depth++; return; }
            At(rect);
            Add("checkbox", "", state == MultiCheckboxState.On ? "True" : "False");
        }
        static void RadioXY(float x, float y, bool chosen) { At(x, y, 24f, 24f); Radio("", chosen); }
        static void RadioCorner(Vector2 topLeft, bool chosen) { At(topLeft.x, topLeft.y, 24f, 24f); Radio("", chosen); }

        // what Mods draw through GUI itself
        static void GuiLabel(Rect position, string text) { At(position); palign = ""; Add("label", text, ""); }
        static void GuiLabelContent(Rect position, GUIContent content) { At(position); palign = ""; Add("label", content?.text, ""); }
        static void GuiButton(Rect position, string text) { if (!NoText(text)) { At(position); Add("button", text, ""); } }
        static void GuiButtonContent(Rect position, GUIContent content) { if (!NoText(content?.text)) { At(position); Add("button", content.text, ""); } }

        // NoText: a button without a text is what an invisible or picture button draws (Click,
        // Pictured): not a control, and the text before it still names the one after it.
        internal static bool NoText(string text)
        {
            if (!string.IsNullOrEmpty(text)) return false;
            if (recording) depth++; // for Leave
            return true;
        }
        static void GuiText(Rect position, string text) { At(position); Text(text); }
        static void GuiToggle(Rect position, bool value, string text) { At(position); Add("checkbox", text, value ? "True" : "False"); }
        static void GuiSlider(Rect position, float value, float leftValue, float rightValue) { At(position); Slider(value, leftValue, rightValue, ""); }

        // PictureFitted, PictureButton, PictureDrawn: a checkbox or radio button drawn as the game's picture
        // of one. Any other picture is skipped.
        static void PictureFitted(Rect outerRect, Texture tex) { if (recording && depth == 0) Pictured(outerRect, tex); }
        static void PictureButton(Rect butRect, Texture2D tex) { if (recording && depth == 0) Pictured(butRect, tex); }
        static void PictureDrawn(Rect position, Texture image) { if (recording && depth == 0) Pictured(position, image); }

        static void Pictured(Rect r, Texture tex)
        {
            if (tex is null) return;
            bool on = ReferenceEquals(tex, boxOn) || ReferenceEquals(tex, radioOn);
            if (!on && !ReferenceEquals(tex, boxOff) && !ReferenceEquals(tex, radioOff)) return;
            At(r);
            Drawn(ReferenceEquals(tex, radioOn) || ReferenceEquals(tex, radioOff) ? "radio" : "checkbox", on ? "True" : "False");
        }

        // Drawn adds a checkbox or radio button seen as its picture. One picture is drawn through
        // several methods, by the last at a size fitted to it: the same one again.
        internal static void Drawn(string kind, string value)
        {
            var items = frame.Controls;
            if (pend && items.Count > 0)
            {
                var l = items[items.Count - 1];
                int x = px + pw / 2, y = py + ph / 2;
                if (l.HasRect && l.Kind == kind && l.Value == value && l.In == CurrentScroll() && x >= l.X && x <= l.X + l.W && y >= l.Y && y <= l.Y + l.H) { pend = false; return; }
            }
            Add(kind, "", value);
            Leave();
        }

        // Mark is where the frame stands as one of the Mod's own checkbox methods begins
        // (ToggleMethods), and the value it was given.
        internal struct Mark
        {
            internal bool Live, On;
            internal int Field, Controls, Clicks;
        }

        internal static Mark ToggleBegins(ref bool on)
        {
            var m = new Mark();
            if (!recording || depth > 0 || frame == null) return m;
            m.Live = true;
            m.On = on;
            m.Field = SettingsFields.Find(ref on);
            m.Controls = frame.Controls.Count;
            m.Clicks = clicks.Count;
            return m;
        }

        // ToggleEnds: what the method drew is a checkbox, when it drew texts only: one it drew
        // through the game's methods is recorded already.
        internal static void ToggleEnds(in Mark m, bool on)
        {
            if (!m.Live || !recording || depth > 0 || frame == null) return;
            var items = frame.Controls;
            if (items.Count < m.Controls) return;
            int name = -1;
            for (int i = m.Controls; i < items.Count; i++)
            {
                if (items[i].Kind != "label") return;
                if (name < 0 && Letters(items[i].Label)) name = i;
            }
            var line = new SettingsBox();
            for (int i = m.Clicks; i < clicks.Count; i++) if (clicks[i].W * clicks[i].H > line.W * line.H) line = clicks[i];
            if (name < 0 && line.W == 0 || items.Count >= MaxControls) return;
            var c = new SettingsControl { Kind = "checkbox", Label = "", Min = "", Max = "", Value = on ? "True" : "False", In = CurrentScroll() };
            if (name >= 0)
            {
                c.Dim = items[name].Dim;
                Take(ref c, items[name]);
            }
            if (line.W > 0 || c.HasLabelRect) PlaceBox(ref c, line);
            SettingsFields.Name(ref c, m.On == on ? m.Field : -1);
            if (name >= 0) items[name] = c;
            else items.Add(c);
            lastLabel = false;
        }

        // PlaceBox places the box: at the end of its line the text leaves free, right of a text
        // whose line is not known, in the middle of a line without a text.
        static void PlaceBox(ref SettingsControl c, in SettingsBox line)
        {
            const int size = 24;
            c.HasRect = true;
            c.W = c.H = size;
            if (line.W == 0)
            {
                c.X = c.LX + c.LW;
                c.Y = c.LY + (c.LH - size) / 2;
                return;
            }
            c.Y = line.Y + (line.H - size) / 2;
            if (!c.HasLabelRect) c.X = line.X + (line.W - size) / 2;
            else if (line.X + line.W - (c.LX + c.LW) >= size / 2 || c.LX - line.X < size) c.X = line.X + line.W - size;
            else c.X = line.X;
        }

        static bool Letters(string s)
        {
            foreach (char ch in s) if (char.IsLetter(ch)) return true;
            return false;
        }

        static void Click(Rect butRect)
        {
            if (!recording || depth > 0 || clicks.Count >= MaxTips) return;
            try
            {
                if (Place(butRect.x, butRect.y, butRect.width, butRect.height, out int x, out int y, out int w, out int h))
                    clicks.Add(new SettingsBox { X = x, Y = y, W = w, H = h, In = CurrentScroll() });
            }
            catch { }
        }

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
        static void RangeFloat(Rect rect, ref FloatRange range, float min, float max) { FloatRangeAt(rect, range, min, max, ""); }
        static void RangeInt(Rect rect, ref IntRange range, int min, int max) { IntRangeAt(rect, range, min, max, ""); }
        // the text the game writes over the bar, when the Mod gave it a name ("Child age range (2 - 15)")
        static void RangeFloatNamed(Rect rect, ref FloatRange range, float min, float max, string labelKey, ToStringStyle valueStyle)
        {
            if (recording) FloatRangeAt(rect, range, min, max, depth > 0 || string.IsNullOrEmpty(labelKey) ? "" : RangeName(labelKey, range.min.ToStringByStyle(valueStyle) + " - " + range.max.ToStringByStyle(valueStyle)));
        }
        static void RangeIntNamed(Rect rect, ref IntRange range, int min, int max, string labelKey)
        {
            if (recording) IntRangeAt(rect, range, min, max, depth > 0 || string.IsNullOrEmpty(labelKey) ? "" : RangeName(labelKey, range.min.ToString(CultureInfo.InvariantCulture) + " - " + range.max.ToString(CultureInfo.InvariantCulture)));
        }

        static string RangeName(string key, string values)
        {
            try { return key.Translate(values).RawText; }
            catch { return ""; }
        }

        static void FloatRangeAt(Rect rect, FloatRange range, float min, float max, string label) { At(rect); Add("range", label, Num(range.min) + "~" + Num(range.max), Num(min), Num(max)); }
        static void IntRangeAt(Rect rect, IntRange range, int min, int max, string label) { At(rect); Add("range", label, range.min.ToString(CultureInfo.InvariantCulture) + "~" + range.max.ToString(CultureInfo.InvariantCulture), min.ToString(CultureInfo.InvariantCulture), max.ToString(CultureInfo.InvariantCulture)); }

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
                    index = ScrollAt(frame.Boxes, x, y, w, h, CurrentScroll());
                    if (index < 0)
                    {
                        index = frame.Boxes.Count;
                        frame.Boxes.Add(new SettingsBox { Kind = "scroll", X = x, Y = y, W = w, H = h, In = CurrentScroll(), Wide = viewRect.width > outRect.width });
                    }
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
            if (!recording || tips.Count >= MaxTips) return;
            try
            {
                string text = Long(tip.text, MaxTip);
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
                written = true;
                firstSig = null;
                Writer.Failure(e);
            }
            pend = false;
            pfield = -1;
            pleft = pright = "";
        }

        static void Record(string kind, string label, string value, string min, string max)
        {
            var items = frame.Controls;
            if (depth++ > 0) return;
            if (items.Count >= MaxControls) { frame.Cut = true; return; }
            // drawn wholly left of or above the window: a Mod measures it, the player never sees it
            if (pend && (pw > 0 && px + pw <= 0 || ph > 0 && py + ph <= 0)) { lastLabel = false; return; }
            label = Long(label, MaxLong);
            bool wasLabel = lastLabel;
            lastLabel = false;
            var c = new SettingsControl { Kind = kind, Label = label, Min = min, Max = max, In = CurrentScroll() };
            if (pend) { c.HasRect = true; c.X = px; c.Y = py; c.W = pw; c.H = ph; c.Dim = pdim; }
            if (kind == "label")
            {
                if (label.Length == 0) return;
                lastLabel = true;
                if (pend) { c.Font = pfont; c.Align = palign; }
            }
            else if (label.Length == 0 && kind == "slider" && NamedAtLeft(pleft, pright, value, max, wasLabel))
            {
                string at = Long(pright, MaxText);
                c.Label = Long(pleft, MaxText);
                if (Number1.IsMatch(at)) c.Note = at;
                else if (at.Length > 0) c.Label += " – " + at; // a word: its value, or the other end
            }
            else if (label.Length == 0 && kind != "button" && kind != "tab")
            {
                int n = items.Count;
                bool box = (kind == "checkbox" || kind == "radio") && c.HasRect;
                if (box && !(wasLabel && Level(items[n - 1], c))) c.Wait = wasLabel ? 2 : 1;
                else if (box && n > 1 && items[n - 2].Wait > 0 && Level(items[n - 1], items[n - 2]) && Right(items[n - 1], items[n - 2]))
                {
                    // checkboxes side by side, each before its text: that text is the last one's
                    var o = items[n - 2];
                    Take(ref o, items[n - 1]);
                    items[n - 2] = o;
                    items.RemoveAt(n - 1);
                    c.Wait = 1;
                }
                else if (wasLabel && kind == "slider" && c.HasRect && RangeEnds(items, c))
                {
                    // the two numbers beside a slider are its range; its name is before them
                    items.RemoveRange(n - 2, 2);
                    n -= 2;
                    if (n > 0 && items[n - 1].Kind == "label" && items[n - 1].In == c.In && (Level(items[n - 1], c) || Above(items[n - 1], c)))
                    {
                        Take(ref c, items[n - 1]);
                        items.RemoveAt(n - 1);
                    }
                }
                else if (wasLabel && !Under(items[n - 1], c))
                {
                    // a field drawn after its own label (Listing_Standard's labeled entries and sliders)
                    Take(ref c, items[n - 1]);
                    items.RemoveAt(n - 1);
                }
            }
            if (value.Length > MaxText) value = Long(value, MaxLong, false);
            c.Value = value;
            SettingsFields.Name(ref c, pfield);
            items.Add(c);
        }

        // NamedAtLeft: the text at a slider's left end is its name and the right one its value
        // ("Settlement Relocation … 1 tiles"), not the two ends of its range ("Low … High").
        // With a text drawn before it, the right end must show a number that is not the maximum.
        internal static bool NamedAtLeft(string left, string right, string value, string max, bool labelled)
        {
            if (string.IsNullOrEmpty(left)) return false;
            bool letter = false, digit = false;
            foreach (char ch in left) { letter |= char.IsLetter(ch); digit |= char.IsDigit(ch); }
            if (!letter) return false;
            if (!labelled) return true;
            if (digit || string.IsNullOrEmpty(right)) return false;
            var m = Number1.Match(right);
            if (!m.Success) return false;
            if (value == max) return true;
            double v = double.Parse(m.Value, CultureInfo.InvariantCulture);
            return !double.TryParse(max, NumberStyles.Float, CultureInfo.InvariantCulture, out double top) || Math.Abs(v - top) > 1e-6 && Math.Abs(v - top * 100) > 1e-6;
        }

        static readonly Regex Number1 = new Regex(@"\d+(\.\d+)?", RegexOptions.Compiled);

        // Long is s cleaned and cut at max; what a window's texts have past MaxText comes out of
        // one budget, so its record stays bounded.
        static string Long(string s, int max, bool clean = true)
        {
            if (clean) s = Clean(s, max);
            else if (s.Length > max) s = Cut(s, max);
            if (s.Length <= MaxText) return s;
            if (s.Length - MaxText > textLeft) s = Cut(s, MaxText + textLeft);
            textLeft -= Math.Max(0, s.Length - MaxText);
            return s;
        }

        // Cut never splits a character written as two.
        static string Cut(string s, int max) => s.Length <= max ? s : s.Substring(0, max > 0 && char.IsHighSurrogate(s[max - 1]) ? max - 1 : max);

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
            return Cut(s, max);
        }
    }
}
