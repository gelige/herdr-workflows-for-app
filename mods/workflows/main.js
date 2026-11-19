import { View, div } from "gpui-kit";
import { v_flex, InputState, Input } from "gpui-base";
import { appHome, checking, exec, focused, spaces, theme } from "herdr";

function captureContext() {
  const focus = focused();
  const space = spaces().find(s => s.id === focus?.space);
  if (!space || space.machine !== null || !focus.pane || !focus.terminal || !focus.cwd) {
    return null;
  }
  return { machine: space.machine, space: space.id, tab: focus.tab, pane: focus.pane,
    terminal: focus.terminal, cwd: focus.cwd, appHome: appHome() };
}

async function helper(args) {
  const r = await exec(appHome() + "/data/workflows/hwf", args);
  if (r.code !== 0) throw new Error(r.stderr.trim() || r.stdout.trim());
  return JSON.parse(r.stdout);
}

function button(id, label, click) {
  return div().id(id).px(10).py(5).rounded(5).cursor_pointer().bg(theme().raised)
    .hover(s => s.bg(theme().hover)).child(label).on_click(click);
}

export default class Workflows extends View {
  init(_, cx) {
    this.context = captureContext();
    this.rows = [];
    if (this.context && !checking()) this.discover(cx);
  }

  task(cx, work) {
    if (this.busy) return;
    this.busy = true;
    this.error = "";
    cx.notify();
    cx.spawn(async cx => {
      try { await work(); } catch (e) { this.error = String(e); }
      this.busy = false;
      cx.notify();
    });
  }

  desktop(command, args = []) {
    return helper(["desktop", command, "--context", JSON.stringify(this.context), ...args]);
  }

  discover(cx) {
    this.task(cx, async () => {
      const result = await this.desktop("list");
      this.root = result.checkout_root;
      this.rows = result.workflows;
      this.page = "pick";
    });
  }

  history(cx) {
    this.task(cx, async () => {
      this.runs = (await helper(["runs", "list", "--json", "--checkout-root", this.root])).runs;
      this.page = "history";
    });
  }

  select(row, cx) {
    this.error = row.error || "";
    if (!row.error) {
      this.selected = row;
      this.fields = row.inputs.map(i => InputState.new({ value: i.default ?? "" }));
      this.page = "form";
    }
    cx.notify();
  }

  async detail(id) {
    this.run = (await helper(["runs", "get", id, "--json"])).run;
    this.page = "detail";
  }

  launch(cx) {
    const args = [this.selected.name];
    this.selected.inputs.forEach((i, n) => args.push("--input", i.name + "=" + this.fields[n].value()));
    this.task(cx, async () => {
      const result = await this.desktop("launch", args);
      await this.detail(result.run.id);
    });
  }

  render() {
    if (!this.context) return div().p(12).text_color(theme().foreground).child("Select a terminal pane in a local space, then reopen Workflows.");
    const rows = [div().font_semibold().child("Workflows · " + this.context.cwd)];
    if (this.busy) rows.push(div().child("Loading…"));
    else {
      if (this.error) rows.push(div().child(this.error));
      rows.push(button("discover", "Choose workflow", (_, cx) => this.discover(cx)));
      if (this.root) rows.push(button("history", "Recent runs", (_, cx) => this.history(cx)));
      if (this.page === "pick") {
        if (!this.rows.length) rows.push(div().child("No workflows found."));
        for (const r of this.rows) rows.push(button("wf-" + r.name,
          `${r.title} · ${r.source}${r.error ? " (unavailable)" : ""}`, (_, cx) => this.select(r, cx)));
      } else if (this.page === "form") {
        rows.push(div().child(`Run ${this.selected.name} (${this.selected.source})`));
        this.selected.inputs.forEach((i, n) => rows.push(div().child(i.description || i.name),
          Input.new(this.fields[n]).h(32).bg(theme().input)));
        rows.push(button("launch", "Run workflow", (_, cx) => this.launch(cx)));
      } else if (this.page === "history") {
        if (!this.runs.length) rows.push(div().child("No recorded runs in this checkout."));
        for (const r of this.runs) rows.push(button(r.id, `${r.workflow} · ${r.status} · ${r.display_id}`,
          (_, cx) => this.task(cx, () => this.detail(r.id))));
      } else if (this.page === "detail") {
        const r = this.run;
        rows.push(div().child(`${r.workflow} · ${r.status}`), div().child(r.id));
        for (const s of r.steps) rows.push(div().child(`${s.ordinal}. ${s.label} · ${s.outcome}`));
        if (r.failure_explanation) rows.push(div().child(r.failure_explanation));
        rows.push(button("refresh", "Refresh run", (_, cx) => this.task(cx, () => this.detail(r.id))));
      }
    }
    return v_flex().id("workflow-picker").size_full().overflow_y_scroll().p(12).gap(6)
      .bg(theme().popover).text_color(theme().foreground).children(rows);
  }
}
