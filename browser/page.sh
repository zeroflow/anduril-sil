#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Puts the page together in build/browser/page: the page of `asil up --web` (ui/web) with the light in the browser in place
# of the bench. Any web server can serve the directory; nothing in it talks to asil. Runs after browser/build.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
SITE=build/browser/site OUT=build/browser/page
rm -rf $OUT.new; mkdir -p $OUT.new/js/bench $OUT.new/core
cp -r ui/web/. $OUT.new/
cp browser/page/client.js $OUT.new/js/client.js
cp browser/page/browser.css $OUT.new/
cp browser/{bench,session,image,worker}.mjs $OUT.new/js/bench/
cp $SITE/*.wasm $SITE/*.mjs $OUT.new/core/
cp -r $SITE/data.json $SITE/recordings LICENSE $OUT.new/
# the worker's folder is js/bench, and ../../ of it is the page
csp="default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' https://zeroflow.github.io; base-uri 'none'; form-action 'none'"
sed -i -e "s|<meta charset=\"utf-8\">|&\n<meta http-equiv=\"Content-Security-Policy\" content=\"$csp\">|" \
    -e 's|<title>asil</title>|<title>Anduril light simulator</title>|' \
    -e 's|<link rel="stylesheet" href="app.css">|&\n<link rel="stylesheet" href="browser.css">|' $OUT.new/index.html
for want in Content-Security-Policy browser.css simulator; do
    grep -q "$want" $OUT.new/index.html || { echo "browser/page.sh: index.html has changed, $want was not put in" >&2; exit 1; }
done
rm -rf $OUT; mv $OUT.new $OUT
