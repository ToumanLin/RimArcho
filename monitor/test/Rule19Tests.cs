using System;
using ArchoMonitor;

// Guards for 19 §2 and §4 that need no game. Each check's text cites the rule.
static class Rule19Tests
{
    internal static int Run()
    {
        int failed = 0;
        void Check(bool ok, string what)
        {
            if (!ok)
            {
                failed++;
                Console.WriteLine("FAIL rule19 " + what);
            }
        }
        string Infer(string m, bool patches = false, bool defLoad = false) =>
            Capture.Infer(new Context { Message = m, DuringPatches = patches, DuringDefLoad = defLoad });

        // 19 §2 inferredType: the first matching rule wins, in this order.
        Check(Infer("Config error in Foo: Could not resolve cross-reference") == "DefConfigError", "Config error wins over a cross-reference");
        Check(Infer("Exception in ConfigErrors() of Foo: x") == "DefConfigError", "ConfigErrors() is a Def config error");
        Check(Infer("Could not resolve cross-reference to Verse.ThingDef named X", true) == "CrossRefError", "cross-reference wins over patching");
        Check(Infer("Could not resolve reference to object with loadID Thing_1") == "CrossRefError", "a loadID is a cross-reference");
        Check(Infer("anything", true, true) == "PatchError", "during XML patching");
        Check(Infer("Patch operation Verse.PatchOperationAdd(x) failed") == "PatchError", "a Patch operation message");
        Check(Infer("System.MissingMethodException: x", false, true) == "XMLSyntaxError", "during a Def load wins over an assembly error");
        foreach (var ex in new[] { "MissingMethodException", "TypeLoadException", "ReflectionTypeLoadException", "MissingFieldException" })
        {
            Check(Infer("System." + ex + ": x") == "AssemblyConflict", ex + " is an assembly conflict");
        }
        Check(Infer("Exception ticking Pawn: System.NullReferenceException") == "TickException", "a tick exception wins over a null reference");
        Check(Infer("Exception drawing Thing: System.NullReferenceException") == "DrawException", "a draw exception wins over a null reference");
        Check(Infer("System.NullReferenceException: Object reference not set") == "NullReference", "a null reference");
        Check(Infer("System.OutOfMemoryException") == "OutOfMemory", "out of memory");
        foreach (var t in new[] { "Failed to find any texture", "Could not load Texture2D", "Could not load UnityEngine.Texture2D" })
        {
            Check(Infer(t + " at X") == "MissingTexture", t + " is a missing texture");
        }
        Check(Infer("something else") == "", "no rule: empty");

        // 19 §4: messages are cut at 4 KiB and details at 16 KiB, with … added.
        Check(Writer.MaxMessage == 4 << 10 && Writer.MaxDetails == 16 << 10, "the cut lengths");
        string cut = Normalize.Cut(new string('x', 10), 4);
        Check(cut == "xxxx…", "a cut text ends with …: " + cut);
        Check(Normalize.Cut("abc", 4) == "abc" && Normalize.Cut(null, 4) == "", "a short or null text is kept");
        Normalize.Split(new string('m', 5000), out var msg, out _);
        Check(msg.Length == (4 << 10) + 1 && msg.EndsWith("…"), "a long message is cut at 4 KiB: " + msg.Length);

        // 19 §4 deduplication: hex addresses become <hex>, numbers <num>, whitespace one space.
        Check(Normalize.Fingerprint("At 0xDEAD  Pawn 42\tTick") == "at <hex> pawn <num> tick", "fingerprint: " + Normalize.Fingerprint("At 0xDEAD  Pawn 42\tTick"));
        failed += Rule19WriterTests.Run();
        failed += Rule19W3Tests.Run();
        return failed;
    }
}
