// Package identity reconciles scan observations against known Instances (04 §2): rules
// R1–R7, lineage membership, change events and identity questions. It is pure logic; the
// caller loads the known state and persists the result.
package identity

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Instance status values.
const (
	Live      = "live"
	Tombstone = "tombstone"
)

// Lineage membership basis (04 §2.1, §3).
const (
	BasisRoot      = ""          // founded the lineage
	BasisInferred  = "inferred"  // R4: similar content + same declaration
	BasisConfirmed = "confirmed" // R5 origin marker, or the player said "copy"
	BasisManual    = "manual"    // lineage split/merge
)

// Thresholds (04 §2.1).
const (
	MoveSimilarity     = 0.85 // R3
	CopySimilarity     = 0.6  // R4
	QuestionSimilarity = 0.6  // R6
)

// Event kinds (04 §2.3).
const (
	EvDiscovered       = "discovered"
	EvUpdated          = "updated"
	EvMoved            = "moved"
	EvCopied           = "copied"
	EvDisappeared      = "disappeared"
	EvReappeared       = "reappeared"
	EvPackageIDChanged = "package-id-changed"
	EvRenamed          = "renamed"
	EvAuthorChanged    = "author-changed"
	EvVersionSupport   = "version-support-changed"
	EvDependencies     = "dependencies-changed"
	EvLoadRules        = "load-rules-changed"
)

// Snap is the part of a stored snapshot reconciliation needs.
type Snap struct {
	ID          int64
	Hash        scan.Hash
	Decl        scan.Decl
	WorkshopID  string
	ACFManifest string
	ACFTime     int64 // ACF timeupdated and size recorded with it
	ACFSize     int64
	GitHead     string
	Origin      *scan.Origin
}

// Known is an existing Instance (live or tombstone) with its latest snapshot.
type Known struct {
	ID        string
	LineageID string
	SourceID  string
	Kind      source.Kind
	Label     string
	Rel       string
	RealPath  string
	Status    string
	Snap      *Snap

	seen bool
}

// Input to Reconcile.
type Input struct {
	Obs   []*scan.Observation // in reconciliation order (scan.Collect order)
	Known []*Known
	// Skip lists sources that were not scanned (missing or awaiting re-binding): their
	// instances are neither matched nor tombstoned.
	Skip map[string]bool
	// Present lists skipped sources that were left out of this scan, not lost: the shared mod
	// folders during a scan of one game's own Data/ and Mods/ (03 §2 item 8). Their live
	// instances are still there, so they count as originals for R4.
	Present map[string]bool
	// Lineages that exist (to validate origin markers).
	Lineages map[string]bool
	NewID    func() string
	// Semantic loads the semantic set of a known instance's latest snapshot.
	Semantic func(k *Known) scan.SemanticSet
}

// Assignment maps one observation to an Instance.
type Assignment struct {
	Obs          *scan.Observation
	Known        *Known // nil when a new Instance was created
	InstanceID   string
	LineageID    string
	NewLineage   bool
	LineageBasis string
	Rule         string // R1 … R7
	Prev         *Snap  // previous snapshot (nil for new instances)
	NeedSnapshot bool   // content or external state changed: write a new snapshot
	// RefreshACF: same content and manifest, but Steam's timeupdated or size moved (the author
	// edited only the Workshop page, #57). Prev's ACF fields are brought up to date in place:
	// a new snapshot would record an update the Mod never had.
	RefreshACF bool
}

// Event is a change event; After is the assignment whose new snapshot is the "after" side.
type Event struct {
	InstanceID string
	Kind       string
	Detail     string
	Before     int64 // snapshot id, 0 if none
	After      *Assignment
}

// Question is an identity question raised by R6.
type Question struct {
	New       *Assignment
	Candidate *Known
	Score     float64
}

// Result of a reconciliation.
type Result struct {
	Assignments []*Assignment
	Events      []*Event
	Questions   []*Question
	Disappeared []*Known
}

type reconciler struct {
	in                 Input
	res                *Result
	semCache           map[*Known]scan.SemanticSet
	questionCandidates map[string]int
	payloadCache       map[*Known]map[scan.Hash]string
	// instances present in this scan: matched known ones and newly created ones
	present []*Assignment
}

// Reconcile applies 04 §2.1. R1, R2, R5 and R3 match against the known state rule by rule;
// the remaining observations then go through R4, R6 and R7 one at a time, so an Instance
// created earlier in the same scan can be the original of a later copy (first scan of a
// workshop item and its Mods/ copy, or Steam + SteamCMD).
func Reconcile(in Input) *Result {
	r := &reconciler{in: in, res: &Result{}, semCache: map[*Known]scan.SemanticSet{}, questionCandidates: map[string]int{}, payloadCache: map[*Known]map[scan.Hash]string{}}
	assigned := make([]*Assignment, len(in.Obs))

	byLoc := map[string]*Known{}
	for _, k := range in.Known {
		byLoc[scan.LocKey(k.SourceID, k.Rel)] = k
	}
	// R1: same source, same relative path.
	for i, ob := range in.Obs {
		if k := byLoc[ob.Loc.Key()]; k != nil && !k.seen {
			assigned[i] = r.match(ob, k, "R1")
		}
	}
	// R2: workshop-like folder name (= workshop ID) seen before under a workshop-like
	// source, and that Instance did not appear this scan.
	for i, ob := range in.Obs {
		if assigned[i] != nil || !ob.Loc.Kind.WorkshopLike() || !ValidWorkshopID(ob.Loc.Rel) {
			continue
		}
		if best := r.workshopFolder(ob); best != nil {
			assigned[i] = r.match(ob, best, "R2")
		}
	}
	// R5: origin marker (before R3/R4).
	for i, ob := range in.Obs {
		if assigned[i] == nil && ob.Origin != nil {
			assigned[i] = r.origin(ob)
		}
	}
	// R3: moved — a vanished Instance with similar content and the same declaration.
	for i, ob := range in.Obs {
		if assigned[i] != nil {
			continue
		}
		if k, _ := r.best(ob, r.vanishing(), MoveSimilarity, declMatch(ob)); k != nil {
			assigned[i] = r.match(ob, k, "R3")
		}
	}
	// R4 / R6 / R7, observation by observation.
	for i, ob := range in.Obs {
		if assigned[i] == nil {
			assigned[i] = r.unmatched(ob)
		}
	}
	r.disappeared()
	// A missing mod that fits several new folders is ambiguous even when each new
	// folder has only that one candidate. Never turn that fan-out into repeated asks.
	r.res.Questions = slices.DeleteFunc(r.res.Questions, func(q *Question) bool {
		if r.questionCandidates[q.Candidate.ID] == 1 {
			return false
		}
		q.New.Rule = "R7"
		return true
	})
	r.res.Assignments = append(r.res.Assignments, assigned...)
	return r.res
}

// workshopFolder is the unseen workshop-like Instance whose folder name is ob's (R2),
// a live one before a tombstone.
func (r *reconciler) workshopFolder(ob *scan.Observation) *Known {
	var best *Known
	for _, k := range r.in.Known {
		if k.seen || r.in.Skip[k.SourceID] || !k.Kind.WorkshopLike() || !strings.EqualFold(k.Rel, ob.Loc.Rel) {
			continue
		}
		if best == nil || (best.Status == Tombstone && k.Status == Live) {
			best = k
		}
	}
	return best
}

// origin assigns an observation with an origin marker (R5). A marker identical to that of
// a vanished instance is that instance renamed, not a new copy.
func (r *reconciler) origin(ob *scan.Observation) *Assignment {
	if k, _ := r.best(ob, r.vanishing(), MoveSimilarity, func(k *Known) bool {
		return k.Snap != nil && k.Snap.Origin != nil && k.Snap.Origin.InstanceID == ob.Origin.InstanceID
	}); k != nil {
		return r.match(ob, k, "R3")
	}
	lineage := ""
	if r.in.Lineages[ob.Origin.LineageID] {
		lineage = ob.Origin.LineageID
	} else {
		for _, k := range r.in.Known {
			if k.ID == ob.Origin.InstanceID {
				lineage = k.LineageID
			}
		}
	}
	a := r.create(ob, "R5", lineage, BasisConfirmed)
	r.event(a, EvCopied, fmt.Sprintf("origin #%s (.rimarcho/origin.json)", ob.Origin.InstanceID), 0)
	return a
}

// unmatched creates the Instance of an observation no earlier rule matched: an inferred
// copy of a present Instance (R4), a new one with a question (R6) or without (R7).
func (r *reconciler) unmatched(ob *scan.Observation) *Assignment {
	if origID, origLineage := r.bestPresent(ob); origID != "" {
		a := r.create(ob, "R4", origLineage, BasisInferred)
		r.event(a, EvCopied, "inferred copy of #"+origID, 0)
		return a
	}
	var gone []*Known
	for _, k := range r.in.Known {
		if !k.seen && !r.in.Skip[k.SourceID] {
			gone = append(gone, k)
		}
	}
	k, score := r.question(ob, gone)
	rule := "R7"
	if k != nil {
		rule = "R6"
	}
	a := r.create(ob, rule, "", BasisRoot)
	r.event(a, EvDiscovered, "src:"+ob.Loc.Label+" "+ob.Loc.Rel, 0)
	if k != nil {
		r.res.Questions = append(r.res.Questions, &Question{New: a, Candidate: k, Score: score})
	}
	return a
}

// disappeared records the live Instances of the scanned sources that did not appear.
func (r *reconciler) disappeared() {
	for _, k := range r.in.Known {
		if !k.seen && k.Status == Live && !r.in.Skip[k.SourceID] {
			r.res.Disappeared = append(r.res.Disappeared, k)
			ev := &Event{InstanceID: k.ID, Kind: EvDisappeared, Detail: "src:" + k.Label + " " + k.Rel}
			if k.Snap != nil {
				ev.Before = k.Snap.ID
			}
			r.res.Events = append(r.res.Events, ev)
		}
	}
}

// vanishing returns live Instances that have not appeared (yet) in this scan.
func (r *reconciler) vanishing() []*Known {
	var out []*Known
	for _, k := range r.in.Known {
		if !k.seen && k.Status == Live && !r.in.Skip[k.SourceID] {
			out = append(out, k)
		}
	}
	return out
}

func (r *reconciler) sem(k *Known) scan.SemanticSet {
	if s, ok := r.semCache[k]; ok {
		return s
	}
	var s scan.SemanticSet
	if r.in.Semantic != nil {
		s = r.in.Semantic(k)
	}
	r.semCache[k] = s
	return s
}

func declMatch(ob *scan.Observation) func(k *Known) bool {
	return func(k *Known) bool {
		if k.Snap == nil {
			return false
		}
		return SameDecl(ob.Decl.PackageID, ob.WorkshopID, k.Snap.Decl.PackageID, k.Snap.WorkshopID)
	}
}

// SameDecl reports whether two mods declare the same packageId or the same workshop ID.
// Two different valid Workshop IDs never match: those are two Workshop items, so two Mods,
// even when they share a packageId (04 §2.1).
func SameDecl(pkgA, wsA, pkgB, wsB string) bool {
	if OtherWorkshopItem(wsA, wsB) {
		return false
	}
	return strings.TrimSpace(pkgA) != "" && strings.EqualFold(pkgA, pkgB) || ValidWorkshopID(wsA) && wsA == wsB
}

// OtherWorkshopItem reports whether two Workshop IDs are both valid and differ.
func OtherWorkshopItem(wsA, wsB string) bool {
	return ValidWorkshopID(wsA) && ValidWorkshopID(wsB) && wsA != wsB
}

// best returns the candidate with the highest similarity ≥ min that passes ok.
func (r *reconciler) best(ob *scan.Observation, cands []*Known, min float64, ok func(*Known) bool) (*Known, float64) {
	var best *Known
	bestS := -1.0
	for _, k := range cands {
		if ok != nil && !ok(k) {
			continue
		}
		s := scan.Similarity(ob.FP.Semantic, r.sem(k))
		if s >= min && s > bestS {
			best, bestS = k, s
		}
	}
	return best, bestS
}

// bestPresent finds an Instance present in this scan that ob is an inferred copy of (R4):
// one seen in this scan, or a live one of a source left out of it (Input.Present). It
// returns the instance and its lineage ("" when none).
func (r *reconciler) bestPresent(ob *scan.Observation) (id, lineage string) {
	bestS := -1.0
	for _, a := range r.present {
		if !SameDecl(ob.Decl.PackageID, ob.WorkshopID, a.Obs.Decl.PackageID, a.Obs.WorkshopID) {
			continue
		}
		s := scan.Similarity(ob.FP.Semantic, a.Obs.FP.Semantic)
		if s >= CopySimilarity && s > bestS {
			id, lineage, bestS = a.InstanceID, a.LineageID, s
		}
	}
	for _, k := range r.in.Known {
		if !r.in.Present[k.SourceID] || k.Status != Live || k.Snap == nil {
			continue
		}
		if !SameDecl(ob.Decl.PackageID, ob.WorkshopID, k.Snap.Decl.PackageID, k.Snap.WorkshopID) {
			continue
		}
		s := scan.Similarity(ob.FP.Semantic, r.sem(k))
		if s >= CopySimilarity && s > bestS {
			id, lineage, bestS = k.ID, k.LineageID, s
		}
	}
	return id, lineage
}

func (r *reconciler) match(ob *scan.Observation, k *Known, rule string) *Assignment {
	k.seen = true
	a := &Assignment{Obs: ob, Known: k, InstanceID: k.ID, LineageID: k.LineageID, Rule: rule, Prev: k.Snap}
	a.NeedSnapshot = k.Snap == nil || k.Snap.Hash != ob.FP.SnapshotHash ||
		k.Snap.GitHead != ob.GitHead || k.Snap.ACFManifest != acfManifest(ob) || !sameOrigin(k.Snap.Origin, ob.Origin)
	a.RefreshACF = !a.NeedSnapshot && ob.ACF != nil && (k.Snap.ACFTime != ob.ACF.TimeUpdated || k.Snap.ACFSize != ob.ACF.Size)
	r.present = append(r.present, a)
	before := int64(0)
	if k.Snap != nil {
		before = k.Snap.ID
	}
	if k.Status == Tombstone {
		r.event(a, EvReappeared, "src:"+ob.Loc.Label+" "+ob.Loc.Rel, before)
	}
	if rule != "R1" {
		r.event(a, EvMoved, fmt.Sprintf("src:%s %s → src:%s %s", k.Label, k.Rel, ob.Loc.Label, ob.Loc.Rel), before)
	}
	if k.Snap != nil && k.Snap.Hash != ob.FP.SnapshotHash {
		r.event(a, EvUpdated, "", before)
		r.fieldEvents(a, &k.Snap.Decl, &ob.Decl, before)
	}
	return a
}

func (r *reconciler) create(ob *scan.Observation, rule, lineage, basis string) *Assignment {
	a := &Assignment{Obs: ob, InstanceID: r.in.NewID(), Rule: rule, NeedSnapshot: true, LineageBasis: basis}
	if lineage == "" {
		a.LineageID, a.NewLineage, a.LineageBasis = r.in.NewID(), true, BasisRoot
	} else {
		a.LineageID = lineage
	}
	r.present = append(r.present, a)
	return a
}

func (r *reconciler) event(a *Assignment, kind, detail string, before int64) {
	r.res.Events = append(r.res.Events, &Event{InstanceID: a.InstanceID, Kind: kind, Detail: detail, Before: before, After: a})
}

// fieldEvents emits the per-field change events of 04 §2.3.
func (r *reconciler) fieldEvents(a *Assignment, old, cur *scan.Decl, before int64) {
	if old.PackageID != cur.PackageID {
		r.event(a, EvPackageIDChanged, fmt.Sprintf("pkg:%s → pkg:%s", old.PackageID, cur.PackageID), before)
	}
	if old.Name != cur.Name {
		r.event(a, EvRenamed, fmt.Sprintf("%q → %q", old.Name, cur.Name), before)
	}
	if !slices.Equal(old.Authors, cur.Authors) {
		r.event(a, EvAuthorChanged, fmt.Sprintf("%s → %s", strings.Join(old.Authors, ", "), strings.Join(cur.Authors, ", ")), before)
	}
	if !slices.Equal(old.SupportedVersions, cur.SupportedVersions) {
		r.event(a, EvVersionSupport, fmt.Sprintf("%s → %s", strings.Join(old.SupportedVersions, " "), strings.Join(cur.SupportedVersions, " ")), before)
	}
	if od, cd := old.AllDeps(), cur.AllDeps(); !slices.Equal(od, cd) {
		r.event(a, EvDependencies, diffList(od, cd), before)
	}
	if old.LoadRulesKey() != cur.LoadRulesKey() {
		r.event(a, EvLoadRules, "", before)
	}
}

func diffList(old, cur []string) string {
	var parts []string
	for _, c := range cur {
		if !slices.Contains(old, c) {
			parts = append(parts, "+pkg:"+c)
		}
	}
	for _, o := range old {
		if !slices.Contains(cur, o) {
			parts = append(parts, "-pkg:"+o)
		}
	}
	return strings.Join(parts, " ")
}

func acfManifest(ob *scan.Observation) string {
	if ob.ACF == nil {
		return ""
	}
	return ob.ACF.Manifest
}

func sameOrigin(a, b *scan.Origin) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// question accepts only an unambiguous candidate with actual content evidence.
func (r *reconciler) question(ob *scan.Observation, cands []*Known) (*Known, float64) {
	var candidate *Known
	var score float64
	count := 0
	observedPayload := payload(ob.FP.Semantic)
	for _, k := range cands {
		if k.Snap == nil {
			continue
		}
		knownPayload, ok := r.payloadCache[k]
		if !ok {
			knownPayload = payload(r.sem(k))
			r.payloadCache[k] = knownPayload
		}
		s := questionScore(SameDecl(ob.Decl.PackageID, ob.WorkshopID,
			k.Snap.Decl.PackageID, k.Snap.WorkshopID), observedPayload, knownPayload)
		if s < QuestionSimilarity {
			continue
		}
		count++
		r.questionCandidates[k.ID]++
		candidate, score = k, s
	}
	if count != 1 {
		return nil, 0
	}
	return candidate, score
}
