// Command asil-drive runs one scenario against a host firmware and writes
// its NDJSON trace (development runner; see internal/scenario).
//
//	asil-drive -fw BIN -scenario FILE [-trace FILE] [-eeprom FILE] [-grant-us N] [-test-no-adc]
//
// The exit status is the firmware's (0 after bye), or 1 if the run failed.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/zeroflow/anduril-sil/internal/scenario"
)

func main() {
	fw := flag.String("fw", "", "host firmware binary (bin/build-fw.sh)")
	scen := flag.String("scenario", "", "scenario JSON file")
	tracePath := flag.String("trace", "-", "trace output file (- for stdout)")
	eeprom := flag.String("eeprom", "", "EEPROM file passed to the firmware (absent: erased)")
	grant := flag.Int64("grant-us", 0, "longest grant in µs (0: grant to the next input change)")
	noADC := flag.Bool("test-no-adc", false, "pass --test-no-adc to the firmware")
	flag.Parse()
	if *fw == "" || *scen == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	sc, err := scenario.Load(*scen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "asil-drive:", err)
		os.Exit(1)
	}
	var out io.Writer = os.Stdout
	if *tracePath != "-" {
		f, err := os.Create(*tracePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "asil-drive:", err)
			os.Exit(1)
		}
		defer f.Close()
		out = f
	}
	opt := scenario.Options{GrantUs: *grant, EEPROM: *eeprom, Stderr: os.Stderr}
	if *noADC {
		opt.Args = append(opt.Args, "--test-no-adc")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	end, err := scenario.Run(ctx, *fw, sc, out, opt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "asil-drive:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "asil-drive: end %s at %d us, status %d\n", end.Reason, end.T, end.Status)
	if end.Status != 0 {
		stop()
		os.Exit(end.Status)
	}
}
