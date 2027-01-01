// SPDX-License-Identifier: GPL-3.0-or-later

// Package uitest holds the browser tests of the page in ui/web. They run a headless Chrome against a
// fake bench that speaks docs/web-api.md, and need the build tag, so that no other test run starts a browser:
//
//	go test -count=1 -tags uitest ./uitest
//
// Chrome is taken from $ASIL_CHROME or PATH; without one the tests are skipped.
package uitest
