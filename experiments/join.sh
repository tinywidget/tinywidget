#!/bin/bash
# Joins a Wi-Fi network from the Guition board and asks it for an IP address,
# using c6test from tiny_esp_hosted. It asks for the name and password, so
# they don't end up in the shell's history. The password does become part of
# the program in the board's flash, and is visible to other users of this
# computer (in "ps") while the program is being built.
set -euo pipefail
cd "$(dirname "$0")/../../tiny_esp_hosted"

read -rp "Network name (2.4 GHz): " ssid
read -rsp "Password (empty if open): " password; echo
case "$ssid$password" in *[\'\"\\]*)
	echo "Sorry, this script can't pass on quotes or backslashes." >&2; exit 1;;
esac

export flags="-X 'main.ssid=$ssid' -X 'main.password=$password'"
elf=$(mktemp --suffix=.elf); export elf
trap 'rm -f "$elf"' EXIT
[ "${1:-}" = -n ] && { tinygo build -target=targets/jc4880p443.json -serial=usb -ldflags="$flags" -o "$elf" ./cmd/c6test; grep -c -a -F "$ssid" "$elf"; exit; }

flock -w 300 /tmp/ttyACM0.lock bash -c '
	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 -ldflags="$flags" ./cmd/c6test
	echo "Look for \"ok   connect\" and \"ok   DHCP offer\". Ctrl-C stops."
	tinygo monitor -port /dev/ttyACM0'
