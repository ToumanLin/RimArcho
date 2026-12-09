//go:build windows || cgo

package gui

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// DirectoryMovePreview only reads the common incoming-link plan. The existing
// directory dialog displays these lines before its move button becomes active.
func (s *API) DirectoryMovePreview(id, path string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.a.PlanDirectoryMove(id, path)
	if err != nil {
		return nil, err
	}
	lines := view.Lines(p.Lines()) // "detach and reattach -> …" in the interface language (VM V3 bug 8)
	if id == app.LocalRootID {
		// RimArcho's local folder as a whole: which of its folders go with it, and which the
		// player moved elsewhere and stay
		moves, stay, err := s.a.LocalMoveFolders()
		if err != nil {
			return nil, err
		}
		head := []string{}
		for _, part := range []struct {
			title string
			dirs  []app.ManagedDirectory
		}{{"these move with it:", moves}, {"these stay where they are:", stay}} {
			var names []string
			for _, d := range part.dirs {
				// the backup library is a word to learn only once something is kept (16 §2.14)
				if d.Kind != "lock" || d.Status != "unused" {
					names = append(names, view.DirectoryLabel(d))
				}
			}
			if len(names) == 0 {
				continue
			}
			head = append(head, view.T(part.title), strings.Join(names, view.T(", ")))
		}
		lines = append(head, lines...)
	}
	if strings.HasPrefix(id, "game:") {
		e, err := s.a.Store.EnvByID(strings.TrimPrefix(id, "game:"))
		if err != nil {
			return nil, err
		}
		if e != nil {
			more, err := s.a.EnvGameChangePreview(e.Name, path)
			if err != nil {
				return nil, err
			}
			for _, line := range more {
				lines = append(lines, view.Text(line))
			}
		}
	}
	return lines, nil
}

// DirectoryMoveTarget is where "move to…" puts the directory for the folder the player
// chose: that folder when it is empty, else a folder of the directory's name inside it.
func (s *API) DirectoryMoveTarget(id, chosen string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.a.DirectoryMoveTarget(id, chosen)
}

func (s *API) PackRemovePreview(name string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := s.a.RemovePack(name, true)
	if err != nil {
		return nil, err
	}
	p, err := s.a.PlanIncomingLinks(dir, "")
	if err != nil {
		return nil, err
	}
	return view.Lines(p.Lines()), nil
}

// GameFolderLocate is what "locate" on Settings' game folder row does with the folder the
// player chose (#62): another game is the Game Config's change of game folder, as on the
// Game Config page (03 §6.2): Env names the Game Config and Lines say what the change does,
// for the confirmation. Env is "" when the folder is this game folder moved (folder set).
func (s *API) GameFolderLocate(id, path string) (*GameFolderLocate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, err := s.a.AnotherGameFolder(id, path)
	if err != nil || name == "" {
		return &GameFolderLocate{}, err
	}
	lines, err := s.a.EnvGameChangePreview(name, path)
	if err != nil {
		return nil, err
	}
	for i, line := range lines {
		lines[i] = view.Text(line)
	}
	lines = append([]string{view.Tf("Game Config %s starts this game from now on", name)}, lines...)
	return &GameFolderLocate{Env: name, Lines: lines}, nil
}

// GameFolderLocate: see API.GameFolderLocate.
type GameFolderLocate struct {
	Env   string   `json:"env,omitempty"`
	Lines []string `json:"lines,omitempty"`
}
