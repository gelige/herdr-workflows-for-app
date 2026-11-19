package cli

import (
	"encoding/json"
	"testing"

	"github.com/aorumbayev/herdr-workflows/internal/workflow"
)

func TestDesktopReceiptsRejectUnrelatedIdle(t *testing.T) {
	for _, raw := range []string{
		`{"turn":2,"wait":{"ended":true,"reason":"status","status":"idle","turn":2,"terminal":"t1"}}`,
		`{"turn":2,"wait":{"ended":true,"reason":"status","status":"idle","turn":3,"terminal":"t2"}}`,
		`{"turn":2,"wait":{"ended":false,"reason":"not_started","status":"idle","turn":2,"terminal":"t1"}}`,
	} {
		var r turnReceipt
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatal(err)
		}
		if err := r.check("t1", false); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestDesktopPreflightRejectsUnsupportedSplits(t *testing.T) {
	size := 35
	focus := false
	for _, pane := range []*workflow.PaneSpec{{Open: "beside", Size: &size}, {Open: "below", Focus: &focus}} {
		wf := &workflow.Definition{Name: "child", Steps: []workflow.Step{{Action: workflow.AgentAction{Pane: pane}}}}
		if err := desktopSupport(wf); err == nil {
			t.Fatalf("accepted %+v", pane)
		}
	}
}
