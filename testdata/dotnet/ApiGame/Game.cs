// The stand-in game for the missing-API check (05 §5.3): OLD is the build the Mod was compiled
// against, NEW (DefineConstants=NEW) the one it runs on.
namespace Verse
{
    public class Thing
    {
        public int hitPoints;
#if NEW
        public int stackCount;
        public void Changed(float x) { }
        public void Moved() { }
#else
        public float stackCount;
        public void Changed(int x) { }
        public void OldMethod() { }
#endif
        public virtual void Tick() { }
    }

    public class Building : Thing
    {
#if !NEW
        public void Moved() { }
#endif
    }

    public class Holder<T>
    {
        public T Get(int i) => default(T);
        public void Put(T x) { }
#if !NEW
        public void Gone(T x) { }
#endif
    }

    public class Outer
    {
        public class Inner
        {
            public void M() { }
#if !NEW
            public void Old() { }
#endif
        }
    }

#if NEW
    public class Fwd
    {
        public static int Value() => 1;
    }
#else
    public class OldType
    {
        public void M() { }
    }
#endif
}
