//go:build windows || cgo

package gui

import (
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The notice after an update (09 §3): RimArcho's Mod folders an older version kept on the
// local folder's drive, while the game is on another, move beside the game when the player
// says so. Asked once per window start, not again on the day of a "later", never again for
// these drives after "keep"; the start page's line opens it until then.

// DriveMoveAsk is the notice at this start, nil when there is none or it was asked already.
// The folders are measured on a session of their own, outside the window's lock.
func (s *API) DriveMoveAsk() (*view.DriveOffer, error) {
	if s.driveAsked.Swap(true) {
		return nil, nil
	}
	return s.driveOffer(true)
}

// DriveMoveOffer is the notice from the start page's line: also on the day of a "later".
func (s *API) DriveMoveOffer() (*view.DriveOffer, error) { return s.driveOffer(false) }

func (s *API) driveOffer(due bool) (*view.DriveOffer, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if es, err := r.Store.Envs(); err != nil || len(es) == 0 {
		return nil, err // the first-run guide comes first
	}
	p, err := r.GameDriveMovePlan(true)
	if err != nil || p == nil || !r.DriveMoveUndecided(p) || due && !r.DriveMoveDue(p) {
		return nil, err
	}
	return view.BuildDriveOffer(p), nil
}

// DriveMoveCheck is the notice for the folder the player chose with Change…: the room there,
// and a word when it is not the game's drive.
func (s *API) DriveMoveCheck(to string) (*view.DriveOffer, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	p, err := r.GameDriveMovePlanTo(true, to)
	if err != nil || p == nil {
		return nil, err
	}
	return view.BuildDriveOffer(p), nil
}

// DriveMoveStart is the notice's move into to (RimArcho\ on the game's drive, or the folder
// the player chose): one background task (view.TaskDriveMove).
func (s *API) DriveMoveStart(to string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.board = nil
	return settingQueued(s.queueSettingTaskLocked(view.TaskDriveMove, []string{"folder", "move-to-game-drive", "--to", to}, ""))
}

// DriveMoveLater is the notice's "later" (esc, a click outside): asked again on a later day.
func (s *API) DriveMoveLater() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.a.DriveMoveLater()
}

// DriveMoveKeep is the notice's "keep them": not asked again for these drives.
func (s *API) DriveMoveKeep() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.a.GameDriveMovePlan(false)
	if err != nil {
		return err
	}
	return s.a.KeepOffGameDrive(p)
}
