package logline

import (
	"strings"
	"testing"
	"time"
)

const (
	prefix = `1.2.3.4 - frank [01/Mar/2027:10:00:00 +0100] `
	tail   = ` "http://ref/" "Mozilla/5.0 (X11)"`
)

// line builds a log line from a request field, status, size and an optional suffix.
func line(request, status, size, suffix string) string {
	return prefix + `"` + request + `" ` + status + " " + size + tail + suffix
}

func TestParseValid(t *testing.T) {
	when := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		line string
		want Entry
	}{
		{
			name: "spec example",
			line: `host ident user [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "referer" "user agent" 0.250`,
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 200, Size: 512, Seconds: 0.25, HasSeconds: true},
		},
		{
			name: "without seconds",
			line: line("GET /a HTTP/1.1", "200", "512", ""),
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 200, Size: 512},
		},
		{
			name: "integer seconds",
			line: line("POST /b HTTP/1.0", "500", "0", " 3"),
			want: Entry{Time: when, Method: "POST", Path: "/b", HasPath: true, Status: 500, Seconds: 3, HasSeconds: true},
		},
		{
			name: "dash size means zero",
			line: line("GET /a HTTP/1.1", "304", "-", " 0.001"),
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 304, Seconds: 0.001, HasSeconds: true},
		},
		{
			name: "status bounds 100",
			line: line("GET /a HTTP/1.1", "100", "1", ""),
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 100, Size: 1},
		},
		{
			name: "status bounds 599",
			line: line("GET /a HTTP/1.1", "599", "1", ""),
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 599, Size: 1},
		},
		{
			name: "max uint64 size",
			line: line("GET /a HTTP/1.1", "200", "18446744073709551615", ""),
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 200, Size: 18446744073709551615},
		},
		{
			name: "escaped quotes in referer and user agent",
			line: prefix + `"GET /a HTTP/1.1" 200 5 "a \"q\" b" "UA \\ \"x\""`,
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 200, Size: 5},
		},
		{
			name: "escaped quote in request kept raw",
			line: line(`GET /a\"b HTTP/1.1`, "200", "5", ""),
			want: Entry{Time: when, Method: "GET", Path: `/a\"b`, HasPath: true, Status: 200, Size: 5},
		},
		{
			name: "dash request has no path",
			line: line("-", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "empty request has no path",
			line: line("", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "two-part request has no path",
			line: line("GET /a", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "four-part request has no path",
			line: line("GET /a b HTTP/1.1", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "double space in request has no path",
			line: line("GET  /a HTTP/1.1", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "third part not HTTP has no path",
			line: line("GET /a FTP/1.1", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "lowercase http has no path",
			line: line("GET /a http/1.1", "400", "0", ""),
			want: Entry{Time: when, Status: 400},
		},
		{
			name: "query only path becomes empty path",
			line: line("GET ?x=1 HTTP/1.1", "200", "0", ""),
			want: Entry{Time: when, Method: "GET", Path: "", HasPath: true, Status: 200},
		},
		{
			name: "path cut at first question mark",
			line: line("GET /a?b?c HTTP/2", "200", "0", ""),
			want: Entry{Time: when, Method: "GET", Path: "/a", HasPath: true, Status: 200},
		},
		{
			name: "negative offset and leap day",
			line: `h i u [29/Feb/2028:23:59:59 -0230] "GET / HTTP/1.1" 200 1 "-" "-"`,
			want: Entry{Time: time.Date(2028, 3, 1, 2, 29, 59, 0, time.UTC), Method: "GET", Path: "/", HasPath: true, Status: 200, Size: 1},
		},
		{
			name: "control bytes kept in path",
			line: line("GET /a\x1b[31m HTTP/1.1", "200", "0", ""),
			want: Entry{Time: when, Method: "GET", Path: "/a\x1b[31m", HasPath: true, Status: 200},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Parse([]byte(tt.line))
			if !ok {
				t.Fatalf("Parse(%q) = invalid, want valid", tt.line)
			}
			if !got.Time.Equal(tt.want.Time) {
				t.Errorf("Time = %v, want %v", got.Time, tt.want.Time)
			}
			got.Time, tt.want.Time = time.Time{}, time.Time{}
			if got != tt.want {
				t.Errorf("Parse(%q) =\n %+v\nwant\n %+v", tt.line, got, tt.want)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	valid := line("GET /a HTTP/1.1", "200", "512", " 0.250")
	if _, ok := Parse([]byte(valid)); !ok {
		t.Fatalf("base line %q should be valid", valid)
	}
	withTime := func(ts string) string {
		return `h i u [` + ts + `] "GET / HTTP/1.1" 200 1 "-" "-"`
	}
	tests := []struct {
		name string
		line string
	}{
		{"empty", ""},
		{"double space after host", strings.Replace(valid, "1.2.3.4 ", "1.2.3.4  ", 1)},
		{"double space before status", strings.Replace(valid, `" 200`, `"  200`, 1)},
		{"tab separator", strings.Replace(valid, "1.2.3.4 ", "1.2.3.4\t", 1)},
		{"trailing space", valid + " "},
		{"trailing space without seconds", line("GET /a HTTP/1.1", "200", "512", " ")},
		{"trailing junk", valid + " x"},
		{"trailing junk after seconds", valid + "s"},
		{"trailing CR is not stripped", valid + "\r"},
		{"empty ident", `h  u [01/Mar/2027:10:00:00 +0100] "GET / HTTP/1.1" 200 1 "-" "-"`},
		{"empty host", ` - frank [01/Mar/2027:10:00:00 +0100] "GET / HTTP/1.1" 200 1 "-" "-"`},
		{"missing user", `h i [01/Mar/2027:10:00:00 +0100] "GET / HTTP/1.1" 200 1 "-" "-"`},
		{"missing user agent", prefix + `"GET / HTTP/1.1" 200 1 "-"`},
		{"missing referer and user agent", prefix + `"GET / HTTP/1.1" 200 1`},
		{"unquoted user agent", prefix + `"GET / HTTP/1.1" 200 1 "-" ua`},
		{"no space between quoted fields", prefix + `"GET / HTTP/1.1" 200 1 "-""-"`},
		{"lowercase month", withTime("01/mar/2027:10:00:00 +0100")},
		{"uppercase month", withTime("01/MAR/2027:10:00:00 +0100")},
		{"unknown month", withTime("01/Foo/2027:10:00:00 +0100")},
		{"one-digit hour", withTime("01/Mar/2027:1:00:00 +0100")},
		{"one-digit day", withTime("1/Mar/2027:10:00:00 +0100")},
		{"31 February", withTime("31/Feb/2027:10:00:00 +0100")},
		{"29 February non-leap", withTime("29/Feb/2027:10:00:00 +0100")},
		{"hour 25", withTime("01/Mar/2027:25:00:00 +0100")},
		{"minute 60", withTime("01/Mar/2027:10:60:00 +0100")},
		{"day 00", withTime("00/Mar/2027:10:00:00 +0100")},
		{"missing offset", withTime("01/Mar/2027:10:00:00")},
		{"named zone", withTime("01/Mar/2027:10:00:00 UTC")},
		{"offset without sign", withTime("01/Mar/2027:10:00:00 0100")},
		{"short offset", withTime("01/Mar/2027:10:00:00 +01")},
		{"offset with colon", withTime("01/Mar/2027:10:00:00 +01:00")},
		{"fractional seconds in time", withTime("01/Mar/2027:10:00:00.5 +0100")},
		{"missing brackets", `h i u 01/Mar/2027:10:00:00 +0100 "GET / HTTP/1.1" 200 1 "-" "-"`},
		{"status 099", line("GET /a HTTP/1.1", "099", "1", "")},
		{"status 600", line("GET /a HTTP/1.1", "600", "1", "")},
		{"status 20x", line("GET /a HTTP/1.1", "20x", "1", "")},
		{"status two digits", line("GET /a HTTP/1.1", "20", "1", "")},
		{"status four digits", line("GET /a HTTP/1.1", "2000", "1", "")},
		{"status dash", line("GET /a HTTP/1.1", "-", "1", "")},
		{"size abc", line("GET /a HTTP/1.1", "200", "abc", "")},
		{"size negative", line("GET /a HTTP/1.1", "200", "-1", "")},
		{"size double dash", line("GET /a HTTP/1.1", "200", "--", "")},
		{"size empty", line("GET /a HTTP/1.1", "200", "", "")},
		{"size with sign", line("GET /a HTTP/1.1", "200", "+1", "")},
		{"size decimal", line("GET /a HTTP/1.1", "200", "1.5", "")},
		{"size overflow", line("GET /a HTTP/1.1", "200", "18446744073709551616", "")},
		{"seconds 1.", line("GET /a HTTP/1.1", "200", "1", " 1.")},
		{"seconds .5", line("GET /a HTTP/1.1", "200", "1", " .5")},
		{"seconds 1e3", line("GET /a HTTP/1.1", "200", "1", " 1e3")},
		{"seconds negative", line("GET /a HTTP/1.1", "200", "1", " -1")},
		{"seconds dash", line("GET /a HTTP/1.1", "200", "1", " -")},
		{"seconds two dots", line("GET /a HTTP/1.1", "200", "1", " 1.2.3")},
		{"seconds Inf", line("GET /a HTTP/1.1", "200", "1", " Inf")},
		{"seconds NaN", line("GET /a HTTP/1.1", "200", "1", " NaN")},
		{"seconds hex", line("GET /a HTTP/1.1", "200", "1", " 0x10")},
		{"huge seconds", line("GET /a HTTP/1.1", "200", "1", " 1"+strings.Repeat("0", 400))},
		{"two seconds fields", line("GET /a HTTP/1.1", "200", "1", " 1 2")},
		{"unclosed request quote", prefix + `"GET /a HTTP/1.1 200 1 "-" "-"`},
		{"unclosed user agent quote", prefix + `"GET /a HTTP/1.1" 200 1 "-" "ua`},
		{"trailing backslash", prefix + `"GET /a HTTP/1.1" 200 1 "-" "ua\`},
		{"escaped closing quote", prefix + `"GET /a HTTP/1.1" 200 1 "-" "ua\"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if e, ok := Parse([]byte(tt.line)); ok {
				t.Errorf("Parse(%q) = %+v, valid; want invalid", tt.line, e)
			}
		})
	}
}

func TestParseDoesNotAliasInput(t *testing.T) {
	b := []byte(line("GET /abc HTTP/1.1", "200", "1", ""))
	e, ok := Parse(b)
	if !ok {
		t.Fatal("want valid")
	}
	for i := range b {
		b[i] = 'z'
	}
	if e.Method != "GET" || e.Path != "/abc" {
		t.Errorf("entry changed with input buffer: %+v", e)
	}
}
