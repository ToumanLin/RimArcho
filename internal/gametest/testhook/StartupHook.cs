// ArchoTestRun: the .NET startup hook of RimArcho's RimWorld 1.7 test runs (docs/specs 20 §2).
//
// Offline: before the game's Main runs, the hook checks that this is 1.7's Waylith entry point and
// that Verse.Steam.SteamManager and Verse.GenFilePaths have the members it relies on, points the
// game's Mods folder at the run's own folder of links, and patches SteamManager.InitIfNeeded with
// Harmony so that Steam is never initialized. Any mismatch fails closed: the hook writes
// hook-error.txt into the run folder and exits with code 170 before the game starts, so the
// game never falls back to Steam.
//
// Requests: RimArcho writes request.txt into the run folder. Every 20 frames, and at least
// every half second however slowly frames come (a loaded save on a software renderer draws
// about one frame a second, so 20 frames outlasted RimArcho's wait), the hook looks for
// it on the game's main thread and answers in response.json: whether Steam is initialized, the
// program state, an optional screenshot, and, when asked, the cost-list and recipe self-checks,
// run silently (nothing is logged).
//
// The offline approach (a redirected Mods folder, a Harmony prefix that skips InitIfNeeded, fail
// closed) and the self-checks are adapted from RimWorld-AutoTest-Harness by xyzf2023, MIT
// License (its notice: LICENSE-RimWorld-AutoTest-Harness.txt), https://github.com/xyzf2023/RimWorld-AutoTest-Harness
// (tools/OfflineStartupHook/StartupHook.cs, src/Harness.Core/Cases/ModSmokeAuditCase.cs).
using System;
using System.Collections;
using System.IO;
using System.Reflection;
using System.Runtime.Loader;
using System.Text;
using System.Threading;

internal static class StartupHook
{
    private const string DirVariable = "ARCHO_TESTRUN_DIR";
    private const string ModsVariable = "ARCHO_TESTRUN_MODS";
    private const string HarmonyVariable = "ARCHO_TESTRUN_HARMONY";
    private const int FailExitCode = 170;
    private const int MaxIssues = 200;

    private static string runDir, modsDir, harmonyPath;
    private static PropertyInfo steamInitialized, modsFolderPath, programState;
    private static Assembly verse;
    private static int frames, skipped;
    private static long lastLook; // Environment.TickCount64 of the last look for request.txt

    public static void Initialize()
    {
        // The variables stay set for the game's children: a replacement the game starts for
        // itself must meet the hook too (below).
        string dir = Environment.GetEnvironmentVariable(DirVariable), mods = Environment.GetEnvironmentVariable(ModsVariable),
            harmony = Environment.GetEnvironmentVariable(HarmonyVariable);
        // The game's program is RimWorld.exe on Windows and RimWorld on Linux (Steam's native 1.7).
        string program = Path.GetFileName(Environment.ProcessPath);
        if (dir == null || !string.Equals(program, OperatingSystem.IsWindows() ? "RimWorld.exe" : "RimWorld", StringComparison.OrdinalIgnoreCase))
            return; // not a RimArcho test run, or a helper process the game started
        runDir = dir;
        try
        {
            // 1.7 restarts itself for some settings (Waylith's RestartManager adds
            // -WaitForExitingPid). A test run does not follow it: the replacement stops here.
            foreach (string arg in Environment.GetCommandLineArgs())
            {
                if (arg.StartsWith("-WaitForExitingPid", StringComparison.OrdinalIgnoreCase))
                    throw new InvalidOperationException("the game restarted itself (" + arg + "); a test run does not follow a restart");
            }
            modsDir = FullPath(mods, ModsVariable);
            harmonyPath = FullPath(harmony, HarmonyVariable);
            if (!Directory.Exists(modsDir))
                throw new InvalidOperationException("the run's Mods folder does not exist: " + modsDir);
            if (!harmonyPath.StartsWith(modsDir + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase) || !File.Exists(harmonyPath))
                throw new InvalidOperationException("Harmony must come from the run's Mods folder: " + harmonyPath);

            Assembly entry = Assembly.GetEntryAssembly();
            if (entry == null || entry.GetName().Name != "RimWorld" || entry.EntryPoint?.DeclaringType?.FullName != "RimWorldWaylith.Program")
                throw new InvalidOperationException("this game build has no RimWorldWaylith.Program entry point in RimWorld.dll (only RimWorld 1.7 is supported)");
            verse = AssemblyLoadContext.Default.LoadFromAssemblyName(new AssemblyName("Assembly-CSharp"));
            if (!SamePath(verse.Location, Path.Combine(AppContext.BaseDirectory, "Assembly-CSharp.dll")))
                throw new InvalidOperationException("Assembly-CSharp.dll is not the game folder's: " + verse.Location);

            const BindingFlags publicStatic = BindingFlags.Public | BindingFlags.Static;
            Type steam = Need(verse.GetType("Verse.Steam.SteamManager"), "type Verse.Steam.SteamManager");
            MethodInfo init = steam.GetMethod("InitIfNeeded", publicStatic, Type.EmptyTypes);
            steamInitialized = steam.GetProperty("Initialized", publicStatic);
            if (init?.ReturnType != typeof(void) || steamInitialized?.PropertyType != typeof(bool))
                throw new MissingMemberException("Verse.Steam.SteamManager", "InitIfNeeded() or Initialized");
            if (SteamUp())
                throw new InvalidOperationException("Steam was initialized before the hook ran");

            Type paths = Need(verse.GetType("Verse.GenFilePaths"), "type Verse.GenFilePaths");
            FieldInfo modsField = paths.GetField("modsFolderPath", BindingFlags.NonPublic | BindingFlags.Static);
            modsFolderPath = paths.GetProperty("ModsFolderPath", publicStatic);
            if (modsField?.FieldType != typeof(string) || modsFolderPath?.PropertyType != typeof(string))
                throw new MissingMemberException("Verse.GenFilePaths", "modsFolderPath or ModsFolderPath");

            Type root = Need(verse.GetType("Verse.Root"), "type Verse.Root");
            MethodInfo update = root.GetMethod("Update", BindingFlags.Public | BindingFlags.Instance, Type.EmptyTypes);
            if (update == null || update.DeclaringType != root)
                throw new MissingMemberException("Verse.Root", "Update()");
            programState = Need(verse.GetType("Verse.Current"), "type Verse.Current").GetProperty("ProgramState", publicStatic);

            // The game reads this cache instead of looking for <game>/Mods.
            modsField.SetValue(null, modsDir);
            Patch(init, nameof(SkipSteam), update);
            Publish("hook-ready.json", "{\"status\":\"patched\",\"pid\":" + Environment.ProcessId +
                ",\"mods_folder\":" + Json(modsDir) + ",\"harmony\":" + Json(harmonyPath) + "}");
        }
        catch (Exception e)
        {
            Fail(e);
        }
    }

    // Patch loads Harmony from the run's Mods folder with Assembly.LoadFrom, as the game's Mod
    // loader will, so the Harmony Mod and this hook share one Harmony.
    private static void Patch(MethodInfo init, string prefixName, MethodInfo update)
    {
        Assembly lib = Assembly.LoadFrom(harmonyPath);
        if (lib.GetName().Name != "0Harmony" || !SamePath(lib.Location, harmonyPath))
            throw new InvalidOperationException("Harmony did not load from " + harmonyPath + " but from " + lib.Location);
        Type harmonyType = Need(lib.GetType("HarmonyLib.Harmony"), "type HarmonyLib.Harmony");
        Type methodType = Need(lib.GetType("HarmonyLib.HarmonyMethod"), "type HarmonyLib.HarmonyMethod");
        MethodInfo patch = harmonyType.GetMethod("Patch", new[] { typeof(MethodBase), methodType, methodType, methodType, methodType })
            ?? throw new MissingMethodException("HarmonyLib.Harmony", "Patch");
        object harmony = Activator.CreateInstance(harmonyType, "rimarcho.testrun");
        object prefix = Activator.CreateInstance(methodType, typeof(StartupHook).GetMethod(prefixName, BindingFlags.NonPublic | BindingFlags.Static));
        object postfix = Activator.CreateInstance(methodType, typeof(StartupHook).GetMethod(nameof(AfterUpdate), BindingFlags.NonPublic | BindingFlags.Static));
        if (patch.Invoke(harmony, new[] { init, prefix, null, null, null }) is not MethodInfo)
            throw new InvalidOperationException("Harmony did not patch SteamManager.InitIfNeeded");
        if (patch.Invoke(harmony, new[] { update, null, postfix, null, null }) is not MethodInfo)
            throw new InvalidOperationException("Harmony did not patch Root.Update");
    }

    // SkipSteam replaces InitIfNeeded: Steam stays uninitialized. The first call records it.
    private static bool SkipSteam()
    {
        if (Interlocked.Increment(ref skipped) == 1)
        {
            try
            {
                if (SteamUp())
                    throw new InvalidOperationException("Steam is initialized");
                string actual = modsFolderPath.GetValue(null) as string;
                if (!SamePath(actual, modsDir))
                    throw new InvalidOperationException("the game uses another Mods folder: " + actual);
                Publish("steam-skipped.json", "{\"target\":\"Verse.Steam.SteamManager.InitIfNeeded\",\"steam_initialized\":false,\"mods_folder\":" + Json(actual) + "}");
            }
            catch (Exception e)
            {
                Fail(e);
            }
        }
        return false;
    }

    // AfterUpdate answers RimArcho's request on the main thread; it never throws into the game.
    private static void AfterUpdate()
    {
        long now = Environment.TickCount64;
        if (++frames % 20 != 0 && now - lastLook < 500)
            return;
        lastLook = now;
        string request = Path.Combine(runDir, "request.txt");
        try
        {
            if (!File.Exists(request))
                return;
            string shot = null;
            bool check = false;
            foreach (string line in File.ReadAllLines(request))
            {
                if (line.StartsWith("shot=", StringComparison.Ordinal))
                    shot = line.Substring(5);
                else if (line == "check=1")
                    check = true;
            }
            File.Delete(request);
            var b = new StringBuilder("{\"steam_initialized\":");
            b.Append(SteamUp() ? "true" : "false");
            b.Append(",\"program_state\":").Append(Json(programState?.GetValue(null)?.ToString() ?? ""));
            if (shot != null)
            {
                b.Append(",\"shot\":").Append(Json(shot));
                string error = Screenshot(shot);
                if (error != null)
                    b.Append(",\"shot_error\":").Append(Json(error));
            }
            if (check)
                b.Append(",\"check\":").Append(SelfCheck());
            b.Append('}');
            Publish("response.json", b.ToString());
        }
        catch (Exception e)
        {
            try { Publish("response.json", "{\"error\":" + Json(e.GetType().Name + ": " + e.Message) + "}"); }
            catch (Exception) { /* the request stays unanswered; RimArcho times out */ }
        }
    }

    // Screenshot asks the game's own ScreenCapture to save the frame; it writes the file at the frame's end.
    private static string Screenshot(string path)
    {
        foreach (Assembly a in AppDomain.CurrentDomain.GetAssemblies())
        {
            MethodInfo capture = a.GetType("UnityEngine.ScreenCapture")?.GetMethod("CaptureScreenshot", BindingFlags.Public | BindingFlags.Static, new[] { typeof(string) });
            if (capture != null)
            {
                capture.Invoke(null, new object[] { path });
                return null;
            }
        }
        return "UnityEngine.ScreenCapture.CaptureScreenshot(string) not found";
    }

    // SelfCheck runs the cost-list and recipe checks over every loaded def without logging: a
    // cost, butcher, smelt or product entry with no thing or a count below 1, and an ingredient
    // with no filter. It returns {"issues":[…],"total":n,"truncated":b} or {"error":…}.
    private static string SelfCheck()
    {
        var issues = new StringBuilder();
        int total = 0;
        try
        {
            Type thingDef = Need(verse.GetType("Verse.ThingDef"), "type Verse.ThingDef");
            Type recipeDef = Need(verse.GetType("Verse.RecipeDef"), "type Verse.RecipeDef");
            Type db = Need(verse.GetType("Verse.DefDatabase`1"), "type Verse.DefDatabase`1");
            Func<Type, IList> all = t => (IList)db.MakeGenericType(t).GetProperty("AllDefsListForReading", BindingFlags.Public | BindingFlags.Static).GetValue(null);
            Func<Type, string, FieldInfo> field = (t, n) => t.GetField(n, BindingFlags.Public | BindingFlags.Instance) ?? throw new MissingFieldException(t.FullName, n);
            Type def = thingDef.BaseType;
            while (def != null && def.FullName != "Verse.Def")
                def = def.BaseType;
            Need(def, "type Verse.Def");
            FieldInfo defName = field(def, "defName"), pack = field(def, "modContentPack");
            PropertyInfo packageId = pack.FieldType.GetProperty("PackageId"), official = pack.FieldType.GetProperty("IsOfficialMod");
            Type countClass = Need(verse.GetType("Verse.ThingDefCountClass"), "type Verse.ThingDefCountClass");
            FieldInfo countThing = field(countClass, "thingDef"), count = field(countClass, "count");
            FieldInfo filter = field(Need(verse.GetType("Verse.IngredientCount"), "type Verse.IngredientCount"), "filter");

            void Record(object owner, string type, string where, string issue)
            {
                total++;
                if (total > MaxIssues)
                    return;
                object p = pack.GetValue(owner);
                if (issues.Length > 0)
                    issues.Append(',');
                issues.Append("{\"package_id\":").Append(Json(p == null ? "" : packageId?.GetValue(p) as string ?? ""))
                    .Append(",\"official\":").Append(p != null && official?.GetValue(p) is true ? "true" : "false")
                    .Append(",\"def_type\":").Append(Json(type)).Append(",\"def\":").Append(Json(defName.GetValue(owner) as string ?? ""))
                    .Append(",\"field\":").Append(Json(where)).Append(",\"issue\":").Append(Json(issue)).Append('}');
            }
            void Counts(object owner, string type, string name, IList list)
            {
                if (list == null)
                    return;
                for (int i = 0; i < list.Count; i++)
                {
                    string where = name + "[" + i + "]";
                    if (list[i] == null)
                        Record(owner, type, where, "empty entry");
                    else if (countThing.GetValue(list[i]) == null)
                        Record(owner, type, where, "no thingDef");
                    else if ((int)count.GetValue(list[i]) <= 0)
                        Record(owner, type, where, "count " + count.GetValue(list[i]));
                }
            }
            FieldInfo cost = field(thingDef, "costList"), butcher = field(thingDef, "butcherProducts"), smelt = field(thingDef, "smeltProducts");
            foreach (object d in all(thingDef))
            {
                if (d == null)
                    continue;
                Counts(d, "ThingDef", "costList", cost.GetValue(d) as IList);
                Counts(d, "ThingDef", "butcherProducts", butcher.GetValue(d) as IList);
                Counts(d, "ThingDef", "smeltProducts", smelt.GetValue(d) as IList);
            }
            FieldInfo ingredients = field(recipeDef, "ingredients"), products = field(recipeDef, "products");
            foreach (object d in all(recipeDef))
            {
                if (d == null)
                    continue;
                if (ingredients.GetValue(d) is IList list)
                {
                    for (int i = 0; i < list.Count; i++)
                    {
                        if (list[i] == null)
                            Record(d, "RecipeDef", "ingredients[" + i + "]", "empty entry");
                        else if (filter.GetValue(list[i]) == null)
                            Record(d, "RecipeDef", "ingredients[" + i + "]", "no filter");
                    }
                }
                Counts(d, "RecipeDef", "products", products.GetValue(d) as IList);
            }
        }
        catch (Exception e)
        {
            return "{\"error\":" + Json(e.GetType().Name + ": " + e.Message) + "}";
        }
        return "{\"issues\":[" + issues + "],\"total\":" + total + ",\"truncated\":" + (total > MaxIssues ? "true" : "false") + "}";
    }

    private static bool SteamUp() => steamInitialized.GetValue(null) is not false;

    private static T Need<T>(T value, string what) where T : class =>
        value ?? throw new InvalidOperationException("this game build has no " + what);

    private static string FullPath(string value, string name)
    {
        if (string.IsNullOrWhiteSpace(value) || !Path.IsPathFullyQualified(value))
            throw new InvalidOperationException(name + " must be an absolute path");
        return Path.TrimEndingDirectorySeparator(Path.GetFullPath(value));
    }

    private static bool SamePath(string a, string b) =>
        a != null && b != null && string.Equals(Path.GetFullPath(a), Path.GetFullPath(b), StringComparison.OrdinalIgnoreCase);

    private static void Publish(string name, string json)
    {
        string path = Path.Combine(runDir, name), tmp = path + ".tmp";
        File.WriteAllText(tmp, json, new UTF8Encoding(false));
        File.Move(tmp, path, true);
    }

    private static string Json(string s)
    {
        var b = new StringBuilder("\"");
        foreach (char c in s)
        {
            if (c == '"' || c == '\\')
                b.Append('\\').Append(c);
            else if (c < ' ')
                b.Append("\\u").Append(((int)c).ToString("x4"));
            else
                b.Append(c);
        }
        return b.Append('"').ToString();
    }

    // Fail stops the game before it can reach Steam, saying why in hook-error.txt.
    private static void Fail(Exception e)
    {
        try
        {
            File.WriteAllText(Path.Combine(runDir, "hook-error.txt"), e.GetType().Name + ": " + e.Message + "\n", new UTF8Encoding(false));
            Console.Error.WriteLine("ArchoTestRun: " + e.Message);
        }
        catch (Exception)
        {
            // Exit anyway: a run that cannot say why still must not go online.
        }
        Environment.Exit(FailExitCode);
    }
}
