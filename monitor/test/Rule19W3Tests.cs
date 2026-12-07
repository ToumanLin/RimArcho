using System;
using System.Text.Json;
using ArchoMonitor;

// Wave-3 guards for 19 §4 rows whose earlier guard did not fail when the rule broke.
static class Rule19W3Tests
{
    internal static int Run()
    {
        int failed = 0;
        void Check(bool ok, string what)
        {
            if (!ok)
            {
                failed++;
                Console.WriteLine("FAIL rule19 w3 " + what);
            }
        }

        // 19 §4 field level: an entry's level is written as ERROR, WARNING or INFO.
        {
            string dir = Rule19WriterTests.Rule19WriterOpen();
            Writer.Add(Level.Error, "rule19w3 an error", new Context { Message = "rule19w3 an error" });
            Writer.Add(Level.Warning, "rule19w3 a warning", new Context { Message = "rule19w3 a warning" });
            Writer.Add(Level.Info, "rule19w3 a message", new Context { Message = "rule19w3 a message" });
            string text = Rule19WriterTests.Rule19WriterClose(dir);
            string error = null, warning = null, info = null;
            foreach (var line in text.Split('\n', StringSplitOptions.RemoveEmptyEntries))
            {
                var e = JsonDocument.Parse(line).RootElement;
                string m = e.GetProperty("message").GetString();
                string level = e.GetProperty("level").GetString();
                if (m == "rule19w3 an error") error = level;
                if (m == "rule19w3 a warning") warning = level;
                if (m == "rule19w3 a message") info = level;
            }
            Check(error == "ERROR" && warning == "WARNING" && info == "INFO", "level is ERROR, WARNING, INFO: " + error + " " + warning + " " + info);
        }
        return failed;
    }
}
