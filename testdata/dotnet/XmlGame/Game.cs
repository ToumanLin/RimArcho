// The part of the game the broken reference check reads (05 §5.2): written for the tests, with
// the names and shapes of RimWorld's classes and none of its code.
using System;
using System.Collections.Generic;
using System.Xml;

namespace Verse
{
    public class LoadAliasAttribute : Attribute { public LoadAliasAttribute(string alias) { } }
    public class IgnoreSavedElementAttribute : Attribute { public IgnoreSavedElementAttribute(string name) { } }
    public class DefModExtension { }
    public class Def
    {
        public string defName;
        public string label;
        public string description;
        public List<DefModExtension> modExtensions;
    }
    public class SoundDef : Def { public List<string> eventNames; }
    public class HediffDef : Def { public Type hediffClass; public ThingDef spawnThingOnRemoved; }
    public class TerrainDef : Def { }
    public class WorkTypeDef : Def { }
    public class PawnColumnDef : Def { }
    public class StatDef : Def { }
    public class Thing { }
    public class ThingWithComps : Thing { }
    public class ThingComp { }
    public class CompProperties { public Type compClass; }
    public class CompProperties_Glower : CompProperties { public float glowRadius; }
    public enum TechLevel { Undefined, Neolithic }

    [IgnoreSavedElement("oldSetting")]
    public class ThingDef : Def
    {
        public Type thingClass;
        public TechLevel techLevel;
        private int hidden;
        [LoadAlias("stackMax")] public int stackLimit;
        public List<CompProperties> comps;
        public List<ThingDefCountClass> costList;
        public List<ThingDef> smallerThings;
        public Dictionary<StatDef, ThingDef> byStat;
        public SoundDef soundInteract;
        public List<SoundDef> sounds;
        public HediffDef hediff;
        public ThingDef filth;
        public BuildingProperties building;
    }
    public class BuildingProperties { public ThingDef trap; public Nullable<int> rows; }
    public class PawnKindDef : Def { public ThingDef race; }

    // <Steel>5</Steel>
    public class ThingDefCountClass
    {
        public ThingDef thingDef;
        public int count;
        public void LoadDataFromXmlCustom(XmlNode xmlRoot)
        {
            DirectXmlCrossRefLoader.RegisterObjectWantsCrossRef(this, "thingDef", xmlRoot.Name);
            count = int.Parse(xmlRoot.InnerText);
        }
    }
    public static class DirectXmlCrossRefLoader
    {
        public static void RegisterObjectWantsCrossRef(object wanter, string fieldName, string targetDefName) { }
    }
    public static class BackCompatibility
    {
        public static Type GetBackCompatibleType(string providedClassName) { return null; }
    }
}
namespace RimWorld
{
    public class Building_Bed : Verse.ThingWithComps { }
    public class ResearchProjectDef : Verse.Def { public List<ResearchProjectDef> prerequisites; }
}
