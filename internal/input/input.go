// Package input reads access log lines from files and standard input.
//
// Sources are read in order. Input that starts with the gzip magic bytes
// (1f 8b) is decompressed, whatever its name, including every member of a
// multi-member gzip stream. Lines are split on LF; one trailing CR is
// removed and empty lines are skipped. Lines longer than MaxLineLen bytes
// are reported as overlong without keeping their content in memory.
package input

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
)

// MaxLineLen is the longest line, without its line ending, that is passed on
// with its content. Longer lines are reported as overlong.
const MaxLineLen = 1048576

// Stdin is the source name that stands for standard input.
const Stdin = "-"

// readBufSize is the size of the bufio.Reader buffer used for each source.
const readBufSize = 64 * 1024

// LineFunc is called once for each non-empty line. line holds the content
// without the line ending and is only valid until the call returns; it is nil
// when overlong is true.
type LineFunc func(line []byte, overlong bool)

// Each reads the sources named in names in order and calls fn for every line.
// The name "-", or an empty names list, reads from stdin. It stops at the
// first open, read or gzip error and returns it wrapped with the source name.
func Each(names []string, stdin io.Reader, fn LineFunc) error {
	if len(names) == 0 {
		names = []string{Stdin}
	}
	for _, name := range names {
		if err := eachInSource(name, stdin, fn); err != nil {
			return err
		}
	}
	return nil
}

// eachInSource opens one source and reads its lines.
func eachInSource(name string, stdin io.Reader, fn LineFunc) error {
	if name == Stdin {
		return wrap("standard input", read(stdin, fn))
	}
	f, err := os.Open(name)
	if err != nil {
		return err // *os.PathError already names the file
	}
	defer f.Close()
	return wrap(name, read(f, fn))
}

func wrap(name string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("read %s: %w", name, err)
}

// read decompresses r if it is gzip and passes its lines to fn.
func read(r io.Reader, fn LineFunc) error {
	br := bufio.NewReaderSize(r, readBufSize)
	magic, err := br.Peek(2)
	if err != nil && err != io.EOF {
		return err
	}
	if len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return gzipErr(err)
		}
		defer zr.Close()
		return gzipErr(lines(bufio.NewReaderSize(zr, readBufSize), fn))
	}
	return lines(br, fn)
}

// gzipErr reports a cut-off gzip stream as such instead of a bare "unexpected EOF".
func gzipErr(err error) error {
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return fmt.Errorf("gzip: truncated input: %w", err)
	}
	return err
}

// lines splits br into lines and passes the non-empty ones to fn.
// Memory use is bounded: at most MaxLineLen+2 bytes of a line are kept.
func lines(br *bufio.Reader, fn LineFunc) error {
	// Room for the content plus CR and LF, so a line of exactly MaxLineLen
	// bytes with a CRLF ending is still kept whole.
	const keep = MaxLineLen + 2
	buf := make([]byte, 0, readBufSize)
	overlong := false

	emit := func() {
		if overlong {
			fn(nil, true)
		} else {
			line := bytes.TrimSuffix(buf, []byte{'\n'})
			line = bytes.TrimSuffix(line, []byte{'\r'})
			switch {
			case len(line) > MaxLineLen:
				fn(nil, true)
			case len(line) > 0:
				fn(line, false)
			}
		}
		buf = buf[:0]
		overlong = false
	}

	for {
		chunk, err := br.ReadSlice('\n')
		if !overlong {
			if len(buf)+len(chunk) > keep {
				overlong = true
				buf = buf[:0]
			} else {
				buf = append(buf, chunk...)
			}
		}
		switch {
		case err == nil:
			emit()
		case errors.Is(err, bufio.ErrBufferFull):
			// The line goes on; keep reading.
		case err == io.EOF:
			if overlong || len(buf) > 0 {
				emit() // last line without LF
			}
			return nil
		default:
			return err
		}
	}
}
