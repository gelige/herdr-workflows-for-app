#!/bin/sh
set -eu
os=$(go env GOHOSTOS)
arch=$(go env GOHOSTARCH)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export HOME="$work/home" HERDR_APP_HOME="$work/app home"
mkdir -p "$HERDR_APP_HOME/data/workflows" "$HOME/.hwf/workflows" "$HOME/.hwf/state"
for path in "$HERDR_APP_HOME/keys.json" "$HERDR_APP_HOME/data/workflows/config.yaml" \
  "$HOME/.hwf/workflows/user.yaml" "$HOME/.hwf/state/user"; do echo keep > "$path"; done
tar -xzf dist/herdr-workflows_*_"$os"_"$arch".tar.gz -C "$work"
cd "$work"
test -s LICENSE
test -s preview.png
test -s RECIPE.md
sh scripts/desktop-package.sh install
sh scripts/desktop-package.sh upgrade
cmp mods/workflows/main.js "$HERDR_APP_HOME/mods/workflows/main.js"
cmp mods/workflows/mod.json "$HERDR_APP_HOME/mods/workflows/mod.json"
"$HERDR_APP_HOME/mods/workflows/hwf" --version
echo custom > "$HERDR_APP_HOME/mods/workflows/jsconfig.json"
sh scripts/desktop-package.sh remove
test ! -e "$HERDR_APP_HOME/mods/workflows"
grep -qx custom "$HERDR_APP_HOME"/workflows-removed.*/workflows/jsconfig.json
for path in "$HERDR_APP_HOME/keys.json" "$HERDR_APP_HOME/data/workflows/config.yaml" \
  "$HOME/.hwf/workflows/user.yaml" "$HOME/.hwf/state/user"; do grep -qx keep "$path"; done
