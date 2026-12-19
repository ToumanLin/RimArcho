using System;
using System.IO;
using Verse;

namespace ArchoMonitor
{
    internal static class Phases
    {
        internal static void Menu()
        {
#if RW_WAYLITH
            Startup.Menu();
#endif
            Change("menu");
            MemoryRecord.At("menu");
            SettingsRecord.Write();
            HugsLibRecord.Queue();
        }

        // LastSave: the file name of the save loaded last this session ("" none), for the perf record.
        internal static string LastSave = "";

        internal static void Save(string __0)
        {
            try { LastSave = Path.GetFileNameWithoutExtension(__0 ?? "") ?? ""; } catch { }
            Change("save", __0);
        }
        internal static void New() { Change("new"); }
        internal static void Play()
        {
            Change("play");
            MemoryRecord.At("play");
        }

        static void Change(string phase, string save = null)
        {
            if (!Writer.Ready) return;
            try
            {
                if (save != null) save = Path.GetFileName(save);
                if (!Writer.WritePhase(phase, save)) return;
                // Keep Player.log useful without the companion, including recordMessages=off.
                Log.Message("[Archo Monitor] phase " + phase);
            }
            catch (Exception e) { Writer.Failure(e); }
        }
    }
}
