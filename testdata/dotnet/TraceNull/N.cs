// The victim of a def with an empty field: it walks through all pawn kinds and reads x.race
// without a check, in a lambda and through the game's own property.
using System.Collections.Generic; using Verse;
namespace TraceNull {
  public static class Startup {
    public static List<PawnKindDef> Kinds = new List<PawnKindDef>();
    public static int Fish;
    static Startup() { Fish = Kinds.FindAll(x => x.race.fish).Count; }
    public static int Count() { return Kinds.FindAll(x => x.RaceFish).Count; }
  }
}
