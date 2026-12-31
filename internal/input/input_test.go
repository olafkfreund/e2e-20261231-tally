package input

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// overlongMark stands for an overlong line in collected results.
const overlongMark = "<overlong>"

// collect runs Each and returns the lines it reported.
func collect(t *testing.T, names []string, stdin string) ([]string, error) {
	t.Helper()
	var got []string
	err := Each(names, strings.NewReader(stdin), func(line []byte, overlong bool) {
		if overlong {
			if line != nil {
				t.Errorf("overlong line has content of %d bytes", len(line))
			}
			got = append(got, overlongMark)
			return
		}
		got = append(got, string(line))
	})
	return got, err
}

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLineSplitting(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"LF", "a\nb\n", []string{"a", "b"}},
		{"CRLF", "a\r\nb\r\n", []string{"a", "b"}},
		{"no final newline", "a\nb", []string{"a", "b"}},
		{"no final newline CR", "a\nb\r", []string{"a", "b"}},
		{"empty lines skipped", "\na\n\n\r\nb\n\n", []string{"a", "b"}},
		{"only one CR stripped", "a\r\r\n", []string{"a\r"}},
		{"inner CR kept", "a\rb\n", []string{"a\rb"}},
		{"empty input", "", nil},
		{"single byte", "x", []string{"x"}},
		{"single 1f byte", "\x1f", []string{"\x1f"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := collect(t, nil, tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMultipleFilesInOrder(t *testing.T) {
	a := writeFile(t, "a.log", []byte("a1\na2"))
	b := writeFile(t, "b.log", []byte("b1\n"))
	got, err := collect(t, []string{a, "-", b}, "s1\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a1", "a2", "s1", "b1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDashReadsStdin(t *testing.T) {
	got, err := collect(t, []string{"-"}, "x\ny\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"x", "y"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGzipFileNamedLog(t *testing.T) {
	path := writeFile(t, "access.log", gz(t, "g1\r\ng2"))
	got, err := collect(t, []string{path}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"g1", "g2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPlainFileNamedGz(t *testing.T) {
	path := writeFile(t, "access.log.gz", []byte("plain\n"))
	got, err := collect(t, []string{path}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"plain"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGzipOnStdin(t *testing.T) {
	got, err := collect(t, nil, string(gz(t, "s1\ns2\n")))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"s1", "s2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMultiMemberGzip(t *testing.T) {
	// The first member ends in the middle of a line; members form one stream.
	data := append(gz(t, "m1\nm"), gz(t, "2\nm3\n")...)
	path := writeFile(t, "multi.gz", data)
	got, err := collect(t, []string{path}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"m1", "m2", "m3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGzipErrors(t *testing.T) {
	full := gz(t, strings.Repeat("some log line\n", 100))

	badCRC := bytes.Clone(full)
	badCRC[len(badCRC)-8] ^= 0xff // CRC-32 is the 8th..5th byte from the end

	tests := []struct {
		name string
		data []byte
	}{
		{"truncated", full[:len(full)/2]},
		{"truncated trailer", full[:len(full)-4]},
		{"magic only", []byte{0x1f, 0x8b}},
		{"corrupted CRC", badCRC},
		{"bad header", []byte{0x1f, 0x8b, 0x00, 0x00, 'x', 'y', 'z', '\n'}},
	}
	for _, tt := range tests {
		t.Run(tt.name+" file", func(t *testing.T) {
			path := writeFile(t, "bad.log", tt.data)
			_, err := collect(t, []string{path}, "")
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name the file", err)
			}
		})
		t.Run(tt.name+" stdin", func(t *testing.T) {
			if _, err := collect(t, nil, string(tt.data)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}

	t.Run("CRC error is gzip.ErrChecksum", func(t *testing.T) {
		_, err := collect(t, nil, string(badCRC))
		if !errors.Is(err, gzip.ErrChecksum) {
			t.Errorf("got %v, want gzip.ErrChecksum", err)
		}
	})
}

func TestErrorStopsLaterFiles(t *testing.T) {
	good := writeFile(t, "good.log", []byte("ok\n"))
	missing := filepath.Join(t.TempDir(), "missing.log")
	later := writeFile(t, "later.log", []byte("later\n"))
	got, err := collect(t, []string{good, missing, later}, "")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got %v, want os.ErrNotExist", err)
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %q does not name the file", err)
	}
	if want := []string{"ok"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDirectoryIsError(t *testing.T) {
	dir := t.TempDir()
	_, err := collect(t, []string{dir}, "")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("error %q does not name the directory", err)
	}
}

func TestLineLengthLimit(t *testing.T) {
	exact := strings.Repeat("a", MaxLineLen)
	over := strings.Repeat("b", MaxLineLen+1)
	huge := strings.Repeat("c", 3*MaxLineLen)

	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"exact LF", exact + "\nnext\n", []string{exact, "next"}},
		{"exact CRLF", exact + "\r\nnext\r\n", []string{exact, "next"}},
		{"exact no newline", exact, []string{exact}},
		{"exact plus CR at EOF", exact + "\r", []string{exact}},
		{"over LF", over + "\nnext\n", []string{overlongMark, "next"}},
		{"over CRLF", over + "\r\nnext\r\n", []string{overlongMark, "next"}},
		{"over no newline", "first\n" + over, []string{"first", overlongMark}},
		{"huge", huge + "\nnext", []string{overlongMark, "next"}},
		{"two in a row", over + "\n" + over + "\r\nx\n", []string{overlongMark, overlongMark, "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := collect(t, nil, tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !equalLines(got, tt.want) {
				t.Errorf("got %s, want %s", summary(got), summary(tt.want))
			}
		})
	}

	t.Run("gzip over CRLF", func(t *testing.T) {
		got, err := collect(t, nil, string(gz(t, over+"\r\nnext\r\n")))
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{overlongMark, "next"}; !equalLines(got, want) {
			t.Errorf("got %s, want %s", summary(got), summary(want))
		}
	})
}

func equalLines(a, b []string) bool {
	return reflect.DeepEqual(a, b)
}

// summary describes long lines by length so failures don't print megabytes.
func summary(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if len(l) > 20 {
			out[i] = l[:5] + "...(" + strconv.Itoa(len(l)) + " bytes)"
		} else {
			out[i] = l
		}
	}
	return "[" + strings.Join(out, " ") + "]"
}
