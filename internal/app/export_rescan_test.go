package app

// SetFolderEntriesVersion stands in for a release that changed what a scan reads (04 §1.6):
// records of the old version count as none. The returned function puts it back.
func SetFolderEntriesVersion(v string) func() {
	old := folderEntriesVersion
	folderEntriesVersion = v
	return func() { folderEntriesVersion = old }
}
