// A framework Mod another Mod builds on; NEW drops Call().
namespace Lib
{
    public static class Api
    {
        public static void Keep() { }
#if !NEW
        public static void Call() { }
#endif
    }
}
