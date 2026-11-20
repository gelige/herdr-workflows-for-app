package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aorumbayev/herdr-workflows/internal/config"
)

func TestDesktopWorktreeRecoversCheckoutAfterWindowFailure(t *testing.T) {
	dir := t.TempDir()
	h := desktopHost{config.InvocationContext{DesktopHome: dir}}
	git := func(args ...string) string {
		t.Helper()
		out, err := checkoutGit(dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q")
	commit := []string{"-c", "user.name=test", "-c", "user.email=test@localhost", "commit", "--allow-empty", "-qm"}
	git(append(commit, "base")...)
	base := git("rev-parse", "HEAD")
	git(append(commit, "tip")...)
	path := filepath.Join(dir, "linked checkout")
	app := filepath.Join(dir, "herdr-app")
	write := func(script string) {
		t.Helper()
		if err := os.WriteFile(app, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	write("exit 1")
	params := map[string]any{"cwd": dir, "branch": "demo/topic", "base": base, "path": path}
	if _, err := h.rawCall("worktree.create", params); err == nil || !strings.Contains(err.Error(), "use worktree.open") {
		t.Fatalf("create: %v", err)
	}
	if got := git("-C", path, "rev-parse", "HEAD"); got != base {
		t.Fatalf("checkout at %s, want %s", got, base)
	}
	delete(params, "path")
	delete(params, "base")
	write(`test "$1" = ls || exit 1
echo '{"spaces":[{"id":"s","machine":null,"folder":"` + path + `","tabs":[{"active":true,"id":"tab","terminals":[{"pane":"p"}]}]}]}'`)
	result, err := h.rawCall("worktree.open", params)
	if err != nil || result["already_open"] != true || result["root_pane"].(map[string]any)["pane_id"] != "p" {
		t.Fatalf("reopen: %v, %v", result, err)
	}
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	git("init", "-qb", "demo/topic", path)
	if _, err := h.rawCall("worktree.open", params); err == nil || !strings.Contains(err.Error(), "no longer matches") {
		t.Fatalf("accepted replacement repository: %v", err)
	}
}
