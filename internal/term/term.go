// Package term is the small terminal toolkit ol is built on: colors,
// width-aware lines, bars, window size and raw mode. It has no dependencies
// beyond the standard library.
package term

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Color is a 24-bit foreground color. The zero value paints nothing.
type Color struct{ R, G, B uint8 }

// None leaves text in the terminal's default color.
var None Color

// Palette (Catppuccin Mocha).
var (
	Fg     = Color{205, 214, 244}
	Dim    = Color{127, 132, 156}
	Faint  = Color{69, 71, 90}
	Accent = Color{137, 180, 250}
	Green  = Color{166, 227, 161}
	Yellow = Color{249, 226, 175}
	Red    = Color{243, 139, 168}
)

// Mode is how much color the output terminal understands.
type Mode uint8

const (
	Plain     Mode = iota // no escape codes at all
	Color256              // xterm 256-color cube (Terminal.app before macOS 26)
	TrueColor             // 24-bit
)

var mode Mode

// SetMode selects the color depth used by Paint. The zero value is Plain,
// which keeps output free of escape codes unless a program opts in.
func SetMode(m Mode) { mode = m }

// Paint wraps s in the escape codes for c, or returns it untouched when color
// is off.
func Paint(c Color, s string) string {
	if mode == Plain || c == None || s == "" {
		return s
	}
	b := make([]byte, 0, len(s)+24)
	b = append(b, "\x1b[38;"...)
	if mode == TrueColor {
		b = append(b, "2;"...)
		b = strconv.AppendInt(b, int64(c.R), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(c.G), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(c.B), 10)
	} else {
		q := func(v uint8) int { return (int(v)*5 + 127) / 255 }
		b = append(b, "5;"...)
		b = strconv.AppendInt(b, int64(16+36*q(c.R)+6*q(c.G)+q(c.B)), 10)
	}
	b = append(b, 'm')
	b = append(b, s...)
	return string(append(b, "\x1b[0m"...))
}

// Heat maps a 0..1 load onto dim → green → yellow → red.
func Heat(f float64) Color {
	switch {
	case f >= .8:
		return Red
	case f >= .5:
		return Yellow
	case f >= .15:
		return Green
	}
	return Dim
}

// Line builds one row of output while tracking its visible width, so columns
// stay aligned regardless of escape codes.
type Line struct {
	b strings.Builder
	n int
}

// Len is the number of visible columns written so far.
func (l *Line) Len() int { return l.n }

func (l *Line) String() string { return l.b.String() }

// Add appends s in color c.
func (l *Line) Add(c Color, s string) *Line {
	l.b.WriteString(Paint(c, s))
	l.n += utf8.RuneCountInString(s)
	return l
}

// Gap appends n spaces.
func (l *Line) Gap(n int) *Line {
	if n > 0 {
		l.b.WriteString(strings.Repeat(" ", n))
		l.n += n
	}
	return l
}

// Pad fills with spaces up to column w.
func (l *Line) Pad(w int) *Line { return l.Gap(w - l.n) }

var eighths = [...]string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

// Bar draws a horizontal bar of width w filled to fraction f (0..1) with
// eighth-block resolution. With grad, each cell is tinted by its position.
func (l *Line) Bar(f float64, w int, grad bool) *Line {
	f = min(max(f, 0), 1) * float64(w)
	for i := range w {
		c := Accent
		if grad {
			c = Heat(.15 + .75*float64(i)/float64(w))
		}
		switch fill := f - float64(i); {
		case fill >= 1:
			l.Add(c, "█")
		case fill > 0:
			l.Add(c, eighths[int(fill*8)])
		default:
			l.Gap(1)
		}
	}
	return l
}

// Fit truncates s to at most w columns, ending in an ellipsis when cut.
func Fit(s string, w int) string {
	if utf8.RuneCountInString(s) <= w {
		return s
	}
	if w < 1 {
		return ""
	}
	i := 0
	for range w - 1 {
		_, n := utf8.DecodeRuneInString(s[i:])
		i += n
	}
	return s[:i] + "…"
}

// LPad right-aligns s in a field of width w.
func LPad(s string, w int) string {
	return strings.Repeat(" ", max(w-utf8.RuneCountInString(s), 0)) + s
}
