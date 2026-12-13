package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aorumbayev/herdr-workflows/internal/config"
	"github.com/aorumbayev/herdr-workflows/internal/workflow"
)

func TestDesktopRawCallsUseLocalIDs(t *testing.T) {
	dir := t.TempDir()
	h := desktopHost{config.InvocationContext{DesktopHome: dir}}
	script := `#!/bin/sh
case "$1" in
ls) echo '{"spaces":[{"machine":"remote","tabs":[{"id":"remote-tab"}]},{"machine":null,"tabs":[{"id":"tab","terminals":[{"pane":"other","terminal":"t2","name":"pane"},{"pane":"pane","terminal":"t1","name":"named"}]}]}]}' ;;
do) echo "$2 $3" >> "$HERDR_APP_HOME/calls"
    if test "$2" = tab.rename; then echo 'rename failed' >&2; exit 1; fi ;;
esac`
	if err := os.WriteFile(filepath.Join(dir, "herdr-app"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if p, err := h.locate("pane"); err != nil || p.Terminal != "t1" {
		t.Fatalf("captured pane: %+v, %v", p, err)
	}
	for _, id := range []string{"", "remote-tab", "pane"} {
		if _, err := h.rawCall("tab.close", map[string]any{"tab_id": id}); err == nil {
			t.Fatalf("accepted tab %q", id)
		}
	}
	for _, id := range []string{"t1", "named", "tab"} {
		if _, err := h.rawCall("pane.close", map[string]any{"pane_id": id}); err == nil {
			t.Fatalf("accepted pane %q", id)
		}
	}
	result, err := h.rawCall("tab.close", map[string]any{"tab_id": "tab"})
	if err != nil || len(result) != 1 || result["type"] != "ok" {
		t.Fatalf("close: %v, %v", result, err)
	}
	if _, err := h.rawCall("tab.rename", map[string]any{"tab_id": "tab", "label": "work"}); err == nil || !strings.Contains(err.Error(), "rename failed") {
		t.Fatalf("rename: %v", err)
	}
	result, err = h.rawCall("tab.focus", map[string]any{"tab_id": "tab"})
	if err != nil || result["type"] != "tab_info" || result["tab"].(map[string]any)["tab_id"] != "tab" {
		t.Fatalf("focus: %v, %v", result, err)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || string(calls) != "tab.close {\"confirmed\":true,\"id\":\"tab\"}\ntab.rename {\"id\":\"tab\",\"name\":\"work\"}\ntab.select {\"id\":\"tab\"}\n" {
		t.Fatalf("app calls: %q, %v", calls, err)
	}
}

func TestDesktopTabResultPreflight(t *testing.T) {
	wf := &workflow.Definition{Name: "example", Steps: []workflow.Step{{ID: "renamed", Action: workflow.HerdrAction{Method: "tab.rename"}}}}
	for _, field := range []string{"", ".tab", ".tab.number", ".tab.pane_count", ".tab.agent_status", ".tab.label"} {
		wf.Returns = &workflow.ReturnsSpec{Template: "{{steps.renamed" + field + "}}"}
		if err := desktopSupport(wf); (err == nil) != (field == ".tab.label") {
			t.Fatalf("field %q: %v", field, err)
		}
	}
}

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

func TestDesktopSplitPreflight(t *testing.T) {
	size := 35
	focus := false
	for _, pane := range []*workflow.PaneSpec{{Open: "beside", Size: &size}, {Open: "below", Focus: &focus}, {Open: "beside", Name: "Review"}} {
		wf := &workflow.Definition{Name: "child", Steps: []workflow.Step{{Action: workflow.AgentAction{Pane: pane}}}}
		if err := desktopSupport(wf); (err != nil) != (pane.Name != "") {
			t.Fatalf("%+v: %v", pane, err)
		}
	}
}
