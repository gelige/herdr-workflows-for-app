package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/aorumbayev/herdr-workflows/internal/caps"
)

func desktopWorktreeParams(method string, p map[string]any) error {
	if p["cwd"] == nil || p["branch"] == nil || p["workspace_id"] != nil || (method == "worktree.open" && p["path"] != nil) {
		return fmt.Errorf("desktop %s requires cwd and branch", method)
	}
	if v := p["trust_repository"]; v != nil && v != false {
		return fmt.Errorf("desktop %s does not support trust_repository", method)
	}
	return nil
}

func checkoutGit(cwd string, args ...string) (string, error) {
	r, err := caps.Spawn(append([]string{"git"}, args...), caps.SpawnOpts{Cwd: cwd, TimeoutMs: 60000, MaxCaptureSource: "git worktree"})
	if err != nil {
		return "", err
	}
	if r.TimedOut || r.ExitCode != 0 {
		return "", fmt.Errorf("git %s failed (exit %d): %s", args[0], r.ExitCode, strings.TrimSpace(r.Stderr))
	}
	return r.Stdout, nil
}

var branchPunctuation = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func (h desktopHost) checkoutPath(cwd, branch string) (string, error) {
	common, err := checkoutGit(cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	main := strings.TrimSuffix(strings.TrimSuffix(common, "\n"), "/.git")
	var settings struct{ Worktrees struct{ Directory string } }
	raw, err := os.ReadFile(filepath.Join(h.ctx.DesktopHome, "settings.json"))
	if err == nil {
		err = json.Unmarshal(raw, &settings)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	dir := cmp.Or(settings.Worktrees.Directory, "~/.herdr/worktrees")
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(dir, "~"), "/"))
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("desktop worktrees.directory must be absolute")
	}
	slug := strings.Trim(strings.ToLower(branchPunctuation.ReplaceAllString(branch, "-")), "-")
	return filepath.Join(dir, filepath.Base(main), cmp.Or(slug, "worktree")), nil
}

func (h desktopHost) worktree(method string, p map[string]any) (map[string]any, error) {
	if err := desktopWorktreeParams(method, p); err != nil {
		return nil, err
	}
	cwd, _ := p["cwd"].(string)
	branch, _ := p["branch"].(string)
	if !filepath.IsAbs(cwd) || branch == "" || strings.HasPrefix(branch, "-") || branch == "HEAD" {
		return nil, fmt.Errorf("desktop %s requires an absolute cwd and a local branch name", method)
	}
	if _, err := checkoutGit(cwd, "check-ref-format", "refs/heads/"+branch); err != nil {
		return nil, err
	}
	ref := "refs/heads/" + branch
	list, err := checkoutGit(cwd, "for-each-ref", "--sort=refname", "--format=%(refname)%00%(worktreepath)%00", ref)
	if err != nil {
		return nil, err
	}
	path, _ := p["path"].(string)
	record, existing := strings.CutPrefix(list, ref+"\x00")
	create := method == "worktree.create"
	if create {
		base, _ := p["base"].(string)
		path, err = h.addCheckout(cwd, branch, base, path, existing)
		if err != nil {
			return nil, err
		}
	} else {
		path, _, _ = strings.Cut(record, "\x00")
		if !existing || path == "" {
			return nil, fmt.Errorf("no checkout for local branch %q", branch)
		}
	}
	actual, err := filepath.EvalSymlinks(path)
	if err == nil {
		err = verifyCheckout(cwd, actual, ref)
	}
	if err == nil {
		label, hasLabel := p["label"].(string)
		focus, _ := p["focus"].(bool)
		result, openErr := h.checkoutSpace(actual, label, hasLabel, focus)
		err = openErr
		if err == nil {
			result["worktree"] = map[string]any{"path": actual, "branch": branch}
			result["type"] = "worktree_opened"
			if create {
				delete(result, "already_open")
				result["type"] = "worktree_created"
			}
			return result, nil
		}
	}
	if create {
		return nil, fmt.Errorf("created checkout %q; use worktree.open: %w", path, err)
	}
	return nil, err
}

func verifyCheckout(repo, path, ref string) error {
	gitPath := func(cwd, flag string) (string, error) {
		out, err := checkoutGit(cwd, "rev-parse", "--path-format=absolute", flag)
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(strings.TrimSuffix(out, "\n"))
	}
	root, err := gitPath(path, "--show-toplevel")
	if err != nil {
		return err
	}
	common, err := gitPath(repo, "--git-common-dir")
	if err != nil {
		return err
	}
	other, err := gitPath(path, "--git-common-dir")
	if err != nil {
		return err
	}
	head, err := checkoutGit(path, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return err
	}
	if root != path || common != other || strings.TrimSuffix(head, "\n") != ref {
		return fmt.Errorf("checkout %q no longer matches %s in %q", path, ref, repo)
	}
	return nil
}

func (h desktopHost) addCheckout(cwd, branch, base, path string, existing bool) (string, error) {
	if path == "" {
		var err error
		path, err = h.checkoutPath(cwd, branch)
		if err != nil {
			return "", err
		}
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("desktop worktree.create requires an absolute path")
	}
	args := []string{"worktree", "add", "--", path, branch}
	if !existing {
		oid, err := checkoutGit(cwd, "rev-parse", "--verify", "--end-of-options", cmp.Or(base, "HEAD")+"^{commit}")
		if err != nil {
			return "", err
		}
		args = []string{"worktree", "add", "-b", branch, "--", path, strings.TrimSpace(oid)}
	}
	_, err := checkoutGit(cwd, args...)
	return path, err
}

func lockCheckout(path string) (*os.File, error) {
	dir, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = dir.Close()
		return nil, fmt.Errorf("lock checkout %q: %w", path, err)
	}
	return dir, nil
}

func (h desktopHost) checkoutSpace(path, label string, hasLabel, focus bool) (map[string]any, error) {
	dir, err := lockCheckout(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	spaces, err := h.spaces()
	if err != nil {
		return nil, err
	}
	var space, tab, pane string
	for _, s := range spaces {
		if string(s.Machine) != "null" || !filepath.IsAbs(s.Folder) {
			continue
		}
		folder, err := filepath.EvalSymlinks(s.Folder)
		if err != nil || folder != path {
			continue
		}
		if space != "" || s.ID == "" {
			return nil, fmt.Errorf("ambiguous desktop space for %q", path)
		}
		space = s.ID
		for _, t := range s.Tabs {
			if t.Active && len(t.Terminals) == 1 {
				tab, pane = t.ID, t.Terminals[0].Pane
			}
		}
	}
	existing := space != ""
	if existing && (tab == "" || pane == "") {
		return nil, fmt.Errorf("cannot identify one root pane in the active tab of %q", space)
	}
	if existing {
		if hasLabel {
			err = h.do("space.rename", map[string]any{"id": space, "name": label}, nil)
		}
		if err == nil && focus {
			err = h.do("tab.select", map[string]any{"id": tab}, nil)
		}
	} else {
		var found desktopPane
		found, err = h.newCheckoutSpace(path, label, focus)
		space, tab, pane = found.WorkspaceID, found.TabID, found.PaneID
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"already_open": existing, "workspace": map[string]any{"workspace_id": space}, "tab": map[string]any{"tab_id": tab}, "root_pane": map[string]any{"pane_id": pane}}, nil
}

func (h desktopHost) newCheckoutSpace(path, label string, focus bool) (desktopPane, error) {
	var created struct{ Space, Tab, Terminal string }
	if err := h.do("space.new", map[string]any{"folder": path, "machine": "", "focus": focus, "name": label}, &created); err != nil {
		return desktopPane{}, err
	}
	found, err := h.locateTerminal(created.Terminal)
	if err != nil {
		return desktopPane{}, err
	}
	if created.Terminal != found.Terminal || created.Space == "" || created.Space != found.WorkspaceID || created.Tab != found.TabID || found.PaneID == "" {
		return desktopPane{}, fmt.Errorf("cannot identify new desktop terminal %q in space %q", created.Terminal, created.Space)
	}
	return found, nil
}
