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
  - run: [test, '{{steps.first.stdout}}', '=', 'expected value']
`)
	writeWorkflow(t, root, "unsupported", `version: v1alpha1
steps:
  - run: [touch, sentinel]
  - herdr: notification.show
    params: {title: hello}
`)
	call := func(args ...string) cliResult { return runCLI(args, other, env, "") }
	listed := call("desktop", "list", "--context", context)
	var list struct {
		Workflows []desktopRow `json:"workflows"`
	}
	if err := json.Unmarshal([]byte(listed.stdout), &list); err != nil || len(list.Workflows) != 2 || len(list.Workflows[0].Inputs) != 1 || list.Workflows[1].Error == "" {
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
