"""Research prototype (2026-12-11, docs/research/2026-12-11_auto-mod-tags.md).

Suggests player-facing tags for Mods from the content facts extract.py writes.
Layer 1: Def types, ThingDef parents and fields, content kinds (no network, no text).
Layer 2: Harmony patch targets and the Mod's own type names (code), then the Mod's name and
About.xml description (text), for Mods Layer 1 leaves without a tag or with code.

usage: python tagger.py <mods.jsonl> <harmony.jsonl> <out.jsonl>
Each output line: pkg, name, usage, tags [[tag, layer, score, why]], plus the inputs' summary.
"""
import collections, json, os, re, sys

# The fixed list (id, en, zh), the text keyword lists and the framework name pattern live in
# tags.zh-CN.json: they hold CJK text, which the house language check allows only in such files.
DATA = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'tags.zh-CN.json'), encoding='utf8'))
TAGS = {t['id']: (t['en'], t['zh']) for t in DATA['tags']}

HAS_DLL, HAS_DEFS_PATCH, HAS_LANG, HAS_PNG = 1, 2, 4, 8
FRAMEWORK_NAME = re.compile(DATA['framework_name'], re.I)

# ---------------------------------------------------------------- Layer 1: Def types
# def type (exact, or namespace prefix ending in '.') -> (tag, weight per def)
DEFTYPE = {
    'WeaponTraitDef': ('weapons', 1), 'DamageDef': ('weapons', .3), 'ToolCapacityDef': ('weapons', .2),
    'CombatExtended.AmmoSetDef': ('weapons', 1), 'CombatExtended.AmmoDef': ('weapons', 1),
    'ApparelLayerDef': ('apparel', .5),
    'AlienRace.': ('races', .5), 'AlienRace.ThingDef_AlienRace': ('races', 10),
    'GeneDef': ('genes', 1), 'XenotypeDef': ('genes', 3), 'GeneCategoryDef': ('genes', .5),
    'XenotypeIconDef': ('genes', .5), 'GeneTemplateDef': ('genes', 1),
    'FactionDef': ('factions', 3), 'TraderKindDef': ('factions', .5), 'RoyalTitleDef': ('factions', .5),
    'RoyalTitlePermitDef': ('factions', .3), 'KCSG.SettlementLayoutDef': ('factions', 1),
    'TrainableDef': ('animals', 1),
    'MU.': ('mechanoids', 1), 'MechWorkModeDef': ('mechanoids', 1),
    'VFEProps.PropDef': ('furniture', .5), 'AlphaPrefabs.PrefabDef': ('furniture', .3),
    'AdaptiveStorage.': ('storage', 1),
    'PipeSystem.': ('production', .5), 'RecipeDef': ('production', .15),
    'ResearchProjectDef': ('research', .25), 'ResearchTabDef': ('research', .5),
    'BiomeDef': ('map', 4), 'TileMutatorDef': ('map', 1), 'GenStepDef': ('map', .3),
    'MapGeneratorDef': ('map', 1), 'WeatherDef': ('map', 1), 'RiverDef': ('map', 1), 'RoadDef': ('map', 1),
    'WorldObjectDef': ('map', .3), 'KCSG.StructureLayoutDef': ('map', .2), 'PrefabDef': ('map', .2),
    'IncidentDef': ('events', 1), 'QuestScriptDef': ('events', 1), 'GameConditionDef': ('events', 1),
    'SitePartDef': ('events', .5), 'RaidStrategyDef': ('events', 1), 'PawnsArrivalModeDef': ('events', 1),
    'BossDef': ('events', 1), 'BossgroupDef': ('events', 1),
    'StorytellerDef': ('storyteller', 6), 'ScenarioDef': ('storyteller', 3), 'ScenPartDef': ('storyteller', .3),
    'ThoughtDef': ('social', .4), 'TraitDef': ('social', 1), 'InteractionDef': ('social', 1),
    'PreceptDef': ('social', 1), 'MemeDef': ('social', 1), 'IssueDef': ('social', .5), 'CultureDef': ('social', .5),
    'RitualBehaviorDef': ('social', .5), 'RitualPatternDef': ('social', .5), 'IdeoIconDef': ('social', .3),
    'JoyGiverDef': ('social', .5), 'JoyKindDef': ('social', .5), 'PawnRelationDef': ('social', 1),
    'BackstoryDef': ('social', .3), 'AlienRace.AlienBackstoryDef': ('races', .2),
    'MentalStateDef': ('social', .5), 'MentalBreakDef': ('social', .5), 'TaleDef': ('social', .1),
    'AbilityDef': ('abilities', 1), 'VEF.Abilities.AbilityDef': ('abilities', 1), 'TorannMagic.': ('abilities', .5),
    'VanillaPsycastsExpanded.': ('abilities', 1), 'AbilityGroupDef': ('abilities', .5),
    'Vehicles.': ('vehicles', 1), 'SRTS.': ('vehicles', 1), 'TransportShipDef': ('vehicles', .3),
    'HairDef': ('looks', 1), 'BeardDef': ('looks', 1), 'TattooDef': ('looks', 1), 'HeadTypeDef': ('looks', 1),
    'BodyTypeDef': ('looks', 1), 'FacialAnimation.': ('looks', .3), 'ThingStyleDef': ('looks', .2),
    'StyleCategoryDef': ('looks', 1), 'StyleItemCategoryDef': ('looks', .3), 'FurDef': ('looks', 1),
    'PawnRenderTreeDef': ('looks', .3),
    'JobDef': ('work', .3), 'WorkGiverDef': ('work', .5), 'ThinkTreeDef': ('work', .3), 'DutyDef': ('work', .2),
    'WorkTypeDef': ('work', 1),
    'MainButtonDef': ('ui', 1), 'PawnColumnDef': ('ui', .5), 'PawnTableDef': ('ui', 1), 'KeyBindingDef': ('ui', .2),
    'UIRethemed.': ('ui', .2), 'TipSetDef': ('ui', .3),
    'HediffDef': ('medical', .1), 'BodyPartDef': ('medical', .3), 'ChemicalDef': ('medical', 1),
    'SongDef': ('sound', 2), 'SoundDef': ('sound', .05),
}


def deftype_rule(dt):
    if dt in DEFTYPE:
        return DEFTYPE[dt]
    for k, v in DEFTYPE.items():
        if k.endswith('.') and dt.startswith(k):
            return v
    return None


def chain(t, abstracts):
    """Names and merged fields from a ThingDef up through the Mod's own abstract parents."""
    names, fields = [t.get('n') or ''], dict(t['f'])
    p, seen = t['p'], set()
    while p and p not in seen and len(seen) < 8:
        seen.add(p)
        names.append(p)
        a = abstracts.get(p)
        if not a:
            break
        for k, v in a['f'].items():
            fields.setdefault(k, v)
        p = a['p']
    return ' '.join(names).lower(), fields


SKIP_THING = re.compile(r'mote|filth|bullet|projectile|ethereal|skyfaller|droppod|chunk|unfinished|fleck|'
                        r'gas|flyer|corpse|blueprint|frame_|incoming|leaving|beam|\bmarker')


def classify_thing(t, abstracts, dt):
    """(tag, weight) for one non-abstract ThingDef, or None."""
    s, f = chain(t, abstracts)
    cat = str(f.get('category') or '')
    tc = str(f.get('thingClass') or '').lower()
    if cat in ('Projectile', 'Mote', 'Ethereal', 'Filth', 'Gas', 'Attachment', 'PsychicEmitter') or SKIP_THING.search(s + ' ' + tc):
        return None
    if 'race' in f or cat == 'Pawn' or 'alienrace' in dt.lower() or \
            re.search(r'basepawn|animalthingbase|insect|\bhuman\b|mechanoid|bird|creature|beast', s):
        if re.search(r'mech|automat|droid|robot', s):
            return ('mechanoids', 3)
        if 'alienrace' in dt.lower() or re.search(r'\bhuman\b|humanlike|race_|alien', s):
            return ('races', 3)
        return ('animals', 2)
    if 'apparel' in f or re.search(r'apparel|\bhat|helmet|armorsmith|armormachin|armorpower|headgear|cloth', s):
        return ('apparel', 1)
    if re.search(r'turret|trap|\bied|barricade|sandbag|embrasure|mortar|artillerybuilding', s + ' ' + tc):
        return ('weapons', 1)
    if re.search(r'gun|weapon|grenade|melee|sword|spear|\bbow\b|launcher|rifle|pistol|blade|\bshell', s) or \
            (('verbs' in f or 'tools' in f) and cat in ('Item', '')):
        return ('weapons', 1)
    if 'plant' in f or re.search(r'plant|tree|bush|crop|grass|mushroom', s):
        if re.search(r'tree|bush|cave|rough|wild|grass|nonedible', s) and not re.search(r'crop|food', s):
            return ('map', .5)
        return ('food', 1)
    if re.search(r'natural|mineable|minable|rockbase|\bore\b', s):
        return ('production', .3)
    building = cat == 'Building' or 'building' in f or re.search(r'building|bench|furniture|\bbed|door|wall|lamp|table', s)
    if building:
        if 'storage' in tc or re.search(r'storage|shelf|\brack|crate|locker|fridge|cabinet|bookcase|deepstor', s):
            return ('storage', 1.5)
        if re.search(r'mech', s):
            return ('mechanoids', 1)
        if re.search(r'gene(?!rat|ral)', s):
            return ('genes', 1)
        if re.search(r'shuttle|gravship|thruster|vehicle|helicopter|aircraft', s + ' ' + tc):
            return ('vehicles', 1)
        if 'researchbench' in tc or re.search(r'research', s):
            return ('research', 1)
        if re.search(r'worktable|bench|machine|drill|refiner|processor|assembler|factory|smelter|furnace|'
                     r'stove|loom|kiln|fabricat|printer|extractor|pump|vat', s + ' ' + tc):
            return ('production', 1)
        if re.search(r'power|battery|generator|solar|conduit|reactor|fueltank|turbine|heater|cooler|vent|'
                     r'cable|watertower|pipe', s + ' ' + tc):
            return ('production', 1)
        if re.search(r'grower|hydroponic|trough|feeder|hopper|dispenser|nutrient', s + ' ' + tc):
            return ('food', 1)
        return ('furniture', 1)
    if re.search(r'drug|medicine|pill|serum|bionic|prosthetic|implant|archotech|bodypart|organ', s):
        if 'mechanitor' in s:
            return ('mechanoids', 1)
        return ('medical', 1)
    if re.search(r'eggfert|eggunfert|meat|leather|wool|milk|fur\b|hide', s):
        return ('animals', .3)
    if re.search(r'meal|food|kibble|pemmican|fruit|vegetable|grain|snack|beer|wine|juice|pastry|cake|soup|cheese|bread', s):
        return ('food', 1)
    if re.search(r'genepack|xenogerm|gene(?!rat|ral)', s):
        return ('genes', 1)
    if re.search(r'resource|stuff|leather|wool|blocks|metal|ingot|fabric|textile|ore|component', s):
        return ('production', .4)
    return None


def floor_terrain(name, parent):
    s = (name + ' ' + parent).lower()
    if re.search(r'floor|tile|carpet|plank|parquet|concrete|paved|smooth|cover|brick|mosaic|rug', s):
        return ('furniture', .4)
    return ('map', .3)


def layer1(m, dependents):
    score = collections.Counter()
    why = collections.defaultdict(collections.Counter)
    for dt, n in m['defs'].items():
        if dt == 'TerrainDef' or dt.endswith('ThingDef') or dt.endswith('ThingDef_AlienRace'):
            continue
        r = deftype_rule(dt)
        if r:
            score[r[0]] += r[1] * n
            why[r[0]][dt] += n
    for t in m['things']:
        r = classify_thing(t, m['abstracts'], t.get('t', 'ThingDef'))
        if r:
            score[r[0]] += r[1]
            why[r[0]]['ThingDef'] += 1
        if t.get('t', '').endswith('ThingDef_AlienRace'):
            score['races'] += 10
            why['races']['ThingDef_AlienRace'] += 1
    for dn, parent in m.get('terrains', []):
        t = floor_terrain(dn, parent)
        score[t[0]] += t[1]
        why[t[0]]['TerrainDef'] += 1
    tags = []
    if score:
        top = max(score.values())
        for tag, sc in score.most_common():
            if sc < 1 or sc < .25 * top:
                continue
            # supporting kinds only count when they lead
            if tag in ('research', 'medical', 'work', 'sound', 'production') and sc < .5 * top:
                continue
            tags.append((tag, 1, round(sc, 1), ','.join(f'{k}×{v}' for k, v in why[tag].most_common(3))))
        tags = tags[:4]
    k = m['kinds']
    has_defs = bool(m['defs'])
    ndefs = sum(m['defs'].values())
    named = FRAMEWORK_NAME.search(m['name'] + ' ' + m['pkg'])
    if k & HAS_DLL and ((named and dependents >= 1) or (dependents >= 4 and ndefs < 30)):
        tags.insert(0, ('framework', 1, dependents, f'{dependents} Mods require it' + (', name' if named else '')))
    elif not has_defs and not k & HAS_DLL:
        if k & HAS_DEFS_PATCH:
            pass  # patches only: Layer 2 decides (title, patch file names)
        elif k & HAS_LANG:
            tags.append(('translation', 1, 1, 'Languages only'))
        elif k & HAS_PNG:
            tags.append(('textures', 1, 1, 'textures only'))
    return tags


# ---------------------------------------------------------------- Layer 2: code
HARMONY = [
    ('balance', r'DebugAction|DebugTool|Dialog_Debug|DevMode|DebugWindow|StatWorker|StatExtension|SkillRecord|'
                r'SkillUI|Passion'),
    ('weapons', r'Verb|Projectile|DamageWorker|ShieldBelt|Pawn_EquipmentTracker|Building_Turret|TurretTop|'
                r'CompEquippable|Bullet|Explosion|Stance_|BattleLog|CoverUtility|ShotReport|ArmorUtility|'
                r'AttackTargetFinder|AttackTargetsCache|Ammo|Pawn_MeleeVerbs'),
    ('social', r'Pawn_RelationsTracker|InteractionWorker|Thought|Need_Mood|MemoryThought|Ideo|Precept|Ritual|'
               r'TraitSet|Pawn_StoryTracker|SocialCard|Joy|Romance|LovePartner|Lovin|Backstory|MentalState|'
               r'MentalBreak|Pawn_ConnectionsTracker|Pawn_InteractionsTracker'),
    ('medical', r'Pawn_HealthTracker|Hediff|HealthUtility|Recipe_|TendUtility|MedicalCare|HealthCardUtility|'
                r'Medicine|SurgeryOutcome|ImmunityHandler|ChemicalDef|Addiction|PawnCapacity'),
    ('genes', r'Gene\b|Gene_|GeneUtility|Pawn_GeneTracker|Xenotype|Genepack|Xenogerm|GeneDef'),
    ('mechanoids', r'Mechanitor|Mechanoid|MechWorkMode|Bill_Mech|Pawn_MechanitorTracker|CompOverseer'),
    ('ui', r'Widgets|Window|Dialog_|MainTabWindow|ITab|Gizmo|InspectPane|PlaySettings|ColonistBar|Listing_|'
           r'MainButtonWorker|Alert|LetterStack|Messages|GUI|Tooltip|ResourceReadout|WorldInspect|FloatMenu|'
           r'MainMenuDrawer|TabDrawer|UIRoot|PawnColumnWorker|Selector|ArchitectCategoryTab|Command|'
           r'OverlayDrawer|TimeControls|MapInterface|Designator'),
    ('work', r'JobDriver|WorkGiver|JobGiver|ThinkNode|Pawn_WorkSettings|Reservation|Toils_|'
             r'HaulAIUtility|StoreUtility|Pawn_JobTracker|WorkTypeDef|Pawn_PathFollower|PathFinder|'
             r'Pawn_DraftController|JobUtility|Pawn_CarryTracker|GenAI'),
    ('events', r'IncidentWorker|Storyteller|Quest|GameCondition|Raid|IncidentParms|LordJob|LordToil'),
    ('map', r'MapGenerator|GenStep|Planet\.World|WorldGen|Biome|TerrainGrid|SnowGrid|WeatherManager|'
            r'WorldLayer|MapParent|GenWorld|DeepResourceGrid|RoofGrid'),
    ('factions', r'Faction|Caravan|Trade|Tradeable|Settlement|Royal|Pawn_RoyaltyTracker|Goodwill'),
    ('looks', r'PawnRenderer|PawnGraphicSet|PawnRenderTree|PawnRenderNode|PawnRenderUtility|HairDef|'
              r'StylingStation|HeadType|BodyType|Portrait|AlienPartGenerator'),
    ('performance', r'TickManager|Profile\.MemoryUtility|GenClosest|RegionTraverser|ListerThings|'
                    r'Verse\.Map\.MapUpdate|DynamicDrawManager|MapDrawer|SectionLayer|GraphicDatabase|'
                    r'RealTime|Verse\.Root|DeepProfiler|GenTicks|TickList|LongEventHandler'),
    ('animals', r'Animal|Pawn_TrainingTracker|Trainable|Tame|Wildlife|Nuzzle'),
    ('storage', r'StorageSettings|ThingFilter|Building_Storage|SlotGroup|Zone_Stockpile|HaulDestination'),
    ('production', r'Bill|RecipeWorker|Building_WorkTable|GenRecipe|PowerNet|CompPower|PowerConnection|'
                   r'WindTurbine|CompDeepDrill|Refuelable'),
    ('research', r'Research'),
    ('vehicles', r'Vehicle|Gravship'),
    ('sound', r'Music|Sound'),
    ('food', r'Plant|Ingest|Food|Nutrition|Hunger|Need_Food|Cook|Meal'),
]
HARMONY_RX = [(t, re.compile(rx)) for t, rx in HARMONY]

TYPES = [
    ('ui', r'(^|\.)(MainTabWindow|Dialog_|ITab_|Alert_|PawnColumnWorker_|MainButtonWorker|Window_)'),
    ('work', r'(^|\.)(JobDriver_|WorkGiver_|JobGiver_|ThinkNode_)'),
    ('events', r'(^|\.)(IncidentWorker_|QuestNode_|StorytellerComp_|GameCondition_)'),
    ('map', r'(^|\.)(GenStep_|BiomeWorker_|WorldGenStep_|TileMutatorWorker)'),
    ('social', r'(^|\.)(ThoughtWorker_|InteractionWorker_|PreceptComp|RitualOutcome|MentalState_)'),
    ('medical', r'(^|\.)(Recipe_|HediffComp_|Hediff_)'),
    ('weapons', r'(^|\.)(Verb_|Projectile_|DamageWorker_)'),
]
TYPES_RX = [(t, re.compile(rx)) for t, rx in TYPES]


def layer2_code(h):
    if not h:
        return []
    score = collections.Counter()
    why = collections.defaultdict(collections.Counter)
    targets = sorted({(a, b) for a, b in h.get('harmony') or [] if a})
    for (typ, meth) in targets:
        full = typ + '.' + meth
        for tag, rx in HARMONY_RX:
            if rx.search(full):
                score[tag] += 1
                why[tag][typ.split('.')[-1]] += 1
                break
    for typ in h.get('types') or []:
        for tag, rx in TYPES_RX:
            if rx.search(typ):
                score[tag] += .5
                why[tag][typ.split('.')[-1].split('_')[0] + '_'] += 1
                break
    total = sum(score.values())
    out = []
    if total:
        top = max(score.values())
        for tag, sc in sorted(score.items(), key=lambda x: (-x[1], x[0]))[:3]:
            need = 2 if total >= 4 else 1
            if sc >= need and sc >= .35 * top and sc >= .2 * total:
                out.append((tag, 2, round(sc, 1), 'code: ' + ','.join(k for k, _ in why[tag].most_common(3))))
    return out[:2]


# ---------------------------------------------------------------- Layer 2: text
TEXT = [(x['tag'], x['re']) for x in DATA['text']]
TEXT_RX = [(t, re.compile(rx, re.I)) for t, rx in TEXT]


def layer2_text(name, desc, limit):
    """Tags from the Mod's name (always) and description head (only when limit > 0)."""
    out, seen = [], set()
    for tag, rx in TEXT_RX:
        if rx.search(name):
            out.append((tag, 2, 2, 'name'))
            seen.add(tag)
    if limit:
        head = desc[:limit]
        for tag, rx in TEXT_RX:
            if tag in seen:
                continue
            hits = len(rx.findall(head))
            if hits >= 2:
                out.append((tag, 2, hits, 'description'))
    return out


def tag_mod(m, h, dependents):
    tags = layer1(m, dependents)
    have = {t[0] for t in tags}
    code_only = not m['defs'] and m['kinds'] & HAS_DLL
    patches_only = not m['defs'] and not m['kinds'] & HAS_DLL and m['kinds'] & HAS_DEFS_PATCH
    lang_only = not m['defs'] and not m['kinds'] & (HAS_DLL | HAS_DEFS_PATCH) and m['kinds'] & HAS_LANG
    if 'Translation' in m.get('steam_tags', []) and not m['defs'] and not m['kinds'] & HAS_DLL and 'translation' not in have:
        tags.append(('translation', 2, 1, 'Steam tag'))
        have.add('translation')
    if m['kinds'] & HAS_DLL and not [t for t in tags if t[0] != 'framework']:
        for t in layer2_code(h):
            if t[0] not in have:
                tags.append(t)
                have.add(t[0])
    # Text: the name always; the description head only for code-only and patch-only Mods.
    limit = 600 if (code_only or patches_only or not tags) else 0
    for t in layer2_text(m['name'], m['desc'], limit):
        if t[0] in have:
            continue
        if t[0] == 'translation' and (m['defs'] or m['kinds'] & HAS_DLL):
            continue  # content Mods that mention translations
        if t[0] == 'compat' and m['defs'] and t[3] != 'name':
            continue
        tags.append(t)
        have.add(t[0])
    if patches_only and not have:
        tags.append(('balance', 2, 1, 'patches only'))
    if lang_only:
        tags = [t for t in tags if t[0] in ('translation', 'compat')] or tags
    return tags[:4]


def main():
    mods_path, harmony_path, out_path = sys.argv[1:4]
    mods = [json.loads(l) for l in open(mods_path, encoding='utf8')]
    harm = {}
    for l in open(harmony_path, encoding='utf8'):
        h = json.loads(l)
        harm[h['pkg']] = h
    dependents = collections.Counter()
    for m in mods:
        for r in set(m['requires']):
            if r != m['pkg'] and r != 'brrainz.harmony':
                dependents[r] += 1
    with open(out_path, 'w', encoding='utf8') as w:
        for m in mods:
            tags = tag_mod(m, harm.get(m['pkg']), dependents[m['pkg']])
            w.write(json.dumps({'pkg': m['pkg'], 'name': m['name'], 'ws': m['ws'], 'usage': m['usage'],
                                'kinds': m['kinds'], 'ndefs': sum(m['defs'].values()),
                                'code_only': bool(not m['defs'] and m['kinds'] & HAS_DLL),
                                'tags': tags}, ensure_ascii=False) + '\n')


if __name__ == '__main__':
    main()
