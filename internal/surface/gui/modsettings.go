//go:build windows || cgo

package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Mod library › Mod settings (16 §2.9 "Mod settings"): the current list's Mods that have
// settings and what one file stores. Reads use their own session over the persisted list
// (WorkspaceSnapshot), as Mod library's do, off the window's own session; a change uses the
// window's session.

func (s *API) modSettingsReader() (*app.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.a.Uninstalled {
		return nil, errors.New("RimArcho was uninstalled; account operations are disabled")
	}
	return s.readInventorySession()
}

// ModSettings is the page's table: one row per settings file of the current list's Mods.
func (s *API) ModSettings() (*view.ModSettingsPage, error) {
	return join(&s.flight, "ModSettings", s.modSettingsRead)
}

func (s *API) modSettingsRead() (*view.ModSettingsPage, error) {
	r, err := s.modSettingsReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer s.free.soon()
	l, err := r.ModSettings()
	if err != nil {
		return nil, err
	}
	p := view.ModSettingsRows(l)
	rec, err := r.SettingsRecording()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	busy, step, since := s.busy["record"], s.recordStep, s.recordAt
	s.mu.Unlock()
	rec.Recording = busy
	view.SettingsHints(p, l, rec)
	e, err := r.Env()
	if err != nil {
		return nil, err
	}
	p.Record = view.SettingsRecordOf(l, rec, func(n int) app.RecordEstimate { return r.EstimateRecording(e, n) })
	if p.Record != nil && busy {
		p.Record.Busy, p.Record.Step, p.Record.Ms = true, &step, time.Since(since).Milliseconds()
	}
	if rec.Running {
		p.Locked = view.T("Game running · values change here once it closes")
	}
	return p, nil
}

// ModSettingChange is SetModSetting's reply: what was written, and the file read again.
type ModSettingChange struct {
	Message string                  `json:"message"`
	Backup  string                  `json:"backup,omitempty"`
	Detail  *view.ModSettingsDetail `json:"detail"`
}

// SetModSetting changes one value of a Mod's settings file or HugsLib pack (class: its key)
// to value, or resets it (16 §2.9): only while no game runs, after backing the file up. old
// is the stored text the page showed ("" not stored); a file changed since is refused.
func (s *API) SetModSetting(instance, class, name, value, old string, reset bool) (*ModSettingChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.a.Uninstalled {
		return nil, errors.New("RimArcho was uninstalled; account operations are disabled")
	}
	ix, err := s.a.Index()
	if err != nil {
		return nil, err
	}
	m := ix.ByID[instance]
	if m == nil {
		return nil, fmt.Errorf("no mod %s", instance)
	}
	w, err := s.a.EditModSettings(m, class, []app.SettingEdit{{Name: name, Value: value, Reset: reset, Old: &old}}, false)
	if err != nil {
		var ie *app.SettingInputError
		if errors.As(err, &ie) {
			return nil, errors.New(view.SettingErrorText(ie))
		}
		return nil, err
	}
	sm, err := s.a.ModSettingsOf(m)
	if err != nil {
		return nil, err
	}
	d := view.ModSettingsFileDetail(sm, class)
	label, now := name, value
	for _, v := range d.Values {
		if v.Key == name || v.Name == name {
			label, now = v.Key, v.Text
			if v.Kind == "bool" {
				now = view.Fragment(now) // "On" in the table, "is now on" in the line (GitHub #78)
			}
		}
	}
	if d.Window != nil {
		// a control of the game's window is called what the window calls it
		for _, c := range d.Window.Controls {
			if c.Name == name && c.Label != "" {
				label, now = view.WindowLabel(c.Label), c.Text
				if c.Kind == "checkbox" || c.Kind == "radio" {
					now = view.Fragment(now) // "On"/"Chosen" in the table, lowered in the line (GitHub #78)
				}
				// a label that ends with the value ("Range: 35") would say it twice
				if t := strings.TrimSuffix(label, c.Value); c.Value != "" && t != label && strings.TrimRight(t, ": \uff1a") != "" {
					label = strings.TrimRight(t, ": \uff1a")
				}
			}
		}
	}
	return &ModSettingChange{Message: view.SettingsWriteText(w, label, now), Backup: w.Backup, Detail: d}, nil
}

// ModSettingsFile is what one of a Mod's settings files stores (class: its Mod class). The
// page passes the instance and class, never a path.
func (s *API) ModSettingsFile(instance, class string) (*view.ModSettingsDetail, error) {
	r, err := s.modSettingsReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	ix, err := r.Index()
	if err != nil {
		return nil, err
	}
	m := ix.ByID[instance]
	if m == nil {
		return nil, fmt.Errorf("no mod %s", instance)
	}
	sm, err := r.ModSettingsOf(m)
	if err != nil {
		return nil, err
	}
	return view.ModSettingsFileDetail(sm, class), nil
}

// OpenModSettingsFolder shows the environment's Config folder, where settings files are.
func (s *API) OpenModSettingsFolder() error {
	s.mu.Lock()
	ix, err := s.a.Index()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if ix.Env.UserDataRoot == "" {
		return errors.New(view.T("Folder not found"))
	}
	dir := filepath.Join(ix.Env.UserDataRoot, "Config")
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errors.New(view.T("Folder not found"))
	}
	if s.openDir != nil {
		return s.openDir(dir)
	}
	return openDir(dir)
}

// OpenModSettingsFile opens a settings file, named as the page shows it, in the system's
// program for it (GitHub #112).
func (s *API) OpenModSettingsFile(name string) error {
	s.mu.Lock()
	ix, err := s.a.Index()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	p, err := app.SettingsFilePath(ix, name)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(view.T("File not found"))
	}
	if err != nil {
		return err
	}
	if s.openDir != nil {
		return s.openDir(p)
	}
	return openDir(p)
}

// ModSettingsFiles is the page's other views (16 §2.9 "All files"): every file of the
// Config folder and where it stands.
func (s *API) ModSettingsFiles() (*view.ConfigFilesPage, error) {
	r, err := s.modSettingsReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	defer s.free.soon()
	cf, err := r.ModSettingsFiles()
	if err != nil {
		return nil, err
	}
	p := view.ConfigFileRows(cf)
	if g, _ := r.RunningGame(); g != nil {
		p.Locked = view.T("Game running · files move once it closes")
	}
	return p, nil
}

// RecycleModSettings moves Mod settings files (names in the Config folder) to the recycle
// bin, after the page's confirmation (16 §2.9 "Cleanup", 02 §1).
func (s *API) RecycleModSettings(files []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.a.Uninstalled {
		return "", errors.New("RimArcho was uninstalled; account operations are disabled")
	}
	r, err := s.a.RecycleModSettings(files, false)
	if err != nil {
		return "", settingsErr(err)
	}
	if len(r.Files) == 0 && len(r.Failed) > 0 {
		return "", errors.New(view.SettingsRecycleText(r))
	}
	return view.SettingsRecycleText(r), nil
}

// ResetModSettings is one Mod's "Reset to defaults": its settings files go to the recycle
// bin (16 §2.9 "Cleanup").
func (s *API) ResetModSettings(instance string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.a.Uninstalled {
		return "", errors.New("RimArcho was uninstalled; account operations are disabled")
	}
	ix, err := s.a.Index()
	if err != nil {
		return "", err
	}
	m := ix.ByID[instance]
	if m == nil {
		return "", fmt.Errorf("no mod %s", instance)
	}
	r, err := s.a.ResetModSettings(m, false)
	if err != nil {
		return "", settingsErr(err)
	}
	if len(r.Files) == 0 && len(r.Failed) > 0 {
		return "", errors.New(view.SettingsRecycleText(r))
	}
	return view.Tf("%s starts with its defaults", m.DisplayName()) + "; " + view.Fragment(view.SettingsRecycleText(r)), nil
}

// ModSettingsSources are the Game Configs settings can be copied from: every other one
// with its own user data folder.
func (s *API) ModSettingsSources() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.a.Env()
	if err != nil {
		return nil, err
	}
	envs, err := s.a.Store.Envs()
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range envs {
		// one saves folder is one set of settings: nothing to copy
		if e.ID != cur.ID && store.UserDataKey(e.UserDataRoot) != store.UserDataKey(cur.UserDataRoot) {
			out = append(out, e.Name)
		}
	}
	return out, nil
}

// CopyModSettingsFrom previews (dryRun) or copies the current list's Mods' settings from
// another Game Config (16 §2.9 "Copy from another Game Config"); instances: only these
// Mods, none for all.
func (s *API) CopyModSettingsFrom(from string, instances []string, dryRun bool) (*view.SettingsCopyView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.a.Uninstalled {
		return nil, errors.New("RimArcho was uninstalled; account operations are disabled")
	}
	p, err := s.a.CopyModSettingsFrom(from, instances, dryRun)
	if err != nil {
		return nil, settingsErr(err)
	}
	return view.SettingsCopyLines(p), nil
}

// settingsErr translates a refusal app gives in its own words.
func settingsErr(err error) error {
	var ie *app.SettingInputError
	if errors.As(err, &ie) {
		return errors.New(view.SettingErrorText(ie))
	}
	return err
}

// CompareModOptions rechecks both configs for selected rows before a single file edit.
func (s *API) CompareModOptions(from, target, instance, class string, selected []app.OptionPair) ([]app.OptionPair, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.a.Uninstalled {
		return nil, errors.New("RimArcho was uninstalled")
	}
	return s.a.OptionPairs(from, target, instance, class, selected)
}
