package cli

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aorumbayev/herdr-workflows/internal/config"
	"github.com/aorumbayev/herdr-workflows/internal/host"
	"github.com/spf13/cobra"
)

func newWorktreeCmd() *cobra.Command {
	parent := &cobra.Command{Use: "worktree", Short: "Manage worktrees from a workflow"}
	var repo, branch, scope string
	remove := &cobra.Command{
		Use: "remove", Short: "Remove a linked checkout on the current workflow host", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			home, ok := os.LookupEnv("HERDR_WORKFLOWS_DESKTOP_HOME")
			if !ok {
				return fmt.Errorf("worktree remove requires a workflow host context")
			}
			message, err := removeWorktree(home, repo, branch, scope)
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), message)
			return err
		},
	}
	remove.Flags().StringVar(&repo, "repo", "", "absolute repository checkout path")
	remove.Flags().StringVar(&branch, "branch", "", "checked-out local branch")
	remove.Flags().StringVar(&scope, "scope", "worktree-only", "worktree-only or worktree-and-branch")
	parent.AddCommand(remove)
	return parent
}

type linkedCheckout struct{ root, path string }

func findLinkedCheckout(repo, branch string) (linkedCheckout, error) {
	var target linkedCheckout
	list, err := checkoutGit(repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		if strings.Contains(err.Error(), "unknown switch") {
			return linkedFromGitDirs(repo, branch)
		}
		return target, err
	}
	for record := range strings.SplitSeq(list, "\x00\x00") {
		fields := strings.Split(record, "\x00")
		path, ok := strings.CutPrefix(fields[0], "worktree ")
		if !ok || !filepath.IsAbs(path) {
			continue
		}
		if target.root == "" {
			target.root = path
			continue
		}
		if !slices.Contains(fields, "branch refs/heads/"+branch) {
			continue
		}
		if target.path != "" {
			return target, fmt.Errorf("multiple checkouts for branch %q", branch)
		}
		for _, field := range fields {
			key, _, _ := strings.Cut(field, " ")
			if key == "prunable" || key == "locked" || key == "bare" {
				return target, fmt.Errorf("checkout %q is %s", path, key)
			}
		}
		target.path = path
	}
	if target.path == "" {
		return target, fmt.Errorf("no linked checkout for branch %q", branch)
	}
	return target, nil
}

func linkedFromGitDirs(repo, branch string) (linkedCheckout, error) {
	target := linkedCheckout{root: repo}
	common, err := checkoutGit(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return target, err
	}
	dir := filepath.Join(strings.TrimSuffix(common, "\n"), "worktrees")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return target, err
	}
	for _, entry := range entries {
		admin := filepath.Join(dir, entry.Name())
		head, err := os.ReadFile(filepath.Join(admin, "HEAD"))
		if err != nil {
			return target, err
		}
		if strings.TrimSuffix(string(head), "\n") != "ref: refs/heads/"+branch {
			continue
		}
		if target.path != "" {
			return target, fmt.Errorf("multiple checkouts for branch %q", branch)
		}
		if _, err := os.Stat(filepath.Join(admin, "locked")); !os.IsNotExist(err) {
			return target, fmt.Errorf("cannot remove locked or inaccessible checkout %q", admin)
		}
		raw, err := os.ReadFile(filepath.Join(admin, "gitdir"))
		if err != nil {
			return target, err
		}
		back := strings.TrimSuffix(string(raw), "\n")
		if !filepath.IsAbs(back) || filepath.Base(back) != ".git" {
			return target, fmt.Errorf("unexpected linked checkout pointer %q", back)
		}
		target.path = filepath.Dir(back)
		actual, err := checkoutGit(target.path, "rev-parse", "--absolute-git-dir")
		if err != nil || strings.TrimSuffix(actual, "\n") != admin {
			return target, fmt.Errorf("checkout %q no longer points to %q", target.path, admin)
		}
	}
	if target.path == "" {
		return target, fmt.Errorf("no linked checkout for branch %q", branch)
	}
	return target, nil
}

func removeWorktree(home, repo, branch, scope string) (string, error) {
	if !filepath.IsAbs(repo) || branch == "" || strings.HasPrefix(branch, "-") {
		return "", fmt.Errorf("worktree remove requires an absolute --repo and a local --branch")
	}
	if scope != "worktree-only" && scope != "worktree-and-branch" {
		return "", fmt.Errorf("invalid worktree removal scope %q", scope)
	}
	target, err := findLinkedCheckout(repo, branch)
	if err != nil {
		return "", err
	}
	if home == "" {
		err = removeTUIWorktree(target, branch)
	} else {
		h := desktopHost{config.InvocationContext{DesktopHome: home}}
		err = h.removeCheckout(target, branch)
	}
	if err != nil {
		return "", err
	}
	if scope == "worktree-only" {
		return fmt.Sprintf("removed the %s worktree; branch kept", branch), nil
	}
	if _, err := checkoutGit(target.root, "branch", "-d", "--", branch); err != nil {
		return fmt.Sprintf("removed the %s worktree; branch kept: %v", branch, err), nil
	}
	return fmt.Sprintf("removed the %s worktree and its branch", branch), nil
}

func removeTUIWorktree(target linkedCheckout, branch string) error {
	list, err := host.HerdrCall("worktree.list", map[string]any{"cwd": target.root})
	if err != nil {
		return err
	}
	entries, _ := list["worktrees"].([]any)
	for _, entry := range entries {
		info, _ := entry.(map[string]any)
		if info["branch"] != branch || info["path"] != target.path || info["is_linked_worktree"] != true {
			continue
		}
		if info["open_workspace_id"] != nil {
			ws, ok := info["open_workspace_id"].(string)
			if !ok || ws == "" {
				return fmt.Errorf("invalid TUI workspace ID for %q", target.path)
			}
			_, err := host.HerdrCall("worktree.remove", map[string]any{"workspace_id": ws, "force": false})
			return err
		}
		_, err := checkoutGit(target.root, "worktree", "remove", "--", target.path)
		return err
	}
	return fmt.Errorf("TUI did not identify linked checkout %q for branch %q", target.path, branch)
}

func (h desktopHost) removeCheckout(target linkedCheckout, branch string) error {
	path, err := filepath.EvalSymlinks(target.path)
	if err != nil {
		return err
	}
	dir, err := lockCheckout(path)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	spaces, err := h.spaces()
	if err != nil {
		return fmt.Errorf("cannot check open desktop spaces: %w", err)
	}
	for _, space := range spaces {
		if string(space.Machine) != "null" {
			if len(space.Machine) < 3 || space.Machine[0] != '"' {
				return fmt.Errorf("desktop space %q has no valid machine selector", space.ID)
			}
			continue
		}
		folder, err := filepath.EvalSymlinks(space.Folder)
		if err != nil || !filepath.IsAbs(folder) {
			return fmt.Errorf("cannot resolve folder %q of desktop space %q", space.Folder, space.ID)
		}
		if folder == path || strings.HasPrefix(folder, path+string(filepath.Separator)) {
			return fmt.Errorf("close desktop space %q and retry: it uses checkout %q", cmp.Or(space.Name, space.ID), path)
		}
	}
	current, err := findLinkedCheckout(target.root, branch)
	if err != nil {
		return err
	}
	if current != target {
		return fmt.Errorf("checkout for branch %q changed before removal", branch)
	}
	_, err = checkoutGit(target.root, "worktree", "remove", "--", target.path)
	return err
}
