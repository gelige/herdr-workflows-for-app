package cli

import (
	"encoding/json"
	"fmt"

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
	}
	child := &cobra.Command{Use: "execute <name>", Hidden: true, Args: machineArgs(1), RunE: runDesktop}
	cmd.AddCommand(list, form, launch, child)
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
	case "execute":
		payload, err := loadLaunchPayload(cmd, args[0])
		if err != nil {
			return err
		}
		return executeRunIn(cmd, runRequest{name: args[0], inputs: payload.Inputs, domains: payload.Domains, runID: payload.RunID, detached: true, requireHistory: true}, app, true)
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
	if err := json.Unmarshal([]byte(domains), &opts.Domains); err != nil {
		return machineErr("invalid_request", err.Error())
	}
	session := workflow.NewInputSession(opts)
	form := cmd.Name() == "form"
	prompt, err := session.ApplyProvided(cmd.Context(), inputs, !form)
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	if prompt != nil {
		in := prompt.Spec
		return writeMachine(cmd.OutOrStdout(), desktopForm{machineSchemaVersion, true, session.Domains(), &desktopInput{in.Name, in.Type, in.Description, in.Default, prompt.Options, in.AllowCustom}})
	}
	collected, err := session.Result()
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	if form {
		return writeMachine(cmd.OutOrStdout(), desktopForm{machineSchemaVersion, true, collected.Domains, nil})
	}
	return launchClaimed(cmd, args[0], collected, app, raw)
}

type desktopForm struct {
	SchemaVersion int                 `json:"schema_version"`
	OK            bool                `json:"ok"`
	Domains       map[string][]string `json:"domains"`
	Prompt        *desktopInput       `json:"prompt"`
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
			if a.Pane != nil || a.ReadyWhen != "" || a.Background {
				return fmt.Errorf("%s: desktop does not support placed run", at)
			}
		case workflow.HerdrAction:
			return fmt.Errorf("%s: desktop does not support herdr: %s", at, a.Method)
		default:
			return fmt.Errorf("%s: desktop does not support %s", at, workflow.ActionKind(step.Action))
		}
		return desktopRefs(at, workflow.TemplateRefs([]workflow.Step{step}, nil, nil))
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
	return desktopRefs(wf.Name+": returns", workflow.TemplateRefs(nil, wf.Returns, nil))
}

func desktopRefs(at string, refs []workflow.TemplatePath) error {
	for _, ref := range refs {
		if ref.Root == "context" && len(ref.Segments) > 0 {
			switch ref.Segments[0] {
			case "agent", "transcript", "transcript_file", "selection", "worktree":
				return fmt.Errorf("%s: desktop does not provide context.%s", at, ref.Segments[0])
			}
		}
	}
	return nil
}
