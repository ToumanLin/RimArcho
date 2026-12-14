package app

import "encoding/json"

// SaveSourceCheckForTest stores an update check's result as CheckSubscriptionSource would,
// so a test can say what a check found without Steam.
func (a *App) SaveSourceCheckForTest(kind string, c SourceCheck) {
	b, _ := json.Marshal(c)
	a.Store.SetMeta(a.subscriptionCheckKey(kind), string(b))
}
