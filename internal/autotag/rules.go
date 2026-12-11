package autotag

import (
	"regexp"
	"strings"
)

type weight struct {
	id string
	w  float64
}

// defWeights map a Def type (or a namespace ending in '.') to an id and a weight per Def.
// Visual and plumbing Defs (Effecter, Fleck, ThingCategory, RulePack) are not listed.
var defWeights = map[string]weight{
	"WeaponTraitDef": {"weapons", 1}, "DamageDef": {"weapons", .3}, "ToolCapacityDef": {"weapons", .2},
	"CombatExtended.AmmoSetDef": {"weapons", 1}, "CombatExtended.AmmoDef": {"weapons", 1},
	"ApparelLayerDef": {"apparel", .5},
	"AlienRace.":      {"races", .5}, "AlienRace.AlienBackstoryDef": {"races", .2},
	"GeneDef": {"genes", 1}, "XenotypeDef": {"genes", 3}, "GeneCategoryDef": {"genes", .5},
	"XenotypeIconDef": {"genes", .5}, "GeneTemplateDef": {"genes", 1},
	"FactionDef": {"factions", 3}, "TraderKindDef": {"factions", .5}, "RoyalTitleDef": {"factions", .5},
	"RoyalTitlePermitDef": {"factions", .3}, "KCSG.SettlementLayoutDef": {"factions", 1},
	"TrainableDef": {"animals", 1},
	"MU.":          {"mechanoids", 1}, "MechWorkModeDef": {"mechanoids", 1},
	"VFEProps.PropDef": {"furniture", .5}, "AlphaPrefabs.PrefabDef": {"furniture", .3},
	"AdaptiveStorage.": {"storage", 1},
	"PipeSystem.":      {"production", .5}, "RecipeDef": {"production", .15},
	"ResearchProjectDef": {"research", .25}, "ResearchTabDef": {"research", .5},
	"BiomeDef": {"map", 4}, "TileMutatorDef": {"map", 1}, "GenStepDef": {"map", .3},
	"MapGeneratorDef": {"map", 1}, "WeatherDef": {"map", 1}, "RiverDef": {"map", 1}, "RoadDef": {"map", 1},
	"WorldObjectDef": {"map", .3}, "KCSG.StructureLayoutDef": {"map", .2}, "PrefabDef": {"map", .2},
	"IncidentDef": {"events", 1}, "QuestScriptDef": {"events", 1}, "GameConditionDef": {"events", 1},
	"SitePartDef": {"events", .5}, "RaidStrategyDef": {"events", 1}, "PawnsArrivalModeDef": {"events", 1},
	"BossDef": {"events", 1}, "BossgroupDef": {"events", 1},
	"StorytellerDef": {"storyteller", 6}, "ScenarioDef": {"storyteller", 3}, "ScenPartDef": {"storyteller", .3},
	"ThoughtDef": {"social", .4}, "TraitDef": {"social", 1}, "InteractionDef": {"social", 1},
	"PreceptDef": {"social", 1}, "MemeDef": {"social", 1}, "IssueDef": {"social", .5}, "CultureDef": {"social", .5},
	"RitualBehaviorDef": {"social", .5}, "RitualPatternDef": {"social", .5}, "IdeoIconDef": {"social", .3},
	"JoyGiverDef": {"social", .5}, "JoyKindDef": {"social", .5}, "PawnRelationDef": {"social", 1},
	"BackstoryDef": {"social", .3}, "MentalStateDef": {"social", .5}, "MentalBreakDef": {"social", .5},
	"TaleDef":    {"social", .1},
	"AbilityDef": {"abilities", 1}, "VEF.Abilities.AbilityDef": {"abilities", 1}, "TorannMagic.": {"abilities", .5},
	"VanillaPsycastsExpanded.": {"abilities", 1}, "AbilityGroupDef": {"abilities", .5},
	"Vehicles.": {"vehicles", 1}, "SRTS.": {"vehicles", 1}, "TransportShipDef": {"vehicles", .3},
	"HairDef": {"looks", 1}, "BeardDef": {"looks", 1}, "TattooDef": {"looks", 1}, "HeadTypeDef": {"looks", 1},
	"BodyTypeDef": {"looks", 1}, "FacialAnimation.": {"looks", .3}, "ThingStyleDef": {"looks", .2},
	"StyleCategoryDef": {"looks", 1}, "StyleItemCategoryDef": {"looks", .3}, "FurDef": {"looks", 1},
	"PawnRenderTreeDef": {"looks", .3},
	"JobDef":            {"work", .3}, "WorkGiverDef": {"work", .5}, "ThinkTreeDef": {"work", .3}, "DutyDef": {"work", .2},
	"WorkTypeDef":   {"work", 1},
	"MainButtonDef": {"ui", 1}, "PawnColumnDef": {"ui", .5}, "PawnTableDef": {"ui", 1}, "KeyBindingDef": {"ui", .2},
	"UIRethemed.": {"ui", .2}, "TipSetDef": {"ui", .3},
	"HediffDef": {"medical", .1}, "BodyPartDef": {"medical", .3}, "ChemicalDef": {"medical", 1},
	"SongDef": {"sound", 2}, "SoundDef": {"sound", .05},
}

func defWeight(typ string) (weight, bool) {
	if w, ok := defWeights[typ]; ok {
		return w, true
	}
	for k, w := range defWeights {
		if strings.HasSuffix(k, ".") && strings.HasPrefix(typ, k) {
			return w, true
		}
	}
	return weight{}, false
}

// chain is a ThingDef's names (defName and parents through the Mod's abstract Defs), lower
// case, and its fields with inherited ones filled in.
func chain(t Thing, abstracts map[string]Thing) (string, map[string]string) {
	names := []string{t.Name}
	fields := map[string]string{}
	for k, v := range t.Fields {
		fields[k] = v
	}
	seen := map[string]bool{}
	for p := t.Parent; p != "" && !seen[p] && len(seen) < 8; {
		seen[p] = true
		names = append(names, p)
		a, ok := abstracts[p]
		if !ok {
			break
		}
		for k, v := range a.Fields {
			if _, has := fields[k]; !has {
				fields[k] = v
			}
		}
		p = a.Parent
	}
	return strings.ToLower(strings.Join(names, " ")), fields
}

func re(s string) *regexp.Regexp { return regexp.MustCompile(s) }

var (
	skipThing     = re(`mote|filth|bullet|projectile|ethereal|skyfaller|droppod|chunk|unfinished|fleck|gas|flyer|corpse|blueprint|frame_|incoming|leaving|beam|\bmarker`)
	raceParent    = re(`basepawn|animalthingbase|insect|\bhuman\b|mechanoid|bird|creature|beast`)
	mechName      = re(`mech|automat|droid|robot`)
	humanName     = re(`\bhuman\b|humanlike|race_|alien`)
	apparelName   = re(`apparel|\bhat|helmet|armorsmith|armormachin|armorpower|headgear|cloth`)
	defenceName   = re(`turret|trap|\bied|barricade|sandbag|embrasure|mortar|artillerybuilding`)
	weaponName    = re(`gun|weapon|grenade|melee|sword|spear|\bbow\b|launcher|rifle|pistol|blade|\bshell`)
	plantName     = re(`plant|tree|bush|crop|grass|mushroom`)
	wildPlant     = re(`tree|bush|cave|rough|wild|grass|nonedible`)
	cropName      = re(`crop|food`)
	rockName      = re(`natural|mineable|minable|rockbase|\bore\b`)
	buildingName  = re(`building|bench|furniture|\bbed|door|wall|lamp|table`)
	storageName   = re(`storage|shelf|\brack|crate|locker|fridge|cabinet|bookcase|deepstor`)
	vehicleName   = re(`shuttle|gravship|thruster|vehicle|helicopter|aircraft`)
	productName   = re(`worktable|bench|machine|drill|refiner|processor|assembler|factory|smelter|furnace|stove|loom|kiln|fabricat|printer|extractor|pump|vat`)
	powerName     = re(`power|battery|generator|solar|conduit|reactor|fueltank|turbine|heater|cooler|vent|cable|watertower|pipe`)
	growerName    = re(`grower|hydroponic|trough|feeder|hopper|dispenser|nutrient`)
	medicalName   = re(`drug|medicine|pill|serum|bionic|prosthetic|implant|archotech|bodypart|organ`)
	animalProduct = re(`eggfert|eggunfert|meat|leather|wool|milk|fur\b|hide`)
	foodName      = re(`meal|food|kibble|pemmican|fruit|vegetable|grain|snack|beer|wine|juice|pastry|cake|soup|cheese|bread|fish`)
	materialName  = re(`resource|stuff|leather|wool|blocks|metal|ingot|fabric|textile|ore|component`)
	floorName     = re(`floor|tile|carpet|plank|parquet|concrete|paved|smooth|cover|brick|mosaic|rug`)
)

// geneOf: gene, but not generator or general.
func geneOf(s string) bool {
	for i := strings.Index(s, "gene"); i >= 0; {
		rest := s[i+4:]
		if !strings.HasPrefix(rest, "rat") && !strings.HasPrefix(rest, "ral") {
			return true
		}
		j := strings.Index(rest, "gene")
		if j < 0 {
			return false
		}
		i += 4 + j
	}
	return false
}

// thingTag is the id and weight of one ThingDef, by its parent chain and fields.
func thingTag(t Thing, abstracts map[string]Thing) (string, float64, bool) {
	s, f := chain(t, abstracts)
	cat := f["category"]
	tc := strings.ToLower(f["thingClass"])
	switch cat {
	case "Projectile", "Mote", "Ethereal", "Filth", "Gas", "Attachment", "PsychicEmitter":
		return "", 0, false
	}
	if skipThing.MatchString(s + " " + tc) {
		return "", 0, false
	}
	_, race := f["race"]
	if race || cat == "Pawn" || strings.Contains(strings.ToLower(t.Type), "alienrace") || raceParent.MatchString(s) {
		switch {
		case mechName.MatchString(s):
			return "mechanoids", 3, true
		case strings.Contains(strings.ToLower(t.Type), "alienrace") || humanName.MatchString(s):
			return "races", 3, true
		}
		return "animals", 2, true
	}
	_, apparel := f["apparel"]
	_, verbs := f["verbs"]
	_, tools := f["tools"]
	switch {
	case apparel || apparelName.MatchString(s):
		return "apparel", 1, true
	case defenceName.MatchString(s + " " + tc):
		return "weapons", 1, true
	case weaponName.MatchString(s) || ((verbs || tools) && (cat == "Item" || cat == "")):
		return "weapons", 1, true
	}
	if _, plant := f["plant"]; plant || plantName.MatchString(s) {
		if wildPlant.MatchString(s) && !cropName.MatchString(s) {
			return "map", .5, true
		}
		return "food", 1, true
	}
	if rockName.MatchString(s) {
		return "production", .3, true
	}
	if _, b := f["building"]; b || cat == "Building" || buildingName.MatchString(s) {
		return buildingTag(s, tc)
	}
	switch {
	case medicalName.MatchString(s):
		if strings.Contains(s, "mechanitor") {
			return "mechanoids", 1, true
		}
		return "medical", 1, true
	case animalProduct.MatchString(s):
		return "animals", .3, true
	case foodName.MatchString(s):
		return "food", 1, true
	case strings.Contains(s, "genepack") || strings.Contains(s, "xenogerm") || geneOf(s):
		return "genes", 1, true
	case materialName.MatchString(s):
		return "production", .4, true
	}
	return "", 0, false
}

func buildingTag(s, tc string) (string, float64, bool) {
	both := s + " " + tc
	switch {
	case strings.Contains(tc, "storage") || storageName.MatchString(s):
		return "storage", 1.5, true
	case strings.Contains(s, "mech"):
		return "mechanoids", 1, true
	case geneOf(s):
		return "genes", 1, true
	case vehicleName.MatchString(both):
		return "vehicles", 1, true
	case strings.Contains(tc, "researchbench") || strings.Contains(s, "research"):
		return "research", 1, true
	case productName.MatchString(both), powerName.MatchString(both):
		return "production", 1, true
	case growerName.MatchString(both):
		return "food", 1, true
	}
	return "furniture", 1, true
}

// terrainTag: floors are furniture, natural terrain is map.
func terrainTag(t Thing) (string, float64) {
	if floorName.MatchString(strings.ToLower(t.Name + " " + t.Parent)) {
		return "furniture", .4
	}
	return "map", .3
}

// codeRules map Harmony target types and methods to ids, first match wins.
var codeRules = []struct {
	id string
	re *regexp.Regexp
}{
	{"balance", re(`DebugAction|DebugTool|Dialog_Debug|DevMode|DebugWindow|StatWorker|StatExtension|SkillRecord|SkillUI|Passion`)},
	{"weapons", re(`Verb|Projectile|DamageWorker|ShieldBelt|Pawn_EquipmentTracker|Building_Turret|TurretTop|CompEquippable|Bullet|Explosion|Stance_|BattleLog|CoverUtility|ShotReport|ArmorUtility|AttackTargetFinder|AttackTargetsCache|Ammo|Pawn_MeleeVerbs`)},
	{"social", re(`Pawn_RelationsTracker|InteractionWorker|Thought|Need_Mood|MemoryThought|Ideo|Precept|Ritual|TraitSet|Pawn_StoryTracker|SocialCard|Joy|Romance|LovePartner|Lovin|Backstory|MentalState|MentalBreak|Pawn_ConnectionsTracker|Pawn_InteractionsTracker`)},
	{"medical", re(`Pawn_HealthTracker|Hediff|HealthUtility|Recipe_|TendUtility|MedicalCare|HealthCardUtility|Medicine|SurgeryOutcome|ImmunityHandler|ChemicalDef|Addiction|PawnCapacity`)},
	{"genes", re(`Gene\b|Gene_|GeneUtility|Pawn_GeneTracker|Xenotype|Genepack|Xenogerm|GeneDef`)},
	{"mechanoids", re(`Mechanitor|Mechanoid|MechWorkMode|Bill_Mech|Pawn_MechanitorTracker|CompOverseer`)},
	{"ui", re(`Widgets|Window|Dialog_|MainTabWindow|ITab|Gizmo|InspectPane|PlaySettings|ColonistBar|Listing_|MainButtonWorker|Alert|LetterStack|Messages|GUI|Tooltip|ResourceReadout|WorldInspect|FloatMenu|MainMenuDrawer|TabDrawer|UIRoot|PawnColumnWorker|Selector|ArchitectCategoryTab|Command|OverlayDrawer|TimeControls|MapInterface|Designator`)},
	{"work", re(`JobDriver|WorkGiver|JobGiver|ThinkNode|Pawn_WorkSettings|Reservation|Toils_|HaulAIUtility|StoreUtility|Pawn_JobTracker|WorkTypeDef|Pawn_PathFollower|PathFinder|Pawn_DraftController|JobUtility|Pawn_CarryTracker|GenAI`)},
	{"events", re(`IncidentWorker|Storyteller|Quest|GameCondition|Raid|IncidentParms|LordJob|LordToil`)},
	{"map", re(`MapGenerator|GenStep|Planet\.World|WorldGen|Biome|TerrainGrid|SnowGrid|WeatherManager|WorldLayer|MapParent|GenWorld|DeepResourceGrid|RoofGrid`)},
	{"factions", re(`Faction|Caravan|Trade|Tradeable|Settlement|Royal|Pawn_RoyaltyTracker|Goodwill`)},
	{"looks", re(`PawnRenderer|PawnGraphicSet|PawnRenderTree|PawnRenderNode|PawnRenderUtility|HairDef|StylingStation|HeadType|BodyType|Portrait|AlienPartGenerator`)},
	{"performance", re(`TickManager|Profile\.MemoryUtility|GenClosest|RegionTraverser|ListerThings|Verse\.Map\.MapUpdate|DynamicDrawManager|MapDrawer|SectionLayer|GraphicDatabase|RealTime|Verse\.Root|DeepProfiler|GenTicks|TickList|LongEventHandler`)},
	{"animals", re(`Animal|Pawn_TrainingTracker|Trainable|Tame|Wildlife|Nuzzle`)},
	{"storage", re(`StorageSettings|ThingFilter|Building_Storage|SlotGroup|Zone_Stockpile|HaulDestination`)},
	{"production", re(`Bill|RecipeWorker|Building_WorkTable|GenRecipe|PowerNet|CompPower|PowerConnection|WindTurbine|CompDeepDrill|Refuelable`)},
	{"research", re(`Research`)},
	{"vehicles", re(`Vehicle|Gravship`)},
	{"sound", re(`Music|Sound`)},
	{"food", re(`Plant|Ingest|Food|Nutrition|Hunger|Need_Food|Cook|Meal`)},
}

// typeRules map the Mod's own type names to ids; each counts half a target.
var typeRules = []struct {
	id string
	re *regexp.Regexp
}{
	{"ui", re(`(^|\.)(MainTabWindow|Dialog_|ITab_|Alert_|PawnColumnWorker_|MainButtonWorker|Window_)`)},
	{"work", re(`(^|\.)(JobDriver_|WorkGiver_|JobGiver_|ThinkNode_)`)},
	{"events", re(`(^|\.)(IncidentWorker_|QuestNode_|StorytellerComp_|GameCondition_)`)},
	{"map", re(`(^|\.)(GenStep_|BiomeWorker_|WorldGenStep_|TileMutatorWorker)`)},
	{"social", re(`(^|\.)(ThoughtWorker_|InteractionWorker_|PreceptComp|RitualOutcome|MentalState_)`)},
	{"medical", re(`(^|\.)(Recipe_|HediffComp_|Hediff_)`)},
	{"weapons", re(`(^|\.)(Verb_|Projectile_|DamageWorker_)`)},
}

// codeSuggestions tag a code-only Mod: an id needs two distinct targets (one when the Mod
// has fewer than four), a third of the strongest id and a fifth of all; at most two.
func codeSuggestions(f Facts) []Suggestion {
	t := newTally()
	seen := map[[2]string]bool{}
	for _, h := range f.Harmony {
		if h[0] == "" || seen[h] {
			continue
		}
		seen[h] = true
		full := h[0] + "." + h[1]
		for _, r := range codeRules {
			if r.re.MatchString(full) {
				t.add(r.id, 1, shortType(h[0]), 1)
				break
			}
		}
	}
	for _, typ := range f.Types {
		for _, r := range typeRules {
			if r.re.MatchString(typ) {
				name := shortType(typ)
				if i := strings.IndexByte(name, '_'); i > 0 {
					name = name[:i+1]
				}
				t.add(r.id, .5, name, 1)
				break
			}
		}
	}
	total := 0.0
	for _, s := range t.score {
		total += s
	}
	need := 2.0
	if total < 4 {
		need = 1
	}
	var out []Suggestion
	kept := t.keep("code", nil)
	for _, s := range kept {
		if s.Score >= need && s.Score*3 >= kept[0].Score && s.Score*5 >= total {
			out = append(out, s)
		}
		if len(out) == 2 {
			break
		}
	}
	return out
}
