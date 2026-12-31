// Package cli implements the tally command line: it parses the flags, reads
// the input, aggregates the requests and writes the report.
//
// Exit codes: 0 a report was printed, 1 a report was printed and the 5xx rate
// is above --max-error-rate, 2 usage error, 3 input error.
package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"

	"tally/internal/filter"
	"tally/internal/input"
	"tally/internal/logline"
	"tally/internal/report"
)

// Exit codes returned by Run.
const (
	ExitOK        = 0
	ExitErrorRate = 1
	ExitUsage     = 2
	ExitInput     = 3
)

// Limits and default of --top.
const (
	minTop     = 1
	maxTop     = 1000
	defaultTop = 10
)

const usageText = `usage: tally [flags] [file ...]

Reads access logs in the Combined Log Format from the files, or from standard
input when no file or "-" is given, and prints a report.

flags:
  --format text|json      output format (default text)
  --top N                 entries kept in each list, 1 to 1000 (default 10)
  --since T               count only requests at or after T (RFC 3339)
  --until T               count only requests before T (RFC 3339)
  --status S              count only these statuses, e.g. 200,404,5xx
  --max-error-rate P      exit 1 when the 5xx share is above P percent (0 to 100)

exit codes: 0 report printed, 1 error rate exceeded, 2 usage error, 3 input error
`

// options holds the parsed command line.
type options struct {
	format       string
	top          int
	filter       filter.Filter
	maxErrorRate *big.Rat
	files        []string
}

// Run runs tally with the arguments after the program name and returns the
// exit code. Nothing is written to stdout unless a full report was made.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args, stderr)
	if err != nil {
		return ExitUsage
	}

	agg := report.New(opts.top)
	err = input.Each(opts.files, stdin, func(line []byte, overlong bool) {
		if overlong {
			agg.AddInvalid()
			return
		}
		e, ok := logline.Parse(line)
		if !ok {
			agg.AddInvalid()
			return
		}
		if opts.filter.Match(e) {
			agg.Add(e)
		}
	})
	if err != nil {
		fmt.Fprintf(stderr, "tally: %v\n", err)
		return ExitInput
	}

	sum := agg.Result()
	var buf bytes.Buffer
	if opts.format == "json" {
		err = report.WriteJSON(&buf, sum)
	} else {
		err = report.WriteText(&buf, sum)
	}
	if err == nil {
		_, err = buf.WriteTo(stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "tally: write output: %v\n", err)
		return ExitInput
	}

	if opts.maxErrorRate != nil && sum.ExceedsErrorRate(opts.maxErrorRate) {
		return ExitErrorRate
	}
	return ExitOK
}

// parseArgs parses the flags and file names. On error, including -h and
// --help, the message and the usage text are already written to stderr.
func parseArgs(args []string, stderr io.Writer) (*options, error) {
	opts := &options{format: "text", top: defaultTop}

	fs := flag.NewFlagSet("tally", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }

	fs.Func("format", "output format: text or json", func(s string) error {
		if s != "text" && s != "json" {
			return fmt.Errorf("want text or json")
		}
		opts.format = s
		return nil
	})
	fs.Func("top", "entries kept in each list", func(s string) error {
		n, err := parseTop(s)
		if err != nil {
			return err
		}
		opts.top = n
		return nil
	})
	fs.Func("since", "count only requests at or after this time", func(s string) error {
		t, err := filter.ParseTime(s)
		if err != nil {
			return err
		}
		opts.filter.Since, opts.filter.HasSince = t, true
		return nil
	})
	fs.Func("until", "count only requests before this time", func(s string) error {
		t, err := filter.ParseTime(s)
		if err != nil {
			return err
		}
		opts.filter.Until, opts.filter.HasUntil = t, true
		return nil
	})
	fs.Func("status", "count only these statuses", func(s string) error {
		set, err := filter.ParseStatus(s)
		if err != nil {
			return err
		}
		opts.filter.Status, opts.filter.HasStatus = set, true
		return nil
	})
	fs.Func("max-error-rate", "highest allowed 5xx percentage", func(s string) error {
		p, err := parsePercent(s)
		if err != nil {
			return err
		}
		opts.maxErrorRate = p
		return nil
	})

	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	opts.files = fs.Args()
	return opts, nil
}

// parseTop parses a --top value: base-10 digits only, 1 to 1000.
func parseTop(s string) (int, error) {
	bad := fmt.Errorf("want a whole number from %d to %d", minTop, maxTop)
	if s == "" || len(s) > 4 {
		return 0, bad
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, bad
		}
		n = n*10 + int(s[i]-'0')
	}
	if n < minTop || n > maxTop {
		return 0, bad
	}
	return n, nil
}

// parsePercent parses a --max-error-rate value: a decimal number written as
// digits with an optional dot and more digits, from 0 to 100.
func parsePercent(s string) (*big.Rat, error) {
	bad := errors.New("want a number from 0 to 100, such as 5 or 2.5")
	if !isDecimal(s) {
		return nil, bad
	}
	p, ok := new(big.Rat).SetString(s)
	if !ok || p.Sign() < 0 || p.Cmp(big.NewRat(100, 1)) > 0 {
		return nil, bad
	}
	return p, nil
}

// isDecimal reports whether s is one or more digits, optionally followed by a
// dot and one or more digits.
func isDecimal(s string) bool {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return false
	}
	if i == len(s) {
		return true
	}
	if s[i] != '.' || i+1 == len(s) {
		return false
	}
	for i++; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
