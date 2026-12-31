//go:build darwin

package sample

import (
	"context"
	"math"
	"testing"
	"time"
)

// A trimmed `ioreg -r -c IOAccelerator -w 0 -l` from an Apple Silicon Mac.
const ioregFixture = `+-o AGXAcceleratorG15X  <class AGXAcceleratorG15X, id 0x100000441, registered, matched, active, busy 0 (280 ms), retain 64>
  | {
  |   "PerformanceStatistics" = {"In use system memory (driver)"=0,"Tiler Utilization %"=100,"Device Utilization %"=42,"In use system memory"=2147483648}
  |   "model" = "Apple M3 Pro"
  |   "gpu-core-count" = 18
  | }
  |
  +-o AGXDeviceUserClient  <class AGXDeviceUserClient, id 0x100000e02>
  | {
  |     "AppUsage" = ()
  |     "IOUserClientCreator" = "pid 452, runningboardd"
  | }
  |
  +-o AGXDeviceUserClient  <class AGXDeviceUserClient, id 0x100000f42>
  | {
  |     "AppUsage" = ({"API"="Metal","lastSubmittedTime"=3483480432375,"accumulatedGPUTime"=2000000000},{"API"="Metal","lastSubmittedTime"=3,"accumulatedGPUTime"=500000000})
  |     "IOUserClientCreator" = "pid 447, WindowServer"
  | }
  |
  +-o AGXDeviceUserClient  <class AGXDeviceUserClient, id 0x100000f43>
  | {
  |     "AppUsage" = ({"API"="Metal","accumulatedGPUTime"=1000000000})
  |     "IOUserClientCreator" = "pid 447, WindowServer"
  | }
`

func TestParseIOReg(t *testing.T) {
	got := parseIOReg(ioregFixture)
	if got.util != 42 {
		t.Errorf("util = %v, want 42", got.util)
	}
	if got.mem != 2 {
		t.Errorf("mem = %v GiB, want 2", got.mem)
	}
	if got.name != "Apple M3 Pro · 18 cores" {
		t.Errorf("name = %q", got.name)
	}
	if got.secs[447] != 3.5 || len(got.secs) != 1 {
		t.Errorf("secs = %v, want only pid 447 → 3.5s (summed over clients and apps)", got.secs)
	}
}

func TestParseIORegEmpty(t *testing.T) {
	if got := parseIOReg(""); got.util != 0 || got.name != "" || len(got.secs) != 0 {
		t.Errorf("empty input must parse to zero values, got %+v", got)
	}
}

func TestParsePS(t *testing.T) {
	pid, ppid, p, ok := parsePS("  123   1  12.5  2048 /usr/bin/python3 -c  print('a  b')")
	if !ok || pid != 123 || ppid != 1 || p.CPU != 12.5 || p.RSS != 2048*1024 {
		t.Fatalf("got pid=%d ppid=%d %+v ok=%v", pid, ppid, p, ok)
	}
	if want := "/usr/bin/python3 -c  print('a  b')"; p.Args != want {
		t.Errorf("args = %q, want %q (inner spacing preserved)", p.Args, want)
	}
	for _, bad := range []string{"", "   ", "1 2 3", "1 2 3 4", "x 1 1.0 1 cmd", "1 2 nan? 4 cmd"} {
		if _, _, _, ok := parsePS(bad); ok {
			t.Errorf("parsePS(%q) accepted garbage", bad)
		}
	}
}

func TestUsedGiB(t *testing.T) {
	const vmStat = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                    15861.
Pages active:                                  65536.
Pages inactive:                                 1000.
Pages wired down:                              32768.
Pages occupied by compressor:                  16384.
`
	// (65536 + 32768 + 16384) pages × 16 KiB = 1.75 GiB
	if got := usedGiB(vmStat); math.Abs(got-1.75) > 1e-9 {
		t.Errorf("usedGiB = %v, want 1.75", got)
	}
	if got := usedGiB(""); got != 0 {
		t.Errorf("usedGiB(\"\") = %v, want 0", got)
	}
}

func TestGPUDelta(t *testing.T) {
	var s Sampler
	t0 := time.Unix(1000, 0)
	first := s.gpuDelta(map[int]float64{1: 10, 2: 5}, t0)
	if first[1].pct != 0 || first[1].secs != 10 {
		t.Errorf("first reading has no delta yet: %+v", first[1])
	}
	second := s.gpuDelta(map[int]float64{1: 10.5, 2: 5, 3: 7}, t0.Add(time.Second))
	if second[1].pct != 50 {
		t.Errorf("pid 1 pct = %v, want 50", second[1].pct)
	}
	if second[2].pct != 0 || second[3].pct != 0 || second[3].secs != 7 {
		t.Errorf("idle and new pids must read 0%%: %+v %+v", second[2], second[3])
	}
}

// TestSample reads the real machine; it only checks invariants.
func TestSample(t *testing.T) {
	s := New()
	snap, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Procs) == 0 {
		t.Fatal("no processes")
	}
	if snap.Stats.Total <= 0 || snap.Stats.Used <= 0 || snap.Stats.Used > snap.Stats.Total {
		t.Errorf("implausible memory: used %.1f of %.1f GiB", snap.Stats.Used, snap.Stats.Total)
	}
	for _, p := range snap.Procs {
		if p.PID <= 0 || p.Args == "" {
			t.Fatalf("bad process %+v", p)
		}
	}
}

func TestSampleHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New().Sample(ctx); err == nil {
		t.Fatal("want an error from a cancelled context")
	}
}

func FuzzParsePS(f *testing.F) {
	f.Add("  1 0 0.0 100 /sbin/launchd")
	f.Fuzz(func(t *testing.T, line string) { parsePS(line) })
}

func FuzzParseIOReg(f *testing.F) {
	f.Add(ioregFixture)
	f.Fuzz(func(t *testing.T, out string) { parseIOReg(out) })
}

func BenchmarkParseIOReg(b *testing.B) {
	for b.Loop() {
		parseIOReg(ioregFixture)
	}
}

func BenchmarkSample(b *testing.B) {
	s := New()
	ctx := context.Background()
	for b.Loop() {
		if _, err := s.Sample(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDemoIsSyntheticAndPlausible(t *testing.T) {
	snap, err := NewDemo().Sample(context.Background())
	if err != nil || len(snap.Procs) == 0 {
		t.Fatalf("demo: %v %d procs", err, len(snap.Procs))
	}
	if snap.Stats.Used <= 0 || snap.Stats.Used > snap.Stats.Total {
		t.Errorf("implausible memory %.1f/%.1f", snap.Stats.Used, snap.Stats.Total)
	}
	for _, p := range snap.Procs {
		if p.CPU < 0 || p.GPU < 0 || p.RSS <= 0 {
			t.Errorf("negative reading: %+v", p)
		}
	}
}
