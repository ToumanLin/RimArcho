using System;
using System.Collections.Generic;
using System.IO;
using System.Xml;
using Verse;

namespace ArchoMonitor
{
    // Texts are Monitor's own words (19 §9), read from <Monitor>/Strings/<language>/*.xml
    // rather than the game's Languages folder: a Mod that loads before Core and ships a
    // Languages folder takes the language's metadata from the game (its native name and the
    // translators' credits, GitHub #83), so Monitor ships none. The files keep the game's
    // Keyed format; a key the player's language lacks falls back to English, then to the key.
    internal static class Texts
    {
        internal const string Folder = "Strings";
        static string root;
        static string loadedFor;
        static Dictionary<string, string> english;
        static Dictionary<string, string> current;

        internal static void Init(ModContentPack content)
        {
            try { root = Path.Combine(content.RootDir, Folder); }
            catch { root = null; }
        }

        // T is the text for key in the game's language, with {0}, {1}… filled in.
        internal static string T(string key, params string[] args)
        {
            Refresh();
            return Lookup(current, english, key, args);
        }

        // Russian counter labels supply one|few|many. A plain label stays as it is.
        internal static string CountLabel(string label, long count)
        {
            if (label.IndexOf('|') < 0) return label;
            string[] forms = label.Split('|');
            if (forms.Length != 3) return label;
            long lastTwo = count % 100;
            if (lastTwo >= 11 && lastTwo <= 14) return forms[2];
            long last = count % 10;
            return last == 1 ? forms[0] : last >= 2 && last <= 4 ? forms[1] : forms[2];
        }

        internal static bool Has(string key)
        {
            Refresh();
            return (current != null && current.ContainsKey(key)) || (english != null && english.ContainsKey(key));
        }

        static void Refresh()
        {
            string lang = Active();
            if (english != null && lang == loadedFor)
            {
                return;
            }
            loadedFor = lang;
            try
            {
                var have = root != null && Directory.Exists(root) ? Directory.GetDirectories(root) : new string[0];
                var names = new List<string>();
                foreach (string d in have)
                {
                    names.Add(Path.GetFileName(d));
                }
                english = Read(root == null ? null : Path.Combine(root, "English"));
                string pick = Pick(lang, names);
                current = pick == null || pick == "English" ? english : Read(Path.Combine(root, pick));
            }
            catch
            {
                english = english ?? new Dictionary<string, string>();
                current = english;
            }
        }

        static string Active()
        {
            try { return LanguageDatabase.activeLanguage?.folderName ?? ""; }
            catch { return ""; }
        }

        // Pick is the Strings folder for the game's language folder name: the same name, or
        // the name before " (…)" as in the 1.5+ folder names "ChineseSimplified (…)"; null when none matches.
        internal static string Pick(string folderName, IList<string> available)
        {
            if (string.IsNullOrEmpty(folderName))
            {
                return null;
            }
            string bare = folderName;
            int p = bare.IndexOf('(');
            if (p > 0)
            {
                bare = bare.Substring(0, p);
            }
            bare = bare.Trim();
            foreach (string a in available)
            {
                if (string.Equals(a, folderName, StringComparison.OrdinalIgnoreCase))
                {
                    return a;
                }
            }
            foreach (string a in available)
            {
                if (string.Equals(a, bare, StringComparison.OrdinalIgnoreCase))
                {
                    return a;
                }
            }
            return null;
        }

        // Read reads every *.xml in dir: <LanguageData><Key>text</Key></LanguageData>.
        internal static Dictionary<string, string> Read(string dir)
        {
            var out_ = new Dictionary<string, string>();
            if (dir == null || !Directory.Exists(dir))
            {
                return out_;
            }
            foreach (string f in Directory.GetFiles(dir, "*.xml"))
            {
                try
                {
                    var doc = new XmlDocument();
                    doc.Load(f);
                    if (doc.DocumentElement == null)
                    {
                        continue;
                    }
                    foreach (XmlNode n in doc.DocumentElement.ChildNodes)
                    {
                        if (n.NodeType == XmlNodeType.Element)
                        {
                            out_[n.Name] = n.InnerText.Replace("\\n", "\n");
                        }
                    }
                }
                catch { }
            }
            return out_;
        }

        internal static string Lookup(Dictionary<string, string> lang, Dictionary<string, string> en, string key, string[] args)
        {
            string s;
            if ((lang == null || !lang.TryGetValue(key, out s)) && (en == null || !en.TryGetValue(key, out s)))
            {
                s = key;
            }
            for (int i = 0; args != null && i < args.Length; i++)
            {
                s = s.Replace("{" + i + "}", args[i] ?? "");
            }
            return s;
        }
    }
}
