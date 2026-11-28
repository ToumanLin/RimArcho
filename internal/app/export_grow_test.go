package app

// SetFullLogReads makes a analyse every log from its first byte (TestGrowingLogEqualsFullAnalysis).
func SetFullLogReads(a *App, on bool) { a.fullLogReads = on }

// GrowingLogs is how many files have kept growing-log state and how many clusters were
// taken from the attribution memo.
func GrowingLogs() (files, hits int) { return growingLogs() }
