// Command tally prints a report from web server access logs.
package main

import (
	"os"

	"tally/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
