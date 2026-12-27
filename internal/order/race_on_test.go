//go:build race

package order

// raceBuild: the test binary has the race detector (17 §4 "Concurrency").
const raceBuild = true
