package app

// StandInFor is the Mods/ folder a launch of pack keeps standing in for the pack's copy
// in folder when the move is not made (planPackEntries with keep), "" when none.
func (a *App) StandInFor(pack, folder string) (string, error) {
	p, err := a.ReadPack(pack)
	if err != nil {
		return "", err
	}
	st, err := a.Loadout()
	if err != nil {
		return "", err
	}
	pp := planPackEntries(st, p, pack, a.packPath(pack), a.ModsCopies(st.Ix), true)
	if m := pp.useLocal[folder]; m != nil {
		return m.Rel, nil
	}
	return "", nil
}
