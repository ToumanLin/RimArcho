// Code the game does not show: one DLL for each way a class can be there unseen.
namespace Extra
{
#if HIDDEN
    // a DLL the Mod loads itself, from a folder the game does not read
    public class HiddenExtension : Verse.DefModExtension { }
#elif LOADER
    // loads an assembly it keeps in another form
    public static class Loader { public static void Load(byte[] b) { System.Reflection.Assembly.Load(b); } }
#elif RENAME
    // gives a class that is gone its new name
    public static class Rename
    {
        public static System.Type Find(string n) { return n == "Gone.OldExtension" ? typeof(Verse.DefModExtension) : Verse.BackCompatibility.GetBackCompatibleType(n); }
    }
#endif
}
