// AC#2: gzip recognised by magic bytes (1f 8b) regardless of file name, on
// files and stdin, and all members of a multi-member gzip stream are read.
package input

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gzipMember(t *testing.T, s string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func multiMember(t *testing.T) []byte {
	t.Helper()
	a := gzipMember(t, "line1\nline2\n")
	b := gzipMember(t, "line3\nline4\n")
	return append(append([]byte{}, a...), b...)
}

// collectFiles runs Each over the given paths and returns the lines seen.
func collectFiles(t *testing.T, paths []string) []string {
	t.Helper()
	var got []string
	err := Each(paths, strings.NewReader(""), func(line []byte, overlong bool) {
		got = append(got, string(line))
	})
	if err != nil {
		t.Fatalf("Each returned error: %v", err)
	}
	return got
}

func TestGzipDetectedByMagicBytesOnFilesRegardlessOfName(t *testing.T) {
	data := multiMember(t)
	if data[0] != 0x1f || data[1] != 0x8b {
		t.Fatalf("test data does not start with 1f 8b")
	}
	want := []string{"line1", "line2", "line3", "line4"}

	for _, name := range []string{"access.log", "access.txt", "noext", "access.gz"} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(p, data, 0o600); err != nil {
				t.Fatal(err)
			}
			got := collectFiles(t, []string{p})
			if len(got) != 4 {
				t.Fatalf("got %d lines %q, want 4 (all members read)", len(got), got)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("line %d: got %q, want %q", i, got[i], want[i])
				}
			}
		})
	}
}

func TestGzipNamedGzButPlainTextIsReadAsPlain(t *testing.T) {
	p := filepath.Join(t.TempDir(), "plain.gz")
	if err := os.WriteFile(p, []byte("a\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := collectFiles(t, []string{p})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("got %q, want [a b]", got)
	}
}

func TestGzipDetectedOnStdinAllMembersRead(t *testing.T) {
	var got []string
	err := Each(nil, bytes.NewReader(multiMember(t)), func(line []byte, overlong bool) {
		got = append(got, string(line))
	})
	if err != nil {
		t.Fatalf("Each returned error: %v", err)
	}
	want := []string{"line1", "line2", "line3", "line4"}
	if len(got) != 4 {
		t.Fatalf("got %d lines %q, want 4", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: got %q, want %q", i, got[i], want[i])
		}
	}
}
