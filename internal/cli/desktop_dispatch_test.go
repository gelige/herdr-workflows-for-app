package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aorumbayev/herdr-workflows/internal/config"
	"github.com/aorumbayev/herdr-workflows/internal/workflow"
)

func TestDesktopAgentDispatch(t *testing.T) {
	dir := t.TempDir()
	h := desktopHost{config.InvocationContext{DesktopHome: dir}}
	for name, script := range map[string]string{
		"herdr-app": `echo '{"spaces":[{"id":"s","machine":null,"tabs":[{"id":"b","terminals":[{"terminal":"t","pane":"p"}]}]}]}'`,
		"hc": `case "$1" in
get) echo '{"address":"t","pid":8,"state":"live","labels":{"herdr.tab":"b","herdr.space":"s"},"foreground":{"pid":'${PID:-8}',"argv":["/bin/bash"]}}' ;;
send) echo "$*" >> "$HERDR_APP_HOME/sent"; exit "${SEND_EXIT:-0}" ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	p := map[string]any{"kind": "test-agent", "args": []any{"a; b"}, "name": "named", "pane_id": "t"}
	if _, err := h.rawCall("agent.start", p); err == nil {
		t.Fatal("accepted terminal address as pane ID")
	}
	p["pane_id"] = "p"
	t.Setenv("PID", "9")
	if _, err := h.rawCall("agent.start", p); err == nil {
		t.Fatal("sent to foreground subprocess")
	}
	t.Setenv("PID", "8")
	if _, err := h.rawCall("agent.start", p); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "sent"))
	if err != nil || string(got) != "send -- t command env test-agent 'a; b'\n" {
		t.Fatalf("send: %s (%v)", got, err)
	}
	t.Setenv("SEND_EXIT", "1")
	if _, err := h.rawCall("agent.start", p); err == nil {
		t.Fatal("ignored dispatch failure")
	}
}

func TestDesktopRejectsUnconfirmedResults(t *testing.T) {
	for method, path := range map[string]string{"agent.start": "agent.interactive_ready", "notification.show": "shown", "worktree.open": "root_pane.focused"} {
		wf := &workflow.Definition{
			Steps:   []workflow.Step{{ID: "sent", Action: workflow.HerdrAction{Method: method, Params: map[string]any{"cwd": "/repo", "branch": "topic"}}}},
			Returns: &workflow.ReturnsSpec{Template: "{{steps.sent." + path + "}}"},
		}
		if err := desktopSupport(wf); err == nil || !strings.Contains(err.Error(), "desktop does not provide steps.sent."+path) {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}
