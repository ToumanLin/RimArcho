package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 06 §8: the pattern card is shown only when the cluster matches a pattern; a cluster no
// pattern matches has no card.
func TestRule06W3DPatternCardOnlyOnMatch(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	r := &app.LogReport{Clusters: []*app.LogCluster{{Cluster: &logs.Cluster{ID: "E1", Class: "rule06w3d-none", Template: "rule06w3d no pattern has this text"}}}}
	if c := view.PatternCardIn(b.St, r, "E1"); c != nil {
		t.Fatalf("a card without a match: %+v", c)
	}
}
