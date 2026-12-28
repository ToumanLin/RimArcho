//go:build windows || cgo

package gui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Import and export of the mod list (07 §7): the page previews a list before anything
// changes, and applies it as one undoable step; export writes a file or copies text.
// The file dialogs and the clipboard are the window's (Wails); the development harness
// has none; local-path editing belongs to the desktop window.

// native is what the window offers beyond the page; nil in the harness and in tests.
type native interface {
	openFile(title string, filters [][2]string) (string, error)
	openDir(title, start string) (string, error)
	saveFile(title, name string, filters [][2]string) (string, error)
	setClipboard(text string) bool
	clipboard() (string, bool)
}

// exchange is the API's import/export state: the list read for import, kept between its
// preview and its apply.
type exchange struct {
	manager *managerPreview
	native  native
	imp     *view.Import
	// follow: once applied, the list follows the collection imported (07 §7.6)
	follow bool
	seq    uint64
	envID  string // game that owns the checked new-list preview
	// settings: the Mod settings the last previewed list carries, kept after its import
	// so the player can apply them (07 §7.3)
	settings *app.PackSettings
}

// ImportSettings is "apply settings" after an import (07 §7.3): mods are package IDs (none:
// all), replace also replaces files that are here (each to the recycle bin first); dryRun
// is the per-Mod preview.
func (s *API) ImportSettings(mods []string, replace, dryRun bool) (*app.ListSettingsPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.x.settings.Empty() {
		return nil, errors.New(view.T("The list has no Mod options."))
	}
	p, err := s.a.ApplyListSettings(s.x.settings, mods, replace, dryRun)
	if err != nil {
		return nil, errors.New(view.Humanize(nil, err.Error()))
	}
	return p, nil
}

// ImportFollow says whether applying the previewed collection makes the list follow it.
func (s *API) ImportFollow(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.x.follow = on
}

var listFilters = [][2]string{
	{"Mod lists (*.xml;*.rml;*.json;*.txt;*.rws)", "*.xml;*.rml;*.json;*.txt;*.rws"},
	{"All files (*.*)", "*.*"},
}

// Exchange says what the page can use: native dialogs and the default export directory.
type Exchange struct {
	Dialogs bool                `json:"dialogs"`
	Dir     string              `json:"dir"`
	Formats []view.ExportFormat `json:"formats"`
	// Game is the current Game Config's ModsConfig.xml: the Import page's "the game's
	// current list" card (16 §2.18); nil when it has none.
	Game *GameList `json:"game,omitempty"`
}

// GameList is the game's own ModsConfig.xml and how many Mods it enables.
type GameList struct {
	Path string `json:"path"`
	Mods int    `json:"mods"`
}

// ExchangeInfo supplies file and clipboard capabilities for the sub-pages (16 §2.17).
func (s *API) ExchangeInfo() *Exchange {
	s.mu.Lock()
	defer s.mu.Unlock()
	x := &Exchange{Dialogs: s.x.native != nil, Dir: view.DefaultExportDir(), Formats: view.ExportFormats(s.a)}
	if e, err := s.a.Env(); err == nil && e != nil {
		path := env.ModsConfigPath(e.UserDataRoot)
		if mc, err := env.ReadModsConfig(path); err == nil {
			x.Game = &GameList{Path: path, Mods: len(mc.ActiveMods)}
		}
	}
	return x
}

// PickFolder shows the folder dialog (the guide's game folder, the settings page's folders),
// starting at start when it exists; "" when it was cancelled. Without a window (the
// development harness) it is an error: select paths in the desktop window.
func (s *API) PickFolder(start string) (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("No folder dialog here. Use the desktop window."))
	}
	start = strings.Trim(strings.TrimSpace(start), `"'`)
	for start != "" {
		if st, err := os.Stat(start); err == nil && st.IsDir() {
			break
		}
		parent := filepath.Dir(start)
		if parent == start {
			start = ""
			break
		}
		start = parent
	}
	return s.x.native.openDir(view.T("Choose a folder"), start)
}

// PickProgram chooses an external tool's executable in the native file dialog.
func (s *API) PickProgram() (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("No file dialog here. Use the desktop window"))
	}
	return s.x.native.openFile(view.T("Choose a program"), nil)
}

// PickUpdateZip chooses a RimArcho release zip the player downloaded in the browser (the
// manual update, 17 §5.1); "" when it was cancelled.
func (s *API) PickUpdateZip() (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("No file dialog here. Use the desktop window"))
	}
	return s.x.native.openFile(view.T("Choose the downloaded RimArcho zip"), [][2]string{{"Zip (*.zip)", "*.zip"}})
}

// PickImportFile shows the open dialog; "" when it was cancelled or there is none.
func (s *API) PickImportFile() (string, error) {
	if s.x.native == nil {
		return "", nil
	}
	return s.x.native.openFile(view.T("Import a mod list"), listFilters)
}

// PickAnyImport is the Import page's one file dialog: lists, saves, packs and other
// managers' data (16 §2.18); "" when it was cancelled or there is no window.
func (s *API) PickAnyImport() (string, error) {
	if s.x.native == nil {
		return "", nil
	}
	return s.x.native.openFile(view.T("Import"), [][2]string{
		{"Lists, saves, packs, manager data (*.xml;*.rml;*.json;*.txt;*.rws;*.archopack;*.db)", "*.xml;*.rml;*.json;*.txt;*.rws;*.archopack;*.db"},
		{"All files (*.*)", "*.*"},
	})
}

// PickPackFile selects an archive for the guide; cancellation leaves the guide unchanged.
func (s *API) PickPackFile() (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("No file dialog here. Use the desktop window"))
	}
	return s.x.native.openFile(view.T("Choose a pack"), [][2]string{{"RimArcho pack (*.archopack)", "*.archopack"}})
}

// PickExportFile shows the save dialog for a format; "" when it was cancelled.
func (s *API) PickExportFile(format string) (string, error) {
	if s.x.native == nil {
		return "", nil
	}
	s.mu.Lock()
	name, ext := "", ""
	for _, f := range view.ExportFormats(s.a) {
		if f.ID == format {
			name, ext = f.File, filepath.Ext(f.File)
		}
	}
	s.mu.Unlock()
	filters := [][2]string{{"*" + ext, "*" + ext}, {"All files (*.*)", "*.*"}}
	return s.x.native.saveFile(view.T("Export the mod list"), name, filters)
}

// Clipboard reads the clipboard's text ("" when the window has none to offer; the page
// then asks the browser).
func (s *API) Clipboard() string {
	if s.x.native == nil {
		return ""
	}
	t, _ := s.x.native.clipboard()
	return t
}

// ImportPreview reads a list (kind: file, text or collection) and shows what importing it
// would do; nothing changes yet.
func (s *API) ImportPreview(kind, src string) (*view.ImportPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.x.seq++
	s.x.imp = nil
	imp, err := view.ReadImport(s.a, kind, src)
	if err != nil {
		return nil, errors.New(view.Humanize(s.boardState(), err.Error()))
	}
	p, err := view.PreviewImport(s.a, imp)
	if err != nil {
		return nil, err
	}
	s.x.imp, s.x.settings = imp, imp.List.Settings
	s.x.follow = imp.Collection != nil // ticked by default (16 §2.17)
	return p, nil
}

// ImportApply puts the previewed list into the workspace: it replaces the enabled list,
// or with merge adds the installed mods it has that the list lacks. One undo step;
// ModsConfig.xml is written only by save.
func (s *API) ImportApply(merge bool) (string, error) {
	release, err := s.lockEdit()
	if err != nil {
		return "", err
	}
	defer release()
	if s.x.imp == nil {
		return "", errors.New(view.T("Nothing to import"))
	}
	imp := s.x.imp
	s.x.imp = nil
	s.needs = nil
	t, err := view.ApplyImport(s.a, imp, merge)
	if err == nil && s.x.follow {
		if st, e := s.a.Loadout(); e == nil {
			if e := view.FollowImported(s.a, imp, st.Plan.ID); e != nil {
				t += "    " + view.ErrorText(e.Error())
			}
		}
	}
	return s.text(t, err)
}

// ExportSave writes the list to a file. overwrite is for paths the save dialog chose (it
// asked); a typed path never replaces a file.
func (s *API) ExportSave(format, path string, overwrite bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.ExportTo(s.a, format, path, overwrite)
}

// ExportCopy renders the list in a short format and puts it on the clipboard; the text
// comes back so the page can copy it itself where the window has no clipboard.
type Copied struct {
	Text   string `json:"text"`
	Copied bool   `json:"copied"`
	Line   string `json:"line"`
}

// ExportCopy copies the list (a share code, the text list).
func (s *API) ExportCopy(format string) (*Copied, error) {
	s.mu.Lock()
	t, err := view.ExportText(s.a, format)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	c := &Copied{Text: strings.TrimRight(t, "\n")}
	if s.x.native != nil {
		c.Copied = s.x.native.setClipboard(c.Text)
	}
	c.Line = view.Tf("Copied: %s", firstLine(c.Text))
	if len([]rune(c.Line)) > 90 {
		c.Line = string([]rune(c.Line)[:89]) + "…"
	}
	return c, nil
}

// pickResult turns the dialog's "cancelled by user" error into an empty choice: cancelling a
// picker changes nothing and is not a failure (VM round 2026-11-05: Settings › folders
// showed "✗ cancelled by user", in English, after Cancel). The error is Wails' internal
// cfd.ErrorCancelled, so it is matched by its text.
func pickResult(path string, err error) (string, error) {
	if err != nil && err.Error() == "cancelled by user" {
		return "", nil
	}
	return path, err
}

// wailsNative is the window's dialogs and clipboard.
type wailsNative struct{ app *application.App }

func (w wailsNative) openFile(title string, filters [][2]string) (string, error) {
	d := w.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false)
	for _, f := range filters {
		d.AddFilter(f[0], f[1])
	}
	if win := w.app.Window.Current(); win != nil {
		d.AttachToWindow(win)
	}
	return pickResult(d.PromptForSingleSelection())
}

func (w wailsNative) openDir(title, start string) (string, error) {
	d := w.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true)
	if start != "" {
		d.SetDirectory(start)
	}
	if win := w.app.Window.Current(); win != nil {
		d.AttachToWindow(win)
	}
	return pickResult(d.PromptForSingleSelection())
}

func (w wailsNative) saveFile(title, name string, filters [][2]string) (string, error) {
	d := w.app.Dialog.SaveFile().SetFilename(name).SetDirectory(view.DefaultExportDir())
	d.SetMessage(title)
	for _, f := range filters {
		d.AddFilter(f[0], f[1])
	}
	if win := w.app.Window.Current(); win != nil {
		d.AttachToWindow(win)
	}
	path, err := pickResult(d.PromptForSingleSelection())
	if err != nil || path == "" {
		return path, err
	}
	return withEnding(path, filters[0][1])
}

// withEnding gives a name typed without its ending the one of the dialog's first filter
// ("*.archopack"): GTK's dialog saves it as typed, and the open dialog then hides the file
// (Linux round 13, finding 11). Another ending of letters is the player's choice and stays.
// The dialog asked about replacing the name as typed, not this one, so a file that has it
// already is refused.
func withEnding(path, pattern string) (string, error) {
	ext := strings.TrimPrefix(pattern, "*")
	own := strings.TrimPrefix(filepath.Ext(path), ".")
	letters := own != "" && strings.IndexFunc(own, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
	if ext == "" || letters || strings.HasSuffix(strings.ToLower(path), strings.ToLower(ext)) {
		return path, nil
	}
	path += ext
	if _, err := os.Stat(path); err == nil {
		return "", errors.New(view.Tf("%s already exists. Choose it in the dialog to replace it.", filepath.Base(path)))
	}
	return path, nil
}

func (w wailsNative) setClipboard(text string) bool { return w.app.Clipboard.SetText(text) }
func (w wailsNative) clipboard() (string, bool)     { return w.app.Clipboard.Text() }
