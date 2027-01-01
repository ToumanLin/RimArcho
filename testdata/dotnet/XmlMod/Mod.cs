// A Mod's own Def class and comp, and a Def it makes in code ("Widget_" and a Def's name).
using Verse;

namespace ModX
{
    public class WidgetDef : Def { public ThingDef thing; }
    public class CompProperties_Spin : CompProperties { public int speed; public HediffDef hediff; }
    public class CompSpin : ThingComp { }
    public static class Maker
    {
        public static ThingDef Make(ThingDef from) { return new ThingDef { defName = "Widget_" + from.defName }; }
    }
}
