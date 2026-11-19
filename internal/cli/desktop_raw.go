package cli

import (
	"fmt"
	"slices"
)

type desktopRawMethod struct {
	command, selector, argument string
}

var desktopRawMethods = map[string]desktopRawMethod{
	"notification.show": {},
	"agent.start":       {},
	"tab.focus":         {"tab.select", "tab_id", "id"},
	"tab.rename":        {"tab.rename", "tab_id", "id"},
	"tab.close":         {"tab.close", "tab_id", "id"},
	"pane.close":        {"pane.close", "pane_id", "pane"},
	"pane.focus":        {"pane.focus", "pane_id", "pane"},
	"worktree.create":   {},
	"worktree.open":     {},
}

func desktopRawField(method, path string) bool {
	switch method {
	case "notification.show":
		return false
	case "agent.start":
		return slices.Contains([]string{"argv", "agent.pane_id", "agent.tab_id", "agent.workspace_id", "agent.terminal_id"}, path)
	case "worktree.create", "worktree.open":
		return (method == "worktree.open" && path == "already_open") || slices.Contains([]string{"tab.tab_id", "workspace.workspace_id", "root_pane.pane_id", "worktree.path", "worktree.branch"}, path)
	case "tab.rename", "tab.focus":
		return slices.Contains([]string{"tab.tab_id", "tab.workspace_id", "tab.label", "tab.focused"}, path)
	default:
		return true
	}
}

func (h desktopHost) localRawTarget(selector, id string) (map[string]any, error) {
	spaces, err := h.spaces()
	if err != nil {
		return nil, err
	}
	for _, s := range spaces {
		if id == "" || string(s.Machine) != "null" {
			continue
		}
		if selector == "workspace_id" && s.ID == id {
			return map[string]any{"workspace_id": id}, nil
		}
		for _, tab := range s.Tabs {
			if selector == "tab_id" && tab.ID == id {
				return map[string]any{"tab_id": tab.ID, "workspace_id": s.ID, "label": tab.Name, "focused": s.Active && tab.Active}, nil
			}
			for _, term := range tab.Terminals {
				if selector == "pane_id" && term.Pane == id {
					return map[string]any{"pane_id": id}, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("no local desktop %s %q", selector, id)
}

func (h desktopHost) rawCall(method string, params map[string]any) (map[string]any, error) {
	switch method {
	case "notification.show":
		return h.postNotification(params)
	case "agent.start":
		return h.startInShell(params)
	}
	if method == "worktree.create" || method == "worktree.open" {
		return h.worktree(method, params)
	}
	spec, ok := desktopRawMethods[method]
	if method == "pane.get" {
		id, _ := params["pane_id"].(string)
		return h.localRawTarget("pane_id", id)
	}
	if !ok {
		return nil, fmt.Errorf("desktop does not support herdr: %s", method)
	}
	id, _ := params[spec.selector].(string)
	if _, err := h.localRawTarget(spec.selector, id); err != nil {
		return nil, err
	}
	args := map[string]any{spec.argument: id}
	switch method {
	case "tab.rename":
		args["name"] = params["label"]
	case "tab.close":
		args["confirmed"] = true
	}
	if err := h.do(spec.command, args, nil); err != nil {
		return nil, err
	}
	if method == "tab.rename" || method == "tab.focus" {
		tab, err := h.localRawTarget("tab_id", id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"type": "tab_info", "tab": tab}, nil
	}
	return map[string]any{"type": "ok"}, nil
}
