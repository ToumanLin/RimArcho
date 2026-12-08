//go:build !windows && !linux && !darwin

package fsscan

func storageKind(string) diskKind { return diskUnknown }
