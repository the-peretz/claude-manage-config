#!/bin/sh
# Run from a protected directory provisioned by your device manager.
set -eu
action=${1:?install, verify or uninstall}
root=${2:?managed directory}
workspace=${3:?workspace name}
package=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
case "$root" in /*) ;; *) echo 'Provide an absolute managed directory' >&2; exit 2;; esac
case "$action" in
  # Users must be able to reach the policy, whatever the caller's umask is.
  install) (umask 022; mkdir -p "$root"); set -- -bundle "$package/release.json" ;;
  verify|uninstall) set -- ;;
  *) exit 2 ;;
esac
# An existing directory keeps its mode, so ask the operator to correct it.
if [ "$action" != uninstall ] && [ -d "$root" ]; then
  case "$(ls -ld "$root/." | cut -c8-10)" in
    r?[xt]) ;;
    *) echo "Other users cannot read $root. Run: chmod o+rx '$root'" >&2; exit 1 ;;
  esac
fi
# previous.pub is present only while the signing key is being replaced.
if [ -f "$package/previous.pub" ]; then set -- "$@" -previous "$package/previous.pub"; fi
exec "$package/agent" "$action" -root "$root" -workspace "$workspace" -public "$package/signing.pub" "$@"
