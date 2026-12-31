// The victim of a def with an empty field: it walks through all pawn kinds and reads x.race
// without a check, in a lambda and through the game's own property.
using System.Collections.Generic; using Verse;
namespace TraceNull {
  public static class Startup {
    public static List<PawnKindDef> Kinds = new List<PawnKindDef>();
    public static int Fish;
    static Startup() { Fish = Kinds.FindAll(x => x.race.fish).Count; }
    public static int Count() { return Kinds.FindAll(x => x.RaceFish).Count; }
    // The null goes to a method of the library, which refuses it.
    static readonly Dictionary<ThingDef, int> seen = new Dictionary<ThingDef, int>();
    public static bool Known(PawnKindDef k) { return seen.ContainsKey(k.race); }
    // The null goes to a method of the game, which hands it on.
    public static bool Through(PawnKindDef k) { return DefTools.Seen(k.race); }
    // A def whose class the game did not find.
    public static bool Closed(ThingDef d) { return d.thingClass.IsSealed; }
  }
}
