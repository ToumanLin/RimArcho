using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using System.Text;
using ArchoMonitor;

// Guards for the writer rules of 19 §3, §4 and §9 that need no game. Writer is static: each
// case starts from a fresh writer (Rule19WriterReset) in its own folder.
static class Rule19WriterTests
{
    internal static int Run()
    {
        int failed = 0;
        void Check(bool ok, string what)
        {
            if (!ok)
            {
                failed++;
                Console.WriteLine("FAIL rule19 writer " + what);
            }
        }

        // 19 §3, §4: the file is UTF-8 without a BOM, written through a buffer; the first
        // ERROR occurrence is flushed at once (the game may crash right after it).
        {
            string dir = Rule19WriterOpen();
            var sw = Stopwatch.StartNew();
            Writer.Add(Level.Warning, "rule19 a warning", new Context { Message = "rule19 a warning" });
            if (sw.ElapsedMilliseconds < 500) // the timer writes after 1 s
            {
                Check(Rule19WriterRead(dir).Length == 0, "a warning waits in the buffer");
            }
            Writer.Add(Level.Error, "rule19 an error", new Context { Message = "rule19 an error" });
            byte[] b = Rule19WriterRead(dir);
            string s = Encoding.UTF8.GetString(b);
            Check(s.Contains("rule19 an error") && s.Contains("rule19 a warning"), "the first ERROR flushes at once: " + s.Length);
            Check(b.Length > 3 && b[0] == (byte)'{' && !(b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF), "no BOM, a JSON object first");
            Check(s.EndsWith("\n") && !s.Contains("\r"), "lines end in \\n");
            Rule19WriterClose(dir);
        }

        // 19 §4: the fingerprint table holds 4000 entries; when full its counts are written
        // and it is cleared, so a later occurrence is a first one again. The exact table
        // holds 8000 texts.
        {
            string dir = Rule19WriterOpen();
            for (int i = 0; i <= 4000; i++)
            {
                string m = "rule19 entry " + Rule19Letters(i);
                Writer.Add(Level.Warning, m, new Context { Message = m });
            }
            var view = new List<EntryView>();
            Writer.View(view, out _, out _, out _, out int dropped);
            Check(dropped == 1 && view.Count == 1, "the 4001st entry clears the table: dropped " + dropped + ", " + view.Count + " left");
            string first = "rule19 entry " + Rule19Letters(0);
            Writer.Add(Level.Warning, first, new Context { Message = first });
            Writer.View(view, out _, out _, out _, out _);
            Check(view.Count == 2, "a later occurrence is first again: " + view.Count);
            for (int i = 0; i <= 8000; i++)
            {
                string m = "rule19 same " + i; // one fingerprint, 8001 texts
                Writer.Add(Level.Error, m, new Context { Message = m });
            }
            var exact = (Array)typeof(Writer).GetField("exact", BindingFlags.NonPublic | BindingFlags.Static).GetValue(null);
            int n = ((IDictionary)exact.GetValue(Level.Error)).Count;
            Check(n == 1, "the exact table is cleared at 8000 texts: " + n);
            string log = Rule19WriterClose(dir);
            Check(Rule19Count(log, "\"message\":\"" + first + "\"") >= 2, "the first entry is written again after the clear");
        }

        // 19 §4: at 32 MiB the writer writes a line of kind full and no new entries; a phase
        // change and the exit still write.
        {
            string dir = Rule19WriterOpen();
            string pad = new string('p', 4000);
            for (int i = 0; i < 9000; i++)
            {
                string m = "rule19 big " + Rule19Letters(i) + " " + pad;
                Writer.Add(Level.Warning, m, new Context { Message = m });
            }
            Writer.Add(Level.Warning, "rule19 after full", new Context { Message = "rule19 after full" });
            Check(Writer.WritePhase("play"), "a phase change after full");
            string log = Rule19WriterClose(dir);
            var lines = log.TrimEnd('\n').Split('\n');
            Check(log.Contains("\"kind\":\"full\""), "a full line");
            Check(!log.Contains("rule19 after full"), "no new entry after full");
            Check(log.Length < (33L << 20), "the file stops near 32 MiB: " + log.Length);
            Check(lines.Length > 1 && lines[lines.Length - 2].Contains("\"kind\":\"phase\"") && lines[lines.Length - 1].Contains("\"kind\":\"exit\""), "phase and exit lines after full");
        }

        // 19 §9: the game's "Reached max messages limit" warning marks where it stopped
        // logging; a later stop (after the log was cleared) moves the mark.
        {
            string dir = Rule19WriterOpen();
            Writer.Add(Level.Warning, Writer.LimitText, new Context { Message = Writer.LimitText });
            Writer.Add(Level.Error, "rule19 boom", new Context { Message = "rule19 boom" });
            Writer.Seen(Level.Error, "rule19 boom");
            var view = new List<EntryView>();
            Writer.View(view, out bool stopped, out _, out _, out _);
            Check(stopped && view.Count == 1 && view[0].After == 2, "after the stop: " + (view.Count > 0 ? view[0].After : -1));
            Check(Writer.Seen(Level.Warning, Writer.LimitText), "the limit warning again");
            Writer.View(view, out stopped, out _, out _, out _);
            Check(stopped && view.Count == 1 && view[0].After == 0, "a later stop moves the mark: " + (view.Count > 0 ? view[0].After : -1));
            // 19 §4: the exit line's context.entries is the number of distinct entries.
            string log = Rule19WriterClose(dir);
            Check(log.Contains("\"context\":{\"entries\":2}"), "exit line entries: " + log.Substring(Math.Max(0, log.Length - 200)));
        }
        return failed;
    }

    // Rule19WriterOpen resets the static writer and opens it in a new folder.
    internal static string Rule19WriterOpen()
    {
        const BindingFlags f = BindingFlags.NonPublic | BindingFlags.Static;
        var t = typeof(Writer);
        void Set(string name, object v) => t.GetField(name, f).SetValue(null, v);
        Set("bytes", 0L);
        Set("full", false);
        Set("closed", false);
        Set("failures", 0);
        Set("distinct", 0);
        Set("resets", 0);
        Set("stopped", false);
        Set("phase", "loading");
        foreach (var d in (Array)t.GetField("exact", f).GetValue(null))
        {
            ((IDictionary)d).Clear();
        }
        ((IDictionary)t.GetField("byPrint", f).GetValue(null)).Clear();
        ((IList)t.GetField("dirty", f).GetValue(null)).Clear();
        string dir = Path.Combine(Path.GetTempPath(), "archo-monitor-rule19-" + Guid.NewGuid().ToString("N"));
        if (!Writer.Open(dir))
        {
            throw new Exception("rule19: Writer.Open failed");
        }
        Writer.Ready = true;
        return dir;
    }

    static byte[] Rule19WriterRead(string dir)
    {
        using (var fs = new FileStream(Path.Combine(dir, "ArchoMonitor.log"), FileMode.Open, FileAccess.Read, FileShare.ReadWrite | FileShare.Delete))
        using (var ms = new MemoryStream())
        {
            fs.CopyTo(ms);
            return ms.ToArray();
        }
    }

    // Rule19WriterClose closes the writer and returns the file's text; the folder is deleted.
    internal static string Rule19WriterClose(string dir)
    {
        Writer.Close();
        string s = File.ReadAllText(Path.Combine(dir, "ArchoMonitor.log"));
        try { Directory.Delete(dir, true); } catch { }
        return s;
    }

    // Rule19Letters spells i in letters: the fingerprint turns digits into <num>.
    static string Rule19Letters(int i)
    {
        var sb = new StringBuilder();
        do
        {
            sb.Append((char)('a' + i % 26));
            i /= 26;
        } while (i > 0);
        return sb.ToString();
    }

    static int Rule19Count(string s, string sub)
    {
        int n = 0;
        for (int i = s.IndexOf(sub, StringComparison.Ordinal); i >= 0; i = s.IndexOf(sub, i + 1, StringComparison.Ordinal))
        {
            n++;
        }
        return n;
    }
}
