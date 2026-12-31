// AC#4: a line longer than 1048576 bytes is invalid, and reading continues.
// A line of exactly 1048576 bytes is read normally; a line of 1048577 bytes
// is reported invalid, and the lines after it are still processed.
package cli

import (
	"bytes"
	"strings"
	"testing"
)

// logLineOfLen builds a valid Combined Log Format line of exactly n bytes by
// padding the request path.
func logLineOfLen(t *testing.T, n int) string {
	t.Helper()
	const head = `1.2.3.4 - frank [01/Mar/2027:10:00:00 +0100] "GET /`
	const tail = ` HTTP/1.1" 200 5 "-" "-"`
	pad := n - len(head) - len(tail)
	if pad < 0 {
		t.Fatalf("n too small: %d", n)
	}
	return head + strings.Repeat("a", pad) + tail
}

func TestRunLineLengthLimit(t *testing.T) {
	okLine := logLineOfLen(t, 1048576)
	longLine := logLineOfLen(t, 1048577)
	if len(okLine) != 1048576 {
		t.Fatalf("okLine length = %d, want 1048576", len(okLine))
	}
	if len(longLine) != 1048577 {
		t.Fatalf("longLine length = %d, want 1048577", len(longLine))
	}

	t.Run("exactly 1048576 bytes is read", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{}, strings.NewReader(okLine+"\n"), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0; stderr=%q", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "requests: 1\n") && !strings.Contains(out, "requests 1\n") {
			t.Errorf("want 1 request counted, got %q", out)
		}
		if !strings.Contains(out, "invalid: 0\n") {
			t.Errorf("want invalid: 0, got %q", out)
		}
	})

	t.Run("1048577 bytes is invalid and reading continues", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		in := strings.NewReader(longLine + "\n" + okLine + "\n")
		code := Run([]string{}, in, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0; stderr=%q", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "invalid: 1\n") {
			t.Errorf("want invalid: 1, got %q", out)
		}
		if !strings.Contains(out, "requests: 1\n") && !strings.Contains(out, "requests 1\n") {
			t.Errorf("line after the overlong one not read; got %q", out)
		}
	})
}
