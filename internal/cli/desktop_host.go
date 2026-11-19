package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aorumbayev/herdr-workflows/internal/caps"
	"github.com/aorumbayev/herdr-workflows/internal/config"
	"github.com/aorumbayev/herdr-workflows/internal/engine"
	"github.com/aorumbayev/herdr-workflows/internal/transcript"
)

type desktopHost struct {
	ctx config.InvocationContext
}

func desktopRunnerDeps(ctx config.InvocationContext) engine.RunnerDeps {
	h := desktopHost{ctx}
	return engine.RunnerDeps{
		PlaceProgram: h.place, WaitReady: h.waitReady, SendTurn: h.sendTurn, AgentInfo: h.agentInfo,
		AgentStatus: func(target string) (string, error) {
			info, err := h.agentInfo(target)
			status, _ := info["agent_status"].(string)
			return status, err
		},
		PaneClose: func(pane string) error {
			return h.do("pane.close", map[string]any{"pane": pane}, nil)
		},
		TranscriptText: func(pane string, extractors map[string]config.TranscriptExtractor, opts engine.TranscriptTextOpts) (string, error) {
			return transcript.Text(pane, extractors, transcript.Options{GetInfo: h.session, InvocationCwd: opts.InvocationCwd, ProjectsBase: opts.ProjectsBase})
		},
	}
}

func (h desktopHost) command(timeout time.Duration, result any, command ...string) error {
	r, err := caps.Spawn(command, caps.SpawnOpts{TimeoutMs: max(1, int(timeout.Milliseconds())), MaxCaptureSource: command[0], Env: append(os.Environ(), "HERDR_APP_HOME="+h.ctx.DesktopHome)})
	if err != nil {
		return err
	}
	if r.TimedOut {
		return fmt.Errorf("%s %s timed out", command[0], command[1])
	}
	if r.ExitCode != 0 {
		return fmt.Errorf("%s %s: %s", command[0], command[1], strings.TrimSpace(r.Stderr+" "+r.Stdout))
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal([]byte(r.Stdout), result)
}

func (h desktopHost) do(command string, params map[string]any, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return h.command(15*time.Second, result, "herdr-app", "do", command, string(body))
}

type desktopPane struct {
	engine.PlacedPane
	Terminal string
}

type windowSpace struct {
	ID      string
	Machine json.RawMessage
	Tabs    []struct {
		ID        string
		Terminals []struct{ Pane, Terminal, Name string }
	}
}

func (h desktopHost) spaces() ([]windowSpace, error) {
	var list struct{ Spaces []windowSpace }
	err := h.command(10*time.Second, &list, "herdr-app", "ls")
	return list.Spaces, err
}

func (h desktopHost) locate(target string) (desktopPane, error) {
	spaces, err := h.spaces()
	if err != nil {
		return desktopPane{}, err
	}
	for _, s := range spaces {
		if string(s.Machine) != "null" {
			continue
		}
		for _, tab := range s.Tabs {
			for _, t := range tab.Terminals {
				if target == "" || (t.Pane != target && t.Terminal != target && t.Name != target) {
					continue
				}
				if t.Pane == "" || t.Terminal == "" || strings.Contains(t.Terminal, "/") ||
					(t.Pane == h.ctx.PaneID && (t.Terminal != h.ctx.DesktopTerminal || s.ID != h.ctx.WorkspaceID || tab.ID != h.ctx.TabID)) {
					return desktopPane{}, fmt.Errorf("desktop pane %s no longer matches its terminal", target)
				}
				return desktopPane{engine.PlacedPane{PaneID: t.Pane, TabID: tab.ID, WorkspaceID: s.ID}, t.Terminal}, nil
			}
		}
	}
	return desktopPane{}, fmt.Errorf("no local desktop terminal for %q", target)
}

func (h desktopHost) place(o engine.PlaceOpts) (engine.PlacedPane, error) {
	var zero engine.PlacedPane
	cwd, err := filepath.Abs(o.Cwd)
	if err != nil {
		return zero, err
	}
	argv := []string{"/bin/sh", "-c", `cd "$1" && shift && exec env "$@"`, "hwf", cwd}
	for key, val := range o.Env {
		argv = append(argv, key+"="+val)
	}
	argv = append(argv, o.Argv...)
	var created struct{ Pane, Terminal string }
	if o.Open == "tab" {
		space := o.Workspace
		if space == "" {
			space = h.ctx.WorkspaceID
		}
		spaces, err := h.spaces()
		if err != nil {
			return zero, err
		}
		local := false
		for _, s := range spaces {
			local = local || (s.ID == space && string(s.Machine) == "null")
		}
		if !local {
			return zero, fmt.Errorf("tab requires a local desktop space: %s", space)
		}
		err = h.do("tab.new", map[string]any{"space": space, "folder": cwd, "argv": argv, "focus": o.Focus, "name": o.Label}, &created)
		if err != nil {
			return zero, err
		}
	} else {
		anchor := o.Anchor
		if anchor == "" {
			anchor = h.ctx.PaneID
		}
		base, err := h.locate(anchor)
		if err != nil {
			return zero, err
		}
		direction := "right"
		if o.Open == "below" {
			direction = "down"
		}
		if err := h.do("pane.split", map[string]any{"pane": base.PaneID, "direction": direction, "argv": argv}, &created); err != nil {
			return zero, err
		}
		if created.Pane == "" {
			return zero, fmt.Errorf("pane.split returned no pane")
		}
		if err := h.do("pane.focus", map[string]any{"pane": created.Pane}, nil); err != nil {
			return zero, err
		}
	}
	placed, err := h.locate(created.Terminal)
	return placed.PlacedPane, err
}
