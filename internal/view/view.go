// Package view renders ol's live and one-shot screens as plain lines of text.
// It does no I/O: everything it needs, including the terminal size and the
// clock, comes in through Input, which keeps it deterministic and testable.
package view

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/albertnieto/overload/internal/sample"
	"github.com/albertnieto/overload/internal/term"
)

// Metric is what processes are ranked by.
type Metric int

const (
	All Metric = iota - 1 // every metric, one section each
	CPU
	RAM
	GPU
)

var metricNames = [...]string{"cpu", "ram", "gpu"}

func (m Metric) String() string {
	if m < CPU || m > GPU {
		return "all"
	}
	return metricNames[m]
}

// ParseMetric parses "cpu", "ram" or "gpu".
func ParseMetric(s string) (Metric, bool) {
	i := slices.Index(metricNames[:], s)
	if i < 0 {
		return All, false
	}
	return Metric(i), true
}

// Style is a screen layout.
type Style string

const (
	Dense  Style = "dense"  // one table, ranked by a single metric
	Zen    Style = "zen"    // plain sections
	Panels Style = "panels" // boxed sections with bars
)

// Styles lists every layout, in the order `s` cycles through them.
var Styles = []Style{Dense, Zen, Panels}

// ParseStyle returns the Style named s.
func ParseStyle(s string) (Style, bool) {
	st := Style(s)
	return st, slices.Contains(Styles, st)
}

// Next returns the style after s, wrapping around.
func (s Style) Next() Style {
	return Styles[(slices.Index(Styles, s)+1)%len(Styles)]
}

// Options choose what to show.
type Options struct {
	Style  Style
	Metric Metric // All for every metric (Dense then ranks by CPU)
	Rows   int    // rows per section; 0 fits the terminal
}

// Input is one frame's worth of data and context.
type Input struct {
	Snap          sample.Snapshot
	History       []float64 // recent total CPU %, oldest first, for the sparkline
	Label         func(sample.Proc) string
	Width, Height int
	Now           time.Time
	Live          bool // reserve the key-hint footer row and fill the screen
}

// Render lays out one screen. In live mode it returns exactly Height lines.
func Render(o Options, in Input) []string {
	in.Width, in.Height = max(in.Width, 1), max(in.Height, 1)
	r := renderer{in}
	foot := 0
	if in.Live {
		foot = 1
	}
	out := []string{r.header()}
	if o.Style == Dense {
		n := o.Rows
		if n <= 0 {
			n = in.Height - 4 - foot
		}
		if in.Live {
			out = append(out, r.spark())
		}
		out = append(out, "")
		out = append(out, r.dense(max(o.Metric, CPU), max(n, 1))...)
	} else {
		secs := []Metric{CPU, RAM, GPU}
		if o.Metric != All {
			secs = []Metric{o.Metric}
		}
		box := o.Style == Panels
		n := o.Rows
		if n <= 0 {
			n = (in.Height-1-foot)/len(secs) - 2
			if box {
				n--
			}
		}
		for _, m := range secs {
			out = append(out, r.section(m, max(n, 1), box)...)
		}
	}
	if in.Live {
		out = out[:min(len(out), in.Height-1)]
		for len(out) < in.Height-1 {
			out = append(out, "")
		}
		out = append(out, term.Paint(term.Faint, "c r g a  metric · s style · q quit"))
	}
	return out
}

type renderer struct{ in Input }

func (r renderer) memTotal() float64 { return r.in.Snap.Stats.Total * sample.GB }

// header is the summary line. Fields that don't fit the width are dropped
// from the right, so it never wraps.
func (r renderer) header() string {
	s, w := r.in.Snap.Stats, r.in.Width
	fields := []struct {
		label string
		c     term.Color
		value string
	}{
		{"  cpu ", term.Heat(s.CPU / 100), fmt.Sprintf("%.0f%%", s.CPU)},
		{"  ram ", term.Heat(s.Used / max(s.Total, 1)), fmt.Sprintf("%.1f/%.0fG", s.Used, s.Total)},
		{"  gpu ", term.Heat(s.GPU / 100), fmt.Sprintf("%.0f%%", s.GPU)},
		{" mem ", term.Fg, fmt.Sprintf("%.1fG", s.GPUMem)},
		{"  load ", term.Fg, s.Load},
	}
	var l term.Line
	l.Add(term.Accent, "ol")
	for _, f := range fields {
		if l.Len()+len(f.label)+len(f.value) > w {
			break
		}
		l.Add(term.Dim, f.label).Add(f.c, f.value)
	}
	if t := r.in.Now.Format("15:04:05"); l.Len()+len(t)+2 <= w {
		l.Pad(w-len(t)).Add(term.Dim, t)
	}
	return l.String()
}

var sparkRunes = []rune("▁▂▃▄▅▆▇█")

func (r renderer) spark() string {
	hist := r.in.History
	hist = hist[max(len(hist)-max(r.in.Width-8, 0), 0):]
	peak := 10.0
	for _, v := range hist {
		peak = max(peak, v)
	}
	var b strings.Builder
	for _, v := range hist {
		b.WriteRune(sparkRunes[min(int(v/peak*8), 7)])
	}
	return term.Paint(term.Dim, "cpu ") + term.Paint(term.Accent, b.String()) + term.Paint(term.Dim, fmt.Sprintf(" %ds", len(hist)))
}

// dense is the default view: one table with all three metrics side by side,
// ranked by m.
func (r renderer) dense(m Metric, n int) []string {
	w := r.in.Width
	widths := [...]int{6, 6, 5}
	var hd term.Line
	for k, name := range [...]string{"CPU%", "RAM", "GPU%"} {
		c := term.Dim
		if Metric(k) == m {
			c = term.Accent
		}
		hd.Add(c, term.LPad(name, widths[k])).Gap(1)
	}
	if m == GPU {
		hd.Add(term.Dim, term.LPad("GPU·T", 6)).Gap(1)
	}
	hd.Add(term.Dim, " WHAT").Pad(w-7).Add(term.Dim, term.LPad("PID", 7))
	out := []string{hd.String()}
	for _, p := range top(r.in.Snap.Procs, m, n) {
		var l term.Line
		for k, cw := range widths {
			l.Add(term.Heat(r.frac(p, Metric(k))), term.LPad(show(p, Metric(k)), cw)).Gap(1)
		}
		if m == GPU {
			l.Add(term.Dim, term.LPad(dur(p.GPUSecs), 6)).Gap(1)
		}
		l.Add(term.Fg, " "+term.Fit(r.in.Label(p), w-l.Len()-9)).Pad(w-7).Add(term.Faint, term.LPad(strconv.Itoa(p.PID), 7))
		out = append(out, l.String())
	}
	return out
}

// section is one metric's block in the zen and panels layouts.
func (r renderer) section(m Metric, n int, box bool) []string {
	w := r.in.Width
	inner := w - 2
	if box {
		inner = w - 4
	}
	var rows []string
	for _, p := range top(r.in.Snap.Procs, m, n) {
		rows = append(rows, r.row(p, m, inner, box))
	}
	var title term.Line
	title.Add(term.Accent, m.String())
	if m == GPU {
		title.Add(term.Dim, term.Fit("  "+r.in.Snap.Stats.GPUName+" · % now · total gpu time", max(w-10, 0)))
	}
	if !box {
		out := []string{"", title.String()}
		for _, row := range rows {
			out = append(out, "  "+row)
		}
		return out
	}
	out := []string{"", term.Paint(term.Faint, "╭─ ") + title.String() + term.Paint(term.Faint, " "+strings.Repeat("─", max(w-5-title.Len(), 0))+"╮")}
	for _, row := range rows {
		out = append(out, term.Paint(term.Faint, "│ ")+row+term.Paint(term.Faint, " │"))
	}
	return append(out, term.Paint(term.Faint, "╰"+strings.Repeat("─", max(w-2, 0))+"╯"))
}

func (r renderer) row(p sample.Proc, m Metric, w int, grad bool) string {
	var l term.Line
	c := term.Fg
	if grad {
		c = term.Heat(r.frac(p, m))
	}
	l.Add(c, term.LPad(show(p, m), 6)).Gap(2).Bar(r.frac(p, m), 10, grad).Gap(2).
		Add(term.Faint, term.LPad(strconv.Itoa(p.PID), 6)).Gap(2)
	if m == GPU {
		l.Add(term.Dim, term.LPad(dur(p.GPUSecs), 6)).Gap(2)
	}
	return l.Add(term.Fg, term.Fit(r.in.Label(p), w-l.Len())).Pad(w).String()
}

func val(p sample.Proc, m Metric) float64 {
	switch m {
	case RAM:
		return p.RSS
	case GPU:
		return p.GPU
	}
	return p.CPU
}

// frac is how full m's bar is: a RAM bar fills at 1/16 of physical memory
// (~2G on a 32G Mac) so a handful of big processes stay distinguishable.
func (r renderer) frac(p sample.Proc, m Metric) float64 {
	if m == RAM {
		return p.RSS / max(r.memTotal()/16, 1)
	}
	return val(p, m) / 100
}

func dur(s float64) string {
	switch {
	case s < 60:
		return fmt.Sprintf("%.0fs", s)
	case s < 3600:
		return fmt.Sprintf("%.0fm", s/60)
	}
	return fmt.Sprintf("%.1fh", s/3600)
}

func show(p sample.Proc, m Metric) string {
	switch {
	case m == RAM && p.RSS >= sample.GB:
		return fmt.Sprintf("%.1fG", p.RSS/sample.GB)
	case m == RAM:
		return fmt.Sprintf("%.0fM", p.RSS/(1<<20))
	case m == GPU && p.GPU < .05:
		return "·"
	}
	return fmt.Sprintf("%.1f", val(p, m))
}

// top ranks the n busiest processes by m. GPU also lists clients that are idle
// right now, ordered by total GPU time.
func top(procs []sample.Proc, m Metric, n int) []sample.Proc {
	var out []sample.Proc
	for _, p := range procs {
		if val(p, m) > 0 || m == GPU && p.GPUSecs >= 1 {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b sample.Proc) int {
		return cmp.Or(cmp.Compare(val(b, m), val(a, m)), cmp.Compare(b.GPUSecs, a.GPUSecs))
	})
	return out[:min(n, len(out))]
}
