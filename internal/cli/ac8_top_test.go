package cli

// AC#8: --top N (1 to 1000, default 10) limits each of the three lists
// (top paths, largest, slowest); 0, 1001 and non-numeric values exit 2.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// ac8Input returns 15 valid log lines with distinct paths, sizes and seconds.
func ac8Input() string {
	var sb strings.Builder
	for i := 1; i <= 15; i++ {
		fmt.Fprintf(&sb, "h - - [01/Mar/2027:10:00:00 +0000] \"GET /p%02d HTTP/1.1\" 200 %d \"-\" \"ua\" %d.5\n", i, i*100, i)
	}
	return sb.String()
}

type ac8Report struct {
	TopPaths []json.RawMessage `json:"top_paths"`
	Largest  []json.RawMessage `json:"largest"`
	Slowest  []json.RawMessage `json:"slowest"`
}

func ac8Run(t *testing.T, args ...string) (int, ac8Report) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(ac8Input()), &out, &errb)
	var r ac8Report
	if code == 0 {
		if err := json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatalf("bad json %q: %v", out.String(), err)
		}
	} else if out.Len() != 0 {
		t.Errorf("stdout not empty on exit %d: %q", code, out.String())
	}
	return code, r
}

func TestTopLimitsAllThreeLists(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"default is 10", []string{"--format", "json"}, 10},
		{"top 3", []string{"--format", "json", "--top", "3"}, 3},
		{"top 1", []string{"--format", "json", "--top", "1"}, 1},
		{"top 1000 keeps all 15", []string{"--format", "json", "--top", "1000"}, 15},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, r := ac8Run(t, c.args...)
			if code != 0 {
				t.Fatalf("exit %d, want 0", code)
			}
			if len(r.TopPaths) != c.want || len(r.Largest) != c.want || len(r.Slowest) != c.want {
				t.Errorf("list lengths paths=%d largest=%d slowest=%d, want %d each",
					len(r.TopPaths), len(r.Largest), len(r.Slowest), c.want)
			}
		})
	}
}

func TestTopRejectsOutOfRangeAndNonNumeric(t *testing.T) {
	for _, v := range []string{"0", "1001", "abc"} {
		t.Run(v, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := Run([]string{"--top", v}, strings.NewReader(ac8Input()), &out, &errb)
			if code != 2 {
				t.Errorf("--top %s: exit %d, want 2", v, code)
			}
			if out.Len() != 0 {
				t.Errorf("--top %s: stdout not empty: %q", v, out.String())
			}
		})
	}
}
