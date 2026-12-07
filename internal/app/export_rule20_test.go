package app

// Rule20AnalysisLoadout exposes analysisLoadout, the list an analysis reads beside a test run
// (20 §2, 14 §1 "Busy"), to the 20 §2 guards.
func (a *App) Rule20AnalysisLoadout() (*LoadoutState, error) { return a.analysisLoadout() }
