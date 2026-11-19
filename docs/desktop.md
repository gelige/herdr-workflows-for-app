# Desktop picker preview

Run a workflow from a local terminal pane in Herdr Desktop. The picker supports `run:` and `agent:` steps, `when:` conditions, child workflows, and failure handlers. Before it collects inputs, it checks every step, including children and failure handlers. Select an unavailable row to see the workflow, step, and unsupported operation.

The picker shows the workflow source and sensitivity labels before you select a workflow. Selecting a workflow can run a dynamic choice command when its input becomes active. The form shows one active input at a time. Select a profile or choice, or enter text and select **Next**. A choice with `allow_custom: true` also accepts text. The detached run uses the choices collected by the form.

## Try the picker

From this source checkout, build the Go helper and copy the mod into your Herdr app home:

```sh
app="${HERDR_APP_HOME:-$HOME/.config/herdr-app}"
mkdir -p "$app/data/workflows" "$app/mods/workflows"
go build -o "$app/data/workflows/hwf" ./cmd/herdr-workflows
cp mods/workflows/main.js mods/workflows/mod.json "$app/mods/workflows/"
herdr-app check "$app/mods/workflows"
```

Create `.hwf/workflows/check-message.yaml` in a checkout:

```yaml
version: v1alpha1
inputs:
  message: text
steps:
  - id: first
    run: [printf, '%s', '{{inputs.message}}']
  - run: [test, '{{steps.first.stdout}}', '=', 'hello']
```

1. Open a terminal pane in that checkout. Open the picker with `herdr-app do mod.open --name workflows`.
2. Select **Check Message**, enter `hello`, select **Next**, then select **Run workflow**. The run detail shows its ID.
3. Press Escape. Reopen the picker, select **Recent runs**, and select the same ID. Both steps should show `succeeded`.
4. Run it again with `goodbye`. The first step should succeed and the second should fail. Use **Refresh run** if you open the detail before the run finishes.

The picker captures the original terminal's folder and pane IDs before opening. The helper uses that folder to find repository workflows. Repository workflows take precedence over `~/.hwf/workflows/`. The desktop global config is `data/workflows/config.yaml` in the app home. The repository config layers still apply.

History uses the same store as `hwf runs list --json` and `hwf runs get <id> --json`. Its directory defaults to `~/.hwf/state`. Set `HERDR_PLUGIN_STATE_DIR` to select another store.

## Place a command or run an agent

With `herdr-app` 0.1.16 and `hc` 0.1.21 on `PATH`, the README review opens the agent beside the pane that opened the picker. Set `profiles.claude.kind` to the interactive executable in the desktop or repository config. The program must report its agent status to herdr-core.

- **Tab:** `pane.open: tab` accepts an explicit local space, tab name, and `focus: false`. A background tab keeps the selected tab by default.
- **Split:** `beside` and `below` target the captured pane or the explicit `pane.target`. A foreground split selects the new pane. The app does not accept a split percentage or `focus: false`. For a background split, set `focus: true`.
- **Readiness:** a placed command can wait for `ready_when` to match a line of recent terminal output. `timeout` fails the step. The result includes the matching line and desktop pane, tab, and space IDs. The core does not provide a TUI read revision.
- **Agent:** a new agent uses its profile executable and arguments. `target: "{{context.agent}}"` sends to the captured agent. A later step can target a previous agent's `pane_id`. The core must report `idle` for guarded delivery. A blocking step waits for the submitted turn to advance and reads its managed response. `expect` and `pane.close` apply to that result. A background step returns after the agent starts working. For a large background prompt, the runner keeps its private prompt file in `.hwf/tmp` so the agent can read it after launch.
- **Transcript:** configured transcript commands run for the agent in the captured pane. The built-in Claude reader needs a native session ID. The adapter recognizes an explicit `claude --session-id UUID` or `claude --resume UUID` in the foreground command. For a session without an explicit ID, configure a transcript command.

To repeat the live turn check, point `HERDR_APP_HOME` and `hc` at a disposable desktop window and its local core. Run `HWF_DESKTOP_LIVE=1 go test ./internal/cli -run '^TestDesktopLiveTurns$' -count=1`. The check creates and closes a test space. It uses a local reporting program in place of a model service.
