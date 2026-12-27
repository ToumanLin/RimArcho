package feedback

import (
	"regexp"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

var operationVersion = regexp.MustCompile("^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}(-network[.][1-9][0-9]{0,3})?$")

func OperationBuild(v string) bool { return operationVersion.MatchString(v) }

func operationExtras(p netcfg.Performance) bool {
	if p.Action != "" && (p.Action != "download" && p.Action != "update" || p.Operation != "delivery" && (p.Operation != "connector" || p.Delivery == "")) {
		return false
	}
	if p.Build != "" && !OperationBuild(p.Build) {
		return false
	}
	if p.Connection != "" && (p.Cache != "network" && p.Cache != "validated" || p.Connection != "fresh" && p.Connection != "reused") {
		return false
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
