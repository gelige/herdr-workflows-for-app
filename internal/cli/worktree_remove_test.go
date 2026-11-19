package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopRemovalRequiresClosedCleanLinkedCheckout(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "repo")
	path := filepath.Join(dir, "topic")
	link := filepath.Join(dir, "alias")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		if _, err := checkoutGit(root, args...); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-qb", "main")
	if _, err := checkoutGit(root, "worktree", "list", "--porcelain", "-z"); err != nil {
		if strings.Contains(err.Error(), "unknown switch") {
			t.Skip("requires git worktree list -z, as does the workflow form")
		}
		t.Fatal(err)
	}
	git("-c", "user.name=test", "-c", "user.email=test@localhost", "commit", "--allow-empty", "-qm", "initial")
	git("worktree", "add", "-b", "topic", "--", path)
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "herdr-app"), []byte("#!/bin/sh\nprintf '%s' \"$WINDOW\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	block := func(branch, reason string) {
		t.Helper()
		if _, err := removeWorktree(dir, root, branch, "worktree-and-branch"); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("delete %s: want %q, got %v", branch, reason, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		git("show-ref", "--verify", "refs/heads/topic")
	}
	t.Setenv("WINDOW", fmt.Sprintf(`{"spaces":[{"machine":null,"folder":%q,"name":"review"}]}`, link))
	block("topic", `close desktop space "review"`)
	block("main", "no linked checkout")
	t.Setenv("WINDOW", `{}`)
	block("topic", "no spaces list")
	t.Setenv("WINDOW", `{"spaces":[]}`)
	dirty := filepath.Join(path, "unsaved")
	if err := os.WriteFile(dirty, []byte("retain"), 0o600); err != nil {
		t.Fatal(err)
	}
	block("topic", "git worktree failed")
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	if _, err := removeWorktree(dir, root, "topic", "worktree-only"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected checkout removal: %v", err)
	}
	git("show-ref", "--verify", "refs/heads/topic")
}
