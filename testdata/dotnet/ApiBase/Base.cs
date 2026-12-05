// A library Mod another library's type derives from; NOHELLO drops Hello() (the provider of
// a base type changes: cached results that walked into it must be checked again).
namespace BaseLib
{
    public class Base
    {
#if !NOHELLO
        public void Hello() { }
#endif
    }
}
