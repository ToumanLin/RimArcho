using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace ArchoMonitor
{
    // Secrets keeps API keys, tokens and passwords out of ArchoMonitor.log, which players share
    // when they ask for help. A text field's value is left out when the setting is named like a
    // secret or the value looks like one; RimArcho shows the value from the settings file.
    internal static class Secrets
    {
        const RegexOptions Opt = RegexOptions.Compiled | RegexOptions.IgnoreCase | RegexOptions.CultureInvariant;

        // A webhook's address lets anyone post. "token" alone or at the end of a name (authToken), never "max tokens".
        static readonly Regex Name = new Regex(
            @"(api|access|secret|private|auth|license|subscription)[ _-]?(key|token|code)|password|passwd|secret|bearer|webhook|token(?![a-z])" +
            @"|\u5bc6\u94a5|\u91d1\u9470|\u5bc6\u9470|\u4ee4\u724c|\u6b0a\u6756|\u5bc6\u7801|\u5bc6\u78bc|\u30d1\u30b9\u30ef\u30fc\u30c9|API\s*\u30ad\u30fc|\u043a\u043b\u044e\u0447(?![\u0430-\u044f])|\u043f\u0430\u0440\u043e\u043b\u044c|\u0442\u043e\u043a\u0435\u043d|API\s*\ud0a4|\ube44\ubc00\ubc88\ud638|\ud1a0\ud070", Opt);

        // the prefixes of well-known services' keys
        static readonly Regex Known = new Regex(@"\b(sk-|sk_|AIza|gsk_|ghp_|github_pat_|hf_|xai-|pplx-|AKIA)[A-Za-z0-9_\-]{12,}", RegexOptions.Compiled | RegexOptions.CultureInvariant);
        static readonly Regex Uuid = new Regex(@"\b[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\b", Opt);
        static readonly Regex Run = new Regex(@"[A-Za-z0-9]{24,}", RegexOptions.Compiled | RegexOptions.CultureInvariant);

        // a file's path on this computer: a folder's name may look random. A key can start with a
        // slash too, so a path from the root names a folder of the system's.
        static readonly Regex LocalPath = new Regex(@"^([A-Za-z]:[\\/]|~/|/(home|Users|Volumes|Applications|Library|mnt|media|run|opt|usr|var|tmp|private)/)", RegexOptions.Compiled | RegexOptions.CultureInvariant);

        // Is: value, a text setting's, is a secret by one of its names or by its look.
        internal static bool Is(string value, params string[] names)
        {
            if (string.IsNullOrEmpty(value)) return false;
            if (Known.IsMatch(value) || Uuid.IsMatch(value)) return true;
            if (!LocalPath.IsMatch(value)) foreach (Match m in Run.Matches(value))
            {
                int digits = 0, letters = 0;
                foreach (char c in m.Value) { if (c <= '9') digits++; else letters++; }
                if (digits >= 3 && letters >= 3) return true;
            }
            if (double.TryParse(value, NumberStyles.Float, CultureInfo.InvariantCulture, out _) || bool.TryParse(value, out _)) return false;
            foreach (string n in names) if (!string.IsNullOrEmpty(n) && Name.IsMatch(n)) return true;
            return false;
        }

        // Hide takes keys of well-known services out of a text a window shows.
        internal static string Hide(string s) => string.IsNullOrEmpty(s) ? s : Known.Replace(s, "\u2026");

        // Clear takes the secrets out of a window's record, once its fields are known.
        internal static void Clear(List<SettingsControl> items)
        {
            for (int i = 0; i < items.Count; i++)
            {
                var c = items[i];
                c.Label = Hide(c.Label);
                c.Tip = Hide(c.Tip);
                c.Note = Hide(c.Note);
                if (c.Kind == "text")
                {
                    // the text above a field that took no label may name it
                    string above = string.IsNullOrEmpty(c.Label) && i > 0 && items[i - 1].Kind == "label" ? items[i - 1].Label : null;
                    if (Is(c.Value, c.Label, c.Key, c.Field, above)) c.Value = "";
                    if (Is(c.Default, c.Label, c.Key, c.Field, above)) c.Default = "";
                }
                items[i] = c;
            }
        }
    }
}
