//go:build windows || cgo

package gui

import (
	"errors"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Diagnostics › Performance reports (16 §2.4.1, 19 §10.1).

// PerfList is the page's list of kept reports.
func (s *API) PerfList() (*view.PerfList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.a.Env()
	if err != nil {
		return nil, err
	}
	l := view.PerfListOf(s.a, e.GameVersion)
	if s.perfRun != nil {
		l.Running = view.PerfProgressOf(s.perfRun, time.Now())
	}
	return l, nil
}

// PerfPage is the report ref names (app.PerfReport), or two joined by "+".
func (s *API) PerfPage(ref string) (*view.PerfPage, error) {
	s.mu.Lock() // an automatic check reads the same open list
	defer s.mu.Unlock()
	r, err := s.a.PerfReport(ref)
	if err != nil {
		return nil, err
	}
	st, err := s.a.LoadoutSnapshot()
	if err != nil {
		return nil, err
	}
	return view.PerfPageOf(s.a, st, r, ref), nil
}

// PerfRunning is the report being made; nil when none is.
func (s *API) PerfRunning() *view.PerfProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.perfRun == nil {
		return nil
	}
	return view.PerfProgressOf(s.perfRun, time.Now())
}

// PerfSetup is what a run can be set up with; the saves come from the Saves page's reader.
func (s *API) PerfSetup() (*view.PerfSetup, error) {
	w := &s.saves.read
	w.mu.Lock()
	defer w.mu.Unlock()
	defer s.retainReader(w)
	r, err := s.savesSession()
	if err != nil {
		return nil, err
	}
	l, err := r.ListSaves()
	if err != nil {
		return nil, err
	}
	return view.PerfSetupOf(r, l)
}

// PerfWithout is what side B of spec leaves out, as the lists are now; ref is the report it
// was asked from ("" none).
func (s *API) PerfWithout(ref string, spec app.PerfSpec) (*view.PerfWithoutView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var from *app.PerfReport
	if ref != "" {
		from, _ = s.a.PerfReport(ref) // deleted meanwhile: nothing to compare with
	}
	return view.PerfWithoutOf(s.a, spec, from)
}

// PerfEstimate is how long spec should take.
func (s *API) PerfEstimate(spec app.PerfSpec) (view.PerfTime, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total, runs, err := s.a.EstimatePerf(spec)
	if err != nil {
		return view.PerfTime{}, err
	}
	return view.PerfTimeOf(total, runs), nil
}

// PerfSaveSetup keeps spec under name; PerfDropSetup forgets it. Both return what is kept.
func (s *API) PerfSaveSetup(name string, spec app.PerfSpec) ([]app.PerfSetup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.a.SavePerfSetup(name, spec); err != nil {
		return nil, err
	}
	return s.a.PerfSetups(), nil
}

func (s *API) PerfDropSetup(name string) ([]app.PerfSetup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.a.DeletePerfSetup(name); err != nil {
		return nil, err
	}
	return s.a.PerfSetups(), nil
}

// PerfRename names a report; "" gives it its save's name again.
func (s *API) PerfRename(id, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.a.RenamePerf(id, name)
	return err
}

// PerfPin keeps reports at the top of the list, or no longer.
func (s *API) PerfPin(ids []string, on bool) error {
	return s.eachPerf(ids, func(id string) error { _, err := s.a.PinPerf(id, on); return err })
}

// PerfDelete deletes reports; PerfRestore brings them back, for a week.
func (s *API) PerfDelete(ids []string) error {
	return s.eachPerf(ids, func(id string) error { _, err := s.a.DeletePerf(id); return err })
}

func (s *API) PerfRestore(ids []string) error { return s.eachPerf(ids, s.a.RestorePerf) }

func (s *API) eachPerf(ids []string, f func(string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	for _, id := range ids {
		errs = append(errs, f(id))
	}
	return errors.Join(errs...)
}

// perfExport is the report ref names as format, and the name its file gets.
func (s *API) perfExport(ref, format string) (b []byte, name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.a.PerfReport(ref)
	if err != nil {
		return nil, "", err
	}
	st, err := s.a.LoadoutSnapshot()
	if err != nil {
		return nil, "", err
	}
	b, err = view.PerfExport(s.a, st, r, format)
	return b, s.a.PerfFileName(r, view.PerfExportFormats[format]), err
}

// PerfText is a report as text, for the clipboard.
func (s *API) PerfText(ref string) (string, error) {
	b, _, err := s.perfExport(ref, "text")
	return string(b), err
}

// PerfExport writes a report as a web page or a data file, to the file picked in the save
// dialog; the sentence that says so, "" when the dialog was cancelled.
func (s *API) PerfExport(ref, format string) (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("No file dialog here. Use the desktop window"))
	}
	b, name, err := s.perfExport(ref, format)
	if err != nil {
		return "", err
	}
	ext := view.PerfExportFormats[format]
	file, err := s.x.native.saveFile(view.T("Export the report"), name, [][2]string{{"*" + ext, "*" + ext}})
	if err != nil || file == "" {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(file), ext) {
		file += ext
	}
	if err := s.a.WritePerfExport(file, b); err != nil {
		return "", err
	}
	return view.Tf("Exported to %s", file), nil
}

// PerfOpenFile keeps the report of a data file picked in the open dialog; its id, "" when the
// dialog was cancelled.
func (s *API) PerfOpenFile() (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("No file dialog here. Use the desktop window"))
	}
	file, err := s.x.native.openFile(view.T("Open a report file"), [][2]string{{"*" + app.PerfFileExt, "*" + app.PerfFileExt}, {"*.json", "*.json"}})
	if err != nil || file == "" {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.a.OpenPerf(file)
	if err != nil {
		return "", err
	}
	return r.ID, nil
}
