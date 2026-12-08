package app

// SubscribedSource registers RimArcho's subscription folder as a source, as the first
// subscription's install does (installedSubscription), so a test can write records without Git.
func (a *App) SubscribedSource() error {
	_, err := a.sharedSource(SubscribedLabel, a.SubscribedDir())
	return err
}
