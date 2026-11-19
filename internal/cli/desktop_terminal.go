package cli

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aorumbayev/herdr-workflows/internal/engine"
	"github.com/aorumbayev/herdr-workflows/internal/host"
)

type coreTerminal struct {
	PID                 int
	Address, Cwd, State string
	Labels              map[string]string
	Status              struct{ State, App string }
	Foreground          struct {
		PID  int
		Cwd  string
		Argv []string
	}
}

func (h desktopHost) get(p desktopPane, timeout time.Duration) (coreTerminal, error) {
	var info coreTerminal
	err := h.command(timeout, &info, "hc", "get", "--json", p.Terminal)
	if err == nil && (info.Address != p.Terminal || info.State != "live" || info.Labels["herdr.space"] != p.WorkspaceID || info.Labels["herdr.tab"] != p.TabID) {
		err = fmt.Errorf("terminal %s is not live in desktop tab %s", p.Terminal, p.TabID)
	}
	return info, err
}

func (h desktopHost) agentInfo(target string) (map[string]any, error) {
	p, err := h.locate(target)
	if err != nil {
		return nil, err
	}
	t, err := h.get(p, 5*time.Second)
	if err != nil {
		return nil, err
	}
	return map[string]any{"agent": t.Status.App, "agent_status": t.Status.State, "pane_id": p.PaneID, "tab_id": p.TabID, "workspace_id": p.WorkspaceID, "terminal_id": p.Terminal, "cwd": t.Cwd, "foreground_cwd": t.Foreground.Cwd}, nil
}

func (h desktopHost) session(pane string) (host.AgentSessionInfo, error) {
	p, err := h.locate(pane)
	if err != nil {
		return host.AgentSessionInfo{}, err
	}
	t, err := h.get(p, 5*time.Second)
	if err != nil {
		return host.AgentSessionInfo{}, err
	}
	info := host.AgentSessionInfo{Agent: t.Status.App, Cwd: t.Foreground.Cwd}
	if info.Cwd == "" {
		info.Cwd = t.Cwd
	}
	argv := t.Foreground.Argv
	if info.Agent == "claude" && len(argv) > 0 && filepath.Base(argv[0]) == "claude" {
		for i, arg := range argv[:len(argv)-1] {
			if (arg == "--session-id" || arg == "--resume") && engine.ValidRunID(argv[i+1]) {
				info.SessionID, info.SessionKind = argv[i+1], "id"
			}
		}
	}
	return info, nil
}

func (h desktopHost) sendTurn(target, prompt string, background bool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	p, err := h.locate(target)
	if err != nil {
		return err
	}
	startup := time.Now().Add(min(time.Until(deadline), 30*time.Second))
	for {
		t, err := h.get(p, time.Until(startup))
		if err != nil {
			return err
		}
		if t.Status.App != "" && t.Status.State == "idle" {
			break
		}
		if t.Status.State == "done" {
			return fmt.Errorf("terminal %s reports done; hc requires idle for guarded delivery", p.Terminal)
		}
		if t.Status.State != "" || !time.Now().Before(startup) {
			return fmt.Errorf("terminal %s did not report an idle agent (status %q)", p.Terminal, t.Status.State)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var receipt turnReceipt
	args := []string{"hc", "send", "--json", "--if", "idle"}
	if !background {
		args = append(args, "--wait", "--timeout", strconv.FormatFloat(time.Until(deadline).Seconds(), 'f', 3, 64))
	}
	args = append(args, "--", p.Terminal, prompt)
	if err := h.command(time.Until(deadline), &receipt, args...); err != nil {
		return err
	}
	return receipt.check(p.Terminal, background)
}

type turnReceipt struct {
	Turn    *uint64
	Started bool
	Wait    struct {
		Ended                    bool
		Reason, Status, Terminal string
		Turn                     uint64
	}
}

func (r turnReceipt) check(terminal string, background bool) error {
	if background {
		if r.Turn != nil && r.Started {
			return nil
		}
		return fmt.Errorf("terminal %s did not start the submitted turn", terminal)
	}
	w := r.Wait
	if r.Turn == nil || w.Terminal != terminal || !w.Ended || w.Reason != "status" || w.Turn != *r.Turn+1 || (w.Status != "idle" && w.Status != "done") {
		return fmt.Errorf("terminal %s did not complete the submitted turn (reason %q, status %q)", terminal, w.Reason, w.Status)
	}
	return nil
}

func (h desktopHost) waitReady(placed engine.PlacedPane, pattern string, timeout time.Duration) (map[string]any, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(timeout)
	p, err := h.locate(placed.PaneID)
	if err != nil {
		return nil, err
	}
	for time.Now().Before(until) {
		var read struct {
			Text     string
			Complete bool
		}
		if err := h.command(time.Until(until), &read, "hc", "read", "--json", "--lines", "80", p.Terminal); err != nil {
			return nil, err
		}
		lines := strings.Split(read.Text, "\n")
		if len(lines) > 80 {
			lines = lines[len(lines)-80:]
		}
		for _, line := range lines {
			if re.MatchString(line) {
				return map[string]any{"type": "output_matched", "matched_line": line, "read": map[string]any{"pane_id": p.PaneID, "workspace_id": p.WorkspaceID, "tab_id": p.TabID, "text": strings.Join(lines, "\n"), "truncated": !read.Complete, "source": "recent", "format": "text"}}, nil
			}
		}
		time.Sleep(min(150*time.Millisecond, time.Until(until)))
	}
	return nil, fmt.Errorf("ready_when /%s/ timed out after %s", pattern, timeout)
}
