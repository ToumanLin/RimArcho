//go:build windows && v118

package main

import "github.com/ToumanLin/RimArcho/internal/app"

// The "before" build: copy this folder into a checkout of v1.1.8 and build with -tags v118.
// v1.1.8 has no background mode, no kept folders and no scan rows.

func background(*app.App) {}

func opts(full, _ bool) app.ScanOptions { return app.ScanOptions{Full: full} }

func lastRow(*app.App) string { return "" }
