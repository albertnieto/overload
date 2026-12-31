package view

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/albertnieto/overload/internal/sample"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden")

func fixture() sample.Snapshot {
	return sample.Snapshot{
		Stats: sample.Stats{CPU: 49, GPU: 100, Used: 28, Total: 36, GPUMem: 13.7, Load: "22.37 34.21 30.41", GPUName: "Apple M3 Pro · 18 cores"},
		Procs: []sample.Proc{
			{PID: 33175, CPU: 99.7, RSS: 42 << 20, Args: "train"},
			{PID: 595, CPU: 49.4, RSS: 16 << 20, Args: "epsext"},
			{PID: 1223, CPU: 14.8, RSS: 1.8 * sample.GB, Args: "renderer"},
			{PID: 428, CPU: 12.9, RSS: 77 << 20, GPU: 3.2, GPUSecs: 90, Args: "WindowServer"},
			{PID: 9058, CPU: 0.3, RSS: 141 << 20, GPU: 16.1, GPUSecs: 3600 * 2, Args: "cwm_closure"},
			{PID: 8999, CPU: 4.6, RSS: 214 << 20, GPU: 0, GPUSecs: 400, Args: "idle gpu client"},
			{PID: 1, CPU: 0, RSS: 10 << 20, Args: "launchd"},
		},
	}
}

func input(live bool) Input {
	hist := make([]float64, 30)
	for i := range hist {
		hist[i] = float64(i * 3)
	}
	return Input{
		Snap: fixture(), History: hist,
		Label: func(p sample.Proc) string { return p.Args },
		Width: 80, Height: 20,
		Now:  time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Live: live,
	}
}

func TestRenderGolden(t *testing.T) {
	for _, tc := range []struct {
		name string
		o    Options
		live bool
	}{
		{"dense", Options{Style: Dense, Metric: All, Rows: 6}, false},
		{"dense-ram", Options{Style: Dense, Metric: RAM, Rows: 6}, false},
		{"dense-gpu-live", Options{Style: Dense, Metric: GPU}, true},
		{"zen", Options{Style: Zen, Metric: All, Rows: 3}, false},
		{"panels", Options{Style: Panels, Metric: All, Rows: 3}, false},
		{"panels-gpu-live", Options{Style: Panels, Metric: GPU}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(Render(tc.o, input(tc.live)), "\n") + "\n"
			path := filepath.Join("testdata", tc.name+".golden")
			if *update {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s (run with -update to accept)\n--- got\n%s--- want\n%s", path, got, want)
			}
		})
	}
}

// Live frames fill the terminal exactly and never overflow its width,
// whatever the style, metric or window size.
func TestLiveFramesFitTheTerminal(t *testing.T) {
	for _, style := range Styles {
		for _, m := range []Metric{All, CPU, RAM, GPU} {
			for _, size := range [][2]int{{120, 50}, {80, 24}, {60, 12}, {45, 6}} {
				in := input(true)
				in.Width, in.Height = size[0], size[1]
				lines := Render(Options{Style: style, Metric: m}, in)
				if len(lines) != size[1] {
					t.Errorf("%s/%v %dx%d: %d lines", style, m, size[0], size[1], len(lines))
				}
				for _, l := range lines {
					if n := utf8.RuneCountInString(l); n > size[0] {
						t.Errorf("%s/%v %dx%d: line is %d columns wide: %q", style, m, size[0], size[1], n, l)
					}
				}
			}
		}
	}
}

// Degenerate sizes must not panic.
func TestTinyTerminals(t *testing.T) {
	for _, style := range Styles {
		for _, size := range [][2]int{{0, 0}, {1, 1}, {8, 3}, {20, 5}} {
			for _, live := range []bool{true, false} {
				in := input(live)
				in.Width, in.Height = size[0], size[1]
				Render(Options{Style: style, Metric: All}, in)
			}
		}
	}
}

func TestTopRanking(t *testing.T) {
	procs := fixture().Procs
	pids := func(m Metric, n int) []int {
		var out []int
		for _, p := range top(procs, m, n) {
			out = append(out, p.PID)
		}
		return out
	}
	if got := pids(CPU, 2); len(got) != 2 || got[0] != 33175 || got[1] != 595 {
		t.Errorf("cpu top = %v", got)
	}
	if got := pids(CPU, 99); len(got) != 6 {
		t.Errorf("idle processes must be left out, got %v", got)
	}
	if got := pids(RAM, 1); got[0] != 1223 {
		t.Errorf("ram top = %v", got)
	}
	// GPU lists active clients first, then idle ones with at least 1s of total GPU time.
	if got := pids(GPU, 9); len(got) != 3 || got[0] != 9058 || got[1] != 428 || got[2] != 8999 {
		t.Errorf("gpu top = %v", got)
	}
}

func TestParsers(t *testing.T) {
	if m, ok := ParseMetric("ram"); !ok || m != RAM {
		t.Error("ParseMetric(ram)")
	}
	if _, ok := ParseMetric("disk"); ok {
		t.Error("ParseMetric(disk) must fail")
	}
	if s, ok := ParseStyle("zen"); !ok || s != Zen {
		t.Error("ParseStyle(zen)")
	}
	if _, ok := ParseStyle("neon"); ok {
		t.Error("ParseStyle(neon) must fail")
	}
	if got := Panels.Next(); got != Dense {
		t.Errorf("styles must cycle, got %q after panels", got)
	}
	if All.String() != "all" || GPU.String() != "gpu" {
		t.Error("Metric.String")
	}
}

func TestFormatting(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{dur(5), "5s"}, {dur(90), "2m"}, {dur(7200), "2.0h"},
		{show(sample.Proc{RSS: 1.5 * sample.GB}, RAM), "1.5G"},
		{show(sample.Proc{RSS: 300 << 20}, RAM), "300M"},
		{show(sample.Proc{GPU: 0.01}, GPU), "·"},
		{show(sample.Proc{CPU: 12.34}, CPU), "12.3"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func BenchmarkRenderDense(b *testing.B) {
	in := input(true)
	in.Snap.Procs = nil
	for i := range 700 {
		in.Snap.Procs = append(in.Snap.Procs, sample.Proc{PID: i + 1, CPU: float64(i%50) / 3, RSS: float64(i) * 1e6, Args: "some process"})
	}
	for b.Loop() {
		Render(Options{Style: Dense, Metric: All}, in)
	}
}
