// AC#1: Input is read from the named files in the order given; '-' means
// stdin; with no file name stdin is read. Lines end in LF or CRLF, the last
// line counts without one, and empty lines are ignored.
package input

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func tfgen_collect(t *testing.T, paths []string, stdin string) []string {
	t.Helper()
	var got []string
	err := Each(paths, strings.NewReader(stdin), func(line []byte, overlong bool) {
		got = append(got, string(line))
	})
	if err != nil {
		t.Fatalf("Each returned error: %v", err)
	}
	return got
}

func TestEachReadsFilesInGivenOrder(t *testing.T) {
	dir := t.TempDir()
	a := writeTemp(t, dir, "a.log", "a1\na2\n")
	b := writeTemp(t, dir, "b.log", "b1\nb2\n")

	got := tfgen_collect(t, []string{b, a}, "")
	want := []string{"b1", "b2", "a1", "a2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEachDashMeansStdinInPosition(t *testing.T) {
	dir := t.TempDir()
	a := writeTemp(t, dir, "a.log", "a1\n")
	b := writeTemp(t, dir, "b.log", "b1\n")

	got := tfgen_collect(t, []string{a, "-", b}, "s1\ns2\n")
	want := []string{"a1", "s1", "s2", "b1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEachNoArgsReadsStdin(t *testing.T) {
	got := tfgen_collect(t, nil, "x\ny\n")
	want := []string{"x", "y"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEachLineEndings(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"LF", "a\nb\n", []string{"a", "b"}},
		{"CRLF", "a\r\nb\r\n", []string{"a", "b"}},
		{"mixed", "a\r\nb\nc\r\n", []string{"a", "b", "c"}},
		{"no final newline", "a\nb", []string{"a", "b"}},
		{"no final newline CRLF before", "a\r\nb", []string{"a", "b"}},
		{"empty lines LF", "a\n\n\nb\n", []string{"a", "b"}},
		{"empty lines CRLF", "a\r\n\r\nb\r\n", []string{"a", "b"}},
		{"only empty lines", "\n\r\n\n", nil},
		{"empty input", "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := tfgen_collect(t, nil, c.in)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEachFileWithoutFinalNewlineThenNextFile(t *testing.T) {
	dir := t.TempDir()
	a := writeTemp(t, dir, "a.log", "a1\na2")
	b := writeTemp(t, dir, "b.log", "b1\n")

	got := tfgen_collect(t, []string{a, b}, "")
	want := []string{"a1", "a2", "b1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEachMissingFileReturnsError(t *testing.T) {
	dir := t.TempDir()
	err := Each([]string{filepath.Join(dir, "missing.log")}, strings.NewReader(""), func(line []byte, overlong bool) {})
	if err == nil {
		t.Errorf("expected error for unreadable file, got nil")
	}
}
