package feedback

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

func TestWorkshopOperationBands(t *testing.T) {
	for _, path := range []string{"rsc", "rsc-web", "web-rsc", "rsc-web-rsc"} {
		first := time.Second
		if path == "rsc" {
			first = 4 * time.Second
		}
		p := netcfg.WorkshopRead("notes", path, "ok", first, 4*time.Second)
		p.LanguageGroup = "zh-Hans"
		p.Build = "1.3.4-network.2"
		data, err := json.Marshal(p)
		if err != nil || len(data) > 1024 || !validOperation(p) {
			t.Fatal(string(data), err)
		}
		for _, f := range []*string{&p.Delivery, &p.Role, &p.Elapsed, &p.Result, &p.Source, &p.First, &p.Total, &p.LanguageGroup} {
			old := *f
			*f = "private"
			if validOperation(p) {
				t.Fatal(p)
			}
			*f = old
		}
	}
}

func TestWorkshopStatsAllowlist(t *testing.T) {
	p := netcfg.WorkshopRead("notes", "rsc", "ok", time.Second, time.Second)
	for _, s := range []string{"", "reused/unused/clear", "none/off/held", "fresh/off/api"} {
		p.ReadStats = s
		if !validOperation(p) {
			t.Fatal(p)
		}
	}
	p.ReadStats = "id/123456/api"
	if validOperation(p) {
		t.Fatal("unexpected field accepted")
	}
}

func TestWorkshopReadPolicy(t *testing.T) {
	p := netcfg.WorkshopRead("notes", "rsc", "ok", time.Second, time.Second)
	p.ReadStats = "reused/off/clear"
	for _, arm := range []string{"warm350", "warm950", "unexpected", ""} {
		p.ReadPolicy = arm
		if validOperation(p) != (arm != "unexpected") {
			t.Fatal(arm)
		}
	}
	p.ReadPolicy = "warm350"
	p.Role = "language"
	if validOperation(p) {
		t.Fatal("wrong role")
	}
}
