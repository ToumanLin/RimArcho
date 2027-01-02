package app

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Earlier terms offered manual installation only. Never upgrade that consent.
const NetworkBetaOn = "on:2"

func (a *App) NetworkBetaChosen() bool {
	return a.Store != nil && a.ResearchChosen() && a.Store.Meta("cfg:network.beta") == NetworkBetaOn
}

func (a *App) LeavingNetworkBeta() bool {
	return selfupdate.NetworkBuild(a.SelfVersionNow()) && !a.NetworkBetaChosen()
}

// stableSchema is store.StableSchema; tests replace it.
var stableSchema = store.StableSchema

// StableTooOld: the stable release before this test build cannot open the data, which this
// build has upgraded. Leaving Network Beta then waits for the next stable release (17 §5.1).
func (a *App) StableTooOld() bool { return store.SchemaVersion > stableSchema }

func (a *App) selfCandidate(r *selfupdate.Release) bool {
	if r == nil {
		return false
	}
	cur := a.SelfVersionNow()
	if selfupdate.NetworkBuild(r.Version) && (!a.NetworkBetaChosen() || !r.Prerelease) {
		return false
	}
	if a.LeavingNetworkBeta() {
		if r.Prerelease || selfPrerelease(r.Version) {
			return false
		}
		if r.Version == selfupdate.NetworkBase(cur) && !a.StableTooOld() && !r.Mirror && r.Via == "" && r.Installable() == nil {
			return true
		}
	}
	return selfupdate.Newer(cur, r.Version)
}

func (a *App) installCandidate(picked string) (*selfupdate.Release, error) {
	var err error
	cur := a.SelfVersionNow()
	if _, ok := selfupdate.Compare(cur, cur); !ok {
		return nil, errors.New("Development builds are not updated. Build or download a release.")
	}
	r := a.SelfUpdatePending()
	if picked != "" {
		if selfupdate.NetworkBuild(manualSelfVersion(filepath.Base(picked))) || (r != nil && (selfupdate.NetworkBuild(r.Version) || selfupdate.NetworkBase(cur) == r.Version)) {
			return nil, errors.New("Choose Check for updates instead of picking a file to switch versions.")
		}

		if r, err = pickedSelfRelease(cur, picked, r); err != nil {
			return nil, err
		}
	}
	if r == nil {
		return nil, fmt.Errorf("RimArcho %s is the newest known version. Check for updates first.", cur)
	}
	if selfupdate.NetworkBuild(r.Version) && !a.NetworkBetaChosen() {
		return nil, errors.New("You turned off Network Beta. Check for updates again.")
	}
	return r, nil
}
