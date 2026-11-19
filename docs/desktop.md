# Desktop picker preview

Run a workflow from a local terminal pane in Herdr Desktop. The picker supports text inputs and blocking local `run:` steps. It checks the complete definition before launch. An unavailable row shows the reason when you select it.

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
2. Select **Check Message**, enter `hello`, and select **Run workflow**. The run detail shows its ID.
3. Press Escape. Reopen the picker, select **Recent runs**, and select the same ID. Both steps should show `succeeded`.
4. Run it again with `goodbye`. The first step should succeed and the second should fail. Use **Refresh run** if you open the detail before the run finishes.

The picker captures the original terminal's folder and pane IDs before opening. The helper uses that folder to find repository workflows. Repository workflows take precedence over `~/.hwf/workflows/`. The desktop global config is `data/workflows/config.yaml` in the app home. The repository config layers still apply.

History uses the same store as `hwf runs list --json` and `hwf runs get <id> --json`. Its directory defaults to `~/.hwf/state`. Set `HERDR_PLUGIN_STATE_DIR` to select another store.
