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
		HerdrCall:    h.rawCall,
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
	return h.commandInput(nil, timeout, result, command...)
}

func (h desktopHost) commandInput(input *string, timeout time.Duration, result any, command ...string) error {
	r, err := caps.Spawn(command, caps.SpawnOpts{Stdin: input, TimeoutMs: max(1, int(timeout.Milliseconds())), MaxCaptureSource: command[0], Env: append(os.Environ(), "HERDR_APP_HOME="+h.ctx.DesktopHome)})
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
	Name    string
	Folder  string
	Active  bool
	Machine json.RawMessage
	Tabs    []struct {
		ID, Name  string
		Active    bool
		Terminals []struct{ Pane, Terminal, Name string }
	}
}

func (h desktopHost) spaces() ([]windowSpace, error) {
	var list struct{ Spaces []windowSpace }
	err := h.command(10*time.Second, &list, "herdr-app", "ls")
	if err == nil && list.Spaces == nil {
		err = fmt.Errorf("desktop response has no spaces list")
	}
	return list.Spaces, err
}

func (h desktopHost) locate(target string) (desktopPane, error) {
	return h.locateID(target, false)
}

func (h desktopHost) locateTerminal(address string) (desktopPane, error) {
	return h.locateID(address, true)
}

func (h desktopHost) locateID(target string, terminal bool) (desktopPane, error) {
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
				id := t.Pane
				if terminal {
					id = t.Terminal
				}
				if target == "" || id != target {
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
	var created createdTerminal
	if o.Open == "tab" {
		err = h.openTab(o, cwd, argv, &created)
	} else {
		err = h.openSplit(o, argv, &created)
	}
	if err != nil {
		return zero, err
	}
	placed, err := h.locateTerminal(created.Terminal)
	return placed.PlacedPane, err
}

type createdTerminal struct{ Pane, Terminal string }

func (h desktopHost) openTab(o engine.PlaceOpts, cwd string, argv []string, result *createdTerminal) error {
	space := o.Workspace
	if space == "" {
		space = h.ctx.WorkspaceID
	}
	if _, err := h.localRawTarget("workspace_id", space); err != nil {
		return err
	}
	return h.do("tab.new", map[string]any{"space": space, "folder": cwd, "argv": argv, "focus": o.Focus, "name": o.Label}, result)
}

func (h desktopHost) openSplit(o engine.PlaceOpts, argv []string, result *createdTerminal) error {
	anchor := o.Anchor
	if anchor == "" {
		anchor = h.ctx.PaneID
	}
	base, err := h.locate(anchor)
	if err != nil {
		return err
	}
	direction := "right"
	if o.Open == "below" {
		direction = "down"
	}
	var before desktopSelection
	if !o.Focus {
		before, err = h.selection()
		if err != nil {
			return err
		}
		if before.Tab == base.TabID && before.Pane == "" {
			return fmt.Errorf("cannot preserve focus: desktop status has no focused pane")
		}
	}
	if err := h.do("pane.split", map[string]any{"pane": base.PaneID, "direction": direction, "argv": argv}, result); err != nil {
		return err
	}
	if result.Pane == "" {
		return fmt.Errorf("pane.split returned no pane")
	}
	if o.Focus {
		err = h.do("pane.focus", map[string]any{"pane": result.Pane}, nil)
	} else if before.Tab == base.TabID && before.Space == base.WorkspaceID {
		err = h.restoreSplitFocus(before, result.Pane)
	}
	if err == nil && o.Size != nil {
		err = h.resizeSplit(base, result.Pane, direction, *o.Size)
	}
	if err != nil {
		return fmt.Errorf("created desktop pane %s but could not finish placement: %w", result.Pane, err)
	}
	return nil
}
