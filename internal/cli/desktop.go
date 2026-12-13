package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aorumbayev/herdr-workflows/internal/config"
	"github.com/aorumbayev/herdr-workflows/internal/workflow"
	"github.com/spf13/cobra"
)

func newDesktopCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "desktop", Short: "Discover and launch local desktop workflows"}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return machineErr("invalid_request", err.Error())
	})
	cmd.PersistentFlags().String("context", "", "captured desktop context (JSON)")
	list := &cobra.Command{Use: "list", Args: machineArgs(0), RunE: runDesktop}
	launch := &cobra.Command{Use: "launch <name>", Args: machineArgs(1), RunE: runDesktop}
	form := &cobra.Command{Use: "form <name>", Args: machineArgs(1), RunE: runDesktop}
	for _, c := range []*cobra.Command{form, launch} {
		c.Flags().StringArray("input", nil, "workflow input (name=value)")
		c.Flags().String("domains", "{}", "resolved dynamic choices (JSON)")
		c.Flags().String("form-session", "", "private desktop form snapshot token")
		c.MarkFlagsMutuallyExclusive("domains", "form-session")
	}
	child := &cobra.Command{Use: "execute <name>", Hidden: true, Args: machineArgs(1), RunE: runDesktop}
	retry := &cobra.Command{Use: "retry <run-id>", Args: machineArgs(1), RunE: runDesktop}
	retry.Flags().Bool("from-failed", false, "reuse successful steps before the failure")
	cmd.AddCommand(list, form, launch, child, retry)
	return cmd
}

func runDesktop(cmd *cobra.Command, args []string) error {
	raw, _ := cmd.Flags().GetString("context")
	app, err := config.LoadDesktopContext(raw)
	if err != nil {
		return machineErr("invalid_context", err.Error())
	}
	switch cmd.Name() {
	case "list":
		return desktopList(cmd, app)
	case "retry":
		fromFailed, _ := cmd.Flags().GetBool("from-failed")
		req := retryRequest{runID: args[0], fromFailed: fromFailed}
		prepared, err := prepareRetry(app, runRequest{retry: &req}, desktopRunnerDeps(app.Ctx))
		if err != nil {
			return machineErr("launch_rejected", err.Error())
		}
		if err := desktopSupport(prepared.workflow); err != nil {
			return machineErr("unsupported_workflow", err.Error())
		}
		return launchClaimed(cmd, prepared.workflow.Name, workflow.CollectedInputs{}, app, raw, req)
	case "execute":
		payload, err := loadLaunchPayload(cmd, args[0])
		if err != nil {
			return err
		}
		req := runRequest{name: args[0], inputs: payload.Inputs, domains: payload.Domains, runID: payload.RunID, detached: true, requireHistory: true}
		if payload.RetryOf != "" {
			req.retry = &retryRequest{runID: payload.RetryOf, fromFailed: payload.FromFailed}
		}
		return executeRunIn(cmd, req, app, true)
	}
	wf, err := workflow.LoadWorkflow(args[0], app.RepoRoot, app.Config)
	if err != nil {
		return machineErr("launch_rejected", err.Error())
	}
	if err := desktopSupport(wf); err != nil {
		return machineErr("unsupported_workflow", err.Error())
	}
	values, _ := cmd.Flags().GetStringArray("input")
	inputs, err := parseInputs(values)
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	domains, _ := cmd.Flags().GetString("domains")
	opts := workflow.InputSessionOptions{Config: app.Config, RepoRoot: app.RepoRoot, Specs: wf.Inputs, File: wf.File}
	token, _ := cmd.Flags().GetString("form-session")
	ref := cmd.Flags().Changed("form-session")
	dir := filepath.Join(app.Ctx.DesktopHome, "data", "workflows", "forms")
	if token != "" {
		opts.Domains, err = readFormSnapshot(dir, token, app.RepoRoot, wf.Name)
	} else {
		err = json.Unmarshal([]byte(domains), &opts.Domains)
	}
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	session := workflow.NewInputSession(opts)
	form := cmd.Name() == "form"
	prompt, err := session.ApplyProvided(cmd.Context(), inputs, !form)
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	if form {
		return showDesktopForm(cmd, session, prompt, formSnapshot{app.RepoRoot, wf.Name, session.Domains()}, dir, token, ref, len(opts.Domains))
	}
	collected, err := session.Result()
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	err = launchClaimed(cmd, args[0], collected, app, raw, retryRequest{})
	if err == nil && token != "" {
		_ = os.Remove(filepath.Join(dir, token))
	}
	return err
}

func showDesktopForm(cmd *cobra.Command, session *workflow.InputSession, prompt *workflow.InputPrompt, snapshot formSnapshot, dir, token string, ref bool, previous int) error {
	out := desktopForm{SchemaVersion: machineSchemaVersion, OK: true, Token: token}
	if prompt != nil {
		in := prompt.Spec
		out.Prompt = &desktopInput{in.Name, in.Type, in.Description, in.Default, prompt.Options, in.AllowCustom}
	} else if _, err := session.Result(); err != nil {
		return machineErr("invalid_request", err.Error())
	}
	if !ref {
		out.Domains = snapshot.Domains
	} else if len(snapshot.Domains) > previous {
		var err error
		out.Token, err = writeFormSnapshot(dir, snapshot)
		if err != nil {
			return machineErr("form_failed", err.Error())
		}
	}
	return writeMachine(cmd.OutOrStdout(), out)
}

type desktopForm struct {
	SchemaVersion int                 `json:"schema_version"`
	OK            bool                `json:"ok"`
	Domains       map[string][]string `json:"domains"`
	Prompt        *desktopInput       `json:"prompt"`
	Token         string              `json:"token,omitempty"`
}

type desktopRow struct {
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Source   string   `json:"source"`
	Warnings []string `json:"warnings"`
	Error    string   `json:"error,omitempty"`
}
type desktopInput struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Default     *string  `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"`
	AllowCustom bool     `json:"allow_custom,omitempty"`
}

func desktopList(cmd *cobra.Command, app config.AppContext) error {
	entries, err := workflow.DiscoverWorkflowFiles(app.RepoRoot)
	if err != nil {
		return machineErr("discovery_failed", err.Error())
	}
	rows := []desktopRow{}
	for _, entry := range entries {
		row := desktopRow{Name: entry.Name, Title: entry.Name, Source: entry.Source}
		wf, err := workflow.LoadWorkflowEntry(entry, app.RepoRoot, app.Config)
		if err == nil {
			if wf.Hidden {
				continue
			}
			row.Title = workflow.DisplayTitle(wf.Name, wf.Title)
			row.Warnings = workflow.SensitivityLabels(wf.Sensitivity(app.RepoRoot))
			err = desktopSupport(wf)
		}
		if err != nil {
			row.Error = err.Error()
		}
		rows = append(rows, row)
	}
	return writeMachine(cmd.OutOrStdout(), map[string]any{"schema_version": machineSchemaVersion, "ok": true, "checkout_root": app.RepoRoot, "workflows": rows})
}

func desktopSupport(wf *workflow.Definition) error {
	return desktopTree(wf, map[*workflow.Definition]bool{})
}

func desktopTree(wf *workflow.Definition, seen map[*workflow.Definition]bool) error {
	if seen[wf] {
		return nil
	}
	seen[wf] = true
	check := func(step workflow.Step, label string) error {
		at := wf.Name + ": " + label
		switch a := step.Action.(type) {
		case workflow.WorkflowAction:
			if err := desktopTree(wf.Children[a.Name], seen); err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
		case workflow.RunAction:
			if err := desktopPlacement(at, wf.Inputs, a.Pane); err != nil {
				return err
			}
		case workflow.AgentAction:
			if err := desktopPlacement(at, wf.Inputs, a.Pane); err != nil {
				return err
			}
		case workflow.HerdrAction:
			if _, ok := desktopRawMethods[a.Method]; !ok {
				return fmt.Errorf("%s: desktop does not support herdr: %s", at, a.Method)
			}
			if strings.HasPrefix(a.Method, "worktree.") {
				if err := desktopWorktreeParams(a.Method, a.Params); err != nil {
					return fmt.Errorf("%s: %w", at, err)
				}
			}
		default:
			return fmt.Errorf("%s: desktop does not support %s", at, workflow.ActionKind(step.Action))
		}
		return desktopRefs(at, wf, workflow.TemplateRefs([]workflow.Step{step}, nil, nil))
	}
	for i, step := range wf.Steps {
		label := fmt.Sprintf("step %d", i+1)
		if step.ID != "" {
			label += " (" + step.ID + ")"
		}
		if err := check(step, label); err != nil {
			return err
		}
	}
	if wf.OnFailure != nil {
		if err := check(workflow.Step{Action: wf.OnFailure}, "on_failure"); err != nil {
			return err
		}
	}
	return desktopRefs(wf.Name+": returns", wf, workflow.TemplateRefs(nil, wf.Returns, nil))
}

func desktopRefs(at string, wf *workflow.Definition, refs []workflow.TemplatePath) error {
	for _, ref := range refs {
		if ref.Root == "context" && len(ref.Segments) > 0 {
			switch ref.Segments[0] {
			case "selection", "worktree":
				return fmt.Errorf("%s: desktop does not provide context.%s", at, ref.Segments[0])
			}
		}
		if ref.Root != "steps" || len(ref.Segments) == 0 {
			continue
		}
		path := strings.Join(ref.Segments[1:], ".")
		for _, step := range wf.Steps {
			if step.ID != ref.Segments[0] {
				continue
			}
			switch a := step.Action.(type) {
			case workflow.HerdrAction:
				if !desktopRawField(a.Method, path) {
					return fmt.Errorf("%s: desktop does not provide steps.%s", at, strings.Join(ref.Segments, "."))
				}
			case workflow.AgentAction:
				if strings.HasPrefix(path, "agent.") && !slices.Contains([]string{"agent.agent", "agent.agent_status", "agent.pane_id", "agent.terminal_id", "agent.tab_id", "agent.workspace_id", "agent.cwd", "agent.foreground_cwd"}, path) {
					return fmt.Errorf("%s: desktop does not provide steps.%s", at, strings.Join(ref.Segments, "."))
				}
			case workflow.RunAction:
				if a.ReadyWhen != "" && (path == "revision" || path == "read.revision") {
					return fmt.Errorf("%s: desktop does not provide steps.%s", at, strings.Join(ref.Segments, "."))
				}
			}
		}
	}
	return nil
}

func desktopPlacement(at string, inputs []workflow.InputSpec, pane *workflow.PaneSpec) error {
	if pane == nil || pane.Open == "tab" || pane.Name == "" {
		return nil
	}
	for _, ref := range workflow.TextTemplates(pane.Open) {
		for _, in := range inputs {
			if in.Name == ref.Segments[0] && !slices.Contains(in.Options, "beside") && !slices.Contains(in.Options, "below") {
				return nil
			}
		}
	}
	return fmt.Errorf("%s: desktop splits do not support pane.name", at)
}
