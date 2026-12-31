package logline

import (
	"bytes"
	"math"
	"strconv"
	"time"
)

// timeLayout is the layout of the bracketed time field, e.g. "01/Mar/2027:10:00:00 +0100".
const timeLayout = "02/Jan/2006:15:04:05 -0700"

var months = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// Parse parses one access log line (without its line ending) in the Combined Log Format,
// optionally followed by the request time in seconds:
//
//	host ident user [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 512 "referer" "user agent" 0.250
//
// It reports false when the line does not have exactly this form. The parser is strict:
// fields are separated by exactly one space and nothing may follow the last field.
// The returned Entry holds copies of its strings and does not refer to line.
func Parse(line []byte) (Entry, bool) {
	var e Entry
	p := parser{b: line}

	// host ident user: non-empty tokens without spaces.
	for i := 0; i < 3; i++ {
		if !p.token() || !p.space() {
			return Entry{}, false
		}
	}

	t, ok := p.time()
	if !ok || !p.space() {
		return Entry{}, false
	}
	e.Time = t

	request, ok := p.quoted()
	if !ok || !p.space() {
		return Entry{}, false
	}
	e.Method, e.Path, e.HasPath = splitRequest(request)

	status, ok := p.status()
	if !ok || !p.space() {
		return Entry{}, false
	}
	e.Status = status

	size, ok := p.size()
	if !ok || !p.space() {
		return Entry{}, false
	}
	e.Size = size

	if _, ok := p.quoted(); !ok || !p.space() { // referer
		return Entry{}, false
	}
	if _, ok := p.quoted(); !ok { // user agent
		return Entry{}, false
	}

	if p.done() {
		return e, true
	}
	if !p.space() {
		return Entry{}, false
	}
	secs, ok := p.seconds()
	if !ok || !p.done() {
		return Entry{}, false
	}
	e.Seconds = secs
	e.HasSeconds = true
	return e, true
}

// parser is a cursor over a single log line.
type parser struct {
	b   []byte
	pos int
}

func (p *parser) done() bool { return p.pos == len(p.b) }

// space consumes exactly one space.
func (p *parser) space() bool {
	if p.pos < len(p.b) && p.b[p.pos] == ' ' {
		p.pos++
		return true
	}
	return false
}

// token consumes a non-empty run of bytes up to the next space or the end of the line.
func (p *parser) token() bool {
	start := p.pos
	for p.pos < len(p.b) && p.b[p.pos] != ' ' {
		p.pos++
	}
	return p.pos > start
}

// time consumes a bracketed time such as "[01/Mar/2027:10:00:00 +0100]".
// The text is checked by hand first because time.Parse accepts month names in any case
// and one-digit hours; time.Parse then rejects dates and times that do not exist.
func (p *parser) time() (time.Time, bool) {
	const n = len(timeLayout) // 26
	if len(p.b)-p.pos < n+2 || p.b[p.pos] != '[' || p.b[p.pos+1+n] != ']' {
		return time.Time{}, false
	}
	s := p.b[p.pos+1 : p.pos+1+n]
	if !validTimeText(s) {
		return time.Time{}, false
	}
	t, err := time.Parse(timeLayout, string(s))
	if err != nil {
		return time.Time{}, false
	}
	p.pos += n + 2
	return t, true
}

// validTimeText checks the form "DD/Mon/YYYY:HH:MM:SS +HHMM" byte by byte.
func validTimeText(s []byte) bool {
	// Positions of digits within the 26-byte text.
	for _, i := range [...]int{0, 1, 7, 8, 9, 10, 12, 13, 15, 16, 18, 19, 22, 23, 24, 25} {
		if !isDigit(s[i]) {
			return false
		}
	}
	if s[2] != '/' || s[6] != '/' || s[11] != ':' || s[14] != ':' || s[17] != ':' || s[20] != ' ' {
		return false
	}
	if s[21] != '+' && s[21] != '-' {
		return false
	}
	mon := string(s[3:6])
	for _, m := range months {
		if mon == m {
			return true
		}
	}
	return false
}

// quoted consumes a double-quoted field and returns its raw text without the quotes.
// A backslash makes the next byte part of the field; nothing is unescaped.
func (p *parser) quoted() ([]byte, bool) {
	if p.pos >= len(p.b) || p.b[p.pos] != '"' {
		return nil, false
	}
	start := p.pos + 1
	for i := start; i < len(p.b); i++ {
		switch p.b[i] {
		case '\\':
			i++ // the next byte is literal; if there is none the quote is never closed
		case '"':
			p.pos = i + 1
			return p.b[start:i], true
		}
	}
	return nil, false
}

// status consumes a three-digit status code from 100 to 599.
func (p *parser) status() (int, bool) {
	if len(p.b)-p.pos < 3 {
		return 0, false
	}
	s := p.b[p.pos : p.pos+3]
	if !isDigit(s[0]) || !isDigit(s[1]) || !isDigit(s[2]) {
		return 0, false
	}
	code := int(s[0]-'0')*100 + int(s[1]-'0')*10 + int(s[2]-'0')
	if code < 100 || code > 599 {
		return 0, false
	}
	p.pos += 3
	return code, true
}

// size consumes the response size: digits, or "-" meaning 0.
// A value that does not fit in a uint64 is rejected.
func (p *parser) size() (uint64, bool) {
	if p.pos < len(p.b) && p.b[p.pos] == '-' {
		p.pos++
		return 0, true
	}
	start := p.pos
	p.digits()
	if p.pos == start {
		return 0, false
	}
	v, err := strconv.ParseUint(string(p.b[start:p.pos]), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// seconds consumes the request time: digits, optionally followed by '.' and digits.
// A value too large to be finite is rejected.
func (p *parser) seconds() (float64, bool) {
	start := p.pos
	p.digits()
	if p.pos == start {
		return 0, false
	}
	if p.pos < len(p.b) && p.b[p.pos] == '.' {
		p.pos++
		fracStart := p.pos
		p.digits()
		if p.pos == fracStart {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(string(p.b[start:p.pos]), 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// digits consumes a possibly empty run of ASCII digits.
func (p *parser) digits() {
	for p.pos < len(p.b) && isDigit(p.b[p.pos]) {
		p.pos++
	}
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// splitRequest extracts the method and path from a request field of exactly three
// non-empty parts separated by single spaces, the third starting with "HTTP/".
// The path is cut before the first '?'. Any other request field has no path.
func splitRequest(r []byte) (method, path string, ok bool) {
	parts := bytes.Split(r, []byte{' '})
	if len(parts) != 3 {
		return "", "", false
	}
	for _, part := range parts {
		if len(part) == 0 {
			return "", "", false
		}
	}
	if !bytes.HasPrefix(parts[2], []byte("HTTP/")) {
		return "", "", false
	}
	pth := parts[1]
	if i := bytes.IndexByte(pth, '?'); i >= 0 {
		pth = pth[:i]
	}
	return string(parts[0]), string(pth), true
}
