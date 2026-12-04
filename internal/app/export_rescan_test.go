package app

// SetFolderEntriesVersion stands in for a release that changed what a scan reads (04 §1.6):
// records of the old version count as none. The returned function puts it back.
func SetFolderEntriesVersion(v string) func() {
	old := folderEntriesVersion
	folderEntriesVersion = v
	return func() { folderEntriesVersion = old }
}

// OwnWrite is App.ownWrite: called before RimArcho writes names in dir, the returned
// function after.
func (a *App) OwnWrite(dir string, names []string) func() { return a.ownWrite(dir, names) }

// SetListed has f see each folder listing as it is taken (another tool may then change the
// folder); the returned function removes it.
func SetListed(f func(dir string, l map[string]int64)) func() {
	listed = f
	return func() { listed = nil }
}
