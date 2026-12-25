// A Mod that calls Steam through the game's Steamworks.NET and by an import of its own.
using System;
using System.Runtime.InteropServices;
public static class TestMod
{
    [DllImport("steamclient64.dll")] private static extern int CreateInterface();
    [DllImport("kernel32", EntryPoint = "GetCurrentProcessId")] private static extern int WindowsPid();
    [DllImport("libc", EntryPoint = "getpid")] private static extern int UnixPid();

    public static void AskGame() => Steamworks.SteamAPI.IsSteamRunning();
    public static void AskOwn() => CreateInterface();
    public static void AskOther()
    {
        if ((OperatingSystem.IsWindows() ? WindowsPid() : UnixPid()) != Environment.ProcessId)
            throw new Exception("another library's import does not work");
    }
}
