package app

// LogOwner is logOwner for tests: own is true only for a positive match; false with no
// error is an unknown owner (06 §4).
func LogOwner(a *App, st *LoadoutState, path string) (own bool, err error) {
	return a.logOwner(st, path)
}

// WaylithHeaderData exposes waylithHeaderData to the external tests.
func WaylithHeaderData(header []byte) (string, bool) { return waylithHeaderData(header) }
