#!/bin/sh
# Run from a protected directory provisioned by your device manager.
set -eu
action=${1:?install, verify or uninstall}
root=${2:?managed directory}
workspace=${3:?workspace name}
package=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
case "$root" in /*) ;; *) echo 'Provide an absolute managed directory' >&2; exit 2;; esac
case "$action" in
  install) mkdir -p "$root"; set -- -bundle "$package/release.json" ;;
  verify|uninstall) set -- ;;
  *) exit 2 ;;
esac
# previous.pub is present only while the signing key is being replaced.
if [ -f "$package/previous.pub" ]; then set -- "$@" -previous "$package/previous.pub"; fi
exec "$package/agent" "$action" -root "$root" -workspace "$workspace" -public "$package/signing.pub" "$@"
