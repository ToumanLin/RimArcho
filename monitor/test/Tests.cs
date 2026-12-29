using System;
using System.IO;
using System.Text.Json;
using ArchoMonitor;

// Runs without the game: only code that touches no Verse type is called.
static class Tests
{
    static int failed;

    static void Check(bool ok, string what)
    {
        if (!ok)
        {
            failed++;
            Console.WriteLine("FAIL " + what);
        }
    }

    static int Main()
    {
        // Split: the message is what precedes the stack.
        Normalize.Split("Exception in Foo: System.Exception: boom\n  at Foo.Bar.Baz () [0x0] in <0>:0\n  at Verse.Root.Update ()", out var msg, out var stack);
        Check(msg == "Exception in Foo: System.Exception: boom", "split .NET message: " + msg);
        Check(stack.StartsWith("at Foo.Bar.Baz"), "split .NET stack: " + stack);
        Normalize.Split("Config error in Foo:\n  missing label", out msg, out stack);
        Check(msg == "Config error in Foo:\n  missing label" && stack == "", "split keeps indented detail: " + msg);
        Normalize.Split("boom\nVerse.Log:Error (string)\nFoo.Bar:Baz ()", out msg, out stack);
        Check(msg == "boom" && stack.StartsWith("Verse.Log:Error"), "split Unity stack: " + stack);

        // Fingerprint: numbers and addresses become placeholders.
        Check(Normalize.Fingerprint("Pawn 12 at 0x7FFA1 failed  x") == Normalize.Fingerprint("Pawn 345 at 0x10 failed x"), "fingerprint numbers");
        Check(Normalize.Fingerprint("A  B\tC") == "a b c", "fingerprint spaces: " + Normalize.Fingerprint("A  B\tC"));
        Check(Normalize.Hash8("x").Length == 8, "hash8");

        // Frame: .NET, Unity, Harmony replacement, constructor.
        Check(Mods.Frame("  at Foo.Bar.Baz (System.Int32 a) [0x0] in <0>:0", out var t, out var m) && t == "Foo.Bar" && m == "Baz", "frame .NET " + t + " " + m);
        Check(Mods.Frame("Foo.Bar:Baz (int)", out t, out m) && t == "Foo.Bar" && m == "Baz", "frame Unity " + t + " " + m);
        Check(Mods.Frame("  at (wrapper dynamic-method) Verse.Pawn.Verse.Pawn.Tick_Patch1(Verse.Pawn)", out t, out m) && t == "Verse.Pawn" && m == "Tick", "frame Harmony 2 " + t + " " + m);
        Check(Mods.Frame("   at .Verse.Pawn.Tick_Patch3(Pawn this)", out t, out m) && t == "Verse.Pawn" && m == "Tick", "frame .NET 10 " + t + " " + m);
        Check(Mods.Frame("  at Foo.Bar..ctor ()", out t, out m) && t == "Foo.Bar" && m == ".ctor", "frame ctor " + t + " " + m);
        Check(Mods.Frame("  at Foo.Bar`1[T].Baz[U] ()", out t, out m) && t == "Foo.Bar`1", "frame generic " + t + " " + m);

        // QuotedDef: the Def a texture error names.
        Check(Enrich.QuotedDef("Could not load Texture2D at 'Things/X' for def 'MyThing' in any active texture path.", out var qd) && qd == "MyThing", "quoted def: " + qd);
        Check(!Enrich.QuotedDef("for def '' x", out _) && !Enrich.QuotedDef("no def here", out _), "no quoted def");

        // GitHub #118: a parse error's value, looked up in the patches of the Def and its parents;
        // the game's loading code, on every such stack, blames none of the mods that patch it.
        Check(Enrich.BadValue("Parsed 0.5 as int.") == "0.5", "bad value: int");
        Check(Enrich.BadValue("Exception parsing <n>abc</n> to type System.Single: System.ArgumentException: Exception parsing System.Single from \"abc\"") == "abc", "bad value: type");
        Check(Enrich.BadValue("'Foo' is not a valid value for Verse.Tradeability. Valid values are: ") == "Foo", "bad value: enum");
        Check(Enrich.BadValue("Could not find a type named My.Type") == "My.Type", "bad value: type name");
        Check(Enrich.BadValue("Config error in X") == null, "bad value: none");
        Check(XmlTracker.HoldsText("<value><li Class=\"C\"><days>0.5</days></li></value>", "0.5"), "patch value holds 0.5");
        Check(!XmlTracker.HoldsText("<value><days>10.55</days></value>", "0.5") && !XmlTracker.HoldsText(null, "0.5"), "part of a value is no match");
        var defs = new System.Xml.XmlDocument();
        defs.LoadXml("<Defs><!-- c --><A Name=\"Base\" Abstract=\"True\" ParentName=\"Root\"/><A Name=\"Root\"/><A ParentName=\"Base\"><defName>D</defName></A></Defs>");
        var up = XmlTracker.Parents(defs.DocumentElement);
        Check(up.Count == 1 && up["Base"] == "Root", "parents of abstract nodes");
        Check(Mods.LoadsEverything("Verse.LoadedModManager") && Mods.LoadsEverything("Verse.LongEventHandler+<>c") && Mods.LoadsEverything("Verse.ParseHelper"), "loading code blames no patcher");
        Check(!Mods.LoadsEverything("Verse.Pawn") && !Mods.LoadsEverything("RimWorld.StorytellerDef") && !Mods.LoadsEverything(null), "other code still does");

        Check(Texts.CountLabel("plain", 1) == "plain", "count: unchanged label");
        foreach (int n in new[] { 1, 21, 101 }) Check(Texts.CountLabel("one|few|many", n) == "one", "count: one " + n);
        foreach (int n in new[] { 2, 4, 23 }) Check(Texts.CountLabel("one|few|many", n) == "few", "count: few " + n);
        foreach (int n in new[] { 0, 5, 11, 14, 111, 113 }) Check(Texts.CountLabel("one|few|many", n) == "many", "count: many " + n);

        // Texts (GitHub #83): Monitor's words come from its own Strings folder, the game's
        // language folder name matched with or without " (…)", English for missing keys.
        Check(Texts.Pick("ChineseSimplified (Jianti)", new[] { "English", "ChineseSimplified" }) == "ChineseSimplified", "pick: bare name");
        Check(Texts.Pick("Japanese", new[] { "English", "Japanese" }) == "Japanese", "pick: same name");
        Check(Texts.Pick("Polish (Polski)", new[] { "English", "Japanese" }) == null, "pick: none");
        string sdir = Path.Combine(Path.GetTempPath(), "archo-monitor-texts-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(sdir);
        File.WriteAllText(Path.Combine(sdir, "a.xml"), "<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<LanguageData>\n  <K_A>\u7532 {0}/{1}</K_A>\n</LanguageData>\n");
        var zh = Texts.Read(sdir);
        var en = new System.Collections.Generic.Dictionary<string, string> { { "K_A", "A {0}" }, { "K_B", "B" } };
        Check(Texts.Lookup(zh, en, "K_A", new[] { "1", "2" }) == "\u7532 1/2", "lookup: own language with args");
        Check(Texts.Lookup(zh, en, "K_B", null) == "B", "lookup: English fallback");
        Check(Texts.Lookup(zh, en, "K_C", null) == "K_C", "lookup: the key");
        Directory.Delete(sdir, true);

        // Writer: rotation, first line with details, a count line, the exit line.
        string dir = Path.Combine(Path.GetTempPath(), "archo-monitor-test-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(dir);
        File.WriteAllText(Path.Combine(dir, "ArchoMonitor.log"), "old\n");
        Check(Writer.Open(dir), "open");
        Check(File.ReadAllText(Path.Combine(dir, "ArchoMonitor-prev.log")) == "old\n", "rotated");
        var c = new Context { Message = "Config error in Foo: \"quoted\" \\ path", Details = "  at Foo.Bar.Baz ()", Inferred = "DefConfigError", Def = "Foo" };
        c.AddFile(@"D:\Mods\A\Defs\X.xml", "a.mod", "xml");
        c.AddMod("b.mod", "patch");
        c.AddMod("a.mod", "stack"); // weaker role: stays xml
        c.AddRef("patch:Foo:PatchOperationAdd@b.mod");
        Writer.Ready = true;
        string text = c.Message + "\n" + c.Details;
        Writer.Add(Level.Error, text, c);
        Check(Writer.Seen(Level.Error, text), "seen after add");
        Check(Writer.Seen(Level.Error, text), "seen twice");
        var c2 = new Context { Message = "Config error in Foo: \"quoted\" \\ path", Inferred = "DefConfigError" };
        Writer.Add(Level.Error, "other text, same fingerprint", c2);
        Check(Writer.WritePhase("save", "Colony1.rws"), "save phase");
        Check(!Writer.WritePhase("save", "Colony1.rws"), "same phase is not repeated");
        Check(Writer.Seen(Level.Error, text), "same entry in save phase");
        Check(Writer.WritePhase("play"), "play phase flushes save counts");
        Check(Writer.Seen(Level.Error, text), "same entry while playing");
        Writer.WriteSettings(new System.Collections.Generic.List<SettingsFile> {
            new SettingsFile { PackageId = "a.mod", Folder = "!ArchoPack_x_1", Class = "AMod", File = "Mod__ArchoPack_x_1_AMod.xml", Title = "A \"quoted\"", Stored = true },
            new SettingsFile { PackageId = "b.mod", Folder = "2", Class = "BMod", File = "Mod_2_BMod.xml", Title = "", Stored = true },
        });
        // A window frame: rects in window coordinates, a tooltip on the control it covers, a
        // field found by value, a section box, and a field that takes its label's rect.
        SettingsFields.Use(new System.Collections.Generic.List<SettingsFields.Cand> {
            new SettingsFields.Cand { Name = "scale", Type = "float", Key = "raidScale", Def = "1", Value = "0.75" },
            new SettingsFields.Cand { Name = "other", Type = "float", Value = "3" },
            new SettingsFields.Cand { Name = "twin", Type = "int", Value = "3" },
        });
        var frame = SettingsWindow.RecordedFrame(() =>
        {
            SettingsWindow.Put(0, 0, 400, 35, "m"); SettingsWindow.Add("label", "A", ""); SettingsWindow.Leave();
            SettingsWindow.PutBox("section", 0, 40, 420, 200);
            SettingsWindow.Put(10, 50, 400, 30, "m", "c"); SettingsWindow.Add("label", "General", ""); SettingsWindow.Leave();
            SettingsWindow.Put(10, 84, 400, 24); SettingsWindow.Add("checkbox", "Raids", "False"); SettingsWindow.Leave();
            SettingsWindow.PutTip(10, 84, 400, 24, "<b>More</b> raids");
            SettingsWindow.Put(10, 110, 400, 22); SettingsWindow.Add("slider", "Scale", "0.75", "0", "2"); SettingsWindow.Leave();
            SettingsWindow.Put(10, 136, 200, 24); SettingsWindow.Add("label", "Count", ""); SettingsWindow.Leave();
            SettingsWindow.Put(210, 136, 200, 24); SettingsWindow.Add("text", "", "3"); SettingsWindow.Leave();
        }, "A");
        SettingsFields.Use(null);
        frame.W = 864; frame.H = 664;
        Check(frame.Controls.Count == 4 && frame.Controls[0].Label == "General", "the dialog's own title is dropped: " + frame.Controls.Count);
        Check(frame.Controls[1].Tip == "More raids" && frame.Controls[2].Tip == null, "a tooltip goes to the control it covers");
        Check(frame.Controls[2].Field == "scale" && frame.Controls[2].Key == "raidScale" && frame.Controls[2].ByValue, "the only field with a slider's value is its field");
        Check(frame.Controls[3].Field == null, "two fields with the value: no field");
        Check(frame.Controls[3].HasLabelRect && frame.Controls[3].LX == 10 && frame.Controls[3].X == 210, "a field keeps its label's rect");
        Check(SettingsFields.Same("0.75", "0.75001") && !SettingsFields.Same("0.75", "0.76") && SettingsFields.Same("abc", "abc") && !SettingsFields.Same("abc", "abd"), "same values");
        Writer.WriteSettingsWindow(new SettingsFile { PackageId = "a.mod", Folder = "A", Class = "AMod", File = "Mod_A_AMod.xml", Title = "A", Hash = "sha256:ab", Code = "0f8fad5b-d9cb-469f-a165-70867728950e" }, frame);
        // Recording a window: a text field drawn with null text (Alpha Animals' search box,
        // 1.0.9 VM round) records "" and does not throw into the Mod's window.
        var drawn = SettingsWindow.Recorded(() =>
        {
            SettingsWindow.Add("label", "Search:", ""); SettingsWindow.Leave();
            SettingsWindow.Add("text", "", null); SettingsWindow.Leave();
            SettingsWindow.Add("checkbox", null, "True", null, null); SettingsWindow.Leave();
        });
        Check(drawn != null && drawn.Count == 2, "null text recorded: " + (drawn == null ? "dropped" : drawn.Count.ToString()));
        Check(drawn != null && drawn[0].Kind == "text" && drawn[0].Label == "Search:" && drawn[0].Value == "", "null text takes its label");
        Check(drawn != null && drawn[1].Label == "" && drawn[1].Value == "True" && drawn[1].Min == "", "null label and range");
        Writer.WriteHugsLib(new System.Collections.Generic.List<HugsLibPack> {
            new HugsLibPack { Id = "APack", PackageId = "a.mod", Folder = "A", Title = "A mod", Handles = new System.Collections.Generic.List<HugsLibHandle> {
                new HugsLibHandle { Name = "raids", Title = "Raids", Description = "More raids", Value = "True", Default = "False", Type = "Boolean" },
                new HugsLibHandle { Name = "seen", Value = "3", Default = "0", Type = "Int32", Hidden = true },
                new HugsLibHandle { Name = "news", Title = "Show news", Value = "False", Default = "False", Type = "Boolean", Unsaved = true },
                new HugsLibHandle { Name = "mode", Title = "Mode", Value = "Hard", Default = "Normal", Type = "Mode", Choices = new[] { "Easy", "Normal", "Hard" } },
            } },
        });
        // RecordWindows' progress (19 §2): the window about to open, then why it was left out.
        Writer.WriteRecordStep("window", 3, 12, new SettingsFile { PackageId = "a.mod", Class = "AMod", Title = "A" }, null);
        Writer.WriteRecordStep("skip", 3, 12, new SettingsFile { PackageId = "a.mod", Class = "AMod", Title = "A" }, "boom");
        // Error window (19 §9): the view, what came after the game stopped logging, grouping.
        var views = new System.Collections.Generic.List<EntryView>();
        Writer.View(views, out bool stopped0, out _, out _, out _);
        Check(!stopped0 && views.Count == 1 && views[0].After == 0, "view before the limit: " + views.Count);
        long before = views[0].Total;
        Writer.Add(Level.Warning, Writer.LimitText, new Context { Message = Writer.LimitText });
        Writer.Seen(Level.Error, text);
        Writer.Seen(Level.Error, text);
        var c3 = new Context { Message = "Exception ticking Pawn", Inferred = "TickException" };
        c3.AddMod("brrainz.harmony", "xml"); // infrastructure: filed elsewhere when another Mod is named
        c3.AddMod("c.mod", "stack");
        Writer.Add(Level.Error, "Exception ticking Pawn", c3);
        Writer.Add(Level.Warning, "a warning", new Context { Message = "a warning" });
        Writer.View(views, out bool stopped1, out _, out _, out _);
        Check(stopped1 && views.Count == 3, "view after the limit leaves out the limit line: " + views.Count);
        EntryView va = default, vc = default;
        foreach (var v in views)
        {
            if (v.Message == c.Message) va = v;
            if (v.Message == c3.Message) vc = v;
        }
        Check(va.Total == before + 2 && va.After == 2, "after the limit: " + va.Total + " " + va.After);
        Check(vc.Total == 1 && vc.After == 1, "new after the limit: " + vc.After);
        var groups = ErrorSummary.Build(views, false, id => id.ToUpperInvariant());
        Check(groups.Count == 2 && groups[0].Id == "a.mod" && groups[0].Name == "A.MOD" && groups[1].Id == "c.mod", "groups by Mod: " + groups.Count);
        Check(groups[0].Kinds.Count == 1 && groups[0].Kinds[0].Key == "DefConfigError" && groups[0].Kinds[0].Value == va.Total, "kinds by occurrences");
        Check(groups[0].After == 2 && groups[1].Kinds[0].Key == "TickException", "group after and kind");
        var others = ErrorSummary.Others(vc.Ctx, "c.mod");
        Check(others.Count == 1 && others[0].Key == "brrainz.harmony" && others[0].Value == "xml", "other Mods on the entry");
        var withWarnings = ErrorSummary.Build(views, true, null);
        Check(withWarnings.Count == 3 && withWarnings[2].Id == "" && withWarnings[2].Kinds[0].Key == "Warning", "warnings without a Mod last");
        string copy = ErrorSummary.CopyText(va, null);
        Check(copy.Contains("mod: a.mod — xml") && copy.Contains(@"file: D:\Mods\A\Defs\X.xml") && copy.Contains("def: Foo") && copy.Contains("Foo.Bar.Baz") && copy.Contains("2 after the game stopped logging"), "copy text: " + copy);
        // Memory record (19 §2): this process's own counters, then one line before exit.
        var sample = MemoryRecord.Read();
        Check(sample.WorkingSet > 0 && sample.Private > 0 && sample.PeakWorkingSet >= sample.WorkingSet && sample.PrivateWorkingSet > 0 && sample.PrivateWorkingSet <= sample.WorkingSet, "memory sample: " + sample.PrivateWorkingSet + " " + sample.WorkingSet + " " + sample.Private);
        Writer.WriteMemory("menu", 60, new MemoryRecord.Sample { PrivateWorkingSet = 2, WorkingSet = 3, Private = 4, PeakWorkingSet = 5, PeakPrivate = 6 }, 7);
        Writer.Close();
        var lines = File.ReadAllLines(Path.Combine(dir, "ArchoMonitor.log"));
        Check(lines.Length == 17, "17 lines, got " + lines.Length);
        var mem = JsonDocument.Parse(lines[15]).RootElement;
        var mc = mem.GetProperty("context").GetProperty("memory");
        Check(mem.GetProperty("kind").GetString() == "memory" && mc.GetProperty("phase").GetString() == "menu" && mc.GetProperty("after").GetInt32() == 60 && mc.GetProperty("mods").GetInt32() == 7, "memory line: " + lines[13]);
        Check(mc.GetProperty("privateWorkingSet").GetInt64() == 2 && mc.GetProperty("workingSet").GetInt64() == 3 && mc.GetProperty("private").GetInt64() == 4 && mc.GetProperty("peakPrivate").GetInt64() == 6 && !mc.TryGetProperty("vram", out _), "memory values: " + lines[13]);
        var first = JsonDocument.Parse(lines[0]).RootElement;
        Check(first.GetProperty("message").GetString() == c.Message, "message round trip");
        Check(first.GetProperty("count").GetInt32() == 1 && first.GetProperty("total").GetInt32() == 1, "first count");
        Check(first.GetProperty("details").GetString().Contains("Foo.Bar.Baz"), "details");
        Check(first.GetProperty("source").GetString() == "archo-monitor" && first.GetProperty("schema").GetInt32() == 1, "source schema");
        var ctx = first.GetProperty("context");
        Check(ctx.GetProperty("relatedFiles")[0].GetString() == @"D:\Mods\A\Defs\X.xml", "file");
        Check(ctx.GetProperty("roles").GetProperty("a.mod").GetString() == "xml", "role kept strongest");
        Check(ctx.GetProperty("roles").GetProperty("b.mod").GetString() == "patch", "role patch");
        Check(ctx.GetProperty("def").GetString() == "Foo", "def");
        var second = JsonDocument.Parse(lines[1]).RootElement;
        Check(second.GetProperty("count").GetInt32() == 3 && second.GetProperty("total").GetInt32() == 4, "count line: " + lines[1]);
        Check(second.GetProperty("id").GetString() == first.GetProperty("id").GetString(), "same id");
        Check(second.GetProperty("details").GetString() == "", "no details on count lines");
        var save = JsonDocument.Parse(lines[2]).RootElement;
        Check(save.GetProperty("kind").GetString() == "phase" && save.GetProperty("context").GetProperty("phase").GetString() == "save", "save boundary follows loading count");
        Check(save.GetProperty("context").GetProperty("save").GetString() == "Colony1.rws", "save file");
        var saveCount = JsonDocument.Parse(lines[3]).RootElement;
        Check(saveCount.GetProperty("count").GetInt32() == 1 && saveCount.GetProperty("total").GetInt32() == 5, "save count before play boundary");
        Check(JsonDocument.Parse(lines[4]).RootElement.GetProperty("context").GetProperty("phase").GetString() == "play", "play boundary");
        var playCount = JsonDocument.Parse(lines[5]).RootElement;
        Check(playCount.GetProperty("count").GetInt32() == 1 && playCount.GetProperty("total").GetInt32() == 6, "play count");
        var settings = JsonDocument.Parse(lines[6]).RootElement;
        Check(settings.GetProperty("kind").GetString() == "settings" && settings.GetProperty("source").GetString() == "archo-monitor", "settings line: " + lines[6]);
        var files = settings.GetProperty("context").GetProperty("settings");
        Check(files.GetArrayLength() == 2, "two settings files");
        Check(files[0].GetProperty("folder").GetString() == "!ArchoPack_x_1" && files[0].GetProperty("file").GetString() == "Mod__ArchoPack_x_1_AMod.xml", "settings file");
        Check(files[0].GetProperty("title").GetString() == "A \"quoted\"" && files[0].GetProperty("stored").GetBoolean(), "settings title");
        Check(files[1].GetProperty("class").GetString() == "BMod" && files[1].GetProperty("title").GetString() == "", "settings without a window");
        var window = JsonDocument.Parse(lines[7]).RootElement;
        Check(window.GetProperty("kind").GetString() == "settings-window", "window line: " + lines[7]);
        var win = window.GetProperty("context").GetProperty("window");
        var controls = win.GetProperty("controls");
        Check(win.GetProperty("class").GetString() == "AMod" && win.GetProperty("full").GetBoolean() && controls.GetArrayLength() == 4, "window record");
        Check(win.GetProperty("size")[0].GetInt32() == 864 && win.GetProperty("boxes")[0].GetProperty("kind").GetString() == "section" && win.GetProperty("boxes")[0].GetProperty("r")[3].GetInt32() == 200, "window size and boxes");
        Check(controls[0].GetProperty("font").GetString() == "m" && controls[0].GetProperty("r")[1].GetInt32() == 50 && controls[0].GetProperty("align").GetString() == "c" && !controls[1].TryGetProperty("align", out _), "a heading's font, rect and alignment");
        Check(controls[1].GetProperty("tip").GetString() == "More raids" && !controls[1].TryGetProperty("field", out _), "a control's tooltip");
        Check(controls[2].GetProperty("field").GetString() == "scale" && controls[2].GetProperty("key").GetString() == "raidScale" && controls[2].GetProperty("default").GetString() == "1" && controls[2].GetProperty("byValue").GetBoolean(), "a control's settings field");
        Check(controls[3].GetProperty("lr")[2].GetInt32() == 200 && controls[3].GetProperty("label").GetString() == "Count", "a field's label rect");
        Check(win.GetProperty("fileHash").GetString() == "sha256:ab", "window file hash");
        Check(win.GetProperty("code").GetString() == "0f8fad5b-d9cb-469f-a165-70867728950e", "the stamp of the Mod's code");
        var steps = new System.Collections.Generic.List<JsonElement>();
        foreach (var l in lines)
        {
            var e = JsonDocument.Parse(l).RootElement;
            if (e.TryGetProperty("kind", out var k) && k.GetString() == "record-step") steps.Add(e.GetProperty("context").GetProperty("recordStep"));
        }
        Check(steps.Count == 2 && steps[0].GetProperty("step").GetString() == "window" && steps[0].GetProperty("n").GetInt32() == 3 && steps[0].GetProperty("of").GetInt32() == 12, "record steps: " + steps.Count);
        Check(steps.Count == 2 && steps[0].GetProperty("packageId").GetString() == "a.mod" && steps[0].GetProperty("class").GetString() == "AMod" && !steps[0].TryGetProperty("text", out _) && steps[1].GetProperty("text").GetString() == "boom", "a record step names its window");
        Check(!controls[0].TryGetProperty("value", out _) && controls[0].GetProperty("label").GetString() == "General", "a label has no value");
        Check(controls[2].GetProperty("kind").GetString() == "slider" && controls[2].GetProperty("value").GetString() == "0.75" && controls[2].GetProperty("max").GetString() == "2", "slider range");
        // FileHash: the settings file as the window opened
        var cfg = Path.Combine(dir, "Mod_A_AMod.xml");
        File.WriteAllText(cfg, "abc");
        Check(SettingsWindow.FileHash(cfg) == "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", "file hash: " + SettingsWindow.FileHash(cfg));
        Check(SettingsWindow.FileHash(Path.Combine(dir, "missing.xml")) == "none" && SettingsWindow.FileHash("") == null, "no file, unknown path");
        var hugs = JsonDocument.Parse(lines[8]).RootElement;
        Check(hugs.GetProperty("kind").GetString() == "hugslib", "hugslib line: " + lines[8]);
        var pack = hugs.GetProperty("context").GetProperty("hugslib")[0];
        var handles = pack.GetProperty("settings");
        Check(pack.GetProperty("id").GetString() == "APack" && pack.GetProperty("packageId").GetString() == "a.mod" && pack.GetProperty("full").GetBoolean() && handles.GetArrayLength() == 4, "hugslib pack");
        Check(handles[0].GetProperty("title").GetString() == "Raids" && handles[0].GetProperty("default").GetString() == "False" && !handles[0].TryGetProperty("hidden", out _), "hugslib setting");
        Check(!handles[1].TryGetProperty("title", out _) && handles[1].GetProperty("hidden").GetBoolean() && handles[1].GetProperty("type").GetString() == "Int32", "hidden hugslib setting");
        Check(handles[2].GetProperty("unsaved").GetBoolean() && !handles[0].TryGetProperty("unsaved", out _), "unsaved hugslib setting");
        Check(!handles[0].TryGetProperty("choices", out _) && handles[3].GetProperty("choices").GetArrayLength() == 3 && handles[3].GetProperty("choices")[2].GetString() == "Hard", "enum choices");
        var exit = JsonDocument.Parse(lines[lines.Length - 1]).RootElement;
        Check(exit.GetProperty("kind").GetString() == "exit", "exit line");
        Directory.Delete(dir, true);

        failed += Rule19Tests.Run();
        failed += PerfTests.Run();
        failed += SettingsWindowTests.Run();
        failed += StartupWarningTests.Run();

        Console.WriteLine(failed == 0 ? "ok" : failed + " failed");
        return failed == 0 ? 0 : 1;
    }
}
