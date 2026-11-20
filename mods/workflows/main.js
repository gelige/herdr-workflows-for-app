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
  const r = await exec(appHome() + "/mods/workflows/hwf", args);
  if (r.code !== 0) {
    let message = r.stderr.trim() || r.stdout.trim();
    try { message = JSON.parse(r.stdout).error.message || message; } catch {}
    throw new Error(message);
  }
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
      this.answers = [];
      this.domains = {};
      this.task(cx, () => this.advance(this.answers));
    }
    cx.notify();
  }

  formArgs(answers) {
    return [this.selected.name, "--domains", JSON.stringify(this.domains),
      ...answers.flatMap(([name, value]) => ["--input", name + "=" + value])];
  }

  async advance(answers) {
    const form = await this.desktop("form", this.formArgs(answers));
    this.answers = answers;
    this.domains = form.domains;
    this.prompt = form.prompt;
    if (this.prompt) this.field = InputState.new({ value: this.prompt.default ?? "" });
    this.page = "form";
  }

  answer(cx, value) {
    this.task(cx, () => this.advance([...this.answers, [this.prompt.name, value]]));
  }

  async detail(id) {
    this.run = (await helper(["runs", "get", id, "--json"])).run;
    this.page = "detail";
  }

  retry(id, fromFailed, cx) {
    this.task(cx, async () => {
      const result = await this.desktop("retry", fromFailed ? [id, "--from-failed"] : [id]);
      await this.detail(result.run.id);
    });
  }

  launch(cx) {
    this.task(cx, async () => {
      const result = await this.desktop("launch", this.formArgs(this.answers));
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
          [r.title, r.source, ...(r.warnings ?? []), ...(r.error ? ["unavailable"] : [])].join(" · "), (_, cx) => this.select(r, cx)));
      } else if (this.page === "form") {
        rows.push(div().child(`Run ${this.selected.name} (${this.selected.source})`));
        if (this.selected.warnings?.length) rows.push(div().child(this.selected.warnings.join(" · ")));
        const i = this.prompt;
        if (i) {
          rows.push(div().child(i.description || i.name));
          for (const [n, option] of (i.options ?? []).entries())
            rows.push(button("option-" + n, option, (_, cx) => this.answer(cx, option)));
          if (i.type === "text" || i.allow_custom) rows.push(Input.new(this.field).h(32).bg(theme().input),
            button("next", "Next", (_, cx) => this.answer(cx, this.field.value())));
        } else rows.push(button("launch", "Run workflow", (_, cx) => this.launch(cx)));
      } else if (this.page === "history") {
        if (!this.runs.length) rows.push(div().child("No recorded runs in this checkout."));
        for (const r of this.runs) rows.push(button(r.id, `${r.workflow} · ${r.status} · ${r.display_id}`,
          (_, cx) => this.task(cx, () => this.detail(r.id))));
      } else if (this.page === "detail") {
        const r = this.run;
        rows.push(div().child(`${r.workflow} · ${r.status}`), div().child(r.id));
        if (r.current_step) rows.push(div().child(`Running: ${r.current_step.label}`));
        for (const s of r.steps) {
          rows.push(div().child(`${s.workflow} · ${s.ordinal}. ${s.label} · ${s.outcome}${s.reused ? " (reused)" : ""}`));
          if (s.explanation) rows.push(div().child(s.explanation));
        }
        if (r.failure_explanation) rows.push(div().child(r.failure_explanation));
        rows.push(button("refresh", "Refresh run", (_, cx) => this.task(cx, () => this.detail(r.id))));
        if (r.status === "failed" || r.status === "interrupted") {
          rows.push(button("resume", "Resume from failed step", (_, cx) => this.retry(r.id, true, cx)),
            button("retry", "Retry all steps", (_, cx) => this.retry(r.id, false, cx)));
        }
      }
    }
    return v_flex().id("workflow-picker").size_full().overflow_y_scroll().p(12).gap(6)
      .bg(theme().popover).text_color(theme().foreground).children(rows);
  }
}
