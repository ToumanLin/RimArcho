package view

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Can it run (16 §5): what the player can act on, grouped by where the problem is, each item one
// sentence in plain words with the actions that fix it. No problem codes and no #refs appear
// here: they stay in the technical information, the CLI and MCP. The top bar's number is
// the number of counted items (16 §2.2).

// Groups, in screen order (16 §2.4).
const (
	GroupList = iota
	GroupDeps
	GroupConflict
	GroupLastRun
	GroupConfirm
	GroupHidden
)

// GroupTitles are the groups' headings (English; T translates them).
var GroupTitles = []string{"this list", "Missing dependencies", "conflicts", "Last run", "Needs your answer", "Hidden mods", "this run"}

// Action kinds. An action is data; each interface binds it to a key or a button.
const (
	ActLocateDirectory = "locate-directory" // Refs[0]: managed directory ID; Lines[0]: old path; Lines[1:]: the Game Configs it moves (a shared game folder)
	ActSort            = "sort"             // open the sort preview (S)
	ActSave            = "save"             // open the save preview (w)
	ActMove            = "move"
	ActEnable          = "enable"           // Refs
	ActUseInstalled    = "use-installed"    // Refs: package IDs, bound in place as one undo step
	ActDisable         = "disable"          // Refs
	ActChooseDisable   = "choose-disable"   // pick one of Options, then disable its Refs
	ActStandIn         = "stand-in"         // pick one of Options: a replaces rule, Refs = [mod, pkg:<id>] (08 §2.1)
	ActOpenURL         = "open-url"         // URL in the browser
	ActProblem         = "problem"          // focused problem, Problem: p:ref
	ActView            = "view"             // read-only command text: Argv
	ActGameLog         = "game-log"         // GUI: Player.log and cluster; TUI: Argv
	ActList            = "list"             // show Title and Lines
	ActFold            = "fold"             // show / hide the item's Parts
	ActIgnoreRule      = "ignore-rule"      // Rule (empty: nothing to ignore)
	ActRaiseRule       = "raise-rule"       // Refs: x, y: the player's rule "x after y" (GitHub #82)
	ActWeakRules       = "weak-rules"       // Refs: order.violated keys: the weaker preferences one by one
	ActLoadExternal    = "load-external"    // check out Version (confirm first)
	ActDismissConflict = "dismiss-conflict" // keep the workspace, ignore the outside change
	ActKeepOutside     = "keep-outside"     // keep the outside change that left mods out (droppedNeed)
	ActAnswer          = "answer"           // Question, Answer (confirm first)
	ActUnhide          = "unhide"           // Refs[0]: rename About.xml back (confirm first)
	ActUnpin           = "unpin"            // Refs[0]: restore the workshop copy (confirm first)
	ActTrash           = "trash"            // Refs[0]: folder to the recycle bin (confirm first)
	ActIgnore          = "ignore"           // Problem: keep as it is (ignore the problem)
	ActUnlinkPacks     = "unlink-packs"     // remove the packs' links from Mods/ (10 §3)
	ActRepairLinks     = "repair-links"
	ActSwap            = "swap"           // Refs[0] → Refs[1] in the plan (one undoable step)
	ActReplace         = "replace"        // Refs: enabled Mods, each replaced in place by its installed recommended replacement (one undoable step)
	ActSubscribe       = "subscribe"      // Refs: Workshop IDs to subscribe to (a background task)
	ActMoveLocked      = "move-to-locked" // Refs[0]: a Mods/ folder into the lock library (confirm first)
	ActTextures        = "textures"       // Refs: convert their textures to DDS again (confirm first)
	ActTexClean        = "textures-clean" // Refs: delete the DDS RimArcho wrote (confirm first)
	ActAddVersion      = "add-version"    // Refs[0]: the list's name, Refs[1]: a game version to allow (07 §1.6)
	ActManageLists     = "manage-lists"   // the list management page (16 §2.17); Argv: the CLI's view of it
	ActDismiss         = "dismiss"        // Refs: item IDs; hidden on Can it run until the item changes (16 §2.4)
	ActUndismiss       = "undismiss"      // Refs: item IDs; shown and counted again
	ActForgetRefused   = "forget-refused" // Refs: Workshop IDs whose refused resubscribe the player has seen
	ActUnsubscribe     = "unsubscribe"    // Refs[0]: a Workshop copy to unsubscribe from (confirm first)
)

// Option is one choice of a choose-disable action.
type Option struct {
	Label string   `json:"label"`
	Refs  []string `json:"refs"`
	Done  string   `json:"done"`
}

// Action is one way to handle an item.
type Action struct {
	ID    string `json:"id,omitempty"`
	After string `json:"after,omitempty"`
	Kind  string `json:"kind"`
	Key   string `json:"key"` // the TUI's key for it (16 §5)
	Label string `json:"label"`
	// Tip is the label said in full, for the tooltip (and an agent): a label stays a few words (#78).
	Tip string `json:"tip,omitempty"`
	// Done is what the status line says afterwards; Confirm, when set, is asked first
	// (16 §6: actions u cannot undo).
	Done    string   `json:"done,omitempty"`
	Confirm string   `json:"confirm,omitempty"` // the TUI's "press again" line
	Warn    string   `json:"warn,omitempty"`    // what a confirmation dialog says
	Undo    bool     `json:"undo,omitempty"`    // one workspace step: the status line offers u
	Refs    []string `json:"refs,omitempty"`
	Options []Option `json:"options,omitempty"`
	Title   string   `json:"title,omitempty"`
	// Wording: what Title was made from (a dismiss's), so the hidden item is said in the
	// language of the day (16 §2.14); nil when Title was not one text of its own.
	Wording *l10ndata.Wording `json:"wording,omitempty"`
	URL     string            `json:"url,omitempty"`
	Argv    []string          `json:"argv,omitempty"`
	Lines   []string          `json:"lines,omitempty"`
	Rule    string            `json:"rule,omitempty"`
	Version int               `json:"version,omitempty"`
	QID     int64             `json:"question,omitempty"`
	Answer  string            `json:"answer,omitempty"`
	Problem string            `json:"problem,omitempty"` // p:<ref> for ignore
	LogPath string            `json:"logPath,omitempty"`
	Cluster string            `json:"cluster,omitempty"`
	// Line: the cluster's normalised first line, for game-log actions whose cluster ids are
	// not the log page's (the running game's items).
	Line string `json:"line,omitempty"`

	GameVersion  string `json:"gameVersion,omitempty"`
	VersionMuted bool   `json:"versionMuted,omitempty"`

	LinkGroups []LinkGroup `json:"linkGroups,omitempty"`
}

// Need is one item of Can it run.
type Need struct {
	ID           string     `json:"id"`
	Target       string     `json:"target,omitempty"`
	RequiredBy   []ModOwner `json:"requiredBy,omitempty"`
	Group        int        `json:"group"`
	Section      int        `json:"section"` // the section it is shown in (SectionOf, 16 §2.4)
	Phase        string     `json:"phase,omitempty"`
	PhaseHeading string     `json:"phaseHeading,omitempty"`
	Text         string     `json:"text"` // one sentence (the TUI's line)
	// Title and Why are the GUI card's bold line and its plain explanation (Title empty:
	// the card shows Text); Evidence is where the claim comes from.
	Title    string    `json:"title,omitempty"`
	Why      string    `json:"why,omitempty"`
	Evidence *Evidence `json:"evidence,omitempty"`
	Actions  []Action  `json:"actions"`
	Counted  bool      `json:"counted"` // in the top bar's number; false for the folded stale log
	// Dismissed: the player dismissed it (ActDismiss, 16 §2.4): shown under worth knowing,
	// not counted on the page; the launch's question and the row marks still have it.
	Dismissed bool `json:"dismissed,omitempty"`
	// DismissKey: what, besides its code, Mods, status and its actions' references, tells this
	// item apart in no language (dismissKey); a change of it shows a dismissed item again.
	DismissKey string `json:"-"`
	// undo is the item's place before playersChoice dismissed it, to put it back.
	undo *needPlace
	// Logged: the last run showed it: a may-cause-errors item its errors moved to handle
	// before launch, or a patch whose failure it logged. The line draws the log mark.
	Logged bool `json:"logged,omitempty"`
	// Errors: a last-run item's error messages (its title's "N errors"), which the Launch
	// page's last game line adds up (LastRunErrors); on a running game's item, its lines
	// (Live.Errors and Live.Warnings add them up).
	Errors int      `json:"errors,omitempty"`
	Mods   []string `json:"mods,omitempty"`
	Status int      `json:"status"` // StatusErr, StatusWarn, StatusLog or StatusHint for the row icon
	Dim    bool     `json:"dim,omitempty"`
	// DataMod: the item rests on shared-log data or the replacement library (EvCorpus,
	// EvCommunity), and this is its Mod's packageId: the item offers "Data is outdated"
	// besides "This is wrong" (16 §2.4, §2.14).
	DataMod string `json:"dataMod,omitempty"`

	Content *NeedContent `json:"content,omitempty"`

	// A folded item stands for several findings one action resolves (16 §5): its parts
	// are shown on demand; every mod in Mods gets the row icon.
	Parts []string `json:"parts,omitempty"`
	Fold  bool     `json:"fold,omitempty"`

	LinkGroups []LinkGroup `json:"linkGroups,omitempty"`

	// Kind is the kind of problem it stands for (a problem code, or "" for the page's own
	// items). The GUI keeps a resolved item in place only when no item of the same kind
	// took its place (16 §5: done items).
	Kind string `json:"kind,omitempty"`
	// Also: lines about what merged into this item (weak order preferences, cycles: 16 §5).
	Also []string `json:"also,omitempty"`
	// Into: the item this one is shown inside on Can it run (its ID); the editor's panel and
	// the CLI still list it on its own.
	Into string `json:"into,omitempty"`
	// Related: items of the other column about the same mod (16 §5: the columns point at
	// each other).
	Related []Related `json:"related,omitempty"`
	// RunErrors: the errors the last run logged for the Mods this item is about (its
	// related last-run groups, or a Logged item's Mods): the log mark on its line (16 §2.4).
	RunErrors int `json:"runErrors,omitempty"`
	// Bars: the GUI draws these in place of the sentences they name (RAM / VRAM, 16 §7
	// principle 9) and shows BarsWhy, the rest of Why. Text and Why keep every sentence.
	Bars    []MemoryBar `json:"bars,omitempty"`
	BarsWhy string      `json:"barsWhy,omitempty"`
	// BarsNote: what the rail shows, muted, under the bars when memory fits (BarsWhy is
	// shown only when it is tight, and holds these too): the last run's figures and that
	// RAM waits for a running game to exit.
	BarsNote string `json:"barsNote,omitempty"`
	// Counts: a last-run group's occurrences by kind, drawn in place of Why (V3)
	Counts *CountBar `json:"counts,omitempty"`

	rank int    // order within the group (16 §5's order)
	code string // the problem code it stands for (LaunchHint)

	linkProblems []*app.Problem // original subjects and targets, retained through folding for name links
	// claims: the findings' own sentences, kept when fill drops linkProblems; a
	// wrong-diagnosis report quotes them (feedbackFinding, GitHub #59)
	claims     []string
	rowReasons map[string]Reason
	// the last run's errors by class and the most frequent one, for the run summary (runSummary)
	runKinds   map[string]int
	runSample  string
	runSampleN int
	runFix     string            // what the player installs so the game starts (installPackage)
	runWarns   int               // the last run's warnings this item names (its title's "N warnings")
	refReasons map[string]Reason // by a missing entry's pkg: ref (16 §5 row icons)
}

// NeedFold is a list of sentences behind a line, each with its Mods' links.
type NeedFold struct {
	Line    string       `json:"line"`
	Parts   []string     `json:"parts"`
	Content [][]NeedPart `json:"content,omitempty"`
	// Keys: each part's order.violated key, for WeakRules (GitHub #82).
	Keys []string `json:"keys,omitempty"`
}

// Needs is the screen's content and what it means for the rest of the interface.
type Needs struct {
	Memory      *app.MemoryAssessment `json:"memory,omitempty"`
	Environment string                `json:"environment,omitempty"`
	Plan        int64                 `json:"plan,omitempty"`
	ListVersion string                `json:"listVersion,omitempty"`
	Sequence    uint64                `json:"sequence"`
	Revision    string                `json:"revision,omitempty"`
	Updating    bool                  `json:"updating"`
	Error       string                `json:"error,omitempty"`
	Items       []Need                `json:"items"`
	Status      map[string]int        `json:"status"` // each mod's row icon
	// Reasons say why a row has its icon: the items behind it, worst first (16 §4.2: the
	// badge's hover / pinned popover).
	Reasons ReasonMap `json:"reasons,omitempty"`
	Count   int       `json:"count"` // the top bar's number
	Never   bool      `json:"never"` // the mods' files were never checked
	Stale   bool      `json:"stale"` // the files changed since the last check
	// Checked is when the shown check of the files ran ("last checked …"; "" never): the
	// page shows the last result with its age and reruns only on check again (16 §8.9).
	Checked string `json:"checked,omitempty"`
	// Launch is the most likely trouble of a launch (app.LaunchChecks among the counted
	// items), for the launch page's tab and the TUI's launch line (16 §2.3); nil when none.
	Launch *LaunchHint `json:"launch,omitempty"`
	// LastRun says which run wrote the last-run log: "the list · Sep 29 19:41" or
	// "pack X · …" (10 §3: a pack's errors are not the list's).
	LastRun    string `json:"lastRun,omitempty"`
	LastRunDay string `json:"lastRunDay,omitempty"` // its day: "Oct 21"
	// LastRunPending: that log is not analysed yet, so its errors are not counted.
	LastRunPending bool   `json:"lastRunPending,omitempty"`
	LogPending     bool   `json:"-"`
	LastRunNotice  string `json:"lastRunNotice,omitempty"`
	LastRunTrimmed bool   `json:"lastRunTrimmed,omitempty"`
	// MissingLog explains why no clean last-run verdict is available.
	MissingLog string `json:"missingLog,omitempty"`
	// Elsewhere: what is not on Can it run but handled on another page (SectionElsewhere),
	// one line each at the bottom of the page (16 §2.4).
	Elsewhere []Elsewhere `json:"elsewhere,omitempty"`
	// LastSave is Before you start's first card: whether the save the last run loaded
	// loads with this list (16 §2.4); nil when no run names a save.
	LastSave *LastSaveView `json:"lastSave,omitempty"`
	// Run is the last run in short, for the page's last-run block (16 §2.4): its errors
	// and the Mods with the most. The game log lists them all.
	Run *RunSummary `json:"run,omitempty"`
	// Corpus is the shared-log data the corpus items use (05 §4.6), a chip in the head.
	Corpus *CorpusChip `json:"corpus,omitempty"`
	// Lag is the rail's "What slows your game" card (19 §10): the newest lag analysis.
	Lag *LagView `json:"lag,omitempty"`
	// LagSave: the save Analyse loads: LastSave's, else the Game Config's newest one, so a
	// run that loaded no save does not take the button away; "" it has no save.
	LagSave string `json:"lagSave,omitempty"`
}

// LastSaveView is the save the last run loaded, checked against the list as it is now
// (app.LastLoadedSave, 12 §4.3): its verdict and the rows that need attention.
type LastSaveView struct {
	Ref     string   `json:"ref"`
	Name    string   `json:"name"`
	Colony  string   `json:"colony,omitempty"`
	Loaded  string   `json:"loaded,omitempty"` // when it was loaded: "Oct 28 18:13"
	Saved   string   `json:"saved,omitempty"`  // a chosen save: when it was written
	Level   string   `json:"level"`            // "" loads, warning, error, writing
	Verdict string   `json:"verdict"`
	Lines   []string `json:"lines,omitempty"` // the warning and error rows' headings, LastSaveLines at most
	More    int      `json:"more,omitempty"`  // rows not in Lines
	Command string   `json:"command"`         // the archo command that shows the whole check
	// Gone: the run named a save (or the player chose one) that is no longer there.
	Gone bool `json:"gone,omitempty"`
	// Chosen: the player chose this save ("save") or its colony ("colony") on Saves
	// (12 §4.8); "" it is the save the last run loaded. Title is the card's heading.
	Chosen string `json:"chosen,omitempty"`
	Title  string `json:"title"`
	// Unseen: the save is in another Game Config's (or a pack's) Saves folder, so the game
	// started with this config does not list it: the sentence saying so.
	Unseen string `json:"unseen,omitempty"`

	savedAt time.Time // when the file was written
}

// LastSaveLines is how many rows the last save's card names.
const LastSaveLines = 3

// lastSaveView checks the save the newest run loaded against st's list (nil: none named,
// or it could not be checked).
func lastSaveView(a *app.App, st *app.LoadoutState, runs []*app.LogRun) *LastSaveView {
	if c, ch, err := a.ChosenSave(st); err == nil && ch != nil {
		v := &LastSaveView{Chosen: ch.Kind}
		if ch.Kind == app.ChooseColony {
			v.Title = Tf("Newest save of %s", ch.Name)
		} else {
			v.Title = T("Chosen save")
		}
		if c == nil {
			v.Name, v.Gone = ch.Name, true
			v.Verdict = T("No longer in its Saves folder")
			return v
		}
		fillLastSave(v, c)
		if t := c.Save.ModTime; !t.IsZero() {
			v.Saved = ShortDate(t) + " " + t.In(a.Loc).Format("15:04")
		}
		if !c.Save.SeenBy(st.Ix.Env) {
			v.Unseen = UnseenText(c.Save.Folder, st.Ix.Env.Name)
		}
		return v
	}
	c, run, err := a.LastLoadedSave(st, runs)
	if err != nil || run == nil {
		return nil
	}
	v := &LastSaveView{Title: T("Your last save")}
	at := run.ModTime
	for _, p := range run.Marks {
		if p != nil && p.Name == "save" && !p.At.IsZero() {
			at = p.At
		}
	}
	if !at.IsZero() {
		v.Loaded = ShortDate(at) + " " + at.In(a.Loc).Format("15:04")
	}
	if c == nil {
		v.Name, v.Gone = shownSave(run.LastSave()), true
		v.Verdict = T("No longer in the Saves folder")
		return v
	}
	fillLastSave(v, c)
	return v
}

func fillLastSave(v *LastSaveView, c *app.SaveCheck) {
	d := SaveDetailOf(c, false, true)
	v.Ref, v.Name, v.Colony, v.Level, v.Verdict = d.Ref, d.Name, d.Colony, d.Level, d.Verdict
	v.Command = "saves show " + d.Ref
	v.savedAt = c.Save.ModTime
	for _, is := range d.Issues {
		if is.Level != app.LevelError && is.Level != app.LevelWarning {
			continue
		}
		if len(v.Lines) == LastSaveLines {
			v.More++
			continue
		}
		line := is.Head
		if is.Kind == app.IssueUpdateRemoved { // the row's head is only the Mod's name
			line = is.Title
		}
		v.Lines = append(v.Lines, line)
	}
}

// UnseenText says a save in folder f is not listed by the game started with cur (a Game
// Config, or "pack X"; 12 §4.8): the folder is another config's, or a pack's.
func UnseenText(f *app.SaveFolder, cur string) string {
	return Tf("In the Saves folder of %s: the game started with %s does not list it", FolderOwner(f), cur)
}

// FolderOwner names who saves in a Saves folder: "pack X", the Game Configs using it
// ("A, C"), or that none does any more.
func FolderOwner(f *app.SaveFolder) string {
	if f.Pack != "" {
		return Tf("pack %s", f.Pack)
	}
	var names []string
	for _, e := range f.Envs {
		names = append(names, e.Name)
	}
	if len(names) == 0 {
		return T("No game config saves here")
	}
	return strings.Join(names, ", ")
}

// Related points at an item of the other column: its ID and a line naming it.
type Related struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Elsewhere is one line at the bottom of Can it run: how many items another page handles.
// Page is "library" (Query: the search it opens with) or "textures".
type Elsewhere struct {
	Page  string `json:"page"`
	Count int    `json:"count"`
	Text  string `json:"text"`
	Query string `json:"query,omitempty"`
}

// Reason is one item behind a row's status icon: its status, its one-line text and the
// same actions Can it run offers for it (the pinned popover's buttons, 16 §4.2).
type Reason struct {
	Content  *NeedContent `json:"content,omitempty"`
	Evidence *Evidence    `json:"evidence,omitempty"`

	Status  int    `json:"status"`
	Text    string `json:"text"`
	Why     string `json:"why,omitempty"`
	Section int    `json:"section"`
	// Mark is the kind of problem (Mark*, markOf): the shape of its mark at the right of
	// the row; "" draws the status's own icon (16 §7).
	Mark    string   `json:"mark,omitempty"`
	Actions []Action `json:"actions,omitempty"`
	// shared: 1 + the index of the item whose rows all carry this reason (indexNeeds), 0
	// for a row's own; ReasonMap sends a shared reason once
	shared int
}

// BuildNeeds turns the problem set and the environment's open questions into items, and
// counts them (16 §7, §4.2, §7).
func BuildNeeds(a *app.App, st *app.LoadoutState, ps *app.ProblemSet) *Needs {
	defer sayingWordings()() // what each item says, for its I (16 §2.14)
	n := &Needs{Status: map[string]int{}, Reasons: map[string][]Reason{}, Corpus: corpusChip(a)}
	n.Never = ps.Analysis == nil || ps.Analysis.Run == nil
	n.Stale = !n.Never && !ps.Analysis.Fresh
	if !n.Never {
		n.Checked = lastChecked(a, ps.Analysis.Run.Finished)
	}
	if st == nil {
		return n
	}
	missing := a.MissingMods(st)
	n.Items = append(mergeDependencies(st, buildItems(a, st, ps, missing)), directoryNeeds(a)...)
	n.Items = append(n.Items, linkNeeds(a, ps.GameLinks)...)
	n.Items = append(n.Items, resubscribeNeeds(a, st)...)
	if ref := a.WorkshopRecoverySource(); ref != "" {
		warn := T("Exit Steam and RimWorld first. Verify local files and rebuild Steam's installation list? The original list will be backed up.")
		title := T("Steam lists no installed Workshop mods")
		n.Items = append(n.Items, Need{Group: GroupConfirm, code: "workshop.emptyInstalled", Actions: []Action{{Kind: TaskRecovery, Label: TaskTitle(TaskRecovery), Key: "r", Confirm: warn, Warn: warn, Refs: []string{ref}}}, Title: title, Text: title,
			Why: T("Subscribed mod files are still on disk. Check Steam Downloads, then scan again when Steam finishes."), Status: StatusWarn, Counted: true})
	}
	capacity := a.CachedMemoryAssessment(st)
	n.Memory = &capacity
	n.Items = append(n.Items, MemoryNeed(capacity, st.Plan.ID))
	var names *needNameIndex
	if len(n.Items) > 0 {
		names = newNeedNames(a, st, missing)
	}
	for i := range n.Items {
		if n.Items[i].code != "memory.capacity" {
			n.Items[i].Section = sectionFor(&n.Items[i])
			if n.Items[i].Section == SectionErrors {
				n.Items[i].Counted = false // nothing confirms it (promoteLogged counts it again)
			}
			if n.Items[i].Status == StatusHint && !n.Items[i].Counted {
				n.Items[i].Section = SectionHint // a quiet hint is worth knowing, not a break
			}
		}
		n.Items[i].Kind = n.Items[i].code
		if ev := n.Items[i].Evidence; ev != nil && ev.Kind == EvCorpus {
			// what shared logs taught: a hint, not counted; on Can it run it is worth knowing (16 §5)
			n.Items[i].Status = StatusHint
			n.Items[i].Counted = false
			if n.Items[i].Section <= SectionErrors {
				n.Items[i].Section = SectionHint
			}
		}
		offerChoice(&n.Items[i]) // before fill, which lets the item's problems go
		names.fill(&n.Items[i])
		identifyNeed(&n.Items[i])
		n.Items[i].DataMod = dataMod(st, &n.Items[i])
	}
	n.Items = promoteLogged(n.Items, func(id string) string { return TokName(st, finding.Inst(id)) })
	mergeIntoSort(n.Items)
	playersChoice(a, n.Items)
	currentLinksFirst(n.Items, st.Ix.Env.GameRoot)
	sort.SliceStable(n.Items, func(i, j int) bool {
		if n.Items[i].Section != n.Items[j].Section {
			return n.Items[i].Section < n.Items[j].Section
		}
		return n.Items[i].Status != StatusHint && n.Items[j].Status == StatusHint
	})
	relateNeeds(n.Items)
	n.Run = runSummary(n.Items, func(id string) string { return TokName(st, finding.Inst(id)) })
	staleRun(a, st, ps, n)
	n.Lag = lagView(a, st, n.Memory)
	n.Elsewhere = elsewhere(n.Items)
	n.Launch = launchHint(n.Items)
	for _, r := range ps.Logs {
		n.LogPending = n.LogPending || r.Pending
		if r.Stale() || r.ModTime.IsZero() {
			continue
		}
		when := ShortDate(r.ModTime) + " " + r.ModTime.In(a.Loc).Format("15:04")
		n.LastRunDay = ShortDate(r.ModTime)
		n.LastRunPending = r.Pending
		n.LastRunNotice, n.LastRunTrimmed = logCoverage(r.OmittedBytes, r.Trimmed), r.Trimmed && r.OmittedBytes > 0
		if pack := a.RunOfLog(st.Ix.Env.ID, r.ModTime); pack != "" {
			n.LastRun = Tf("pack %s", pack) + "  " + when
		} else {
			n.LastRun = T("the list") + "  " + when
		}
		break
	}
	if n.LastRun == "" && st.Ix.Env.UserDataRoot != "" {
		cur, prev := a.LogPaths(st)
		// a log only another game version wrote is no run of this one: say the log was not
		// found rather than leave Launch's last game line empty (release 1.1.4 VM round)
		other := len(ps.Logs) > 0
		for _, r := range ps.Logs {
			other = other && r.OtherGame
		}
		if cur == "" && prev == "" || other {
			path := filepath.Join(st.Ix.Env.UserDataRoot, "Player.log")
			same := env.PathKey(a.DefaultUserData(st.Ix.Env.GameRoot)) == env.PathKey(st.Ix.Env.UserDataRoot)
			if same {
				path = a.DefaultLogPath(st.Ix.Env)
			}
			// Never launched from RimArcho and no log at all: it has no last run, not a
			// missing log (16 §5). A Game Config with saves of its own runs only from
			// RimArcho; the default folder of a game never started (a new player, VM
			// 2026-11-23) has no Player.log either, since the game never deletes its own.
			if a.Store.LastLaunch(st.Ix.Env.ID).IsZero() {
				n.MissingLog = T("Not launched yet")
			} else {
				n.MissingLog = Tf("The last run's log was not found: %s", path)
			}
		}
	}
	n.LastSave = lastSaveView(a, st, ps.Logs)
	if n.Lag != nil && n.Lag.Supported {
		if n.LastSave != nil && !n.LastSave.Gone {
			from := T("Loaded last")
			if n.LastSave.Chosen != "" {
				from = n.LastSave.Title
			}
			n.LagSave, n.Lag.SaveFrom = n.LastSave.Name, lagSaveFrom(a, from, n.LastSave.savedAt)
		} else {
			n.Lag, n.LagSave = LagNewest(a, st, n.Lag)
		}
	}
	indexNeeds(n)
	return n
}

func indexNeeds(n *Needs) {
	n.Status = map[string]int{}
	n.Reasons = map[string][]Reason{}
	n.Count = 0
	n.Launch = launchHint(n.Items)
	// Count actionable problems; also retain uncounted corpus hints on rows (16 §5).
	for i, it := range n.Items {
		// (and what may cause errors: a Mod's row keeps its version or replacement mark)
		if !it.Counted && !it.Dismissed && it.Status != StatusHint && it.Section != SectionErrors {
			continue // (a dismissed item keeps its row marks, 16 §2.4)
		}
		// Hidden mods are housekeeping, not something that stops the game: they are listed
		// on the page but not counted in the sidebar's number (16 §2.1). The last run's
		// errors are the game log's (16 §2.10): the number is what to handle before playing.
		if it.Counted && it.Group != GroupHidden && it.Section != SectionRun {
			n.Count++
		}
		icons := it.Mods
		if !it.Fold && len(icons) > 1 {
			icons = icons[:1] // the subject; the others are what it needs or conflicts with
		}
		text := it.Title
		if text == "" {
			text = it.Text
		}
		var common Reason
		if len(it.rowReasons) == 0 {
			common = Reason{Status: it.Status, Text: text, Why: it.Why, Content: reasonContent(it), Evidence: it.Evidence, Section: it.Section, Actions: popActions(it.Actions), shared: i + 1}
		}
		// A row that only lacks the game's version gets the quiet version icon, so the rows
		// that need something done stand out (16 §5); the item itself stays a warning.
		rowStatus := it.Status
		if it.code == "version.unsupported" {
			rowStatus = StatusVersion
		}
		// A last run's Mod that logged only warnings (a failed patch, a missing reference)
		// draws the log mark in the warning colour: its label and every page call those lines
		// warnings (VM round W2 2026-12-11: a red mark beside "10 warnings").
		if it.Status == StatusLog && it.Group == GroupLastRun && it.Errors == 0 && it.runWarns > 0 {
			rowStatus = StatusWarn
		}
		mark := markOf(&n.Items[i])
		for _, id := range icons {
			if n.Status[id] == StatusNone || rowStatus > n.Status[id] {
				n.Status[id] = rowStatus
			}
			r := common
			if own, ok := it.rowReasons[id]; ok {
				r = own
				r.Section = it.Section
			}
			r.Status, r.Mark = rowStatus, mark
			n.Reasons[id] = append(n.Reasons[id], r)
		}
		// rows with no installed mod (missing list entries) are keyed by their pkg: ref
		for ref, r := range it.refReasons {
			r.Section = it.Section
			if r.Mark == "" {
				r.Mark = mark
			}
			n.Reasons[ref] = append(n.Reasons[ref], r)
		}
	}
	for _, rs := range n.Reasons {
		sort.SliceStable(rs, func(i, j int) bool { return rs[i].Status > rs[j].Status })
	}
}

// packLinksNeed: a pack's links left in Mods/ (10 §3). Launching from RimArcho removes
// them anyway, so it is something to decide, not something that breaks the game: in
// for you to confirm, with one action that removes only the links (no confirmation: launching the
// pack makes them again).
func packLinksNeed(p *app.Problem) Need {
	var packs []string
	for _, s := range p.Subjects {
		if n, ok := strings.CutPrefix(s, "pack:"); ok {
			packs = append(packs, n)
		}
	}
	name := strings.Join(packs, ", ")
	if name == "" {
		name = "?"
	}
	var src []string
	for _, e := range p.Evidence {
		src = append(src, Text(e.Text))
	}
	act := Action{Kind: ActUnlinkPacks, Key: "X", Label: T("Remove the links"), Done: Tf("The links of pack %s are out of Mods/", name)}
	n := Need{Group: GroupConfirm, rank: -1, Counted: true, Status: StatusWarn, Actions: []Action{act},
		Text:     Tf("Pack %s left its links in Mods/; a game started from Steam loads the pack's copies", name),
		Title:    Tf("Pack %s left its links in Mods/", name),
		Why:      T("A game started from Steam, not from RimArcho, loads the pack's copies instead of this list's mods. Launching from RimArcho removes them; launching the pack makes them again."),
		Evidence: evidence(EvInferred, strings.Join(src, ", "))}
	if p.Key == "duplicate" {
		// Next to other copies of the same mods: the game reports an error at every start
		// from Steam, so it is one that breaks the game.
		n.Group, n.rank, n.Status = GroupList, 3, StatusErr
		n.Title = Tf("Pack %s's links put mods twice in Mods/", name)
		n.Text = Tf("Pack %s left its links in Mods/ next to other copies of the same mods; the game reports an error for each", name)
		n.Why = T("A game started from Steam finds two folders with one packageId, reports an error and ignores one. Launching from RimArcho removes the links; launching the pack makes them again without the duplicates.")
	}
	if p.Key == "running" {
		n.Status = StatusErr
		n.Text = Tf("The game is running with pack %s's copies: it was not started from RimArcho", name)
		n.Title = Tf("The game is running with pack %s's copies", name)
		n.Why = T("It was started from Steam while the pack's links were in Mods/, so it loaded the pack's copies. Close the game, then remove the links.")
	}
	return n
}

// modsDuplicateNeed: two folders of one packageId in Mods/ (09 §3). The one action never
// moves a folder RimArcho did not make: it uses the copy in Mods/ instead of RimArcho's link,
// or takes the linked mod out of the plan; with only the player's folders it says what to do.
func modsDuplicateNeed(st *app.LoadoutState, p *app.Problem, ids []string) Need {
	pkg := p.Key
	var where []string
	for _, e := range p.Evidence {
		// "Mods/<name> (<who made it>)": the part in brackets in the UI language
		t := e.Text
		if i := strings.LastIndex(t, " ("); i > 0 && strings.HasSuffix(t, ")") {
			t = t[:i] + " (" + T(t[i+2:len(t)-1]) + ")"
		}
		where = append(where, t)
	}
	// A warning, not a refusal: the game starts and uses the first copy (GitHub #50).
	n := Need{Group: GroupList, rank: 3, Counted: true, Status: StatusWarn, Mods: ids,
		Title:    Tf("Mods/ holds %s twice", TokName(st, "pkg:"+pkg)),
		Text:     Tf("The game finds %d copies of %s in Mods/. It reports an error and uses only one.", len(where), TokName(st, "pkg:"+pkg)),
		Evidence: evidence(EvInferred, strings.Join(where, ", "))}
	var move *Action
	sgs := p.Suggestions
	if len(sgs) > 0 && strings.HasPrefix(sgs[0], "archo library move-to-locked ") {
		tok := strings.TrimPrefix(sgs[0], "archo library move-to-locked ")
		name := TokName(st, tok)
		move = &Action{Kind: ActMoveLocked, Key: "M", Label: T("Move into the backup library"), Refs: []string{TokRef(st, tok)},
			Confirm: T("Press M again to move the folder into the backup library"),
			Warn:    Tf("The folder of %s leaves Mods/ for the backup library. Lists that use it keep it through a link.", name),
			Done:    Tf("%s is in the backup library", name)}
		sgs = sgs[1:]
	}
	sg := ""
	if len(sgs) > 0 {
		sg = sgs[0]
	}
	f := strings.Fields(sg)
	switch {
	case len(f) == 4 && f[1] == "swap":
		from, to := f[2], f[3]
		n.Why = Tf("RimArcho links %s for this list, and Mods/ already has the same mod. Use the copy in Mods/ (the link goes the next time the list is saved).", TokName(st, from))
		n.Actions = []Action{{Kind: ActSwap, Key: "x", Label: T("Use the copy in Mods/"), Refs: []string{TokRef(st, from), TokRef(st, to)}, Undo: true,
			Done: Tf("The list uses the copy of %s in Mods/ (unsaved)", TokName(st, to))}}
	case len(f) == 3 && f[1] == "disable":
		n.Why = Tf("RimArcho links %s for this list, and Mods/ has another mod with the same packageId. Disable it, or move the folder out of Mods/.", TokName(st, f[2]))
		n.Actions = []Action{disable(st, f[2], T("Disable"))}
	default:
		n.Why = T("RimArcho did not make these folders and does not move them. Move all but one out of Mods/ by hand.")
		n.Actions = []Action{{Kind: ActList, Key: "enter", Label: T("See which"), Title: Tf("Mods/ holds %s twice", pkg), Lines: where}}
	}
	if move != nil {
		// move into the lock library first: the plain folder leaves Mods/, plans keep it (09 §3)
		n.Why = T("Moves the plain folder into the backup library. It leaves Mods/; lists that use it keep it through a link.")
		n.Actions = append([]Action{*move}, n.Actions...)
	}
	return n
}

// copyInTheWayNeed: a plain Mods/ folder holds the packageId of a Mod RimArcho would link
// for the list (09 §3). Saves and launches go on without the link and the game loads that
// folder: a warning handled before launch, whose first action moves the folder into the
// lock library when it can, so the list's copy is linked next time.
func copyInTheWayNeed(st *app.LoadoutState, p *app.Problem, ids []string) Need {
	folder := ""
	if len(p.Evidence) > 0 {
		folder = strings.TrimSuffix(p.Evidence[0].Text, " (a folder)")
	}
	name := TokName(st, p.Subjects[0])
	n := Need{Group: GroupList, rank: 3, Counted: true, Status: StatusWarn, Mods: ids,
		Title:    Tf("The game uses %s for %s", folder, name),
		Text:     Tf("%s holds another copy of %s. RimArcho does not link the list's copy, and the game loads that folder.", folder, name),
		Why:      T("Saving and launching go on. To play the list's copy, move the folder into the backup library."),
		Evidence: evidence(EvInferred, folder)}
	if len(p.Suggestions) > 0 {
		if tok, ok := strings.CutPrefix(p.Suggestions[0], "archo library move-to-locked "); ok {
			n.Actions = []Action{{Kind: ActMoveLocked, Key: "M", Label: T("Move into the backup library"), Refs: []string{TokRef(st, tok)},
				Confirm: T("Press M again to move the folder into the backup library"),
				Warn:    Tf("The folder of %s leaves Mods/ for the backup library. Lists that use it keep it through a link.", TokName(st, tok)),
				Done:    Tf("%s is in the backup library", TokName(st, tok))}}
		}
	} else {
		n.Why = T("RimArcho does not move this folder. Saving and launching go on, and the game loads it.")
	}
	return n
}

// monitorOtherNeed: an Archo Monitor link in Mods/ the list does not use (an older
// version, another home's). The game loads it instead of the list's Monitor until the next
// save or launch removes it (09 §3), so the one action is Save.
func monitorOtherNeed(_ *app.LoadoutState, p *app.Problem, ids []string) Need {
	link := "Mods/" + p.Key
	ev := link
	if len(p.Evidence) > 0 {
		ev = p.Evidence[0].Text
		link, _, _ = strings.Cut(ev, " → ")
	}
	return Need{Group: GroupList, rank: 3, Counted: true, Status: StatusWarn, Mods: ids,
		Title:    Tf("The game would load %s instead of the list's Archo Monitor", link),
		Text:     Tf("%s is an Archo Monitor link this list does not use. The game loads it instead of the list's copy.", link),
		Why:      T("Saving or launching the list removes the link."),
		Actions:  []Action{{Kind: ActSave, Key: "w", Label: T("Save")}},
		Evidence: evidence(EvInferred, ev)}
}

func questionNeed(st *app.LoadoutState, q *store.Question) Need {
	nm := func(id string) string { return TokName(st, finding.Inst(id)) }
	x, y := nm(q.InstanceID), nm(q.CandidateID)
	answer := func(key, label, ans, will, done, hint string) Action {
		// Merging or splitting lineages is not undone with u: confirm first (16 §6). The
		// confirmation says what will happen; the status line says what did.
		return Action{Kind: ActAnswer, Key: key, Label: label, QID: q.ID, Answer: ans, Done: done, Confirm: Tf("press %s again: %s", key, will), Warn: will + "\n" + hint + "\n" + T("This answer can't be undone with u"), Title: hint}
	}
	return Need{Group: GroupConfirm, Text: Tf("Is %s the same mod as %s?", x, y), Counted: true, Status: StatusWarn,
		Why:  cmds.IdentityHeadline(q.ComparisonSummary(), Tf),
		Mods: []string{q.InstanceID, q.CandidateID},
		Actions: []Action{
			answer("s", T("Same"), "same", Tf("%s and %s will be treated as one mod", x, y), Tf("%s and %s are one mod", x, y), T("Treat as one mod in lists and merge their change history")),
			answer("c", T("A copy"), "copy", Tf("%s will be recorded as a copy of %s", x, y), Tf("%s is a copy of %s", x, y), T("Keep two copies in lists with separate change histories · mod notes and tags are shared")),
			answer("u", T("Unrelated"), "unrelated", Tf("%s and %s will be recorded as unrelated", x, y), Tf("%s and %s are unrelated", x, y), T("Keep lists and histories separate and close this question")),
			{Kind: ActView, Key: "v", QID: q.ID, Label: T("Why this question?"), Argv: []string{"identity", "why", fmt.Sprintf("q:%d", q.ID)}},
		}}
}

// ---- actions ----

func sortAction() Action { return Action{Kind: ActSort, Key: "S", Label: T("Sort")} }

func unhide(st *app.LoadoutState, tok string) Action {
	name := TokName(st, tok)
	return Action{Kind: ActUnhide, Key: "R", Label: T("Unhide"), Refs: []string{TokRef(st, tok)},
		Confirm: T("press R again to rename About.xml.disabled back to About.xml"), Warn: Tf("RimArcho renames About.xml.disabled back to About.xml in %s", name),
		Done: Tf("%s is visible to the game again", name)}
}

func unpin(st *app.LoadoutState, tok string) Action {
	name := TokName(st, tok)
	return Action{Kind: ActUnpin, Key: "P", Label: T("Use the workshop version"), Refs: []string{TokRef(st, tok)},
		Confirm: T("press P again to unhide the workshop copy and use it"), Warn: Tf("RimArcho unhides the Workshop copy of %s and uses it instead of the backup version. The backup version stays on disk.", name),
		Done: Tf("The list now uses the Workshop version of %s (unsaved)", name)}
}

func trash(st *app.LoadoutState, tok string) Action {
	name := TokName(st, tok)
	return Action{Kind: ActTrash, Key: "D", Label: T("Move to the recycle bin"), Refs: []string{TokRef(st, tok)},
		Confirm: T("press D again to move the folder to the recycle bin"), Warn: Tf("The folder of %s moves to the recycle bin and can be restored from there.", name),
		Done: Tf("%s is in the recycle bin", name)}
}

func keepHidden(p *app.Problem) Action {
	return Action{Kind: ActIgnore, Key: "I", Label: T("Keep it hidden"), Problem: p.Ref, Done: T("Kept hidden · asked again if the mod changes")}
}

// resubscribeNeeds offers to subscribe again to the Workshop items an interrupted
// resubscribe left unsubscribed (16 §2.9): RimArcho closed, or Steam went away, between
// the unsubscribe and the subscribe.
func resubscribeNeeds(a *app.App, st *app.LoadoutState) []Need {
	out := refusedNeeds(a, st)
	items := a.ResubscribePending(st)
	if len(items) == 0 {
		return out
	}
	ids, names := make([]string, len(items)), make([]string, len(items))
	for i, it := range items {
		ids[i], names[i] = it.WorkshopID, it.Name
		if names[i] == "" {
			names[i] = it.WorkshopID
		}
	}
	title := T("A resubscribe was cut short")
	return append(out, Need{Group: GroupConfirm, Title: title, Text: title + ": " + strings.Join(names, ", "),
		Why:    T("RimArcho unsubscribed these Workshop mods to download them again, but closed or lost Steam before subscribing again; they are no longer subscribed") + ": " + strings.Join(names, ", "),
		Status: StatusWarn, Counted: true, Actions: []Action{subscribeAction(ids, T("Subscribe again"))}})
}

// refusedNeeds says, for each item Steam refused to subscribe again after a resubscribe,
// what happened and where the old copy went (11 §2.3): its Workshop page, and "Got it" to
// dismiss; no "Subscribe again", which Steam would refuse.
func refusedNeeds(a *app.App, st *app.LoadoutState) []Need {
	var out []Need
	for _, r := range a.RefusedResubscribes(st) {
		name := r.Name
		if name == "" {
			name = r.WorkshopID
		}
		title := Tf("Steam refused to subscribe to %s again", name)
		acts := []Action{
			{Kind: ActOpenURL, Key: "o", Label: T("Open the Workshop page"), URL: "https://steamcommunity.com/sharedfiles/filedetails/?id=" + r.WorkshopID},
			{Kind: ActForgetRefused, Key: "x", Label: T("Got it"), Refs: []string{r.WorkshopID}, Done: T("dismissed")},
		}
		out = append(out, Need{Group: GroupConfirm, Title: title, Text: title, Why: Text(r.Reason), Status: StatusWarn, Counted: true, Actions: acts})
	}
	return out
}

// subscribeAction subscribes to Workshop items (the interface asks Steam or SteamCMD).
func subscribeAction(ws []string, label string) Action {
	return Action{Kind: ActSubscribe, Key: "s", Label: label, Refs: ws, Argv: append([]string{"subscribe", "workshop"}, ws...),
		Done: Tf("Subscribing to %d mods in the background", len(ws))}
}

func viewAction(label string, argv ...string) Action {
	return Action{Kind: ActView, Key: "enter", Label: label, Argv: argv}
}

func enable(st *app.LoadoutState, tok string) Action {
	name := TokName(st, tok)
	return Action{Kind: ActEnable, Key: "space", Label: Tf("Enable %s", name), Refs: []string{TokRef(st, tok)}, Done: Tf("enabled %s", name)}
}

func disable(st *app.LoadoutState, tok, label string) Action {
	return Action{Kind: ActDisable, Key: "space", Label: label, Refs: []string{TokRef(st, tok)}, Done: Tf("Disabled %s", TokName(st, tok))}
}

// removeEntry: take a list entry that is not installed out of the list. For the game it is
// the same edit as disable (the entry leaves ModsConfig.xml), but nothing stays to switch
// back on, so the status line says it was removed, not disabled.
func removeEntry(st *app.LoadoutState, tok string) Action {
	a := disable(st, tok, T("Remove from list"))
	a.Done = Tf("Removed %s", TokName(st, tok))
	return a
}

// disableOne: choose which of two to disable (incompatible mods). Each option says which
// enabled mods would be left without a required mod (app.DependentsOf), and the one fewer
// mods need comes first: disabling a library to settle a conflict breaks everything built
// on it.
func disableOne(st *app.LoadoutState, dependents func(id string) []*store.Mod, x, y string) Action {
	type opt struct {
		o    Option
		need int
	}
	var opts []opt
	for _, tok := range []string{x, y} {
		name := TokName(st, tok)
		o := opt{o: Option{Label: Tf("Disable %s", name), Refs: []string{TokRef(st, tok)}, Done: Tf("Disabled %s", name)}}
		if id := finding.InstID(tok); id != "" {
			if deps := dependents(id); len(deps) > 0 {
				o.need = len(deps)
				o.o.Label = Tf("Disable %s (%d enabled mods need it: %s)", name, len(deps), modNames(deps, 3))
				o.o.Done = Tf("Disabled %s · %d mods that need it now lack it", name, len(deps))
			}
		}
		opts = append(opts, o)
	}
	slices.SortStableFunc(opts, func(p, q opt) int { return p.need - q.need })
	act := Action{Kind: ActChooseDisable, Key: "space", Label: T("Choose which to disable"), Title: T("Disable which one?")}
	for _, o := range opts {
		act.Options = append(act.Options, o.o)
	}
	return act
}

// modNames: up to n display names, then an ellipsis.
func modNames(ms []*store.Mod, n int) string {
	var names []string
	for _, m := range ms[:min(n, len(ms))] {
		names = append(names, m.DisplayName())
	}
	s := strings.Join(names, ", ")
	if len(ms) > n {
		s += ", …"
	}
	return s
}

// keepOne: choose which copy to keep (the same mod enabled twice).
func keepOne(st *app.LoadoutState, ids []string) Action {
	act := Action{Kind: ActChooseDisable, Key: "space", Label: T("Choose which to keep"), Title: T("Keep which copy?")}
	for i, id := range ids {
		mod := st.Ix.ByID[id]
		if mod == nil {
			continue
		}
		var off []string
		for j, other := range ids {
			if j != i {
				off = append(off, st.Ix.Ref(other))
			}
		}
		act.Options = append(act.Options, Option{Label: Tf("Keep the one from %s", SourceText(mod)+"  "+mod.Rel), Refs: off, Done: T("Kept one copy")})
	}
	return act
}

// workshop: open the Workshop page of a missing dependency (its id when the declaration
// names it, else a Workshop search for its name).
func workshop(p *app.Problem, name string) Action {
	u := ""
	for _, s := range p.Suggestions {
		if strings.HasPrefix(s, "subscribe: ") {
			u = strings.TrimPrefix(s, "subscribe: ")
		}
	}
	if u == "" {
		u = WorkshopSearch(name)
	}
	if strings.Contains(u, "sharedfiles/filedetails/") {
		if parsed, err := url.Parse(u); err == nil {
			if ws := parsed.Query().Get("id"); IsNumber(ws) {
				act := subscribeAction([]string{ws}, Tf("Subscribe to %s", name))
				act.URL = u
				return act
			}
		}
	}
	return Action{Kind: ActOpenURL, Key: "o", Label: Tf("Open %s in the Workshop", name), URL: u, Done: T("Opened the Workshop page")}
}

// WorkshopSearch is the Workshop search page for a text.
func WorkshopSearch(q string) string {
	return "https://steamcommunity.com/workshop/browse/?appid=294100&searchtext=" + url.QueryEscape(q)
}

// cycleView: the requirements that contradict each other, in words.
func cycleView(st *app.LoadoutState, p *app.Problem) Action {
	var lines []string
	for _, e := range p.Evidence {
		lines = append(lines, EdgeWords(st, e.Text))
	}
	return Action{Kind: ActList, Key: "enter", Label: T("See which"), Title: T("Order requirements that contradict each other"), Lines: lines}
}

// ErrNothing: the action has nothing to do (an ignore with no suggestion).
var ErrNothing = errors.New("nothing to do")

// Do runs an action that changes data (enable, disable, choose-disable with the chosen
// option, ignore-rule, load-external, dismiss-conflict, answer), the same for every
// interface. The interface asks Confirm first; Done is the text to show afterwards.
// doFolder runs the confirmed actions that change a Mod's folder: unhide, unpin, the recycle
// bin, unsubscribe (Steam deletes the folder) and the move into the lock library.
func doFolder(a *app.App, act Action) error {
	if len(act.Refs) == 0 {
		return fmt.Errorf("%s needs a mod", act.Kind)
	}
	var err error
	switch act.Kind {
	case ActUnhide:
		_, err = a.Unhide(act.Refs[0], false)
	case ActUnpin:
		_, err = a.Unpin(act.Refs[0], false)
	case ActTrash:
		_, err = a.Trash(act.Refs[0], false)
	case ActUnsubscribe:
		_, err = a.Workshop(steamworks.Unsubscribe, act.Refs[:1], false)
	case ActMoveLocked:
		_, err = a.MoveToLocked(act.Refs[0], false)
	}
	return err
}

// Navigation kinds (sort, save, view, list, fold, open-url) are the interface's own.
func Do(a *app.App, act Action, option int) (done string, err error) {
	switch act.Kind {
	case TaskRecovery:
		return recoverWorkshopAction(a, act)
	case ActMove:
		if len(act.Refs) != 1 || act.After == "" {
			return "", fmt.Errorf("move requires one mod and an after reference")
		}
		_, err = a.Move(act.Refs[0], app.Placement{After: act.After})
	case ActSort:
		_, err = a.Sort(false)
	case ActEnable:
		_, err = a.Enable(act.Refs, app.Placement{})
	case ActUseInstalled:
		_, err = a.UseInstalled(act.Refs)
	case ActDisable:
		_, err = a.Disable(act.Refs)
	case ActChooseDisable:
		if option < 0 || option >= len(act.Options) {
			return "", fmt.Errorf("no option %d", option)
		}
		o := act.Options[option]
		_, err = a.Disable(o.Refs)
		return o.Done, err
	case ActStandIn:
		if option < 0 || option >= len(act.Options) || len(act.Options[option].Refs) != 2 {
			return "", fmt.Errorf("no option %d", option)
		}
		o := act.Options[option]
		_, err = a.AddRule(app.RuleSpec{Kind: "replaces", A: o.Refs[0], B: o.Refs[1]})
		return o.Done, err
	case ActIgnoreRule:
		if act.Rule == "" {
			return T("Nothing to ignore here"), ErrNothing
		}
		_, err = a.AddRule(app.RuleSpec{Kind: "ignore", Target: act.Rule})
	case ActRaiseRule:
		if len(act.Refs) != 2 {
			return "", fmt.Errorf("raise-rule needs two mods")
		}
		_, err = a.AddRule(app.RuleSpec{Kind: order.RuleAfter, A: act.Refs[0], B: act.Refs[1]})
	case ActLoadExternal:
		_, _, err = a.Checkout(fmt.Sprintf("v%d", act.Version))
	case ActDismissConflict:
		err = a.DismissConflict(act.Refs...)
	case ActKeepOutside:
		err = a.KeepOutsideChange()
	case ActAnswer:
		_, err = a.ResolveQuestion(act.QID, act.Answer)
	case ActForgetRefused:
		err = a.ForgetRefusedResubscribe(act.Refs...)
	case ActUnhide, ActUnpin, ActTrash, ActUnsubscribe, ActMoveLocked:
		err = doFolder(a, act)
	case ActIgnore:
		if err = ignoreProblems(a, act); err != nil {
			return "", err
		}
	case ActDismiss, ActUndismiss:
		var w []l10ndata.Wording
		if act.Wording != nil {
			w = append(w, *act.Wording)
		}
		_, err = a.SetNeedsDismissed(act.Refs, act.Title, Lang(), act.Kind == ActDismiss, w...)
	case ActVersionMute, ActVersionUnmute:
		err = a.SetVersionMute(act.Refs, act.GameVersion, act.Kind == ActVersionMute)
	case ActUnlinkPacks:
		_, err = a.UnlinkPacks(false)
	case ActRepairLinks:
		if len(act.Refs) != 1 {
			return "", fmt.Errorf("missing link repair preview")
		}
		err = a.ConfirmLinkRepair(act.Refs[0])
	case ActSwap:
		_, err = a.Swap(act.Refs[0], act.Refs[1])
	case ActReplace:
		_, err = a.ReplaceRecommended(act.Refs)
	case ActTextures:
		r, err := a.OptimizeTextures(app.TextureRun{Refs: act.Refs})
		if err != nil {
			return "", err
		}
		return TextureRunText(r), nil
	case ActTexClean:
		_, err = a.CleanTextures(act.Refs, app.TexRefs, false)
	case ActAddVersion:
		return addPlanVersion(a, act)
	default:
		return "", fmt.Errorf("%s is not a data action", act.Kind)
	}
	return act.Done, err
}

// ignoreProblems ignores the action's problems, or its one problem when it names no refs.
func ignoreProblems(a *app.App, act Action) error {
	refs := act.Refs
	if len(refs) == 0 {
		refs = []string{act.Problem}
	}
	_, err := a.IgnoreProblems(refs)
	return err
}

// addPlanVersion adds the game version to the versions the plan allows.
func addPlanVersion(a *app.App, act Action) (string, error) {
	st, err := a.Loadout()
	if err != nil {
		return "", err
	}
	p, err := a.FindPlan(act.Refs[0])
	if err != nil {
		return "", err
	}
	vs := append(append([]string{}, a.PlanAllowedVersions(st, p)...), act.Refs[1])
	r, err := a.SetPlanVersions(p.Name, vs)
	if err != nil {
		return "", err
	}
	return Tf("%s: game versions %s", p.Name, app.FormatVersions(r.After.Allowed)), nil
}

// ---- names and refs ----

// subjects: the finding's subjects that are mods or packages.
func subjects(p *app.Problem) []string {
	var out []string
	for _, s := range p.Subjects {
		if finding.InstID(s) != "" || strings.HasPrefix(s, "pkg:") {
			out = append(out, s)
		}
	}
	return out
}

func instIDs(toks []string) []string {
	var out []string
	for _, t := range toks {
		if id := finding.InstID(t); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// TokName: a mod token's display name; a package id names an installed mod when it can.
func TokName(st *app.LoadoutState, tok string) string {
	ix := st.Ix
	if id := finding.InstID(tok); id != "" {
		if mod := ix.ByID[id]; mod != nil {
			return mod.DisplayName()
		}
		return T("a removed mod")
	}
	pkg := strings.ToLower(strings.TrimPrefix(tok, "pkg:"))
	for _, mod := range ix.Mods {
		if mod.PackageID == pkg && mod.Status == identity.Live {
			return mod.DisplayName()
		}
	}
	return pkg
}

// TokRef: the CLI reference of a token (for the commands actions run; never shown).
func TokRef(st *app.LoadoutState, tok string) string {
	if id := finding.InstID(tok); id != "" {
		return st.Ix.Ref(id)
	}
	return tok
}

var replacedRe = regexp.MustCompile(`has a replacement for [^:]+: (.+) by `)

var depNameRe = regexp.MustCompile(`requires (?:the )?(.+?)(?: DLC)? \(pkg:`)

func depName(claim, pkg string) string {
	if mt := depNameRe.FindStringSubmatch(claim); mt != nil && !strings.Contains(mt[1], "@{") {
		return mt[1]
	}
	return pkg
}

var logCountRe = regexp.MustCompile(` x(\d+): `)

func logCount(p *app.Problem) int {
	n := 1
	if mt := logCountRe.FindStringSubmatch(p.Claim); mt != nil {
		fmt.Sscan(mt[1], &n)
	}
	return n
}

var edgeRe = regexp.MustCompile(`^(?:decl|community|rule r:\d+|builtin) (\S+)(?: About\.xml)? (\S+) (pkg:\S+)`)

// EdgeWords: "decl @{a} About.xml loadAfter pkg:b  [suggested to ignore]" → "A wants to load
// after B · suggested to ignore".
func EdgeWords(st *app.LoadoutState, t string) string {
	sug := strings.Contains(t, "[suggested to ignore]")
	broken := strings.Contains(t, "[not used by sorting]")
	mt := edgeRe.FindStringSubmatch(t)
	if mt == nil {
		return Humanize(st, finding.Expand(t, st.Ix.Ref))
	}
	x, field, y := TokName(st, mt[1]), strings.ToLower(mt[2]), TokName(st, mt[3])
	var s string
	switch {
	case strings.Contains(field, "before"):
		s = Tf("%s wants to load before %s", x, y)
	default:
		s = Tf("%s wants to load after %s", x, y)
	}
	if broken {
		s += "  " + T("Set aside by sorting")
	} else if sug {
		s += "  " + T("Ignore suggested (x)")
	}
	return s
}

var idRe = regexp.MustCompile(`#[0-9a-z]{3,8}\b`)

// playerWords are the CLI's words for a backup version in the messages that stay English
// (16 §7.2): whole phrases of RimArcho's own, so no ordinary name or path matches.
var playerWords = strings.NewReplacer(
	"the lock library", "the backup library",
	"mod folder or lock library;", "mod folder or backup library;",
	"is not a locked version RimArcho made", "is not a backup version RimArcho made",
	"recognised as a locked version", "recognised as a backup version",
)

// steamText is Text for a failure that may be a Steam host no route reached (17 §2.2): then
// the advice in the player's words, and the cause.
func steamText(s string) string {
	i := strings.Index(s, netcfg.SteamHint)
	if i < 0 {
		return Text(s)
	}
	cause := strings.TrimPrefix(s[:i], "Steam unreachable: ")
	if j := strings.LastIndex(cause, " ("); j >= 0 {
		cause = cause[:j]
	}
	return T("Couldn't reach Steam. With a game accelerator (UU, Xiaoheihe, Watt Toolkit), turn on its Steam Community acceleration, or set a proxy in Settings › Network.") + "  " + strings.TrimSpace(cause)
}

// Humanize replaces instance references by mod names, says the player's words and drops
// the "error: " prefix.
func Humanize(st *app.LoadoutState, s string) string {
	s = playerWords.Replace(steamText(strings.TrimPrefix(strings.TrimSpace(s), "error: ")))
	if st == nil {
		return s
	}
	// "#ref Name" (a mod label) becomes the name once, not "Name Name"
	var b strings.Builder
	last := 0
	for _, at := range idRe.FindAllStringIndex(s, -1) {
		r := s[at[0]:at[1]]
		mod, err := st.Ix.ResolveOne(r)
		if err != nil || at[0] < last {
			continue
		}
		name := mod.DisplayName()
		b.WriteString(s[last:at[0]])
		b.WriteString(name)
		last = at[1]
		if rest := strings.TrimLeft(s[last:], " "); rest != s[last:] && strings.HasPrefix(rest, name) {
			if after := rest[len(name):]; after == "" || strings.HasPrefix(after, " ") || strings.HasPrefix(after, ",") {
				last = len(s) - len(after)
			}
		}
	}
	b.WriteString(s[last:])
	return b.String()
}

// ShortDate: a locale-appropriate short date, such as "Oct 17".
func ShortDate(t time.Time) string {
	t = t.Local()
	if format, ok := localeFormat("@date.short"); ok {
		return fmt.Sprintf(format, int(t.Month()), t.Day())
	}
	return t.Format("Jan 2")
}

// popActions are an item's actions as the badge popover offers them: all but "fold" (the
// popover has no parts to unfold).
// missingRowReason explains a missing list entry's row icon (16 §5): the entry's own
// sentence and fixes, then the group's (group) when several entries share them.
func missingRowReason(n Need, group ...Action) Reason {
	acts := popActions(n.Actions)
	switch {
	case len(group) == 0:
	case group[0].Kind == ActDisable: // remove this one, then all of them
		acts = append(acts, group...)
	default: // use the installed copies first
		acts = append(append([]Action{}, group...), acts...)
	}
	text := n.Title
	if text == "" {
		text = n.Text
	}
	return Reason{Status: StatusErr, Text: text, Why: n.Why, Evidence: n.Evidence, Actions: acts}
}

func popActions(as []Action) []Action {
	var out []Action
	for _, a := range as {
		if a.Kind != "fold" {
			out = append(out, a)
		}
	}
	return out
}

func cycleResolution(st *app.LoadoutState, p *app.Problem) string {
	var broken []string
	for _, ev := range p.Evidence {
		if strings.Contains(ev.Text, "[not used by sorting]") {
			broken = append(broken, EdgeWords(st, ev.Text))
		}
	}
	return Tf("Requirements set aside by sorting: %s", strings.Join(broken, "; "))
}

// patchItem is the one item for a Mod's patches that find nothing without an inactive
// target (16 §5, 05 §4.4): the Mod does not fit the game version or a Mod it changes, or
// it changes a Mod that is not installed. A quiet hint with a row mark, not counted; when
// the current game log shows a patch of the Mod failing, a counted warning, since the
// player saw the red error it explains, unless every patch is harmless (an optional patch
// for a Mod that is not installed, or for content that loads only with another Mod): then
// the item stays quiet and says the red error is this. The title names what the patches
// aim at, the Mods and the Defs (patchTargets). problems are the findings; logs the Mod's
// current log problems.
func patchItem(st *app.LoadoutState, x, name string, problems []*app.Problem, logs []*app.Problem) Need {
	reasons := map[string]bool{}
	for _, p := range problems {
		for _, e := range p.Evidence {
			if r, ok := strings.CutPrefix(e.Text, "reason "); ok {
				reasons[r] = true
			}
		}
	}
	why := T("It changes things that are not there (renamed, removed or in another version), so those changes do not take effect. Updating it or the mod it changes usually fixes this.")
	switch {
	case reasons[analyze.ReasonTargetLater]:
		why = T("It changes things that a later-loaded mod adds. Move it after that mod.")
	case reasons[analyze.ReasonFolderInactive]:
		why = T("What it changes loads only when another mod is enabled (or disabled); its patches show which. Harmless without that mod, but the game logs a red error for it.")
	case reasons[analyze.ReasonWrongVersion]:
		why = T("What it changes exists only in another game version's files. Updating it or the mod it changes usually fixes this.")
	case len(reasons) == 1 && reasons[analyze.ReasonTargetMissing]:
		why = T("It changes a mod that is not installed, usually as an optional compatibility patch. Harmless, but the game logs a red error for it.")
	}
	harmless := len(reasons) > 0
	for r := range reasons {
		harmless = harmless && (r == analyze.ReasonTargetMissing || r == analyze.ReasonFolderInactive || r == analyze.ReasonUnguarded)
	}
	mods, defs := patchTargets(st, x, problems)
	title := Tf("%d patches of %s find nothing", len(problems), name)
	switch {
	case len(mods) > 0 && len(problems) == 1:
		title = Tf("A patch of %s for %s finds nothing", name, mods)
	case len(mods) > 0:
		title = Tf("%d patches of %s for %s find nothing", len(problems), name, mods)
	case len(problems) == 1:
		title = Tf("A patch of %s finds nothing", name)
	}
	if defs != "" {
		title += " (" + defs + ")"
	}
	// I: the player who plays the Mod fine stops the warning until the Mod changes (16 §2.4
	// "Ignore and dismiss"; issue 48: a patch the Mod's author left broken, which no update
	// of the player's fixes)
	refs := make([]string, 0, len(problems))
	for _, p := range problems {
		refs = append(refs, p.Ref)
	}
	ignore := Action{Kind: ActIgnore, Key: "I", Label: T("Ignore"), Tip: T("Do not warn about this again"), Refs: refs, Problem: problems[0].Ref, Done: T("Ignored until the mod changes")}
	n := Need{Group: GroupConflict, Title: title, Text: title + T(": ") + Fragment(why), Why: why,
		Actions: []Action{problemAction(problems[0].Ref), ignore}, Mods: []string{finding.InstID(x)},
		Status: StatusHint, Dim: true, Evidence: evidenceFor(problems[0]), linkProblems: problems}
	for _, l := range logs {
		if l.Code == "log.patch-failed" { // logs.ClassPatchFailed
			if harmless {
				n.Why = clause(why) + T("; the red error in the last run is this")
			} else {
				n.Status, n.Counted, n.Dim, n.Logged = StatusWarn, true, false, true
				// the game skips the failed change (in a sequence, the rest of that sequence) and loads the rest of the Mod
				n.Why = T("Failed in the last run") + T("; ") + Fragment(clause(why)) + T("; the game skips this change and loads the rest of the mod. If it plays fine, ignore this warning")
			}
			n.Text = title + T(": ") + Fragment(n.Why)
			break
		}
	}
	return n
}

var (
	// the sentences of a failed patch's detail (analyze, 05 §4.4) that name the Def it aims at
	patchDefRes = []*regexp.Regexp{
		regexp.MustCompile(`^(\S+) is defined by `),
		regexp.MustCompile(`^(\S+) is only in `),
		regexp.MustCompile(`^(\S+) exists on disk `),
		regexp.MustCompile(`^(\S+) does not exist in `),
		regexp.MustCompile(`^no installed mod defines (\S+)$`),
	}
	patchTokRe     = regexp.MustCompile(`@\{[a-z0-9]+\}`)
	patchDefNameRe = regexp.MustCompile(`(?:defName|@Name)\s*=\s*["']([^"']+)["']`)
)

// patchTargetNames is how many Mods and Defs a patch item's title names.
const patchTargetNames = 3

// patchTargets reads what a Mod's failed patches aim at from their findings: the Mods that
// define the Defs or that the patches are written for (never x itself), and the Defs' names;
// each as a short list, "A, B, C and 4 more". Without a detail naming them, the Defs are the
// names in the patch's XPath.
func patchTargets(st *app.LoadoutState, x string, problems []*app.Problem) (mods, defs string) {
	var ms, ds []string
	seenM, seenD := map[string]bool{x: true}, map[string]bool{}
	def := func(d string) {
		if i := strings.LastIndexAny(d, "/@"); i >= 0 {
			d = d[i+1:] // "ThingDef/Gun_A", "ThingDef@BaseGun"
		}
		if d != "" && !seenD[d] {
			seenD[d] = true
			ds = append(ds, d)
		}
	}
	for _, p := range problems {
		found := false
		for _, e := range p.Evidence {
			if strings.HasPrefix(e.Text, "reason ") {
				continue
			}
			for _, part := range strings.Split(e.Text, "; ") {
				for _, re := range patchDefRes {
					if m := re.FindStringSubmatch(part); m != nil {
						def(m[1])
						found = true
						break
					}
				}
				if strings.HasPrefix(part, "similar: ") {
					continue
				}
				for _, tok := range patchTokRe.FindAllString(part, -1) {
					if !seenM[tok] {
						seenM[tok] = true
						ms = append(ms, TokName(st, tok))
					}
				}
			}
		}
		if !found {
			for _, m := range patchDefNameRe.FindAllStringSubmatch(p.Claim, -1) {
				def(m[1])
			}
		}
	}
	short := func(xs []string) string {
		if len(xs) > patchTargetNames {
			return strings.Join(xs[:patchTargetNames], T(", ")) + " " + Tf("and %d more", len(xs)-patchTargetNames)
		}
		return strings.Join(xs, T(", "))
	}
	return short(ms), short(ds)
}

// foldPatchItems folds the patch items of many Mods into one (16 §5): the rows keep each
// Mod's own title and reason. The quiet ones fold into a quiet item; the ones the last run
// logged (all counted) into one counted warning, with the game log as its second action.
func foldPatchItems(items []Need) Need {
	f := Need{Group: GroupConflict, Status: StatusHint, Dim: true, Fold: true, rowReasons: map[string]Reason{},
		Title:    Tf("Patches of %d Mods find nothing", len(items)),
		Why:      T("Those changes do not take effect; the mods may not fit this game version or the mods they change"),
		Evidence: items[0].Evidence, Actions: []Action{{Kind: ActFold, Key: "f", Label: T("Show which")}}}
	if items[0].Counted {
		f.Status, f.Dim, f.Counted, f.Logged = StatusWarn, false, true, true
		f.Title = Tf("%d mods with failed patches in the last run", len(items))
		f.Actions = append(f.Actions, Action{Kind: ActGameLog, Key: "l", Label: T("Open game log")})
	}
	f.Text = f.Title
	for _, it := range items {
		f.Mods = append(f.Mods, it.Mods...)
		f.linkProblems = append(f.linkProblems, it.linkProblems...)
		f.Parts = append(f.Parts, it.Title)
		for _, id := range it.Mods {
			f.rowReasons[id] = Reason{Status: it.Status, Text: it.Title, Why: it.Why, Evidence: it.Evidence, Actions: popActions(it.Actions)}
		}
	}
	return f
}

// dataMod is the packageId of the Mod a data-backed item is about (Need.DataMod): its
// subject, when the claim comes from shared logs or the replacement library.
func dataMod(st *app.LoadoutState, it *Need) string {
	if it.Evidence == nil || (it.Evidence.Kind != EvCorpus && it.Evidence.Kind != EvCommunity) || len(it.Mods) == 0 {
		return ""
	}
	if m := st.Ix.ByID[it.Mods[0]]; m != nil {
		if m.PackageID != "" {
			return m.PackageID
		}
		return m.WorkshopID()
	}
	return ""
}

// DataNote is a Can it run item about one Mod that rests on shared-log data or the
// replacement library, as the Mod's details show it with "Data is outdated" (16 §2.9).
type DataNote struct {
	Text     string    `json:"text"`
	Evidence *Evidence `json:"evidence,omitempty"`
	Finding  string    `json:"finding"` // the item's ID, attached to the report
	Mod      string    `json:"mod"`     // the Mod's packageId (or Workshop ID)
}

// DataNotes are the data-backed items that name the instance, in Can it run's order.
func DataNotes(n *Needs, st *app.LoadoutState, inst string) []DataNote {
	if n == nil || st == nil || st.Ix == nil {
		return nil
	}
	m := st.Ix.ByID[inst]
	if m == nil {
		return nil
	}
	ref := m.PackageID
	if ref == "" {
		ref = m.WorkshopID()
	}
	var out []DataNote
	for _, it := range n.Items {
		if it.DataMod == "" || it.Into != "" || !slices.Contains(it.Mods, inst) {
			continue
		}
		text := it.Title
		if text == "" {
			text = it.Text
		}
		out = append(out, DataNote{Text: text, Evidence: it.Evidence, Finding: it.ID, Mod: ref})
	}
	return out
}

func recoverWorkshopAction(a *app.App, act Action) (string, error) {
	if len(act.Refs) != 1 || act.Refs[0] == "" || a.WorkshopRecoverySource() != act.Refs[0] {
		return "", ErrNothing
	}
	return a.RecoverWorkshop(context.Background(), act.Refs[0], true, true)
}
