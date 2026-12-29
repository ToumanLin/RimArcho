package cmds

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A bare Workshop ID checks Steam's copy. An exact reference can select another copy (11 §1).
func TestWorkshopVerifyCopy(t *testing.T) {
	for _, id := range []string{"5101", "#3"} {
		op := &app.SubscribeOp{Action: "verify Steam Workshop", Items: []app.SubscribeItem{{ID: id, Name: "Example", WorkshopCheck: &app.WorkshopCheck{}}}}
		doc, err := subscriptionDoc(op, nil)
		if err != nil || strings.Contains(doc.String(), "Steam copy") != (id == "5101") {
			t.Fatalf("%s: %v %v", id, doc, err)
		}
	}
}
