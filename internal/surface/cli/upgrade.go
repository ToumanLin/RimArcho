package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/surface/upgradewin"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// upgradeShowAfter: an upgrade that ends sooner shows nothing.
const upgradeShowAfter = 300 * time.Millisecond

// upgradeReport shows a database upgrade while app.Open runs it (04 §4): after
// upgradeShowAfter, a small native window for RimArcho.exe (no console; window), else lines
// on stderr (CLI, MCP, and the TUI before it takes the terminal). lang: the text follows
// ui.lang (GUI, TUI); otherwise it is English, like the CLI.
type upgradeReport struct {
	window, lang bool
	dbPath       string
	stderr       io.Writer

	mu      sync.Mutex
	p       store.UpgradeProgress
	started time.Time
	stop    chan struct{}
	done    chan struct{}
	win     *upgradewin.Window
	printed bool // the stderr line is open
	tty     bool
}

// progress is app.OpenOptions.Upgrade.
func (u *upgradeReport) progress(p store.UpgradeProgress) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.p = p
	if u.stop == nil {
		u.started = time.Now()
		u.stop, u.done = make(chan struct{}), make(chan struct{})
		go u.run()
	}
}

func (u *upgradeReport) run() {
	defer close(u.done)
	// not scheduled: redraws the upgrade progress (04 §4), a UI throttle
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-u.stop:
			return
		case <-t.C:
			u.mu.Lock()
			if time.Since(u.started) >= upgradeShowAfter {
				u.show()
			}
			u.mu.Unlock()
		}
	}
}

// show draws the current state (u.mu held).
func (u *upgradeReport) show() {
	if u.win == nil && !u.printed && u.lang {
		view.SetLang(store.PeekMeta(u.dbPath, "cfg:ui.lang"))
	}
	text := view.T("Upgrading the RimArcho database…")
	frac := -1.0
	if u.p.Total > 0 {
		frac = float64(u.p.Done) / float64(u.p.Total)
		text += fmt.Sprintf(" %d%%", int(frac*100))
	}
	switch {
	case u.window:
		if u.win == nil {
			u.win = openUpgradeWindow("RimArcho", text, store.PeekMeta(u.dbPath, "cfg:ui.archo.motion") != "off")
		}
		u.win.Update(text, frac)
	case !u.printed:
		if fi, err := os.Stderr.Stat(); err == nil && u.stderr == os.Stderr {
			u.tty = fi.Mode()&os.ModeCharDevice != 0
		}
		u.printed = true
		if u.tty {
			fmt.Fprint(u.stderr, "\r"+text)
		} else {
			fmt.Fprintln(u.stderr, view.Tf("Upgrading the RimArcho database (schema %d → %d)…", u.p.From, u.p.To))
		}
	case u.tty:
		fmt.Fprint(u.stderr, "\r"+text)
	}
}

// finish ends the display after app.Open returned; ok: the upgrade succeeded.
func (u *upgradeReport) finish(ok bool) {
	u.mu.Lock()
	if u.stop == nil {
		u.mu.Unlock()
		return
	}
	close(u.stop)
	u.mu.Unlock()
	<-u.done
	u.mu.Lock()
	defer u.mu.Unlock()
	u.win.Close()
	if u.printed {
		took := time.Since(u.started).Seconds()
		msg := view.Tf("The database was upgraded in %.1f s.", took)
		if !ok {
			msg = view.T("The database upgrade did not finish.")
		}
		if u.tty {
			fmt.Fprint(u.stderr, "\r\x1b[K")
		}
		fmt.Fprintln(u.stderr, msg)
	}
}

// openUpgradeWindow opens the progress window, with Pearl's icon when Archo is off (16 §8.6);
// tests replace it.
var openUpgradeWindow = func(title, text string, archo bool) *upgradewin.Window {
	upgradewin.SetArcho(archo)
	return upgradewin.Open(title, text)
}

// showOpenError is upgradewin.ShowError; tests replace it.
var showOpenError = upgradewin.ShowError

// openFailed reports an app.Open error in a message box when the program has no console
// (RimArcho.exe): otherwise the window would never appear and nothing would say why. The
// error is still written to stderr by the caller.
//
// The box follows the Windows display language, not ui.lang: the error text it carries comes
// from SQLite and Windows, and the setting lives in the database that failed to open. With
// ui.lang read from the database, an English Windows showed a Chinese sentence around an
// English error.
func (u *upgradeReport) openFailed(err error) {
	if !u.window {
		return
	}
	view.SetLang("auto")
	text := view.Tf("RimArcho could not open its database:\n%s", err.Error())
	if errors.Is(err, store.ErrPreRelease) {
		text = view.Tf("This database was made by a RimArcho development build from before 1.0, and this version cannot open it:\n%s\n\nMove or rename the file, then start RimArcho again to begin with a new database.", u.dbPath)
	}
	if home := filepath.Dir(u.dbPath); u.dbPath != "" && cannotWriteHome(home, err) {
		text = view.Tf("RimArcho could not write to its data folder:\n%s\n\nThis usually means that security software is blocking RimArcho, or that your account may not change this folder.\n\nAllow RimArcho in your security software, or check the folder's permissions. Then start RimArcho again.\n\nOriginal error: %s", home, err.Error())
		if exe, exeErr := os.Executable(); exeErr == nil && lowRights() {
			if askRepair("RimArcho", view.Tf("RimArcho could not write to its data folder:\n%s\n\nRimArcho's files are marked as low trust, so Windows runs it with low rights. The files are in:\n%s\n\nRemove the mark now? Windows will ask for permission.\n\nOriginal error: %s", home, filepath.Dir(exe), err.Error())) {
				u.repairLowRights(exe)
			}
			return
		}
	}
	var newer *store.ErrNewerSchema
	if errors.As(err, &newer) {
		text = view.Tf("This RimArcho is older than your data, so it cannot open it. Your lists and settings are safe.\n\nDownload the newest RimArcho. If you used Network Beta, that is the newest test version:\n%s\n\nOriginal error: %s", "https://github.com/ToumanLin/RimArcho/releases", err.Error())
	}
	showOpenError("RimArcho", text)
}

// askRepair is upgradewin.Ask; tests replace it.
var askRepair = upgradewin.Ask

// repairLowRights takes the low-trust mark off the programs beside exe and says how it went.
// It does not start RimArcho again: what a process with low rights starts has low rights too.
func (u *upgradeReport) repairLowRights(exe string) {
	if err := repairRights(exe); err != nil {
		showOpenError("RimArcho", view.Tf("The mark could not be removed.\n\nCopy RimArcho's folder to another drive, or download RimArcho again and extract it with Windows' own \"Extract all\".\n\nOriginal error: %s", err.Error()))
		return
	}
	showInfo("RimArcho", view.T("The mark is removed. Start RimArcho again."))
}

// showInfo is upgradewin.ShowInfo; tests replace it.
var showInfo = upgradewin.ShowInfo

// cannotWriteHome: err means that the data folder home, or a file in it, could not be created
// or written. A refusal at a path outside home does not count, except at a parent of a home
// that does not exist yet.
func cannotWriteHome(home string, err error) bool {
	if store.CannotWrite(err) {
		return true
	}
	if !errors.Is(err, fs.ErrPermission) && !errors.Is(err, syscall.EROFS) {
		return false
	}
	var path *fs.PathError
	var link *os.LinkError
	at := ""
	switch {
	case errors.As(err, &path):
		at = path.Path
	case errors.As(err, &link):
		at = link.New
	default:
		return false
	}
	return within(home, at) || path != nil && path.Op == "mkdir" && within(at, home)
}

// within: path is dir or lies inside it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
