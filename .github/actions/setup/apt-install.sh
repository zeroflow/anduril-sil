#!/usr/bin/env bash
# Usage: apt-install.sh PACKAGE...
#
# Installs Ubuntu packages with a time limit. The mirror sometimes stalls for up to
# half an hour, before anything is unpacked. So the fetch (package lists and
# .deb files) has a limit and is tried again: killing it leaves the installed
# packages alone. The installation works from the fetched files only, without
# network. Killing it can leave dpkg in a broken state, so it is not tried
# again: past its limit the job fails.
#
# Limits, from 404 CI jobs until 2026-12-28:
#   fetch: median 7 s, slowest normal one 38 s, stalls 148 s to 1873 s
#   installation: median 6 s, slowest 43 s
set -euo pipefail

fetch_limit=${APT_FETCH_LIMIT:-90}
install_limit=${APT_INSTALL_LIMIT:-180}
tries=${APT_TRIES:-4}
pause=${APT_PAUSE:-10}

# timeout runs as root: it could not kill apt-get otherwise
limited() {
  local limit=$1
  shift
  sudo timeout --verbose --kill-after=10 "$limit" "$@"
}

# -q instead of -qq: the log then shows which server and file a stall hangs on.
# The trap keeps sh alive until apt-get has ended, so that --kill-after also
# reaches an apt-get that ignores the first signal.
# shellcheck disable=SC2016 # "$@" is for the inner shell
fetch='
  set -e
  trap : TERM
  apt-get -qy update
  apt-get -qy install --download-only "$@"
'

for ((try = 1; ; try++)); do
  echo "apt: fetch, try $try of $tries, limit $fetch_limit s"
  rc=0
  limited "$fetch_limit" sh -c "$fetch" sh "$@" || rc=$?
  if ((rc == 0)); then
    break
  fi
  # 124: ended by timeout, 137: had to be killed
  if ((rc == 124 || rc == 137)); then
    reason="no result within $fetch_limit s"
  else
    reason="exit code $rc"
  fi
  if ((try >= tries)); then
    echo "::error title=apt fetch failed::Fetching $* failed $tries times, last: $reason. The Ubuntu mirror is probably down; see the log of this step."
    exit 1
  fi
  echo "::warning title=apt fetch::Try $try of $tries failed ($reason), next try in $pause s"
  sleep "$pause"
done

echo "apt: installation, limit $install_limit s"
rc=0
limited "$install_limit" apt-get -qqy install --no-download "$@" || rc=$?
if ((rc != 0)); then
  echo "::error title=apt installation failed::Installing $* failed with exit code $rc (124 or 137: over the limit of $install_limit s)"
  exit 1
fi
