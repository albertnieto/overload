package term

import (
	"strings"
	"testing"
)

func TestPaint(t *testing.T) {
	t.Cleanup(func() { SetMode(Plain) })
	c := Color{137, 180, 250}
	for _, tc := range []struct {
		mode Mode
		in   Color
		want string
	}{
		{Plain, c, "x"},
		{TrueColor, c, "\x1b[38;2;137;180;250mx\x1b[0m"},
		{Color256, c, "\x1b[38;5;153mx\x1b[0m"},
		{Color256, Color{0, 0, 0}, "x"}, // None never paints
		{TrueColor, None, "x"},
	} {
		SetMode(tc.mode)
		if got := Paint(tc.in, "x"); got != tc.want {
			t.Errorf("mode %d color %v: got %q, want %q", tc.mode, tc.in, got, tc.want)
		}
	}
	SetMode(TrueColor)
	if got := Paint(c, ""); got != "" {
		t.Errorf("empty string must stay empty, got %q", got)
	}
}

func TestHeat(t *testing.T) {
	for f, want := range map[float64]Color{0: Dim, .14: Dim, .15: Green, .5: Yellow, .8: Red, 5: Red} {
		if got := Heat(f); got != want {
			t.Errorf("Heat(%v) = %v, want %v", f, got, want)
		}
	}
}

func TestLineTracksVisibleWidth(t *testing.T) {
	SetMode(TrueColor)
	t.Cleanup(func() { SetMode(Plain) })
	var l Line
	l.Add(Accent, "héllo").Gap(2).Bar(.5, 4, true).Pad(20)
	if l.Len() != 20 {
		t.Fatalf("Len = %d, want 20", l.Len())
	}
	if plain := stripANSI(l.String()); len([]rune(plain)) != 20 {
		t.Fatalf("rendered %q is %d columns, want 20", plain, len([]rune(plain)))
	}
}

func TestBar(t *testing.T) {
	for _, tc := range []struct {
		f    float64
		w    int
		want string
	}{
		{0, 4, "    "},
		{1, 4, "████"},
		{.5, 4, "██  "},
		{.625, 4, "██▌ "},
		{-1, 3, "   "},
		{9, 3, "███"},
	} {
		var l Line
		if got := l.Bar(tc.f, tc.w, false).String(); got != tc.want {
			t.Errorf("Bar(%v, %d) = %q, want %q", tc.f, tc.w, got, tc.want)
		}
	}
}

func TestFitAndLPad(t *testing.T) {
	for _, tc := range []struct {
		in   string
		w    int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"hello", 4, "hel…"},
		{"héllo wörld", 6, "héllo…"},
		{"hello", 1, "…"},
		{"hello", 0, ""},
		{"hello", -3, ""},
		{"", 0, ""},
	} {
		if got := Fit(tc.in, tc.w); got != tc.want {
			t.Errorf("Fit(%q, %d) = %q, want %q", tc.in, tc.w, got, tc.want)
		}
	}
	if got := LPad("é", 3); got != "  é" {
		t.Errorf("LPad = %q", got)
	}
	if got := LPad("long", 2); got != "long" {
		t.Errorf("LPad must not truncate, got %q", got)
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\x1b' {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func BenchmarkPaint(b *testing.B) {
	SetMode(TrueColor)
	b.Cleanup(func() { SetMode(Plain) })
	for b.Loop() {
		Paint(Accent, "hello")
	}
}
