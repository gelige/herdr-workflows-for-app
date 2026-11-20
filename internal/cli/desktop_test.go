package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopDetachedHistory(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	cwd := filepath.Join(root, "sub")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	env := boardEnv(t, other)
	env["HERDR_SOCKET_PATH"] = filepath.Join(other, "missing.sock")
	env["HERDR_PLUGIN_CONFIG_DIR"] = ""
	context := fmt.Sprintf(`{"machine":null,"space":"s1","tab":"tab1","pane":"p1","terminal":"t1","cwd":%q,"appHome":%q}`, cwd, other)
	writeWorkflow(t, root, "chain", `version: v1alpha1
inputs:
  message: text
steps:
  - id: first
    run: [printf, '%s', '{{inputs.message}}']
  - env: {MESSAGE: '{{steps.first.stdout}}', ROOT: '{{context.cwd}}'}
    run: 'test "$PWD" = "$ROOT" && test -d .hwf/workflows && test "$MESSAGE" = "expected value"'
`)
	writeWorkflow(t, root, "unsupported", `version: v1alpha1
steps:
  - run: [touch, sentinel]
  - herdr: tab.get
    params: {tab_id: missing}
`)
	call := func(args ...string) cliResult { return runCLI(args, other, env, "") }
	listed := call("desktop", "list", "--context", context)
	var list struct {
		Workflows []desktopRow `json:"workflows"`
	}
	if err := json.Unmarshal([]byte(listed.stdout), &list); err != nil || len(list.Workflows) != 2 || len(list.Workflows[0].Warnings) != 1 || list.Workflows[1].Error == "" {
		t.Fatalf("discovery: %+v", listed)
	}
	expectMachineError(t, call("desktop", "launch", "unsupported", "--context", context), "unsupported_workflow")
	if _, err := os.Stat(filepath.Join(root, "sentinel")); !os.IsNotExist(err) {
		t.Fatalf("unsupported workflow ran: %v", err)
	}
	expectMachineError(t, call("desktop", "list", "--context", strings.Replace(context, "null", `"remote"`, 1)), "invalid_context")
	for _, tc := range []struct{ value, status string }{{"expected value", "succeeded"}, {"different", "failed"}} {
		launched := decodeMachine(t, call("desktop", "launch", "chain", "--context", context, "--input", "message="+tc.value))
		id, ok := launched.Run["id"].(string)
		if !ok {
			t.Fatal(launched)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			detail := decodeMachine(t, call("runs", "get", id, "--json")).Run
			if detail["status"] == tc.status {
				steps := detail["steps"].([]any)
				if len(steps) != 2 || steps[0].(map[string]any)["outcome"] != "succeeded" || steps[1].(map[string]any)["outcome"] != tc.status {
					t.Fatal(steps)
				}
				break
			}
			if detail["status"] != "running" || time.Now().After(deadline) {
				t.Fatal(detail)
			}
			time.Sleep(20 * time.Millisecond)
		}
		runs := decodeMachine(t, call("runs", "list", "--json", "--checkout-root", root, "--status", tc.status))
		if len(runs.Runs) != 1 || runs.Runs[0]["id"] != id {
			t.Fatal(runs)
		}
	}
}

func TestDesktopRetryFrozenRun(t *testing.T) {
	e := newRetryEnv(t, flakyWorkflow)
	e.env[childEnv] = "1"
	ctx := fmt.Sprintf(`{"machine":null,"space":"s","tab":"t","pane":"p","terminal":"term","cwd":%q,"appHome":%q}`, e.root, e.root)
	call := func(command string, args ...string) string {
		result := e.run(append([]string{"desktop", command, "--context", ctx}, args...), "")
		return decodeMachine(t, result).Run["id"].(string)
	}
	wait := func(id, status string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			r := decodeMachine(t, e.run([]string{"runs", "get", id, "--json"}, "")).Run
			if r["status"] == status {
				return r
			}
			if r["status"] != "running" || time.Now().After(deadline) {
				t.Fatal(r)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	id := call("launch", "flaky", "--input", "who=ada")
	wait(id, "failed")
	if err := os.Remove(filepath.Join(e.root, ".hwf/workflows/flaky.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.root, "fixed"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := wait(call("retry", id, "--from-failed"), "succeeded")
	if r["steps"].([]any)[0].(map[string]any)["reused"] != true || e.read(t, "count") != "x\n" || e.read(t, "out.txt") != "ada" {
		t.Fatal(r)
	}
	wait(call("retry", id), "succeeded")
	if e.read(t, "count") != "x\nx\n" {
		t.Fatal("full retry did not repeat the first step")
	}
}

func TestDesktopSequentialChild(t *testing.T) {
	root := t.TempDir()
	env := boardEnv(t, root)
	ctx := fmt.Sprintf(`{"machine":null,"space":"s","tab":"t","pane":"p","terminal":"term","cwd":%q,"appHome":%q}`, root, root)
	call := func(command string, extra ...string) cliResult {
		return runCLI(append([]string{"desktop", command, "parent", "--context", ctx}, extra...), root, env, "")
	}
	writeWorkflow(t, root, "parent", `version: v1alpha1
inputs:
  mode: [pick, skip]
  branch:
    options: {run: [sh, choices.sh]}
    allow_custom: true
    when: '{{inputs.mode}} == "pick"'
steps:
  - run: [touch, started]
  - id: child
    workflow: child
    inputs: {message: '{{inputs.branch}}'}
    when: '{{inputs.mode}} == "pick"'
  - run: [test, '{{steps.child}}', '=', custom]
    when: '{{inputs.mode}} == "pick"'
`)
	writeWorkflow(t, root, "child", `version: v1alpha1
inputs: {message: text}
steps:
  - id: echo
    run: [printf, '%s', '{{inputs.message}}']
returns: '{{steps.echo.stdout}}'
`)
	if err := os.WriteFile(filepath.Join(root, "choices.sh"), []byte("echo called >> calls\nawk 'BEGIN {for(i=1;i<=950;i++) printf \"%0140d\\n\",i}'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	form := func(args ...string) desktopForm {
		t.Helper()
		got := call("form", args...)
		var result desktopForm
		if err := json.Unmarshal([]byte(got.stdout), &result); got.code != 0 || err != nil || !result.OK {
			t.Fatalf("form: %+v", got)
		}
		return result
	}
	if first := form(); first.Prompt == nil || first.Prompt.Name != "mode" {
		t.Fatal(first)
	}
	if skip := form("--input", "mode=skip"); skip.Prompt != nil || len(skip.Domains) != 0 {
		t.Fatal(skip)
	}
	pick := form("--form-session", "", "--input", "mode=pick")
	if pick.Prompt == nil || !pick.Prompt.AllowCustom || len(pick.Prompt.Options) != 950 || pick.Token == "" || len(pick.Domains) != 0 {
		t.Fatal(pick)
	}
	args := []string{"--form-session", pick.Token, "--input", "mode=pick", "--input", "branch=custom"}
	if done := form(args...); done.Prompt != nil {
		t.Fatal(done)
	}
	id := decodeMachine(t, call("launch", args...)).Run["id"].(string)
	deadline := time.Now().Add(10 * time.Second)
	for {
		detail := decodeMachine(t, runCLI([]string{"runs", "get", id, "--json"}, root, env, "")).Run
		if detail["status"] == "succeeded" {
			break
		}
		if detail["status"] != "running" || time.Now().After(deadline) {
			t.Fatal(detail)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if calls, err := os.ReadFile(filepath.Join(root, "calls")); err != nil || string(calls) != "called\n" {
		t.Fatalf("choice calls: %q, %v", calls, err)
	}
	if err := os.Remove(filepath.Join(root, "started")); err != nil {
		t.Fatal(err)
	}
	writeWorkflow(t, root, "child", `version: v1alpha1
inputs: {message: text}
steps:
  - id: echo
    run: [printf, '%s', '{{inputs.message}}']
returns: '{{steps.echo.stdout}}'
on_failure:
  herdr: tab.get
  params: {tab_id: missing}
`)
	got := call("launch", "--input", "mode=skip")
	expectMachineError(t, got, "unsupported_workflow")
	if !strings.Contains(got.stdout, "child: on_failure: desktop does not support herdr: tab.get") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(root, "started")); !os.IsNotExist(err) {
		t.Fatalf("parent started: %v", err)
	}
}
