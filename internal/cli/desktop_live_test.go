package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aorumbayev/herdr-workflows/internal/config"
)

// Run against a disposable local Herdr Desktop window and core.
func TestDesktopLiveTurns(t *testing.T) {
	if os.Getenv("HWF_DESKTOP_LIVE") != "1" {
		t.Skip("set HWF_DESKTOP_LIVE=1 with a disposable HERDR_APP_HOME")
	}
	home := os.Getenv("HERDR_APP_HOME")
	if home == "" {
		t.Fatal("set HERDR_APP_HOME")
	}
	root := t.TempDir()
	file := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	command := func(argv ...string) string {
		t.Helper()
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s: %v", argv, out, err)
		}
		return string(out)
	}
	app := func(cmd string, args ...string) map[string]string {
		t.Helper()
		raw := command(append([]string{"herdr-app", "do", cmd}, args...)...)
		var out map[string]string
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(raw)
		}
		return out
	}
	command("git", "init", "-q")
	file("tracked", "initial\n")
	command("git", "add", "tracked")
	command("git", "-c", "user.email=test@localhost", "-c", "user.name=test", "commit", "-qm", "initial")
	space := app("space.new", "--name", "hwf-turn-test", "--folder", root)
	defer command("herdr-app", "do", "space.close", "--id", space["space"], "--confirmed", "true")
	h := desktopHost{config.InvocationContext{DesktopHome: home}}
	anchor, err := h.locateTerminal(space["terminal"])
	if err != nil {
		t.Fatal(err)
	}
	context := fmt.Sprintf(`{"machine":null,"space":%q,"tab":%q,"terminal":%q,"pane":%q,"cwd":%q,"appHome":%q}`, anchor.WorkspaceID, anchor.TabID, anchor.Terminal, anchor.PaneID, root, home)
	env := map[string]string{childEnv: "1", "HERDR_PLUGIN_STATE_DIR": t.TempDir()}
	launch := func(name string) string {
		t.Helper()
		return decodeMachine(t, runCLI([]string{"desktop", "launch", name, "--context", context}, root, env, "")).Run["id"].(string)
	}
	wait := func(id, status, outcome string, step int, message string) {
		t.Helper()
		end := time.Now().Add(60 * time.Second)
		for {
			detail := decodeMachine(t, runCLI([]string{"runs", "get", id, "--json"}, root, env, "")).Run
			if detail["status"] != "running" {
				steps := detail["steps"].([]any)
				if detail["status"] != status || len(steps) <= step {
					t.Fatal(detail)
				}
				record := steps[step].(map[string]any)
				explanation, _ := record["explanation"].(string)
				if record["outcome"] != outcome || !strings.Contains(explanation, message) {
					t.Fatal(detail)
				}
				return
			}
			if time.Now().After(end) {
				t.Fatal(detail)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	writeWorkflow(t, root, "review", `version: v1alpha1
steps:
  - run: 'while test -e gate; do sleep 0.1; done'
  - id: diff
    run: [git, diff, HEAD]
  - id: review
    agent: |
      Review this diff. Blocking issues only.

      {{steps.diff.stdout}}
    using: claude
    when: "{{steps.diff.stdout}}"
    pane: {open: beside}
`)
	file(".hwf/config.yaml", fmt.Sprintf("profiles:\n  claude:\n    kind: %s\ntranscripts:\n  fixture:\n    command: [cat, transcript]\n", filepath.Join(root, "fixture-agent")))
	file("fixture-agent", `#!/bin/sh
stty -echo
report() { printf '\033]7501;state=%s:app=fixture\033\\' "$1"; }
report idle
while IFS= read -r line; do
  case "$line" in
    *"as UTF-8 and follow its instructions exactly."*)
      report working
      spill=${line#*absolute path }
      spill=${spill%% as UTF-8*}
      path=$(sed -n 's/.*full answer as plain UTF-8 text to the absolute path \(.*\), overwriting.*/\1/p' "$spill")
      grep -q transcript-sentinel "$spill" && printf 'transcript received\n' > "$path"
      report idle
      ;;
    *"background job"*) report working; sleep 0.3; report idle ;;
    *"Printing the answer in chat is not enough."*)
      report working
      path=${line#*absolute path }
      path=${path%%, overwriting*}
      if test -f verdict; then printf 'REJECT\n' > "$path"; elif ! test -f missing; then printf 'reviewed\n' > "$path"; fi
      report idle
      ;;
  esac
done
`)
	wait(launch("review"), "succeeded", "skipped", 2, "")
	file("tracked", "changed\n")
	file("gate", "")
	id := launch("review")
	other := app("tab.new", "--space", anchor.WorkspaceID, "--name", "switched")
	if other["tab"] == anchor.TabID {
		t.Fatal(other)
	}
	if err := os.Remove(filepath.Join(root, "gate")); err != nil {
		t.Fatal(err)
	}
	wait(id, "succeeded", "succeeded", 2, "")
	raw := command("herdr-app", "status")
	var focus struct {
		FocusedPane string `json:"focused_pane"`
	}
	if err := json.Unmarshal([]byte(raw), &focus); err != nil {
		t.Fatal(err)
	}
	newPane, err := h.locate(focus.FocusedPane)
	if err != nil || newPane.TabID != anchor.TabID || newPane.PaneID == anchor.PaneID {
		t.Fatalf("focus: %+v, %v", newPane, err)
	}
	captured := context
	context = strings.NewReplacer(anchor.PaneID, newPane.PaneID, `"terminal":"`+anchor.Terminal+`"`, `"terminal":"`+newPane.Terminal+`"`).Replace(context)
	file("transcript", strings.Repeat("transcript-sentinel\n", 1000))
	writeWorkflow(t, root, "followup", `version: v1alpha1
steps:
  - id: reply
    agent: '{{context.transcript}}'
    target: '{{context.agent}}'
  - run: [test, '{{steps.reply.response}}', '=', "transcript received\n"]
  - agent: background job
    target: '{{steps.reply.pane_id}}'
    background: true
`)
	wait(launch("followup"), "succeeded", "launched", 2, "")
	context = captured
	file("missing", "")
	wait(launch("review"), "failed", "failed", 2, "managed response file was not written")
	file("verdict", "")
	writeWorkflow(t, root, "verdict", `version: v1alpha1
steps:
  - agent: check
    using: claude
    pane: {open: tab, close: always}
    expect: {one_of: [APPROVE, REJECT], require: [APPROVE]}
`)
	before, err := h.spaces()
	if err != nil {
		t.Fatal(err)
	}
	wait(launch("verdict"), "failed", "failed", 0, "REJECT")
	after, err := h.spaces()
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range after {
		if s.ID == anchor.WorkspaceID && len(s.Tabs) != len(before[i].Tabs) {
			t.Fatal("close: always left a tab")
		}
	}
	writeWorkflow(t, root, "ready", `version: v1alpha1
steps:
  - id: first
    run: [sh, -c, 'echo server-42; sleep 8']
    pane: {open: tab, focus: false}
    ready_when: /server-[0-9]+/
    timeout: 4s
  - run: [sleep, '8']
    pane: {open: below, target: '{{steps.first.pane_id}}'}
    ready_when: /not-ready/
    timeout: 1s
`)
	wait(launch("ready"), "failed", "failed", 1, "timed out")
}
