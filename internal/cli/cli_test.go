package cli

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	line200 = `h - - [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "r" "u" 0.250`
	line404 = `h - - [01/Mar/2027:10:00:01 +0100] "GET /b HTTP/1.1" 404 100 "r" "u"`
	line500 = `h - - [01/Mar/2027:10:00:02 +0100] "POST /b HTTP/1.1" 500 88 "r" "u" 1.500`
)

func run(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = Run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func lines(ls ...string) string { return strings.Join(ls, "\n") + "\n" }

type jsonOut struct {
	Requests  uint64           `json:"requests"`
	Invalid   uint64           `json:"invalid"`
	Bytes     uint64           `json:"bytes"`
	ErrorRate json.Number      `json:"error_rate"`
	TopPaths  []jsonPathOut    `json:"top_paths"`
	Largest   []map[string]any `json:"largest"`
	Slowest   []map[string]any `json:"slowest"`
}

type jsonPathOut struct {
	Path     string `json:"path"`
	Requests uint64 `json:"requests"`
	Bytes    uint64 `json:"bytes"`
}

func decode(t *testing.T, s string) jsonOut {
	t.Helper()
	var j jsonOut
	if err := json.Unmarshal([]byte(s), &j); err != nil {
		t.Fatalf("bad JSON %q: %v", s, err)
	}
	return j
}

func TestTextReportFromStdin(t *testing.T) {
	code, out, errs := run(t, lines(line200, line404, line500, "garbage"))
	if code != 0 || errs != "" {
		t.Fatalf("code=%d stderr=%q", code, errs)
	}
	want := "requests: 3\ninvalid: 1\nbytes: 700\nstatus: 1xx=0 2xx=1 3xx=0 4xx=1 5xx=1\n" +
		"error_rate: 33.33%\ntop paths:\n  2 188 /b\n  1 512 /a\nlargest:\n" +
		"  512 200 GET /a 2027-03-01T09:00:00Z\n  100 404 GET /b 2027-03-01T09:00:01Z\n" +
		"  88 500 POST /b 2027-03-01T09:00:02Z\nslowest:\n" +
		"  1.500 500 POST /b 2027-03-01T09:00:02Z\n  0.250 200 GET /a 2027-03-01T09:00:00Z\n"
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
}

func TestJSONReport(t *testing.T) {
	for _, args := range [][]string{{"--format", "json"}, {"--format=json"}} {
		code, out, _ := run(t, lines(line200), args...)
		if code != 0 {
			t.Fatalf("%v: code=%d", args, code)
		}
		j := decode(t, out)
		if j.Requests != 1 || len(j.TopPaths) != 1 || j.TopPaths[0].Path != "/a" || j.TopPaths[0].Bytes != 512 {
			t.Fatalf("%v: got %+v", args, j)
		}
		if j.Largest[0]["time"] != "2027-03-01T09:00:00Z" {
			t.Fatalf("time = %v", j.Largest[0]["time"])
		}
	}
}

func TestFormatText(t *testing.T) {
	code, out, _ := run(t, "", "--format", "text")
	if code != 0 || !strings.HasPrefix(out, "requests: 0\n") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestTop(t *testing.T) {
	in := lines(line200, line404, line500)
	for _, args := range [][]string{{"--top", "1"}, {"--top=1"}} {
		code, out, _ := run(t, in, append(args, "--format", "json")...)
		j := decode(t, out)
		if code != 0 || len(j.TopPaths) != 1 || len(j.Largest) != 1 || len(j.Slowest) != 1 {
			t.Fatalf("%v: code=%d %+v", args, code, j)
		}
	}
	code, out, _ := run(t, in, "--top", "1000", "--format", "json")
	if j := decode(t, out); code != 0 || len(j.Largest) != 3 {
		t.Fatalf("--top 1000: code=%d %+v", code, j)
	}
}

func TestFilters(t *testing.T) {
	in := lines(line200, line404, line500)
	tests := []struct {
		args []string
		want uint64
	}{
		{[]string{"--since", "2027-03-01T09:00:01Z"}, 2},
		{[]string{"--since=2027-03-01T10:00:01+01:00"}, 2},
		{[]string{"--until", "2027-03-01T09:00:01Z"}, 1},
		{[]string{"--status", "4xx,500"}, 2},
		{[]string{"--status=200"}, 1},
		{[]string{"--since", "2027-03-01T09:00:01Z", "--status", "5xx"}, 1},
	}
	for _, tt := range tests {
		code, out, _ := run(t, in, append(tt.args, "--format", "json")...)
		if j := decode(t, out); code != 0 || j.Requests != tt.want {
			t.Errorf("%v: code=%d requests=%d, want %d", tt.args, code, j.Requests, tt.want)
		}
	}
}

func TestMaxErrorRate(t *testing.T) {
	in := lines(line200, line404, line500) // 33.333...% 5xx
	tests := []struct {
		args []string
		want int
	}{
		{[]string{"--max-error-rate", "33.33"}, 1},
		{[]string{"--max-error-rate=33.34"}, 0},
		{[]string{"--max-error-rate", "0"}, 1},
		{[]string{"--max-error-rate", "100"}, 0},
		{[]string{"--max-error-rate", "50.0"}, 0},
	}
	for _, tt := range tests {
		code, out, _ := run(t, in, tt.args...)
		if code != tt.want {
			t.Errorf("%v: code=%d, want %d", tt.args, code, tt.want)
		}
		if !strings.HasPrefix(out, "requests: 3\n") {
			t.Errorf("%v: report not printed: %q", tt.args, out)
		}
	}
	if code, _, _ := run(t, "", "--max-error-rate", "0"); code != 0 {
		t.Errorf("no requests: code=%d, want 0", code)
	}
}

func TestUsageErrors(t *testing.T) {
	tests := [][]string{
		{"--bogus"},
		{"-h"},
		{"--help"},
		{"--top", "0"},
		{"--top", "1001"},
		{"--top", "abc"},
		{"--top", "0x10"},
		{"--top=+5"},
		{"--top", "-1"},
		{"--top", ""},
		{"--top"},
		{"--format", "xml"},
		{"--format="},
		{"--max-error-rate", "-1"},
		{"--max-error-rate", "101"},
		{"--max-error-rate", "100.01"},
		{"--max-error-rate", "NaN"},
		{"--max-error-rate", "Inf"},
		{"--max-error-rate", "abc"},
		{"--max-error-rate", "1e1"},
		{"--max-error-rate", "1/2"},
		{"--max-error-rate", "1."},
		{"--since", "2027-03-01"},
		{"--until", "yesterday"},
		{"--status", "6xx"},
		{"--status", "200,,404"},
	}
	for _, args := range tests {
		code, out, errs := run(t, lines(line200), args...)
		if code != 2 {
			t.Errorf("%q: code=%d, want 2", args, code)
		}
		if out != "" {
			t.Errorf("%q: stdout=%q, want empty", args, out)
		}
		if errs == "" {
			t.Errorf("%q: no message on stderr", args)
		}
	}
}

func TestFiles(t *testing.T) {
	a := writeFile(t, "a.log", []byte(lines(line200)))
	b := writeFile(t, "b.log", []byte(lines(line404)))
	code, out, _ := run(t, lines(line500), "--format", "json", a, "-", b)
	j := decode(t, out)
	if code != 0 || j.Requests != 3 {
		t.Fatalf("code=%d %+v", code, j)
	}
	if j.Largest[0]["path"] != "/a" || j.Largest[1]["path"] != "/b" {
		t.Fatalf("order: %+v", j.Largest)
	}
}

func TestGzipFile(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(lines(line200, line404)))
	zw.Close()
	p := writeFile(t, "plain.log", buf.Bytes())
	code, out, _ := run(t, "", p)
	if code != 0 || !strings.HasPrefix(out, "requests: 2\n") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestArgsAfterFileAreFiles(t *testing.T) {
	a := writeFile(t, "a.log", []byte(lines(line200)))
	// "--top" after a file name is a file name, which does not exist.
	code, out, errs := run(t, "", a, "--top", "5")
	if code != 3 || out != "" || !strings.HasPrefix(errs, "tally: ") {
		t.Fatalf("code=%d out=%q stderr=%q", code, out, errs)
	}
	if !strings.Contains(errs, "--top") {
		t.Fatalf("stderr does not name the file: %q", errs)
	}
}

func TestInputErrors(t *testing.T) {
	good := writeFile(t, "good.log", []byte(lines(line200)))
	missing := filepath.Join(t.TempDir(), "missing.log")

	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(lines(line200, line404)))
	zw.Close()
	truncated := writeFile(t, "cut.gz", buf.Bytes()[:buf.Len()-6])

	tests := [][]string{
		{good, missing},
		{good, truncated},
		{"--format", "json", good, missing},
		{"--max-error-rate", "0", good, truncated},
	}
	for _, args := range tests {
		code, out, errs := run(t, "", args...)
		if code != 3 {
			t.Errorf("%q: code=%d, want 3", args, code)
		}
		if out != "" {
			t.Errorf("%q: stdout=%q, want empty", args, out)
		}
		if !strings.HasPrefix(errs, "tally: ") {
			t.Errorf("%q: stderr=%q", args, errs)
		}
	}
}

func TestOverlongLineIsInvalid(t *testing.T) {
	in := strings.Repeat("x", 1048577) + "\n" + line200 + "\n"
	code, out, _ := run(t, in)
	if code != 0 || !strings.HasPrefix(out, "requests: 1\ninvalid: 1\n") {
		t.Fatalf("code=%d out=%.60q", code, out)
	}
}

func TestInvalidCountedDespiteFilters(t *testing.T) {
	code, out, _ := run(t, lines("junk", line200), "--status", "5xx")
	if code != 0 || !strings.HasPrefix(out, "requests: 0\ninvalid: 1\n") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}
