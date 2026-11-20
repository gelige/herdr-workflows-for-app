#!/bin/sh
set -eu

package=$(CDPATH='' cd "$(dirname "$0")/.." && pwd)
app=${HERDR_APP_HOME:-"${XDG_CONFIG_HOME:-$HOME/.config}/herdr-app"}
mods=$app/mods
dest=$mods/workflows
owned=$dest/.herdr-workflows-package

case "${1:-}" in
  install)
    mkdir -p "$mods"
    mkdir "$dest" || { echo "Move the existing $dest aside first." >&2; exit 1; }
    ;;
  upgrade|remove)
    [ ! -L "$dest" ] && [ -f "$owned" ] || { echo "No packaged Workflows mod in $dest" >&2; exit 1; }
    ;;
  *) echo "Usage: sh scripts/desktop-package.sh install|upgrade|remove" >&2; exit 2 ;;
esac

if [ "$1" = remove ]; then
  backup=$(mktemp -d "$app/workflows-removed.XXXXXX")
  mv "$dest" "$backup/workflows"
  dir=$backup/workflows
  rm -f "$dir/main.js" "$dir/mod.json" "$dir/hwf" "$dir/.herdr-workflows-package"
  rmdir "$dir" "$backup" 2>/dev/null || echo "Additional mod files kept in $dir"
  exit
fi

stage=$(mktemp -d "$dest/.package.XXXXXX")
cleanup() {
  rm -rf "$stage"
  if [ "$1" = install ] && [ ! -f "$owned" ]; then
    rm -f "$dest/main.js" "$dest/mod.json" "$dest/hwf"
    rmdir "$dest" 2>/dev/null || :
  fi
}
trap 'cleanup "$1"' EXIT
cp "$package/mods/workflows/main.js" "$package/mods/workflows/mod.json" "$stage/"
install -m 755 "$package/herdr-workflows" "$stage/hwf"
"$stage/hwf" --version
for file in hwf main.js mod.json; do mv -f "$stage/$file" "$dest/$file"; done
touch "$owned"
