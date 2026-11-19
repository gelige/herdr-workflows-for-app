package cli

import (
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
	launch.Flags().StringArray("input", nil, "workflow input (name=value)")
	child := &cobra.Command{Use: "execute <name>", Hidden: true, Args: machineArgs(1), RunE: runDesktop}
	cmd.AddCommand(list, launch, child)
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
		return executeRunIn(cmd, runRequest{name: args[0], inputs: payload.Inputs, runID: payload.RunID, detached: true, requireHistory: true}, app, true)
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
	_, err = workflow.CompleteWorkflowInputs(cmd.Context(), wf, workflow.InputSessionOptions{Config: app.Config, RepoRoot: app.RepoRoot}, inputs)
	if err != nil {
		return machineErr("invalid_request", err.Error())
	}
	return launchClaimed(cmd, args[0], inputs, app, raw)
}

type desktopRow struct {
	Name   string         `json:"name"`
	Title  string         `json:"title"`
	Source string         `json:"source"`
	Inputs []desktopInput `json:"inputs"`
	Error  string         `json:"error,omitempty"`
}
type desktopInput struct {
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Default     *string `json:"default,omitempty"`
}

func desktopList(cmd *cobra.Command, app config.AppContext) error {
	entries, err := workflow.DiscoverWorkflowFiles(app.RepoRoot)
	if err != nil {
		return machineErr("discovery_failed", err.Error())
	}
	rows := []desktopRow{}
	for _, entry := range entries {
		row := desktopRow{Name: entry.Name, Title: entry.Name, Source: entry.Source, Inputs: []desktopInput{}}
		wf, err := workflow.LoadWorkflowEntry(entry, app.RepoRoot, app.Config)
		if err == nil {
			if wf.Hidden {
				continue
			}
			row.Title = workflow.DisplayTitle(wf.Name, wf.Title)
			err = desktopSupport(wf)
		}
		if err != nil {
			row.Error = err.Error()
		} else {
			for _, input := range wf.Inputs {
				row.Inputs = append(row.Inputs, desktopInput{input.Name, input.Description, input.Default})
			}
		}
		rows = append(rows, row)
	}
	return writeMachine(cmd.OutOrStdout(), map[string]any{"schema_version": machineSchemaVersion, "ok": true, "checkout_root": app.RepoRoot, "workflows": rows})
}

func desktopSupport(wf *workflow.Definition) error {
	for _, in := range wf.Inputs {
		if in.Type != "text" || len(in.When) > 0 {
			return fmt.Errorf("%s: input %s: desktop requires unconditional text inputs", wf.Name, in.Name)
		}
	}
	if wf.OnFailure != nil {
		return fmt.Errorf("%s: desktop does not support on_failure", wf.Name)
	}
	for i, step := range wf.Steps {
		run, ok := step.Action.(workflow.RunAction)
		if !ok || run.Pane != nil || run.Background || run.ReadyWhen != "" || len(step.When) > 0 {
			return fmt.Errorf("%s: step %d (%s): desktop requires an unconditional blocking local run, got %s", wf.Name, i+1, step.ID, workflow.ActionKind(step.Action))
		}
	}
	for _, ref := range workflow.TemplateRefs(wf.Steps, wf.Returns, nil) {
		if ref.Root == "context" && len(ref.Segments) > 0 {
			switch ref.Segments[0] {
			case "agent", "transcript", "transcript_file", "selection", "worktree":
				return fmt.Errorf("%s: desktop does not provide context.%s", wf.Name, ref.Segments[0])
			}
		}
	}
	return nil
}
