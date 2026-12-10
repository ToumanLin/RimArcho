//go:build !windows && !linux

package gametest

func steamLibraryLoaded(int) string { return "" }
