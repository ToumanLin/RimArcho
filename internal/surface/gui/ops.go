//go:build windows || cgo

package gui

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The plan editor's filter bar, the ops both pages share and the help per page (16 §2.5,
// §2.9, §3.5, §8.5).

// BarFilter is the editor's filter bar over Not enabled and Enabled: the rows that match, and the
// groups while the bar is open.
func (s *API) BarFilter(search string, filters []string, groups bool) (*view.BarFilter, error) {
	defer perftrace.Span("BarFilter")()
	// Filtering follows Workspace and uses exactly its row order. Keep that
	// reader's immutable rows; revalidate the index and list on every request.
	w := &s.workspaceReader
	w.mu.Lock()
	defer w.mu.Unlock()
	s.mu.Lock()
	r, err := s.inventorySession(w)
	cache, links := s.needsCacheCopyLocked(), s.lastLinks
	s.mu.Unlock()
	if err == nil {
		err = s.refreshPageIndex(r)
	}
	if err != nil {
		return nil, err
	}
	release, err := pinPageRead(r)
	if err != nil {
		return nil, err
	}
	defer release()
	reader := &API{a: r, busy: map[string]bool{}, board: w.board, boardAt: w.boardAt}
	// the window's problems when they were read for the inputs as they are now, as the
	// workspace read takes them: the bar asked after every edit and read the whole list's
	// problems again (0.8 s on a 1,143-Mod list, 18 §2 "Common operations")
	reader.pinNeeds(cache, links)
	b := reader.boardLocked()
	w.board, w.boardAt = reader.board, reader.boardAt
	if b.Error != "" {
		return nil, errors.New(b.Error)
	}
	if b.Board == nil || b.St == nil {
		return &view.BarFilter{}, nil
	}
	f := view.MatchFacts{Status: b.Status, Now: r.Now().In(r.Loc)}
	if view.BarNeedsContent(search, filters, groups) {
		c, err := reader.content.Get(r, b.St)
		if err != nil {
			return nil, err
		}
		f.Content = c
	}
	return view.FilterBoard(b.Board, search, filters, f, groups, b.St.GameMM()), nil
}

// MoveShown is J / K while the bar filters Enabled: past the next shown row (view.StepAt).
// shown are the load positions of the rows shown, in order.
func (s *API) MoveShown(ids []string, d int, shown []int) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	st := s.boardState()
	if st == nil {
		return nil, errors.New("no list")
	}
	ps := view.Positions(st, ids)
	if len(ps) == 0 {
		return nil, errors.New(view.T("Only enabled mods can be moved"))
	}
	at := view.StepAt(shown, ps, d)
	if at == 0 {
		return &view.Result{Text: view.T("Already at the edge of the rows shown")}, nil
	}
	return s.after(view.Place(s.a, view.Active, s.object(ids, nil), at))
}

// RowOps are the op codes of an editor row (its copy's, with the column's plan ops).
func (s *API) RowOps(col int, id string) []string {
	out := view.RowOps(nil, id, view.Column(col))
	_ = s.withCopyLibrary(id, func(_ *app.App, lib *app.Library) error {
		out = view.RowOps(lib, id, view.Column(col))
		return nil
	})
	return out
}

// RunOp runs an op of the version and disk groups (and disable in every list) on editor rows; the
// plan ops have their own verbs.
func (s *API) RunOp(code string, ids []string) (string, error) {
	s.mu.Lock()
	st := s.boardState()
	s.mu.Unlock()
	if st == nil {
		return "", errors.New("no list")
	}
	var refs []string
	for _, id := range ids {
		refs = append(refs, st.Ix.Ref(id))
	}
	return s.LibraryDo(code, refs)
}

// OpPreview is the dry run of an editor row's op that changes files.
func (s *API) OpPreview(code string, ids []string) (*view.Preview, error) {
	s.mu.Lock()
	st := s.boardState()
	s.mu.Unlock()
	if st == nil {
		return nil, errors.New("no list")
	}
	var refs []string
	for _, id := range ids {
		refs = append(refs, st.Ix.Ref(id))
	}
	return s.LibraryPreview(code, refs)
}

// Keys is the help of a page (`?`, 16 §3.5).
// Keys is the ? help of a page; q is left out while Archo is off: no quick buttons then
// (ui.archo.motion off, 16 §7.1).
func (s *API) Keys(page string) []view.KeyRow {
	rows := view.KeyHelp(page, false)
	if cmds.Setting(s.a, "ui.archo.motion") == "off" {
		rows = slices.DeleteFunc(rows, func(r view.KeyRow) bool { return r.Keys == "q" })
	}
	return rows
}

// SetModAlias changes the display name for all copies of a Mod ("" clears it).
func (s *API) SetModAlias(id, alias string) (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	ix, err := s.a.Index()
	if err != nil {
		return "", err
	}
	m := ix.ByID[id]
	if m == nil {
		return "", errors.New("no mod " + id)
	}
	if err := s.a.SetAlias("#"+id, alias); err != nil {
		return s.text("", err)
	}
	s.lib = nil
	if strings.TrimSpace(alias) == "" {
		return s.text(view.Tf("Cleared the alias of %s", m.Name), nil)
	}
	return s.text(view.Tf("Alias of %s saved", m.Name), nil)
}

// Adopted is what SuggestNames did: its line, and the Mods whose alias it set (the undo
// clears those).
type Adopted struct {
	Text string   `json:"text"`
	IDs  []string `json:"ids"`
}

// SuggestNames makes each Mod's suggested name its alias (07 §6.1), by instance ID; Mods
// with an alias or no suggestion are left as they are.
func (s *API) SuggestNames(ids []string) (*Adopted, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	done, err := s.a.AdoptSuggestedNames(ids)
	s.lib, s.board = nil, nil
	if err != nil {
		return nil, err
	}
	out := &Adopted{IDs: done}
	switch len(done) {
	case 0:
		out.Text = view.T("No suggested name to use")
	case 1:
		out.Text = view.T("Used the suggested name")
	default:
		out.Text = view.Tf("Used %d suggested names", len(done))
	}
	return out, nil
}

// UnsuggestNames is SuggestNames' undo: it clears the aliases of those Mods.
func (s *API) UnsuggestNames(ids []string) (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	err = s.a.ClearAliases(ids)
	s.lib, s.board = nil, nil
	if err != nil {
		return "", err
	}
	return view.T("undone"), nil
}

// SetModNote sets a Mod's Lineage note ("" clears it).
func (s *API) SetModNote(id, text string) (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	ix, err := s.a.Index()
	if err != nil {
		return "", err
	}
	if ix.ByID[id] == nil {
		return "", errors.New("no mod " + id)
	}
	s.lib = nil
	return s.text(view.SetModNote(s.a, "#"+id, text))
}

// CompleteDependencies enables installed prerequisites and sorts the open plan.
// Subscription remains a separate Subscribe call after choosing Steam or SteamCMD.
func (s *API) CompleteDependencies() (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	s.needs, s.board = nil, nil
	return s.after(view.CompleteDependencies(s.a))
}

// SortSteps reads the steps after a sort for the open plan (16 §6.1): past are the kinds the
// player applied or skipped; the first other step comes with a preview of what it changes.
func (s *API) SortSteps(past []string) (*view.SortSteps, error) {
	pending := s.subscribing()
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := view.ReadSortSteps(s.a, past, pending)
	if err != nil {
		return nil, errors.New(view.Humanize(s.boardState(), err.Error()))
	}
	return r, nil
}

// workshopID is a Workshop item's ID in a subscription task's arguments (an ID or a URL).
var workshopID = regexp.MustCompile(`\d{6,}`)

// subscribing is the Workshop IDs of the subscriptions queued or running in this window: the
// steps after a sort show them in progress instead of asking for them again (16 §6.1).
func (s *API) subscribing() map[string]bool {
	out := map[string]bool{}
	if s.tasks == nil {
		return out
	}
	for _, t := range s.tasks.List() {
		if t.Kind != view.TaskSubscribe || t.End != 0 {
			continue
		}
		for _, a := range t.Args {
			for _, id := range workshopID.FindAllString(a, -1) {
				out[id] = true
			}
		}
	}
	return out
}

// ApplySortStep applies one list step after a sort as its own undoable edit (16 §6.1).
func (s *API) ApplySortStep(kind string) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	s.needs, s.board = nil, nil
	return s.after(view.ApplySortStep(s.a, kind))
}

// DownloadedToAdd is what a finished subscription task can add to the current list (16 §2.9):
// the status line offers "add to <list>" when it is not empty.
func (s *API) DownloadedToAdd(taskID string) (*view.AddOffer, error) {
	var task *app.Task
	for _, t := range s.tasks.List() {
		if t.ID == taskID {
			task = &t
			break
		}
	}
	if task == nil {
		return &view.AddOffer{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.DownloadedOffer(s.a, *task)
}

// AddDownloaded enables the downloaded Mods in the current list, one undo step.
func (s *API) AddDownloaded(refs []string) (*view.Result, error) {
	release, err := s.lockEdit()
	if err != nil {
		return nil, err
	}
	defer release()
	s.needs, s.board = nil, nil
	return s.after(view.AddDownloaded(s.a, refs))
}
