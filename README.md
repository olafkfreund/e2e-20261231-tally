# Tally

`tally` reads web server access logs in the Combined Log Format and prints a
report: how many requests there were, how they ended, which paths are asked
for most, and which responses were largest and slowest. Its exit code tells a
script whether too many requests failed.

Go 1.23 or later, standard library only.

## Build

    go build -o tally ./cmd/tally

`go build ./...` builds everything.

## Use

    tally [flags] [file ...]

Flags come before the file names and are written `--name value` or
`--name=value`. Files are read in the order given. `-`, or no file at all,
means standard input. Gzip input is recognised by its content (in files and on
standard input), including multi-member streams.

Each line is one request:

    host ident user [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "referer" "user agent" 0.250

The request time in seconds at the end is optional. A line that does not have
this form, or is longer than 1048576 bytes, is counted as `invalid`.

Examples:

    tally access.log
    tally --format json --top 5 access.log.gz
    zcat *.gz | tally --status 5xx,404 --since 2027-03-01T09:00:00Z -
    tally --max-error-rate 2.5 access.log || echo "too many errors"

### Flags

- `--format text|json`: output format (default `text`).
- `--top N`: most entries kept in each list, 1 to 1000 (default 10).
- `--since T`: count only requests at or after `T` (RFC 3339, e.g. `2027-03-01T09:00:00Z`).
- `--until T`: count only requests before `T` (RFC 3339).
- `--status S`: count only these statuses: codes (`100` to `599`) and classes
  (`1xx` to `5xx`), separated by commas without spaces, e.g. `200,404,5xx`.
- `--max-error-rate P`: exit with 1 when the percentage of 5xx requests is
  greater than `P` (a number from 0 to 100).

Filters combine. Invalid lines are counted whatever the filters are.

### Output

Text output:

    requests: 3
    invalid: 0
    bytes: 700
    status: 1xx=0 2xx=2 3xx=0 4xx=0 5xx=1
    error_rate: 33.33%
    top paths:
      2 600 /a
      1 100 /b
    largest:
      500 200 GET /a 2027-03-01T09:00:00Z
    slowest:
      1.500 500 POST /b 2027-03-01T09:00:02Z

Control bytes in methods and paths are written as `\xNN`. With `--format json`
the output is one object with the keys `requests`, `invalid`, `bytes`,
`status`, `error_rate`, `top_paths`, `largest` and `slowest`.

### Exit codes

- `0`: a report was printed.
- `1`: a report was printed and the 5xx rate is above `--max-error-rate`.
- `2`: usage error (unknown flag or a value that is not allowed).
- `3`: input error (unreadable file, or damaged or cut-off gzip input).

On errors 2 and 3 a message is written to standard error and nothing to
standard output.

## Test

    go test ./...
