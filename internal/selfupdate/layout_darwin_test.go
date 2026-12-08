package selfupdate

// The swap, journal and manifest work the same everywhere. Their tests build a flat
// program folder from Files (archo, README.md, monitor, …); on macOS, whose release is the
// one bundle RimArcho.app (MacBundle), they run with the Linux layout instead.
func init() { Files = releaseFiles("linux") }
