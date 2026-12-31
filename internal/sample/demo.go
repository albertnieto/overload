package sample

import (
	"context"
	"fmt"
	"math"
	"time"
)

// Demo produces believable, animated, entirely synthetic readings. It exists
// for screenshots, recordings and bug reports that must not show the real
// processes of the machine they were made on.
type Demo struct {
	start time.Time
}

// NewDemo returns a Demo that starts now.
func NewDemo() *Demo { return &Demo{start: time.Now()} }

// demoProcs are the fake workload: base load, how much it wobbles, and the
// command line a real process of that kind would have.
var demoProcs = []struct {
	cpu, wobble, rssMB, gpu float64
	args                    string
}{
	{96, 8, 1900, 0, "/opt/homebrew/bin/python3 /Users/me/code/atlas/train.py --out runs/exp7"},
	{71, 25, 640, 0, "/usr/bin/clang -c main.c -o main.o"},
	{48, 30, 310, 0, "node /Users/me/code/web/server.js"},
	{32, 12, 1450, 41, "/Applications/Safari.app/Contents/MacOS/Safari"},
	{24, 20, 220, 0, "ffmpeg -i in.mov out.mp4"},
	{15, 9, 4200, 12, "/Applications/Xcode.app/Contents/MacOS/Xcode"},
	{9, 6, 180, 8, "/System/Library/PrivateFrameworks/SkyLight.framework/Resources/WindowServer"},
	{6, 5, 95, 0, "/usr/sbin/mDNSResponder"},
	{4, 3, 520, 0, "/Applications/Slack.app/Contents/MacOS/Slack"},
	{2, 2, 240, 0, "/usr/libexec/trustd --agent"},
	{1.4, 1, 60, 0, "/usr/bin/top -l 1"},
	{0.6, 0.5, 38, 0, "/usr/sbin/cfprefsd agent"},
}

// Sample returns the synthetic machine at the current moment.
func (d *Demo) Sample(context.Context) (Snapshot, error) {
	t := time.Since(d.start).Seconds()
	snap := Snapshot{Stats: Stats{Total: 36, GPUName: "Apple M3 Pro · 18 cores"}}
	var used float64
	for i, p := range demoProcs {
		wave := math.Sin(t/(2+float64(i)*.7) + float64(i))
		cpu := max(p.cpu+p.wobble*wave, 0)
		gpu := 0.0
		if p.gpu > 0 {
			gpu = max(p.gpu+p.gpu*.6*wave, 0)
		}
		snap.Procs = append(snap.Procs, Proc{
			PID: 1000 + i*137, CPU: cpu, RSS: p.rssMB * (1 << 20) * (1 + .03*wave),
			GPU: gpu, GPUSecs: gpu*t/100 + float64(i*40), Args: p.args,
		})
		snap.Stats.CPU += cpu
		snap.Stats.GPU = max(snap.Stats.GPU, gpu)
		used += p.rssMB / 1024
	}
	snap.Stats.CPU /= 12
	snap.Stats.Used = 9 + used
	snap.Stats.GPUMem = 2 + snap.Stats.GPU/20
	snap.Stats.Load = fmt.Sprintf("%.2f %.2f %.2f", 3+math.Sin(t/9), 3.4, 3.1)
	return snap, nil
}
