// AC#3: A valid line is one request. An invalid line is only counted
// (Parse must accept valid Combined Log lines — escaped quotes, '-' size,
// optional request time, no-path request — and reject malformed lines and
// trailing junk).
package logline

import "testing"

func TestParseAcceptsValidLines(t *testing.T) {
	cases := []struct {
		name   string
		line   string
		method string
		path   string
		status int
		bytes  uint64
	}{
		{
			name:   "basic with seconds",
			line:   `host ident user [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "referer" "user agent" 0.250`,
			method: "GET", path: "/a", status: 200, bytes: 512,
		},
		{
			name:   "without request time",
			line:   `h - - [01/Mar/2027:10:00:00 +0000] "POST /b HTTP/1.1" 500 100 "-" "ua"`,
			method: "POST", path: "/b", status: 500, bytes: 100,
		},
		{
			name:   "dash size means 0",
			line:   `h - - [01/Mar/2027:10:00:00 +0000] "GET /c HTTP/1.1" 304 - "-" "ua"`,
			method: "GET", path: "/c", status: 304, bytes: 0,
		},
		{
			name:   "escaped quotes in fields",
			line:   `h - - [01/Mar/2027:10:00:00 +0000] "GET /d HTTP/1.1" 200 5 "ref \"x\"" "ua \"y\" z" 1`,
			method: "GET", path: "/d", status: 200, bytes: 5,
		},
		{
			name:   "request without path",
			line:   `h - - [01/Mar/2027:10:00:00 +0000] "-" 400 0 "-" "ua"`,
			method: "", path: "", status: 400, bytes: 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, ok := Parse([]byte(c.line))
			if !ok {
				t.Fatalf("Parse(%q) returned false, want valid", c.line)
			}
			if r.Method != c.method {
				t.Errorf("Method = %q, want %q", r.Method, c.method)
			}
			if r.Path != c.path {
				t.Errorf("Path = %q, want %q", r.Path, c.path)
			}
			if r.Status != c.status {
				t.Errorf("Status = %d, want %d", r.Status, c.status)
			}
			if r.Size != c.bytes {
				t.Errorf("Size = %d, want %d", r.Size, c.bytes)
			}
		})
	}
}

func TestParseRejectsInvalidLines(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{"empty", ``},
		{"garbage", `not a log line`},
		{"trailing junk", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1" 200 5 "r" "ua" 0.5 extra`},
		{"trailing junk without time", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1" 200 5 "r" "ua" x`},
		{"status 99", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1" 99 5 "r" "ua"`},
		{"status 600", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1" 600 5 "r" "ua"`},
		{"bad date", `h - - [31/Feb/2027:10:00:00 +0000] "GET /a HTTP/1.1" 200 5 "r" "ua"`},
		{"missing user agent", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1" 200 5 "r"`},
		{"unterminated quote", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1 200 5 "r" "ua"`},
		{"bad size", `h - - [01/Mar/2027:10:00:00 +0000] "GET /a HTTP/1.1" 200 abc "r" "ua"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := Parse([]byte(c.line)); ok {
				t.Errorf("Parse(%q) returned true, want invalid", c.line)
			}
		})
	}
}
