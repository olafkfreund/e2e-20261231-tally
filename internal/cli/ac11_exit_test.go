// AC#11: Exit code 0 means a report was printed; --max-error-rate P (a number
// from 0 to 100) prints the report as usual and exits 1 when the exact
// percentage of 5xx requests, before rounding, is greater than P; with no
// requests it is 0. An out-of-range P exits with 2.
package cli

import (
	"bytes"
	"strings"
	"testing"
)

const ac11Log = `h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 500 "-" "ua" 0.250
h - - [01/Mar/2027:10:00:01 +0100] "GET /a HTTP/1.1" 200 100 "-" "ua" 0.500
h - - [01/Mar/2027:10:00:02 +0100] "POST /b HTTP/1.1" 500 100 "-" "ua" 1.500
`

func ac11Run(t *testing.T, input string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(input), &out, &errb)
	return code, out.String(), errb.String()
}

func TestAC11MaxErrorRateExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		args       []string
		wantCode   int
		wantReport bool
	}{
		{"no flag exits 0", ac11Log, nil, 0, true},
		{"exact 33.333 greater than 33.33 exits 1", ac11Log, []string{"--max-error-rate", "33.33"}, 1, true},
		{"exact 33.333 not greater than 33.34 exits 0", ac11Log, []string{"--max-error-rate", "33.34"}, 0, true},
		{"equals form exits 1", ac11Log, []string{"--max-error-rate=10"}, 1, true},
		{"threshold 100 exits 0", ac11Log, []string{"--max-error-rate", "100"}, 0, true},
		{"threshold 0 with errors exits 1", ac11Log, []string{"--max-error-rate", "0"}, 1, true},
		{"no requests exits 0", "", []string{"--max-error-rate", "0"}, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, _ := ac11Run(t, tc.input, tc.args...)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			if tc.wantReport && !strings.Contains(out, "requests:") {
				t.Errorf("report not printed, stdout = %q", out)
			}
		})
	}
}

func TestAC11MaxErrorRateOutOfRangeExits2(t *testing.T) {
	for _, p := range []string{"-1", "100.01", "101", "abc"} {
		t.Run(p, func(t *testing.T) {
			code, out, errOut := ac11Run(t, ac11Log, "--max-error-rate="+p)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if out != "" {
				t.Errorf("stdout = %q, want empty", out)
			}
			if errOut == "" {
				t.Errorf("expected message on stderr")
			}
		})
	}
}
