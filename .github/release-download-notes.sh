#!/usr/bin/env bash
# Prints the download section appended to the GitHub release notes. Links
# are built from the final asset names, and a missing asset fails instead
# of publishing a dead link. With --partial, assets (and their sections)
# absent from dist are omitted instead, so a release that builds only some
# platforms still gets accurate links.
# Usage: release-download-notes.sh [--partial] [--unsigned-macos] <dist-dir> <tag> <owner/repo>
set -euo pipefail

partial=0
unsigned_macos=0
while [[ "${1:-}" == --* ]]; do
  case "$1" in
    --partial) partial=1 ;;
    --unsigned-macos) unsigned_macos=1 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

if [[ $# -ne 3 ]]; then
  echo "usage: $0 [--partial] <dist-dir> <tag> <owner/repo>" >&2
  exit 2
fi
dist="$1"
base="https://github.com/$3/releases/download/$2"

# link <label> <glob>: Markdown link to the single asset matching glob.
# In partial mode a missing asset yields an empty string; a duplicate still
# fails so an ambiguous link is never published.
link() {
  local matches=()
  local path
  for path in "$dist"/$2; do
    [[ -e "$path" ]] && matches+=("${path##*/}")
  done
  if [[ ${#matches[@]} -eq 0 && $partial -eq 1 ]]; then
    printf ''
    return 0
  fi
  if [[ ${#matches[@]} -ne 1 ]]; then
    echo "expected one asset matching $2, found ${#matches[@]}" >&2
    return 1
  fi
  printf '[%s](%s/%s)' "$1" "$base" "${matches[0]}"
}

# One assignment per link: in "$(a) · $(b)" only b's status reaches set -e
mac_arm_dmg="$(link DMG 'sparkterm-*-arm64.dmg')"
mac_x64_dmg="$(link DMG 'sparkterm-*-amd64.dmg')"
win_x64_setup="$(link Installer 'sparkterm-setup-*-amd64.exe')"
win_x64_portable="$(link 'Portable ZIP' 'sparkterm-*-windows-amd64-portable.zip')"
win_arm_setup="$(link Installer 'sparkterm-setup-*-arm64.exe')"
win_arm_portable="$(link 'Portable ZIP' 'sparkterm-*-windows-arm64-portable.zip')"
linux_x64_deb="$(link .deb 'sparkterm_*_amd64.deb')"
linux_x64_tar="$(link .tar.gz 'sparkterm-*-linux-amd64.tar.gz')"
linux_arm_deb="$(link .deb 'sparkterm_*_arm64.deb')"
linux_arm_tar="$(link .tar.gz 'sparkterm-*-linux-arm64.tar.gz')"
install_sh="$(link install.sh 'install.sh')"
checksums="$(link SHA256SUMS 'SHA256SUMS')"

# join prints the non-empty links separated by " · ".
join() {
  local first=1 item
  for item in "$@"; do
    [[ -n "$item" ]] || continue
    if [[ $first -eq 1 ]]; then
      printf '%s' "$item"
      first=0
    else
      printf ' · %s' "$item"
    fi
  done
}

# row appends a table row to $table only when at least one link is present.
table=""
row() {
  local label="$1"; shift
  local cells
  cells="$(join "$@")"
  [[ -n "$cells" ]] || return 0
  table+="| $label | $cells |"$'\n'
}

row 'Apple Silicon' "$mac_arm_dmg"
row 'Intel' "$mac_x64_dmg"
mac_table="$table"

table=""
row x64 "$win_x64_setup" "$win_x64_portable"
row Arm64 "$win_arm_setup" "$win_arm_portable"
win_table="$table"

table=""
row 'x64 (amd64)' "$linux_x64_deb" "$linux_x64_tar"
row 'Arm64 (aarch64)' "$linux_arm_deb" "$linux_arm_tar"
linux_table="$table"

out="---"$'\n\n'"## Downloads"
if [[ -n "$mac_table" ]]; then
  if [[ "$unsigned_macos" -eq 1 ]]; then
    mac_note="macOS 12 or later, unsigned: on first launch, right-click the app and choose Open to allow it (Gatekeeper)."
  else
    mac_note="macOS 12 or later, signed and notarized."
  fi
  out+=$'\n\n'"### macOS"$'\n\n'"$mac_note"$'\n\n'"| Architecture | Download |"$'\n'"| --- | --- |"$'\n'"${mac_table%$'\n'}"
fi
if [[ -n "$win_table" ]]; then
  out+=$'\n\n'"### Windows"$'\n\n'"| Architecture | Download |"$'\n'"| --- | --- |"$'\n'"${win_table%$'\n'}"
  out+=$'\n\n'"The installer installs for the current user into \`%LOCALAPPDATA%\\Programs\` and supports in-app updates; no administrator rights needed."
  out+=$'\n\n'"For the portable version, extract the ZIP into a writable folder and run \`SparkTerm.exe\`; no installation needed. App data is stored in \`%APPDATA%\\SparkTerm\`, and saved credentials remain tied to the Windows user account."
fi
if [[ -n "$linux_table" ]]; then
  out+=$'\n\n'"### Linux"$'\n\n'"| Architecture | Download |"$'\n'"| --- | --- |"$'\n'"${linux_table%$'\n'}"
  out+=$'\n\n'"Install the .deb with your package manager, or put $install_sh next to the .tar.gz and run \`sh install.sh\` to install into \`~/.local\`."
fi
if [[ -n "$checksums" ]]; then
  out+=$'\n\n'"Verify downloads with $checksums."
fi
printf '\n%s\n' "$out"
