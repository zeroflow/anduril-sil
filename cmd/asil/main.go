// SPDX-License-Identifier: GPL-3.0-or-later

// Command asil is the anduril-sil bench: simulated Anduril lights driven
// over the sim-bus (internal/cli, README.md).
package main

import (
	"os"

	"github.com/zeroflow/anduril-sil/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
