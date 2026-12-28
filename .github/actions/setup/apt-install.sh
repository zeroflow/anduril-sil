#!/usr/bin/env bash
# Usage: apt-install.sh PACKAGE...
#
# Installs Ubuntu packages with a time limit. Now and then the runner's first
# mirror sends only about 150 kB/s to a job, which then waits for up to half an
# hour. The fetch (package lists and .deb files) therefore has a limit, and
# each further try starts with the next mirror of the runner's list. The last
# try gets a long limit: if every mirror is slow, the job is slow, not red.
#
# The installation uses the fetched files only, without network. Killing the
# fetch leaves the installed packages alone; killing the installation can leave
# dpkg in a broken state, so that is not tried again.
#
# Limits, from 404 CI jobs until 2026-12-28:
#   fetch: median 7 s, slowest normal one 38 s, stalls 148 s to 1873 s;
#     64 MB of packages and 7 MB of lists at 150 kB/s take about 470 s
#   installation: median 6 s, slowest 43 s
# Longest time in all: 90 + 90 + 900 + 180 s and the pauses, about 22 minutes.
set -euo pipefail

read -ra fetch_limits <<<"${APT_FETCH_LIMITS:-90 90 900}"
install_limit=${APT_INSTALL_LIMIT:-180}
pause=${APT_PAUSE:-10}
mirrors=${APT_MIRRORS:-/etc/apt/apt-mirrors.txt}
sources=${APT_SOURCES:-/etc/apt/sources.list.d}
tries=${#fetch_limits[@]}

# timeout runs as root: it could not kill apt-get otherwise
limited() {
  local limit=$1
  shift
  sudo timeout --verbose --kill-after=10 "$limit" "$@"
}

# Puts the first mirror of the runner's list last. The lines are
# "URL<tab>priority:N"; apt starts with the lowest N.
next_mirror() {
  local list
  if ! grep -rqsF "mirror+file:$mirrors" "$sources" || [ ! -r "$mirrors" ] ||
    grep -qvE '^https?://[^[:space:]]+[[:space:]]+priority:[0-9]+$' "$mirrors" ||
    (($(wc -l <"$mirrors") < 2)); then
    echo "apt: no mirror list of the known form in $mirrors, next try with the same servers"
    return
  fi
  list=$(sort -t: -k3n "$mirrors" | awk '
    { url[NR] = $1 }
    END { for (i = 1; i <= NR; i++) printf "%s\tpriority:%d\n", url[i % NR + 1], i }')
  if printf '%s\n' "$list" | sudo tee "$mirrors" >/dev/null; then
    echo "apt: next try starts with ${list%%$'\t'*}"
  else
    echo "apt: could not write $mirrors, next try with the same servers"
  fi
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
  limit=${fetch_limits[try - 1]}
  echo "apt: fetch, try $try of $tries, limit $limit s"
  rc=0
  limited "$limit" sh -c "$fetch" sh "$@" || rc=$?
  if ((rc == 0)); then
    break
  fi
  # 124: ended by timeout, 137: had to be killed
  if ((rc == 124 || rc == 137)); then
    reason="not finished within $limit s"
  else
    reason="exit code $rc"
  fi
  if ((try >= tries)); then
    echo "::error title=apt fetch failed::Fetching $* failed $tries times, last: $reason. See the log of this step for the server."
    exit 1
  fi
  echo "::warning title=apt fetch::Try $try of $tries failed ($reason), next try in $pause s"
  next_mirror
  sleep "$pause"
done

echo "apt: installation, limit $install_limit s"
rc=0
limited "$install_limit" apt-get -qqy install --no-download "$@" || rc=$?
if ((rc != 0)); then
  echo "::error title=apt installation failed::Installing $* failed with exit code $rc (124 or 137: over the limit of $install_limit s)"
  exit 1
fi
