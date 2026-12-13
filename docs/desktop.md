# Desktop picker preview

Run a workflow from a local terminal pane in Herdr Desktop. The picker supports `run:` and `agent:` steps, `when:` conditions, child workflows, and failure handlers. Before it collects inputs, it checks every step, including children and failure handlers. Select an unavailable row to see the workflow, step, and unsupported operation.

The picker shows the workflow source and sensitivity labels before you select a workflow. Selecting a workflow can run a dynamic choice command when its input becomes active. The form shows one active input at a time. Select a profile or choice, or enter text and select **Next**. A choice with `allow_custom: true` also accepts text. The detached run uses the choices collected by the form.

## Install the desktop package

On Linux amd64, the picker, local commands, agent turns and split placement passed checks with `herdr-app` 0.1.21 and `hc` 0.1.23. Earlier checks with `herdr-app` 0.1.16 and `hc` 0.1.21 covered the text form, a helper error, success and failure history, and the README review with a local reporting agent. CI checks the native package on Linux and macOS. Live Desktop checks on Linux arm64 and macOS are pending. See [raw method compatibility](#raw-method-compatibility) and [shipped examples](#shipped-examples) for workflow coverage.

Put `herdr-app` and `hc` on `PATH`. Desktop uses its own helper. You do not need the TUI plugin or `hwf update`.

### Build from source

Before the first Desktop release, use Go 1.27 or later. Run these commands at the root of the `gelige/herdr-workflows-for-app` checkout:

```sh
set -e
package=$(mktemp -d)
mkdir -p "$package/mods/workflows" "$package/scripts"
go build -o "$package/herdr-workflows" ./cmd/herdr-workflows
cp mods/workflows/main.js mods/workflows/mod.json "$package/mods/workflows/"
cp scripts/desktop-package.sh "$package/scripts/"
sh "$package/scripts/desktop-package.sh" install
herdr-app check "${HERDR_APP_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/herdr-app}/mods/workflows"
```

For a later build, replace `install` with `upgrade`.

### Install a release archive

From the [Desktop releases](https://github.com/gelige/herdr-workflows-for-app/releases), download `checksums.txt` and the matching `herdr-workflows_VERSION_OS_ARCH.tar.gz` into an empty folder. Use `linux` or `darwin` for your OS and `amd64` or `arm64` for your CPU. In that folder:

```sh
set -e
set -- herdr-workflows_*.tar.gz
awk -v name="$1" '$2 == name {print}' checksums.txt | shasum -a 256 -c -
tar -xzf "$1"
sh scripts/desktop-package.sh install
herdr-app check "${HERDR_APP_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/herdr-app}/mods/workflows"
```

The mod runs its bundled `mods/workflows/hwf` by absolute path. Close the picker and wait for running workflows before upgrading. Download and verify the new archive in another empty folder, extract it, then run `sh scripts/desktop-package.sh upgrade` from that folder. Reopen **Recent runs**. If you installed the source preview, move its `mods/workflows` folder aside first and use `install`. The package does not use the old `data/workflows/hwf`.

To remove the package, close the picker and run `sh scripts/desktop-package.sh remove` from the extracted archive. This removes the installed helper and mod files. It keeps config, history, workflows, and desktop bindings. If Desktop added editor files or you added other files to the mod folder, the script prints their backup path. No binding is required. If you want a shortcut, add an unused key mapped to `mod.open:workflows` under `global` in the app home's `keys.json`.

## Try the picker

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

The picker captures the original terminal's folder and pane IDs before opening. The helper uses that folder to find the project root. Commands start at that root unless a step sets `cwd`. Repository workflows take precedence over `~/.hwf/workflows/`. The desktop global config is `data/workflows/config.yaml` in the app home. The repository config layers still apply.

The picker keeps dynamic choice lists in private files under `data/workflows/forms` in the app home. It passes a token between input screens. It removes the final snapshot after launch and clears abandoned snapshots older than one day when it saves a new list.

![Workflow rows in the running desktop picker](../preview.png)

History uses the same store as `hwf runs list --json` and `hwf runs get <id> --json`. Its directory defaults to `~/.hwf/state`. Set `HERDR_PLUGIN_STATE_DIR` to select another store.

Open **Recent runs** and select a run to see its steps and failure explanation. For a failed or interrupted run, **Retry all steps** starts a new run from the recorded workflow and inputs. **Resume from failed step** reuses earlier successful or skipped steps and their recorded results. The detail marks those steps `reused`. Both actions require the original checkout. Resume fails if a later step needs a reused pane that no longer exists, or if an earlier step launched background work.

## Place a command or run an agent

With `herdr-app` 0.1.16 and `hc` 0.1.21 on `PATH`, the README review opens the agent beside the pane that opened the picker. Set `profiles.claude.kind` to the interactive executable in the desktop or repository config. The program must report its agent status to herdr-core.

- **Tab:** `pane.open: tab` accepts an explicit local space, tab name, and `focus: false`. A background tab keeps the selected tab by default.
- **Split:** `beside` and `below` target the captured pane or the explicit `pane.target`. A foreground split selects the new pane by default. The adapter supports `size` and `focus: false` as described below. Preflight still rejects an explicit `pane.name` for splits.
- **Readiness:** a placed command can wait for `ready_when` to match a line of recent terminal output. `timeout` fails the step. The result includes the matching line and desktop pane, tab, and space IDs. The core does not provide a TUI read revision.
- **Agent:** a new agent uses its profile executable and arguments. `target: "{{context.agent}}"` sends to the captured agent. A later step can target a previous agent's `pane_id`. The core must report `idle` for guarded delivery. A blocking step waits for the submitted turn to advance and reads its managed response. `expect` and `pane.close` apply to that result. A background step returns after the agent starts working. For a large background prompt, the runner keeps its private prompt file in `.hwf/tmp` so the agent can read it after launch.
- **Transcript:** configured transcript commands run for the agent in the captured pane. The built-in Claude reader needs a native session ID. The adapter recognizes an explicit `claude --session-id UUID` or `claude --resume UUID` in the foreground command. For a session without an explicit ID, configure a transcript command.

### Split workarounds and when to replace them

These workarounds apply to `herdr-app` 0.1.16 and `hc` 0.1.21. The placement code lives in `internal/cli/desktop_host.go` and `internal/cli/desktop_split.go`.

| YAML request | What the adapter does today | When to replace it |
| --- | --- | --- |
| `size: 40` on a split | After `pane.split`, read the local `herdr-app` layout with `doc.get` through `hc connect`. Find the original and new panes as adjacent siblings in the target tab. Set their weights with two `layout.resize` calls: 60% of their combined weight to the original and 40% to the new pane. Other siblings keep their weights. | Use a native split ratio when the app can assign a percentage of the **target pane** at creation. A resize command that accepts pixels alone does not provide that contract. |
| `focus: false`, including the default for a background split | Read `herdr-app status` before the split. If the target tab was visible, restore its previously focused pane with `pane.focus` only if the same space and tab still show the new pane. For a hidden target tab, do not switch to it. | Use a native no-focus split when it preserves the visible selection without a separate focus command. Check both visible and hidden target tabs. |
| `open: "{{inputs.placement}}"` in `handoff` | Let the engine resolve the choice. `tab` goes directly to `tab.new` with `focus: false`. Only `beside` and `below` use split focus restoration. | Keep dispatch by the resolved value. If Desktop adds one placement command for all three choices, verify that a background tab and both split directions preserve the visible selection. |

The size is a layout weight, not a pixel guarantee. The adapter waits briefly for the new pair to appear in the core's layout. It fails if it cannot identify the pair or if either pane has a fixed or constrained size. Split, resize, and focus restoration are separate commands. An error after creation reports the new pane ID and leaves the pane open. Focus can switch briefly, a split can clear zoom, and a manual selection between the last status check and `pane.focus` can still race with restoration.

To verify a replacement API, point `HERDR_APP_HOME` and `hc` at a disposable desktop window and its local core. Run `HWF_DESKTOP_LIVE=1 go test ./internal/cli -run '^TestDesktopLive' -count=1`. The tests check split weights with a third sibling, focus when the anchor was not selected, placement in a hidden tab, and managed turns with a local reporting program.

## Raw method compatibility

The Go loader checks `params` and result paths against the same schema on both hosts. The desktop preflight then checks each method, even in conditional steps. The runner validates the substituted arguments before it calls the app. The table uses the command catalog from `herdr-app` 0.1.16 and `hc` 0.1.21.

| YAML method | Arguments and target | YAML result | Desktop behavior |
| --- | --- | --- | --- |
| `tab.focus` | `tab_id` | `type: tab_info`, `tab` | Calls `tab.select` with `id`, then reads the tab. |
| `tab.rename` | `tab_id`, `label` | `type: tab_info`, `tab` | Calls `tab.rename` with `id` and `name`, then reads the tab. |
| `tab.close` | `tab_id` | `type: ok` | Calls `tab.close` with `id` and `confirmed: true`. |
| `pane.close` | `pane_id` | `type: ok` | Calls `pane.close` with `pane`. The ID must identify a local terminal pane. |
| `pane.focus` | `pane_id` | `type: ok` | Calls `pane.focus` for the local terminal pane. |
| `notification.show` | `title`, optional `body` | `type: notification_show` | Sends a system notification with `notify-send` on Linux or `osascript` on macOS. The system controls placement and sound. |
| `agent.start` | `pane_id`, `kind`, `name`, optional `args`, `timeout_ms` | `type: agent_started`, `argv`, target IDs | Submits `kind` as an executable with its arguments through `hc send` to the specified local terminal. The original `sh`, `bash`, `dash`, or `zsh` process must be in the foreground. |
| `worktree.create` | Absolute `cwd`, `branch`, optional `base`, absolute `path`, `label`, `focus` | `type: worktree_created`, checkout path, branch, and desktop IDs | Runs `git worktree add`. A new branch starts at `base` (default `HEAD`). An existing branch keeps its tip. Opens a local space for the checkout. |
| `worktree.open` | Absolute `cwd`, `branch`, optional `label`, `focus` | `type: worktree_opened`, same fields as create, plus `already_open` | Finds the branch's checkout in Git. Reuses the local space with that canonical folder or creates one. |

Calls that target a tab or pane require an exact local ID. An empty, unknown, or remote ID fails the step. The runner does not use the focused tab or pane as a substitute.

**Unconfirmed delivery:** `notification.show` and `agent.start` succeed when the sending command succeeds. A dispatch error still fails the step. Desktop does not confirm that the user saw the notification or that the agent executable started. It does not register the requested agent `name` or wait for readiness with `timeout_ms`. Preflight rejects references to `shown`, `reason`, and unconfirmed agent fields. Agent templates can read `argv` and `agent.pane_id`, `agent.terminal_id`, `agent.tab_id`, or `agent.workspace_id`. Use a managed `agent:` step when you need a response.

Worktree templates can read `worktree.path`, `worktree.branch`, `workspace.workspace_id`, `tab.tab_id`, and `root_pane.pane_id`. On open, `already_open` reports whether Desktop reused a space. Reuse requires one matching local space and one terminal in its active tab. If creation succeeds in Git but opening the window fails, use `worktree.open` for the branch. The checkout stays on disk. The default parent directory is `worktrees.directory` in desktop settings or `~/.herdr/worktrees`. The adapter does not support `workspace_id` as the source, opening by path, or `trust_repository: true`.

After focus or rename, templates can read `tab.tab_id`, `tab.workspace_id`, `tab.label`, and `tab.focused`. Desktop preflight rejects the whole result, the whole `tab` object, and the TUI-only fields `tab.number`, `tab.pane_count`, and `tab.agent_status`.

## Shipped examples

A Linux check called `desktop launch` for all eight unchanged example files in a disposable checkout. All eight succeeded in history. The check used a local reporting program for managed turns, a local Git remote, `xclip`, a system notification service, and `/usr/bin/true` for the two worktree examples.

| Example | Result |
| --- | --- |
| `adversarial-revise` | The proposal and critique ran in sized splits. The `APPROVE` verdict skipped the revision. |
| `branch-check` | Succeeded in `status` mode with no unstaged changes. |
| `handoff` | The brief completed and the background handoff launched for each choice: `tab`, `beside`, and `below`. |
| `prompt-enhance` | The managed turn completed in a split with `focus: false`. The Linux clipboard step succeeded. |
| `remote-branch-log` | Succeeded with `origin/main`. The runner submitted the commit log as a notification. |
| `review-gate` | A nonempty diff reached the reviewer in a sized split. The `APPROVE` verdict reached the notification step. |
| `worktree` | Create and open succeeded with Git 2.56.0 and no `herdr` CLI on `PATH`. Opening an existing space kept its space, tab, and pane IDs and skipped the child layout. Opening the checkout after closing its space ran the child layout once. |
| `worktree-layout` | Succeeded for an existing terminal pane. The agent step submitted its command without waiting for readiness. |

The `open` and `delete` forms use Python 3 and `git for-each-ref` to list linked checkouts with a local branch. The worktree forms support Git 2.34.1. For a new space, `worktree-layout` starts `HERDR_WORKTREE_AGENT` or `claude`. Reopening a space does not restart an agent, even if it has exited.

**Delete:** Close any local Desktop space whose folder is the checkout or a folder inside it, then select **delete**. The helper checks `herdr-app ls` for the captured app home. If it cannot check the window, it stops. It does not close terminals or contact a TUI server. Git removes the linked checkout without `--force`. The default keeps the branch. `worktree-and-branch` also requests `git branch -d` after checkout removal.
