using System;
using System.Linq;
using ArchoMonitor;

// 19 §2: what a settings window's record holds for windows Mods draw by hand. Places are
// window coordinates, as the game's prefixes give them.
static class SettingsWindowTests
{
    static void Label(int x, int y, int w, int h, string text, string font = "") { SettingsWindow.Put(x, y, w, h, font); SettingsWindow.Add("label", text, ""); SettingsWindow.Leave(); }
    static void Box(int x, int y, bool on, int size = 24) { SettingsWindow.Put(x, y, size, size); SettingsWindow.Add("checkbox", "", on ? "True" : "False"); SettingsWindow.Leave(); }
    static void Slider(int x, int y, string value, string max, string left, string right, string min = "0") { SettingsWindow.Put(x, y, 300, 18); SettingsWindow.PutEnds(left, right); SettingsWindow.Add("slider", "", value, min, max); SettingsWindow.Leave(); }

    static string Show(Action draw)
    {
        var f = SettingsWindow.RecordedFrame(draw, "");
        return string.Join("|", f.Controls.Select(c => c.Kind + ":" + c.Label + (c.Value == "" ? "" : "=" + c.Value) + (string.IsNullOrEmpty(c.Note) ? "" : "(" + c.Note + ")")));
    }

    internal static int Run()
    {
        int failed = 0;
        void Check(string got, string want, string what)
        {
            if (got == want) return;
            failed++;
            Console.WriteLine("FAIL settings window: " + what + "\n  got  " + got + "\n  want " + want);
        }

        // 19 §2, §3: the recording switch is exact, so no ordinary session has it, and the skip
        // file names Mod classes by package and class.
        Check(RecordWindows.Requested(new[] { "RimWorld.exe", "-ARCHOSETTINGS" }) + "," + RecordWindows.Requested(new[] { "-archosettingsx", "-archoperf", null }) + "," + RecordWindows.Requested(null),
            "True,False,False", "the switch that records every settings window");
        var skips = RecordWindows.Skips(new[] { "\ufeffA.Mod\tAMod\r", "", "b.mod", "c.mod\tX\tY", null });
        Check(skips.Count + "," + skips.Contains(RecordWindows.Key("a.mod", "AMod")) + "," + skips.Contains(RecordWindows.Key("a.mod", "amod")), "1,True,False", "the skip file");

        // 19 §2: a secret's value never reaches the log, by its name or by its look; everything
        // else keeps its value. The keys here are made up.
        void Text(string label, string value) { SettingsWindow.Add("label", label, ""); SettingsWindow.Leave(); SettingsWindow.Add("text", "", value); SettingsWindow.Leave(); }
        string look = "AIza" + "SyTEST-not_a_real_key-0123456789";
        Check(Show(() =>
        {
            Text("API Key", "short"); Text("authToken", "abc"); Text("\u5bc6\u94a5", "abc"); Text("Server", look);
            Text("Id", "0123456789abcdef0123456789abcdef");
            Text("Max tokens", "4000"); Text("Token", "300"); Text("Model", "claude-haiku-5-5-20251001");
            Text("Prompt", "Answer in at most 200 words"); Text("Key binding", "F8");
        }), "text:API Key|text:authToken|text:\u5bc6\u94a5|text:Server|text:Id|text:Max tokens=4000|text:Token=300|text:Model=claude-haiku-5-5-20251001|text:Prompt=Answer in at most 200 words|text:Key binding=F8", "secrets stay out of the record");
        Check(Show(() => Label(0, 0, 200, 24, "Using " + look)), "label:Using \u2026", "a key inside a text");
        // a folder's random name in a path is no key; a key's own prefix and a secret's name still count
        Check(Show(() => { Text("Save path", "C:\\runs\\q7w8e9r1t2y3u4i5o6p7a8s9d0\\Filters"); Text("Folder", "C:\\x\\" + look); Text("Password", "C:\\x"); Text("Discord webhook URL", "https://example.test/api/webhooks/1/a-b"); }), "text:Save path=C:\\runs\\q7w8e9r1t2y3u4i5o6p7a8s9d0\\Filters|text:Folder|text:Password|text:Discord webhook URL", "a path is not a key");
        // a key may start with a slash: only a folder of the system's makes it a path
        Check(Show(() => { Text("Code", "/q7w8e9r1t2y3u4i5o6p7a8s9d0f1g2/h3"); Text("Folder", "/home/q7w8e9r1t2y3u4i5o6p7a8s9d0/x"); }), "text:Code|text:Folder=/home/q7w8e9r1t2y3u4i5o6p7a8s9d0/x", "a key that starts with a slash");

        // A checkbox drawn before its text (Level Up!) takes the text on its own line; the
        // heading above stays a text.
        Check(Show(() =>
        {
            Label(0, 40, 263, 24, "Actions");
            Box(239, 64, true); Label(10, 64, 229, 24, "Animation");
            Box(239, 88, false); Label(10, 88, 229, 24, "Sound");
        }), "label:Actions|checkbox:Animation=True|checkbox:Sound=False", "a checkbox before its text, left of it");
        // the text right of the checkbox (Dubs Mint Minimap), and several on one line
        Check(Show(() =>
        {
            Label(3, 100, 272, 22, "Mode");
            Box(3, 126, true, 22); Label(33, 126, 60, 22, "Fires");
            Box(103, 126, false, 22); Label(133, 126, 60, 22, "Hostiles");
        }), "label:Mode|checkbox:Fires=True|checkbox:Hostiles=False", "checkboxes side by side, each before its text");
        // the text before the checkbox, on its line and in columns
        Check(Show(() =>
        {
            Label(0, 40, 200, 29, "Quadrant"); Box(210, 40, true);
            Label(300, 40, 200, 29, "Triangle"); Box(510, 40, false);
        }), "checkbox:Quadrant=True|checkbox:Triangle=False", "a checkbox after its text");
        // a text just above a checkbox that has no other is its text; one far above is not
        Check(Show(() => { Label(0, 40, 200, 20, "Above"); Box(0, 62, true); }), "checkbox:Above=True", "a text just above");
        Check(Show(() => { Label(0, 40, 200, 20, "Heading"); Box(0, 120, true); }), "label:Heading|checkbox:=True", "a text far above");

        // Texts at a slider's ends: its name and value, or the ends of its range.
        Check(Show(() => Slider(0, 60, "0.5", "2", "River size", "+50%")), "slider:River size=0.5(+50%)", "a slider named at its left end");
        Check(Show(() => { Label(0, 40, 300, 18, "Note"); Slider(0, 80, "0.2", "1", "Sell price", "20%"); }), "label:Note|slider:Sell price=0.2(20%)", "the note above is not its name");
        Check(Show(() => { Label(0, 40, 300, 18, "Volume"); Slider(0, 60, "0.2", "1", "Low", "High"); }), "slider:Volume=0.2", "words at both ends");
        Check(Show(() => { Label(0, 40, 300, 18, "Volume"); Slider(0, 60, "0.2", "1", "Off", "100%"); }), "slider:Volume=0.2", "the right end is the maximum");
        Check(Show(() => { Label(0, 40, 300, 18, "Volume"); Slider(0, 60, "0.2", "1", "0", "1"); }), "slider:Volume=0.2", "numbers at both ends");

        // The two numbers beside a slider are its range; its name is above it.
        Check(Show(() => { Label(10, 146, 828, 22, "Updates per second"); Label(10, 168, 8, 22, "1"); Label(822, 168, 16, 22, "20"); Slider(23, 168, "2", "20", "", "", "1"); }), "slider:Updates per second=2", "the range beside a slider");
        // A text or button right of what its window shows is not seen; a setting there is kept.
        var wide = new SettingsFrame { W = 864 };
        wide.Boxes.Add(new SettingsBox { Kind = "scroll", W = 864 });
        wide.Controls.Add(new SettingsControl { Kind = "label", Label = "Seen", HasRect = true, X = 400, In = 1 });
        wide.Controls.Add(new SettingsControl { Kind = "label", Label = "Unseen", HasRect = true, X = 847, In = 1 });
        wide.Controls.Add(new SettingsControl { Kind = "button", Label = "Unseen button", HasRect = true, X = 1501, In = 1 });
        wide.Controls.Add(new SettingsControl { Kind = "checkbox", Label = "Setting", HasRect = true, X = 881 });
        SettingsWindow.Unseen(wide);
        Check(string.Join("|", wide.Controls.Select(c => c.Label)), "Seen|Setting", "a text the player cannot see");

        // Texts inside an invisible button are one button; not when it holds a control too.
        Check(Show(() =>
        {
            Label(8, 216, 374, 30, "Placement");
            Label(706, 218, 110, 26, "Classic"); Label(815, 218, 20, 26, "\u25bc"); SettingsWindow.PutClick(700, 218, 140, 26);
        }), "label:Placement|button:Classic \u25bc", "a dropdown drawn by hand");
        Check(Show(() =>
        {
            SettingsWindow.PutClick(0, 40, 200, 24); Label(0, 40, 170, 24, "Fires"); Box(176, 40, true);
        }), "checkbox:Fires=True", "a checkbox whose line can be clicked");
        Check(Show(() => { Label(39, 98, 300, 30, "Ancient bed"); SettingsWindow.PutClick(5, 98, 357, 30); }), "label:Ancient bed", "a list's row that can be clicked");
        // An invisible button draws a button without a text: it is no control and does not part
        // a text from its checkbox.
        Check(Show(() =>
        {
            Label(4, 76, 802, 22, "Plants"); SettingsWindow.PutClick(4, 76, 826, 22); SettingsWindow.NoText(""); SettingsWindow.Leave(); Box(806, 75, true);
        }), "checkbox:Plants=True", "a clickable line, then its checkbox");

        // What a Mod draws outside the window to measure it is not recorded.
        Check(Show(() =>
        {
            Label(-9999, -9999, 800, 22, "Measured"); Box(-9999, -9975, true);
            Label(0, 40, 200, 24, "Shown");
        }), "label:Shown", "drawn outside the window");

        // Long texts are kept, within one budget for the window.
        var f = SettingsWindow.RecordedFrame(() => { for (int i = 0; i < 100; i++) Label(0, 40 + i * 20, 200, 20, new string('x', 5000)); }, "");
        Check(f.Controls[0].Label.Length.ToString(), SettingsWindow.MaxLong.ToString(), "one text's length");
        Check((f.Controls.Sum(c => c.Label.Length) <= SettingsWindow.MaxLongTotal + 100 * 200).ToString(), "True", "all texts' length");
        Check(f.Controls[99].Label.Length.ToString(), "200", "every text keeps its start");

        // The first event is recorded in case the window closes at once, then every repaint
        // until the record is written: windows measure themselves in the first ones.
        SettingsWindow.Opened(new object());
        string seen = "";
        foreach (int ev in new[] { 0, 0, 2, 1, 0, 2, 0, 2 })
        {
            bool rec = SettingsWindow.Records(ev);
            seen += rec ? "R" : "-";
            if (rec) SettingsWindow.early = new SettingsFrame();
        }
        Check(seen, "R-R--R-R", "events recorded as a window opens");
        Check(SettingsWindow.repaints.ToString(), SettingsWindow.Settled.ToString(), "repaints before the record is written");
        // A window's inherited method is patched as the type that declares it has it.
        var close = SettingsWindow.Declared(typeof(Inherits), "Close");
        Check(close.DeclaringType.Name + " " + close.ReflectedType.Name, "Declares Declares", "an inherited method");
        // Written once two repaints are laid out the same, or when it never stands still.
        Check(SettingsWindow.Written(true) + " " + SettingsWindow.Written(false), "True False", "the third repaint is written when it stands still");
        SettingsWindow.repaints = SettingsWindow.SettledMost;
        Check(SettingsWindow.Written(false).ToString(), "True", "a window that never stands still");
        System.Func<int, SettingsFrame> at = y => SettingsWindow.RecordedFrame(() => Label(0, y, 200, 20, "A"), "");
        Check(SettingsWindow.SameLayout(at(40), at(40)) + " " + SettingsWindow.SameLayout(at(40), at(60)) + " " + SettingsWindow.SameLayout(null, at(40)), "True False False", "two frames laid out the same");
        SettingsWindow.Opened(null);

        // A checkbox drawn as the game's picture of one, seen once by each method that draws it
        // (DrawTextureFitted at its whole place, GUI.DrawTexture at the size fitted into it): one
        // checkbox. The next one, with the same value, is another.
        void Picture(int x, int y, int size, bool on) { SettingsWindow.Put(x, y, size, size); SettingsWindow.Drawn("checkbox", on ? "True" : "False"); SettingsWindow.Leave(); }
        Check(Show(() =>
        {
            Picture(0, 40, 24, true); Picture(2, 42, 20, true); Label(30, 40, 200, 24, "A");
            Picture(0, 70, 12, true); Label(20, 66, 200, 24, "B");
            Picture(0, 94, 12, false); Label(20, 90, 200, 24, "C");
        }), "checkbox:A=True|checkbox:B=True|checkbox:C=False", "checkboxes drawn as pictures");

        // A column of names drawn first, then the controls (Realistic Rooms): the last name is not
        // the first control's.
        Check(Show(() =>
        {
            Label(0, 76, 280, 22, "Rather tight"); Label(0, 100, 280, 22, "Average");
            Slider(297, 74, "6.5", "16.5", "", ""); Slider(297, 98, "16.5", "28.5", "", "");
        }), "label:Rather tight|label:Average|slider:=6.5|slider:=16.5", "names in a column of their own");

        // A window drawn twice in one frame (NightmareCore) is one; equal rows elsewhere stay.
        Action once = () => { Label(0, 34, 72, 22, "Size"); Label(0, 60, 72, 22, "Size"); Box(100, 60, true); };
        Check(Show(() => { once(); once(); }), "label:Size|checkbox:Size=True", "a window drawn twice");

        // A list with a row for each item (Minify Everything: 3,543 texts) is kept whole; what is
        // past the most kept is said to be missing.
        System.Func<int, SettingsFrame> rows = n => SettingsWindow.RecordedFrame(() => { for (int i = 0; i < n; i++) { Label(0, i * 24, 200, 24, "Item " + i); Box(210, i * 24, true); } }, "");
        var list = rows(1500);
        Check(list.Controls.Count + " " + list.Cut, "1500 False", "a long list");
        list = rows(SettingsWindow.MaxControls);
        Check(list.Controls.Count + " " + list.Cut, SettingsWindow.MaxControls + " True", "a list past the most kept");

        // The window a Mod opened in place of its settings window: its own, though another Mod's
        // news opened over it; a library's window when the Mod has none.
        object news = "another Mod's window", own = new Declares(), lib = "a library's window";
        Check((SettingsWindow.Pick(new System.Collections.Generic.List<object> { news, own }, typeof(Declares).Assembly) == own).ToString(), "True", "the Mod's own window under another's");
        Check((SettingsWindow.Pick(new System.Collections.Generic.List<object> { lib }, typeof(Declares).Assembly) == lib).ToString(), "True", "a library's window");
        Check((SettingsWindow.Pick(new System.Collections.Generic.List<object>(), typeof(Declares).Assembly) == null).ToString(), "True", "no window opened");

        // A checkbox a Mod's own method draws with its own pictures: the method takes the value by
        // reference, turns it over on an invisible button's click and picks the checkbox sounds by
        // it. Anything less proves nothing, and the state stays unknown.
        string Proof(string name)
        {
            var m = typeof(SettingsWindowTests).GetMethod(name, System.Reflection.BindingFlags.Static | System.Reflection.BindingFlags.NonPublic);
            int at = ToggleMethods.Param(m);
            return name + "=" + (at >= 0 && ToggleMethods.Proves(HarmonyLib.PatchProcessor.GetOriginalInstructions(m), at));
        }
        Check(string.Join(" ", new[] { nameof(Tick), nameof(Many), nameof(Fold), nameof(Inverted), nameof(Changed), nameof(NoClick), nameof(Two) }.Select(Proof)),
            "Tick=True Many=True Fold=False Inverted=False Changed=False NoClick=False Two=False", "methods that draw a checkbox of their own");

        // What such a method drew becomes one checkbox: its text is the name, the box stands at
        // the end of its line that the text leaves free. One drawn through the game's own
        // checkbox is not recorded again, and one without a text keeps its place.
        void Own(bool on, Action draw) { bool v = on; var mark = SettingsWindow.ToggleBegins(ref v); draw(); SettingsWindow.ToggleEnds(mark, v); }
        Check(Show(() =>
        {
            Label(0, 40, 400, 26, "Heading");
            Own(true, () => { Label(2, 70, 370, 26, "Right box"); SettingsWindow.PutClick(0, 70, 400, 26); });
            Own(false, () => { Label(48, 100, 348, 28, "Left box"); Label(48, 118, 348, 10, "More about it"); SettingsWindow.PutClick(0, 100, 400, 28); });
            Own(false, () => { Label(0, 130, 370, 26, "Locked"); });
            Own(true, () => { Label(0, 160, 300, 24, "Drawn by the game"); Box(310, 160, true); });
            Own(true, () => { });
        }), "label:Heading|checkbox:Right box=True|checkbox:Left box=False|label:More about it|checkbox:Locked=False|checkbox:Drawn by the game=True", "a checkbox of the Mod's own");
        var places = SettingsWindow.RecordedFrame(() =>
        {
            Own(true, () => { Label(2, 70, 370, 26, "Right"); SettingsWindow.PutClick(0, 70, 400, 26); });
            Own(true, () => { Label(48, 100, 348, 28, "Left"); SettingsWindow.PutClick(0, 100, 400, 28); });
            Own(true, () => SettingsWindow.PutClick(0, 140, 44, 44));
        }, "").Controls;
        Check(string.Join(" ", places.Select(c => c.X + "," + c.Y + (c.HasLabelRect ? "<" + c.LX : ""))), "376,71<2 0,102<48 10,150", "where the box stands");

        // The options list: the Mod chosen and the window made for it pass through Monitor, whoever
        // makes the window; other code is left as it is.
        System.Reflection.MethodInfo Named(string name) => typeof(SettingsWindowTests).GetMethod(name, System.Reflection.BindingFlags.Static | System.Reflection.BindingFlags.NonPublic);
        string Codes(params HarmonyLib.CodeInstruction[] ins) => string.Join(" ", SettingsWindow.Through(ins.ToList(), m => m.Name == nameof(Open), m => m.Name == nameof(Add), Named(nameof(Before)), Named(nameof(After)))
            .Select(c => (c.operand is System.Reflection.MethodBase m ? m.Name : c.opcode.Name) + (c.labels.Count > 0 ? "*" : "")));
        HarmonyLib.CodeInstruction Op(string call = null) => call == null ? new HarmonyLib.CodeInstruction(System.Reflection.Emit.OpCodes.Ldloc_0) : new HarmonyLib.CodeInstruction(System.Reflection.Emit.OpCodes.Call, Named(call));
        var target = Op(nameof(Open));
        target.labels.Add(default);
        Check(Codes(Op(), target, Op(nameof(Add)), Op()), "ldloc.0 Before* Open After Add ldloc.0", "a window opened from the options list");
        Check(Codes(Op(), Op(nameof(Add)), Op(nameof(Open)), Op()), "ldloc.0 Add Open ldloc.0", "a window made elsewhere");
        return failed;
    }

    static object Open(object mod) => mod;
    static void Add(object window) { }
    static object Before(object mod) => mod;
    static object After(object window) => window;

    static class SoundDefOf { internal static object Checkbox_TurnedOn = 1, Checkbox_TurnedOff = 0; }
    static class Widgets { internal static bool ButtonInvisible(int at) => at > 0; }
    static void Play(object sound) { }

    static void Tick(int at, ref bool on)
    {
        if (!Widgets.ButtonInvisible(at)) return;
        on = !on;
        Play(on ? SoundDefOf.Checkbox_TurnedOn : SoundDefOf.Checkbox_TurnedOff);
    }
    static bool Many(int at, string a, string b, string c, string d, ref bool on)
    {
        if (!Widgets.ButtonInvisible(at)) return false;
        on = !on;
        Play(!on ? SoundDefOf.Checkbox_TurnedOff : SoundDefOf.Checkbox_TurnedOn);
        return true;
    }
    static void Fold(int at, ref bool open) { if (Widgets.ButtonInvisible(at)) open = !open; }
    static void Inverted(int at, ref bool hidden)
    {
        if (!Widgets.ButtonInvisible(at)) return;
        hidden = !hidden;
        Play(hidden ? SoundDefOf.Checkbox_TurnedOff : SoundDefOf.Checkbox_TurnedOn);
    }
    static void Changed(int at, ref bool changed)
    {
        if (!Widgets.ButtonInvisible(at)) return;
        changed = true;
        Play(changed ? SoundDefOf.Checkbox_TurnedOn : SoundDefOf.Checkbox_TurnedOff);
    }
    static void NoClick(ref bool on) { on = !on; Play(on ? SoundDefOf.Checkbox_TurnedOn : SoundDefOf.Checkbox_TurnedOff); }
    static void Two(int at, ref bool on, ref bool other)
    {
        if (!Widgets.ButtonInvisible(at)) return;
        on = !on;
        Play(on ? SoundDefOf.Checkbox_TurnedOn : SoundDefOf.Checkbox_TurnedOff);
    }

    class Declares { public virtual void Close() { } }
    class Inherits : Declares { }
}
