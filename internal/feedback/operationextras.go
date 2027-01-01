package feedback

import (
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

var operationVersion = regexp.MustCompile("^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}(-network[.][1-9][0-9]{0,3})?$")

func OperationBuild(v string) bool { return operationVersion.MatchString(v) }

var workshopStats = regexp.MustCompile("^(none|fresh|reused)/(off|used|unused)/(clear|cm|api|web|held)$")

func validReadLabels(p netcfg.Performance) bool {
	if p.ReadPolicy != "" && (p.Operation != "workshop" || p.Role != "notes" || p.ReadStats == "" || p.ReadPolicy != "warm350" && p.ReadPolicy != "warm950") {
		return false
	}
	if p.ReadStats != "" && (p.Operation != "workshop" || !workshopStats.MatchString(p.ReadStats)) {
		return false
	}
	return true
}

func validSteps(p netcfg.Performance) bool {
	if p.Steps == "" {
		return true
	}
	if p.Operation != "delivery" || len(p.Steps) > 360 || !(p.Role == "bootstrap" && p.Source == "steam" || p.Role == "release" && p.Source == "github") {
		return false
	}
	seen := map[string]bool{}
	for _, row := range strings.Split(p.Steps, ",") {
		parts := strings.Split(row, "/")
		if len(parts) != 3 || seen[parts[0]] || !slices.Contains([]string{"ok", "fail", "mixed"}, parts[1]) || !slices.Contains([]string{"lt250ms", "lt1s", "lt3s", "lt10s", "lt60s", "gte60s"}, parts[2]) {
			return false
		}
		seen[parts[0]] = true
		switch parts[0] {
		case "login", "metadata", "manifest", "chunks", "verify", "backup", "cdn", "cncdn", "steamcmd":
		case "discovery", "version", "checksum", "archive":
			if p.Role != "release" {
				return false
			}
		case "github", "lanzou", "install":
			if p.Role != "bootstrap" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func validBlocks(p netcfg.Performance) bool {
	if p.Blocks != "" && (!netcfg.ValidBlockBands(p.Blocks) || p.Build == "" || p.Action == "" || p.Cache != "network" ||
		!(p.Operation == "connector" && p.Source == "steam" && p.SteamKind != "game" && p.Delivery != "" ||
			p.Operation == "delivery" && (p.Source == "steam" && p.Role == "bootstrap" || p.Source == "github" && p.Role == "release"))) {
		return false
	}
	return true
}

func operationExtras(p netcfg.Performance) bool {
	if !validBlocks(p) || !validSteps(p) {
		return false
	}
	if !validReadLabels(p) {
		return false
	}
	if p.Action != "" && (p.Action != "download" && p.Action != "update" || p.Operation != "delivery" && (p.Operation != "connector" || p.Delivery == "")) {
		return false
	}
	if p.Build != "" && !OperationBuild(p.Build) {
		return false
	}
	if p.Connection != "" && (p.Cache != "network" && p.Cache != "validated" || p.Connection != "fresh" && p.Connection != "reused") {
		return false
	}
	if p.Operation == "workshop" {
		return workshopExtras(p)
	}
	if p.Delivery != "" || p.Elapsed != "" {
		if p.Operation != "connector" || !slices.Contains([]string{"rsc", "steamcmd", "fallback", "mixed", "partial", "failed", "canceled", "local"}, p.Delivery) || !slices.Contains([]string{"lt250ms", "lt1s", "lt3s", "lt10s", "lt60s", "gte60s"}, p.Elapsed) {
			return false
		}
	}
	switch p.Operation {
	case "delivery":
		if p.Cache != "network" {
			return false
		}
		switch p.Source {
		case "steam":
			return p.Role == "bootstrap" || p.Role == "rsc" || p.Role == "steamcmd" || p.Role == "mixed" || p.Role == "fallback"
		case "gitgud":
			return p.Role == "archive"
		case "loverslab":
			return p.Role == "site" || p.Role == "browser"
		case "github":
			return p.Role == "release"
		}
		return false
	case "page":
		if p.Source == "steam" {
			return slices.Contains([]string{"", "api", "notes", "community", "static"}, p.Role)
		}
	}
	return p.Role == ""
}

func workshopExtras(p netcfg.Performance) bool {
	validRoute := p.Delivery == "rsc" || p.Delivery == "rsc-web" || p.Delivery == "web-rsc" || p.Delivery == "rsc-web-rsc"
	if !validRoute || p.Source != "steam" || p.Cache != "network" || p.Connection != "" || !slices.Contains([]string{"details", "notes", "language"}, p.Role) || !slices.Contains([]string{"ok", "error", "partial"}, p.Result) {
		return false
	}
	if p.First == "na" || p.Delivery == "rsc" {
		return p.Delivery == "rsc" && p.Elapsed == "na" && p.First == p.Total
	}
	return slices.Contains([]string{"lt250ms", "lt1s", "lt3s", "lt10s", "lt60s", "gte60s"}, p.Elapsed)
}
