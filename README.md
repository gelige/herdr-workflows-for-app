<h3 align="center">
  <img src="docs/assets/logo.svg" width="80" alt="herdr-workflows" /><br />
  herdr-workflows for Herdr Desktop
</h3>

<p align="center">An unofficial Desktop port by Gelige</p>

<p align="center">
  <a href="docs/desktop.md#install-the-desktop-package">Install for Desktop</a> · <a href="RECIPE.md">Picker preview</a> · <a href="docs/desktop.md#shipped-examples">Desktop compatibility</a>
</p>

<p align="center">
  <img src="preview.png" alt="Workflows picker in Herdr Desktop" width="620" />
</p>

---

[Gelige](https://github.com/gelige) created and maintains this Desktop port of [herdr-workflows](https://github.com/aorumbayev/herdr-workflows) by Altynbek Orumbayev. See [port maintenance](CONTRIBUTING.md#desktop-port) for the upstream base and update procedure.

[Install the Desktop package](docs/desktop.md#install-the-desktop-package). Open a local terminal in your checkout and run `herdr-app do mod.open --name workflows`. [Try the picker](docs/desktop.md#try-the-picker) with a two-step workflow.

You retype the same sequence every day: run the tests, read the diff, ask an agent to review it. herdr-workflows is a [herdr](https://herdr.dev) plugin that writes that sequence once, as a short YAML file, and starts it from a hotkey. Each step does one of four things:

| Step        | What it does                                        |
| ----------- | --------------------------------------------------- |
| `run:`      | Runs a local command and captures its output        |
| `agent:`    | Starts a coding agent, sends a prompt, waits for it |
| `herdr:`    | Calls one herdr API method                          |
| `workflow:` | Runs another workflow as a child                    |

```yaml
# .hwf/workflows/review.yaml
version: v1alpha1
steps:
  - id: diff
    run: [git, diff, HEAD]
  - agent: |
      Review this diff. Blocking issues only.

      {{steps.diff.stdout}}
    using: claude
    when: "{{steps.diff.stdout}}"
    pane:
      open: beside
```

This workflow reads your diff, then opens Claude in a split pane for a review. It skips the review when the diff is empty. On Desktop, [configure the agent](docs/desktop.md#place-a-command-or-run-an-agent) and select **Review** in the picker.

> [!IMPORTANT]
> A workflow file is code that you choose to run. There is no sandbox. Read a workflow before you run it, especially one that another person shared.

## Original terminal plugin

The following installation command and shortcuts apply to the upstream TUI plugin. Desktop uses the package above.

You need [herdr](https://herdr.dev) 0.8.2 or later on Linux or macOS. Windows uses WSL2.

```bash
herdr plugin install aorumbayev/herdr-workflows
cd your-repo
hwf init
```

`hwf init` writes the agents on your `PATH` into `.hwf/config.yaml` as profiles. The [install page](https://aorumbayev.github.io/herdr-workflows/install) covers PATH setup, updates, and config layers.

## Ways to work in the TUI

| Command or key   | What it is for                                              |
| ---------------- | ----------------------------------------------------------- |
| `prefix+k`       | Pick and run a workflow. `Ctrl+P` opens the actions palette |
| `hwf run <name>` | Run from a terminal or a script, with `--input name=value`  |
| `hwf retry <id>` | Run a failed run again, or resume it with `--from-failed`   |
| `hwf run <name> --detach --json` | Start a run in the background and print its JSON summary |
| `hwf runs list --json` | One page of run history as JSON, newest first          |
| `hwf runs get <run-id> --json` | One run with its step records as JSON            |
| `hwf console`    | Full-screen console with diagrams and run history           |
| `hwf help`       | List every command                                          |

[Run and manage](https://aorumbayev.github.io/herdr-workflows/surfaces) covers the rest.

## Build workflows with your agent

Run `hwf skills show herdr-workflow-create` and hand the text to your agent. The [guide](https://aorumbayev.github.io/herdr-workflows/guide#build-with-an-agent) has a prompt to paste.

## Docs

- [Documentation](https://aorumbayev.github.io/herdr-workflows/)
- [Contributing](CONTRIBUTING.md)

## License

[MIT](LICENSE)
