// A Mod built against the OLD game; run on NEW it uses what NEW no longer has.
using Verse;

namespace ApiMod
{
    public class Patches
    {
        public static void Use(Thing t, Building b, Holder<Thing> h, Outer.Inner inner)
        {
            t.hitPoints = 1;             // still there
            t.stackCount = 2f;           // field type changed: float -> int
            t.Changed(3);                // parameter type changed: int -> float
            t.OldMethod();               // removed
            b.Moved();                   // moved to the base class: still binds
            h.Get(0);                    // generic: still there
            h.Gone(t);                   // generic: removed
            inner.M();                   // nested: still there
            inner.Old();                 // nested: removed
            new OldType().M();           // type removed
            Fwd.Value();                 // forwarded from Facade to Assembly-CSharp: binds
            Lib.Api.Keep();              // another Mod: still there
            Lib.Api.Call();              // another Mod: removed
            new Lib.Derived().Hello();   // another Mod: moved to a base class in a third Mod
        }

        public static void Optional()
        {
            Soft.S.Gone();               // a Mod that is not enabled: not reported
        }
    }
}
