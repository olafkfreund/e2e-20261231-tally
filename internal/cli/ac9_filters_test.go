// AC#9: invalid lines are counted whatever the filters are.
// A request filtered out appears nowhere in the report, while invalid lines
// are still counted in `invalid`.
package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestRunFilteredOutRequestsVanishInvalidStillCounted(t *testing.T) {
	input := strings.Join([]string{
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /keep HTTP/1.1" 200 100 "-" "ua"`,
		`h - - [01/Mar/2027:10:00:01 +0100] "GET /drop HTTP/1.1" 500 900 "-" "ua"`,
		`this line is not valid`,
		`another invalid line`,
	}, "\n") + "\n"

	var stdout, stderr bytes.Buffer
	code := Run([]string{"--format", "json", "--status", "2xx"}, strings.NewReader(input), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
	}

	var rep struct {
		Requests int            `json:"requests"`
		Invalid  int            `json:"invalid"`
		Bytes    int            `json:"bytes"`
		Status   map[string]int `json:"status"`
		TopPaths []struct {
			Path string `json:"path"`
		} `json:"top_paths"`
		Largest []struct {
			Path string `json:"path"`
		} `json:"largest"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, stdout.String())
	}
	if rep.Requests != 1 {
		t.Errorf("requests = %d, want 1", rep.Requests)
	}
	if rep.Invalid != 2 {
		t.Errorf("invalid = %d, want 2", rep.Invalid)
	}
	if rep.Bytes != 100 {
		t.Errorf("bytes = %d, want 100", rep.Bytes)
	}
	if rep.Status["5xx"] != 0 {
		t.Errorf("status 5xx = %d, want 0", rep.Status["5xx"])
	}
	if rep.Status["2xx"] != 1 {
		t.Errorf("status 2xx = %d, want 1", rep.Status["2xx"])
	}
	for _, p := range rep.TopPaths {
		if p.Path == "/drop" {
			t.Errorf("filtered-out path /drop in top_paths")
		}
	}
	for _, p := range rep.Largest {
		if p.Path == "/drop" {
			t.Errorf("filtered-out path /drop in largest")
		}
	}
}

func TestRunInvalidCountedWhenAllRequestsFilteredOut(t *testing.T) {
	input := `h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 100 "-" "ua"` + "\n" +
		"garbage\n"

	var stdout, stderr bytes.Buffer
	code := Run([]string{"--since", "2027-03-02T00:00:00Z"}, strings.NewReader(input), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "requests: 0\n") {
		t.Errorf("want 'requests: 0' in output:\n%s", out)
	}
	if !strings.Contains(out, "invalid: 1\n") {
		t.Errorf("want 'invalid: 1' in output:\n%s", out)
	}
	if strings.Contains(out, "/a") {
		t.Errorf("filtered-out path /a appears in report:\n%s", out)
	}
}
