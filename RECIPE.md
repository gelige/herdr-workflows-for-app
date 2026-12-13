# Workflows

Open a dialog over a local terminal, choose a workflow from its checkout, and enter the values it asks for. Reopen the dialog to see what each step did.

![Workflows picker in Herdr Desktop](preview.png)

**What you see:** A 620 × 480 scrollable dialog takes its background, text and button colors from the current theme. The checkout folder appears above **Choose workflow** and **Recent runs**. Each workflow row shows its title, source and sensitivity labels.

**How it behaves:** Click a row to see its next input or the reason it is unavailable. Choose a value or type one and click **Next**. Click **Run workflow** to launch. The dialog shows **Loading…** while waiting for the helper and shows any error above the controls. Escape closes the dialog. Recent runs opens a run by ID. Refresh shows the latest recorded step outcomes. Failed or interrupted runs offer retry and resume.

**Built from:** `mods/workflows/mod.json` declares a dialog with no permanent place in the layout. `main.js` renders a GPUI `View` with buttons and an `InputState`. It captures `focused()` and `spaces()` before requesting rows. `exec` invokes `appHome() + "/mods/workflows/hwf"`. The Go helper owns discovery, form progression, detached launch and history. It can read the checkout, run workflow commands and call `herdr-app` and `hc`.

**Watch out:** A remote space or a pane without a local terminal cannot launch workflows. Selecting a workflow can run a dynamic choice command. Pass the captured context and collected choice domains back to the helper. Never infer a launch target from later focus. An initial mod check does not exercise the async form.

**Done when:** From a local terminal, run the [two-step check](https://github.com/gelige/herdr-workflows-for-app/blob/main/docs/desktop.md#try-the-picker) with both inputs. Close and reopen the dialog, find both IDs and inspect the step that failed. Upgrade the package and reopen the same history.
