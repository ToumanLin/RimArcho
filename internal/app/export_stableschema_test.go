package app

import "testing"

// SetStableSchema makes the stable release before a test build one that reads schema v.
func SetStableSchema(t testing.TB, v int) {
	old := stableSchema
	stableSchema = v
	t.Cleanup(func() { stableSchema = old })
}
