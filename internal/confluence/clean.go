package confluence

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

// cleaner removes characters that XML can't have, and which exports still do.
// Bytes that aren't UTF-8 become U+FFFD. Fixed says how many it changed.
type cleaner struct {
	r     *bufio.Reader
	Fixed int
	// rest is a character that didn't fit into the last read.
	rest []byte
}

func newCleaner(r io.Reader) *cleaner { return &cleaner{r: bufio.NewReaderSize(r, 64<<10)} }

func allowed(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}

func (c *cleaner) Read(p []byte) (n int, err error) {
	n = copy(p, c.rest)
	c.rest = c.rest[n:]
	for n < len(p) {
		r, size, err := c.r.ReadRune()
		if err != nil {
			if n > 0 {
				return n, nil
			}
			return 0, err
		}
		switch {
		case r == utf8.RuneError && size == 1:
			c.Fixed++
		case !allowed(r):
			c.Fixed++
			continue
		case r == '&' && c.badReference():
			c.Fixed++
			continue
		}
		if r < utf8.RuneSelf {
			p[n] = byte(r)
			n++
			continue
		}
		char := utf8.AppendRune(nil, r)
		fit := copy(p[n:], char)
		n, c.rest = n+fit, char[fit:]
	}
	return n, nil
}

// badReference skips the rest of a reference such as &#2; to a character that
// XML can't have.
func (c *cleaner) badReference() bool {
	next, _ := c.r.Peek(12)
	end := bytes.IndexByte(next, ';')
	if end < 2 || next[0] != '#' {
		return false
	}
	digits, base := string(next[1:end]), 10
	if digits[0] == 'x' {
		digits, base = digits[1:], 16
	}
	code, err := strconv.ParseUint(digits, base, 32)
	if err != nil || code <= 0x10FFFF && allowed(rune(code)) {
		return false
	}
	_, _ = c.r.Discard(end + 1)
	return true
}

var errValue = errors.New("a value in entities.xml is larger than 100 MB")

const maxValue = 100 << 20

// limiter fails when one value goes on for too long, because the XML decoder
// keeps a value in memory. Its reader sets left again after each one.
type limiter struct {
	r    io.Reader
	left int
}

func (l *limiter) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errValue
	}
	n, err := l.r.Read(p)
	l.left -= n
	return n, err
}
