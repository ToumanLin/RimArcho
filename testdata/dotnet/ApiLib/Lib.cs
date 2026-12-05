// A framework Mod another Mod builds on; NEW drops Call() and moves Derived.Hello() to its
// base class in BaseLib (another Mod).
namespace Lib
{
    public static class Api
    {
        public static void Keep() { }
#if !NEW
        public static void Call() { }
#endif
    }

    public class Derived : BaseLib.Base
    {
#if !NEW
        public new void Hello() { }
#endif
    }
}
