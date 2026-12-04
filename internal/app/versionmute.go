package app

import (
	"encoding/json"
	"fmt"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// SetVersionMute changes a global preference for packages resolved from mod references.
// Resolution and validation finish before the batch is written.
func (a *App) SetVersionMute(refs []string, mm string, muted bool) error {
	if len(refs) == 0 {
		return fmt.Errorf("give at least one mod reference")
	}
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	if mm == "" {
		mm = st.GameMM()
	}
	if env.MajorMinor(mm) != mm || mm == "" {
		return fmt.Errorf("%q is not a game minor version: write 1.7", mm)
	}
	var packages []string
	for _, ref := range refs {
		// Package references (pkg: or bare) also allow undo after the mod was removed.
		pkg, explicit := PackageRef(ref)
		if !explicit {
			m, err := st.Ix.ResolveOne(ref)
			if err != nil {
				return err
			}
			pkg = m.PackageID
		}
		pkg = store.VersionMuteKey(pkg)
		if pkg == "" {
			return fmt.Errorf("%q has no package id", ref)
		}
		packages = append(packages, pkg)
	}
	if err := a.Store.SetVersionMutes(packages, mm, muted); err != nil {
		return err
	}
	return a.stampVersionMutes(packages, mm, muted)
}

// versionMuteTimesKey: when each version mute was made, "<mm>|<package>" → Unix seconds, for
// Settings › ignored warnings (16 §2.14). Mutes made before 1.1.9 have no time.
const versionMuteTimesKey = "version_mute.at"

func (a *App) versionMuteTimes() map[string]int64 {
	out := map[string]int64{}
	json.Unmarshal([]byte(a.Store.Meta(versionMuteTimesKey)), &out)
	return out
}

func (a *App) stampVersionMutes(packages []string, mm string, muted bool) error {
	return a.Store.UpdateMeta(versionMuteTimesKey, func(old string) (string, error) {
		at := map[string]int64{}
		json.Unmarshal([]byte(old), &at)
		for _, pkg := range packages {
			if muted {
				at[mm+"|"+pkg] = a.Now().Unix()
			} else {
				delete(at, mm+"|"+pkg)
			}
		}
		b, err := json.Marshal(at)
		return string(b), err
	})
}
