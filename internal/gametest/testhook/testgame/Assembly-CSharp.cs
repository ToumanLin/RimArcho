// The members of the game's Assembly-CSharp the hook checks for.
namespace Verse
{
    public static class GenFilePaths { private static string modsFolderPath; public static string ModsFolderPath => modsFolderPath; }
    public class Root { public virtual void Update() { } }
    public static class Current { public static int ProgramState => 0; }
}
namespace Verse.Steam
{
    public static class SteamManager { public static bool Initialized => false; public static void InitIfNeeded() { } }
}
