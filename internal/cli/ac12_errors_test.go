// AC#12: exits 2 or 3 with stderr message and nothing on stdout.
// An unknown flag or a flag value that is not allowed exits with 2. A file
// that cannot be read, or damaged or cut-off gzip input, exits with 3. In
// both cases there is a message on standard error and nothing on standard
// output, even when other files were fine.
package cli

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ac12GoodLine = `h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 500 "-" "ua" 0.250` + "\n"

func ac12WriteFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func ac12Gzip(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func ac12Run(args []string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestAC12UsageErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	good := ac12WriteFile(t, dir, "good.log", []byte(ac12GoodLine))

	cases := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"--bogus", good}},
		{"unknown flag with value", []string{"--bogus=1", good}},
		{"format invalid", []string{"--format", "xml", good}},
		{"top zero", []string{"--top", "0", good}},
		{"top 1001", []string{"--top", "1001", good}},
		{"top not a number", []string{"--top", "abc", good}},
		{"since not rfc3339", []string{"--since", "yesterday", good}},
		{"until not rfc3339", []string{"--until", "2027-03-01", good}},
		{"status code 99", []string{"--status", "99", good}},
		{"status code 600", []string{"--status", "600", good}},
		{"status class 6xx", []string{"--status", "6xx", good}},
		{"status with space", []string{"--status", "200, 404", good}},
		{"max error rate negative", []string{"--max-error-rate", "-1", good}},
		{"max error rate 101", []string{"--max-error-rate", "101", good}},
		{"max error rate not a number", []string{"--max-error-rate", "x", good}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := ac12Run(c.args)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if out != "" {
				t.Errorf("stdout = %q, want empty", out)
			}
			if strings.TrimSpace(errOut) == "" {
				t.Errorf("stderr is empty, want a message")
			}
		})
	}
}

func TestAC12InputErrorsExit3(t *testing.T) {
	dir := t.TempDir()
	good := ac12WriteFile(t, dir, "good.log", []byte(ac12GoodLine))
	missing := filepath.Join(dir, "does-not-exist.log")

	full := ac12Gzip(t, strings.Repeat(ac12GoodLine, 50))
	truncated := ac12WriteFile(t, dir, "truncated.gz", full[:len(full)/2])

	corrupt := append([]byte{0x1f, 0x8b}, []byte("this is not a valid gzip stream at all")...)
	corruptPath := ac12WriteFile(t, dir, "corrupt.log", corrupt)

	flipped := ac12Gzip(t, strings.Repeat(ac12GoodLine, 50))
	flipped[len(flipped)-6] ^= 0xff // damage the CRC32 trailer
	flippedPath := ac12WriteFile(t, dir, "flipped.gz", flipped)

	cases := []struct {
		name string
		args []string
	}{
		{"missing file", []string{missing}},
		{"directory as file", []string{dir}},
		{"good then missing", []string{good, missing}},
		{"missing then good", []string{missing, good}},
		{"truncated gzip", []string{truncated}},
		{"good then truncated gzip", []string{good, truncated}},
		{"corrupt gzip", []string{corruptPath}},
		{"good then corrupt gzip", []string{good, corruptPath}},
		{"damaged gzip trailer", []string{flippedPath}},
		{"json format with missing file", []string{"--format", "json", good, missing}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := ac12Run(c.args)
			if code != 3 {
				t.Errorf("exit code = %d, want 3", code)
			}
			if out != "" {
				t.Errorf("stdout = %q, want empty even after good files", out)
			}
			if strings.TrimSpace(errOut) == "" {
				t.Errorf("stderr is empty, want a message")
			}
		})
	}
}

func TestAC12TruncatedGzipOnStdinExit3(t *testing.T) {
	full := ac12Gzip(t, strings.Repeat(ac12GoodLine, 50))
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-"}, bytes.NewReader(full[:len(full)/2]), &stdout, &stderr)
	if code != 3 {
		t.Errorf("exit code = %d, want 3", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if strings.TrimSpace(stderr.String()) == "" {
		t.Errorf("stderr is empty, want a message")
	}
}
