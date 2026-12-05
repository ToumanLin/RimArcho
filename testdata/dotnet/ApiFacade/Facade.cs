// OLD: Facade defines Verse.Fwd; NEW: it forwards Verse.Fwd to Assembly-CSharp, as
// UnityEngine.dll forwards to its modules.
#if NEW
[assembly: System.Runtime.CompilerServices.TypeForwardedTo(typeof(Verse.Fwd))]
#else
namespace Verse
{
    public class Fwd
    {
        public static int Value() => 1;
    }
}
#endif
