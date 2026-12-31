package tests

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tally/internal/cli"
)

// specText is the text report given in AC10 for acLine200, acLine200b, acLine500.
const specText = "requests: 3\ninvalid: 0\nbytes: 700\nstatus: 1xx=0 2xx=2 3xx=0 4xx=0 5xx=1\n" +
	"error_rate: 33.33%\ntop paths:\n  2 600 /a\n  1 100 /b\nlargest:\n" +
	"  500 200 GET /a 2027-03-01T09:00:00Z\nslowest:\n  1.500 500 POST /b 2027-03-01T09:00:02Z\n"

func runCLI(t *testing.T, stdin []byte, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = cli.Run(args, bytes.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func tempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func joinLines(ls ...string) []byte { return []byte(strings.Join(ls, "\n") + "\n") }

func gz(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAC10SpecTextExample(t *testing.T) {
	in := joinLines(acLine200, acLine200b, acLine500)
	for _, args := range [][]string{nil, {"--top", "1"}, {"--top", "1", "--format", "text"}, {"--top=1", "-"}} {
		code, out, errs := runCLI(t, in, args...)
		if args == nil {
			// Default top 10 keeps all three largest entries.
			if code != 0 || !strings.HasPrefix(out, specText[:strings.Index(specText, "largest:")]) {
				t.Errorf("default: code=%d out=%q", code, out)
			}
			continue
		}
		if code != 0 || errs != "" {
			t.Errorf("%q: code=%d stderr=%q", args, code, errs)
		}
		want := strings.Replace(specText, "  1 100 /b\n", "", 1)
		if out != want {
			t.Errorf("%q: got\n%s\nwant\n%s", args, out, want)
		}
	}
}

func TestAC1FilesInOrderWithStdinAndCRLF(t *testing.T) {
	a := tempFile(t, "a.log", []byte(acLine200+"\r\n\r\n"))
	b := tempFile(t, "b.log", []byte(acLine500)) // no final newline
	code, out, _ := runCLI(t, []byte(acLine200b+"\n"), "--format", "json", b, "-", a)
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	var j struct {
		Requests uint64
		Invalid  uint64
		Largest  []struct{ Path string }
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatal(err)
	}
	if j.Requests != 3 || j.Invalid != 0 {
		t.Fatalf("got %+v", j)
	}
	// Equal sizes (100) keep input order: b.log first, then stdin.
	if len(j.Largest) != 3 || j.Largest[1].Path != "/b" || j.Largest[2].Path != "/a" {
		t.Fatalf("largest order %+v", j.Largest)
	}
}

func TestAC2GzipByContent(t *testing.T) {
	multi := append(gz(t, joinLines(acLine200)), gz(t, joinLines(acLine500))...)
	plainNamedGz := tempFile(t, "plain.gz", joinLines(acLine200b))
	zipNamedLog := tempFile(t, "zipped.log", multi)

	code, out, errs := runCLI(t, multi, "--format", "json", zipNamedLog, plainNamedGz, "-")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errs)
	}
	var j struct{ Requests, Invalid uint64 }
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatal(err)
	}
	if j.Requests != 5 || j.Invalid != 0 {
		t.Fatalf("got %+v", j)
	}
}

func TestAC5JSONShape(t *testing.T) {
	code, out, _ := runCLI(t, nil, "--format", "json")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"bytes", "error_rate", "invalid", "largest", "requests", "slowest", "status", "top_paths"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	for _, k := range []string{"top_paths", "largest", "slowest"} {
		if string(m[k]) != "[]" {
			t.Errorf("%s = %s, want []", k, m[k])
		}
	}
	var status map[string]uint64
	if err := json.Unmarshal(m["status"], &status); err != nil || len(status) != 5 {
		t.Fatalf("status = %s", m["status"])
	}
	for _, c := range []string{"1xx", "2xx", "3xx", "4xx", "5xx"} {
		if _, ok := status[c]; !ok {
			t.Errorf("status lacks %s", c)
		}
	}
	if string(m["error_rate"]) != "0" && string(m["error_rate"]) != "0.0" && string(m["error_rate"]) != "0.00" {
		t.Errorf("error_rate = %s, want 0", m["error_rate"])
	}
}

func TestAC7JSONRequestEntries(t *testing.T) {
	code, out, _ := runCLI(t, joinLines(acLine200, acLine200b, acLine500), "--format=json")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	var j struct {
		ErrorRate float64 `json:"error_rate"`
		Largest   []map[string]any
		Slowest   []map[string]any
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatal(err)
	}
	if j.ErrorRate != 33.33 {
		t.Errorf("error_rate = %v", j.ErrorRate)
	}
	wantFirst := map[string]any{"time": "2027-03-01T09:00:00Z", "method": "GET", "path": "/a",
		"status": 200.0, "bytes": 500.0, "seconds": 0.25}
	if !reflect.DeepEqual(j.Largest[0], wantFirst) {
		t.Errorf("largest[0] = %v", j.Largest[0])
	}
	if v, ok := j.Largest[1]["seconds"]; !ok || v != nil {
		t.Errorf("seconds without request time = %v, want null", v)
	}
	if len(j.Slowest) != 2 || j.Slowest[0]["path"] != "/b" {
		t.Errorf("slowest = %v", j.Slowest)
	}
}

func TestAC10TextEscapesControlBytes(t *testing.T) {
	line := "h - - [01/Mar/2027:10:00:00 +0100] \"GET /a\x1b[31m\x7f HTTP/1.1\" 200 1 \"r\" \"u\""
	code, out, _ := runCLI(t, joinLines(line))
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if strings.ContainsAny(out, "\x1b\x7f") || !strings.Contains(out, `/a\x1b[31m\x7f`) {
		t.Fatalf("control bytes not escaped: %q", out)
	}
}

func TestAC9FiltersAndInvalid(t *testing.T) {
	in := joinLines(acLine200, "junk", acLine200b, acLine500)
	code, out, _ := runCLI(t, in, "--since", "2027-03-01T10:00:01+01:00", "--until", "2027-03-01T09:00:02Z", "--status", "2xx")
	if code != 0 || !strings.HasPrefix(out, "requests: 1\ninvalid: 1\nbytes: 100\n") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if strings.Contains(out, "POST") || strings.Contains(out, " 500 ") {
		t.Fatalf("filtered request appears in report: %q", out)
	}
}

func TestAC12ExitCodes(t *testing.T) {
	in := joinLines(acLine200, acLine200b, acLine500)
	good := tempFile(t, "good.log", in)
	missing := filepath.Join(t.TempDir(), "missing.log")
	damaged := tempFile(t, "bad.gz", append([]byte{0x1f, 0x8b}, "not really gzip"...))

	tests := []struct {
		args  []string
		code  int
		empty bool // stdout must be empty, stderr must not
	}{
		{[]string{"--max-error-rate", "33.33", good}, 1, false},
		{[]string{"--max-error-rate", "33.34", good}, 0, false},
		{[]string{"--unknown", good}, 2, true},
		{[]string{"--top", "1001", good}, 2, true},
		{[]string{"--max-error-rate", "101", good}, 2, true},
		{[]string{good, missing}, 3, true},
		{[]string{good, damaged}, 3, true},
	}
	for _, tt := range tests {
		code, out, errs := runCLI(t, nil, tt.args...)
		if code != tt.code {
			t.Errorf("%q: code=%d, want %d", tt.args, code, tt.code)
		}
		if tt.empty && (out != "" || errs == "") {
			t.Errorf("%q: stdout=%q stderr=%q", tt.args, out, errs)
		}
		if !tt.empty && !strings.HasPrefix(out, "requests: 3\n") {
			t.Errorf("%q: report not printed: %q", tt.args, out)
		}
	}
}

func TestAC4LineLengthLimit(t *testing.T) {
	prefix := `h - - [01/Mar/2027:10:00:00 +0100] "GET /`
	suffix := ` HTTP/1.1" 200 1 "r" "u"`
	fit := prefix + strings.Repeat("p", 1048576-len(prefix)-len(suffix)) + suffix
	over := prefix + strings.Repeat("p", 1048577-len(prefix)-len(suffix)) + suffix
	code, out, _ := runCLI(t, joinLines(over, fit, acLine200))
	if code != 0 || !strings.HasPrefix(out, "requests: 2\ninvalid: 1\n") {
		t.Fatalf("code=%d out=%.80q", code, out)
	}
}

func TestAC3InvalidLinesCountedAndReadingGoesOn(t *testing.T) {
	code, out, _ := runCLI(t, joinLines("junk", acLine200+" trailing", acLine200b, "", acLine500))
	if code != 0 || !strings.HasPrefix(out, "requests: 2\ninvalid: 2\nbytes: 200\n") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestAC6TopPathsOrder(t *testing.T) {
	mk := func(path string) string {
		return `h - - [01/Mar/2027:10:00:00 +0100] "GET ` + path + ` HTTP/1.1" 200 1 "r" "u"`
	}
	in := joinLines(mk("/b"), mk("/a"), mk("/c"), mk("/c"), mk("/B"),
		`h - - [01/Mar/2027:10:00:00 +0100] "-" 200 1 "r" "u"`)
	code, out, _ := runCLI(t, in, "--format", "json")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	var j struct {
		Requests uint64
		TopPaths []struct{ Path string } `json:"top_paths"`
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range j.TopPaths {
		got = append(got, p.Path)
	}
	want := []string{"/c", "/B", "/a", "/b"}
	if j.Requests != 6 || !reflect.DeepEqual(got, want) {
		t.Fatalf("requests=%d top paths %v, want %v", j.Requests, got, want)
	}
}

func TestAC11MaxErrorRate(t *testing.T) {
	in := joinLines(acLine200, acLine200b, acLine500) // exactly 33.333...% 5xx
	tests := []struct {
		rate string
		want int
	}{{"33.33", 1}, {"33.34", 0}, {"0", 1}, {"100", 0}}
	for _, tt := range tests {
		code, out, _ := runCLI(t, in, "--max-error-rate", tt.rate)
		if code != tt.want || !strings.HasPrefix(out, "requests: 3\n") {
			t.Errorf("%s: code=%d, want %d; out=%q", tt.rate, code, tt.want, out)
		}
	}
	if code, _, _ := runCLI(t, nil, "--max-error-rate", "0"); code != 0 {
		t.Errorf("no requests: code=%d, want 0", code)
	}
}
