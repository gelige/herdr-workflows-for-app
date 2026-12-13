# Contributing

Thanks for contributing to herdr-workflows.

## Desktop port

Current upstream base: [v0.16.0](https://github.com/aorumbayev/herdr-workflows/releases/tag/v0.16.0) (`2eb7a2a880049a7e25a423885b2c3edb7fbb89a1`). The port started at `6b87628`. Keep Desktop changes in the mod, helper and host adapter where possible. Keep the upstream Go module path.

### Sync a stable release

Clone `gelige/herdr-workflows-for-app` as `origin`. Run this once per clone:

```bash
git remote add --no-tags upstream https://github.com/aorumbayev/herdr-workflows.git
```

Start with a clean checkout. Set `tag` to the [stable release](https://github.com/aorumbayev/herdr-workflows/releases) you want to review. Store it outside the fork's tag namespace.

```bash
tag=v0.16.0
ref="refs/upstream/releases/$tag"
git fetch origin
git fetch --no-tags upstream "refs/tags/$tag:$ref"
git log --oneline "origin/main..$ref"
git diff --stat "origin/main...$ref"
```

Stop if the log is empty. Otherwise, review the changes and merge on a new branch:

```bash
git switch --no-track -c "sync/upstream-$tag" origin/main
git merge --no-ff "$ref"
```

Resolve conflicts with `git add` and `git merge --continue`, or cancel with `git merge --abort`. Record the new base here. Run the checks below. Push the branch to `origin` and open a PR against `gelige/herdr-workflows-for-app:main`. Choose **Create a merge commit** so Git remembers the upstream history. After the merge, run `git fetch origin` and `git merge-base --is-ancestor "$ref" origin/main`. Expect exit code 0.

### Prepare a Desktop package

Use independent `desktop-vX.Y.Z` tags for Desktop. The manifest and `hwf --version` identify the upstream engine. The `release` workflow, `scripts/install-release.sh` and `hwf update` target the TUI plugin. For Desktop, build all four archives from the same clean commit. Set the package version before verification, for example:

```bash
GORELEASER_CURRENT_TAG=v0.1.0 go tool verify
sh scripts/check-desktop-package.sh
(cd dist && shasum -a 256 -c checksums.txt)
```

In a separate Desktop home, [install the archive](docs/desktop.md#install-a-release-archive), run the picker example and an agent workflow, then upgrade. Check the history, config and workflows again. For a manual release in the fork, attach the four archives and `checksums.txt` from `dist/`. List the upstream tag or commit, tested `herdr-app` and `hc` versions, and platforms that only passed a build check.

## Prerequisites

- [Go](https://go.dev) **1.27** or newer
- [Node.js](https://nodejs.org) **22** or newer with `npm` (VitePress docs only)
- [golangci-lint](https://golangci-lint.run) **v2.15.0** or newer for full verification and lint in fast verification
- [herdr](https://herdr.dev) **0.8.2** or newer for live plugin work
- Git

## Local setup

```bash
go mod download
git config core.hooksPath .githooks
```

The second command turns on the pre-commit and commit-msg hooks in `.githooks/`.

Optional live link into herdr. This command also sets `core.hooksPath`:

```bash
go run ./scripts/install-dev
```

Herdr runtime docs and schema live in a local checkout. Use `.agents/references/AGENTS.md` to clone and update `.agents/references/herdr`.

## Change classes

Pick the class that matches the change. `go tool verify` remains the gate.

### Risk-class change

The machine is the change. Update the loader, schema, or tests that own the invariant. Add a Hard constraints bullet in `AGENTS.md` only when it is a new agent-facing invariant that a machine already owns. Update the user-facing contract in `docs/` and `README.md` when users see the change.

### Ordinary UI

Put short acceptance criteria in the pull request.

### Skip ritual

Local refactors, tests-only work, and trivial documentation fixes need no extra process beyond the gate.

## Branch and pull requests

1. Create a feature branch. Do not commit to `main`.
2. Keep the change focused.
3. Open a pull request. For ordinary UI, include short acceptance criteria.
4. Wait for CI. Fix failures before merge.

## Checks

Full verification (same command CI runs on Linux and macOS):

```bash
go tool verify
```

Fast verification for pre-commit:

```bash
go tool verify -fast
```

Test the Go package whose interface you changed.

Pre-commit runs `go tool verify -fast`. CI runs `go tool verify` on Linux and macOS after it installs Node.js, golangci-lint, and GoReleaser. Docs publish uses `npm ci && npm run build` in `docs/`.

## Documentation style

Prose in README, CONTRIBUTING, AGENTS, docs, and tracked skills follows Simplified Technical English form. Use active voice. Use one term per concept. Prefer short sentences. Avoid marketing filler. Do not use semicolons. Use American spelling. Keep exact technical contracts and examples unchanged.
