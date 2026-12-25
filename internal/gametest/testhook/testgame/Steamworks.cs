// Stands in for the game's Steamworks.NET: a call that needs Steam's library.
using System.Runtime.InteropServices;
namespace Steamworks
{
    public static class SteamAPI
    {
        [DllImport("steam_api64")] private static extern bool SteamAPI_IsSteamRunning();
        public static bool IsSteamRunning() => SteamAPI_IsSteamRunning();
    }
}
