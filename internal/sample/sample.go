//go:build darwin

package sample

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// toolTimeout bounds every helper process so a wedged tool can't freeze the UI.
const toolTimeout = 5 * time.Second

// Sampler takes Snapshots. Per-process GPU % is a delta between two readings,
// so it keeps the previous one; use a single Sampler for the whole session.
type Sampler struct {
	memTotal float64
	gpuPrev  map[int]float64
	gpuAt    time.Time
}

// New returns a Sampler.
func New() *Sampler {
	return &Sampler{memTotal: float64(binary.LittleEndian.Uint64(sysctl("hw.memsize", 8)))}
}

// Sample reads the machine once. Only a failing ps is fatal; the GPU and
// memory readings degrade to zero.
func (s *Sampler) Sample(ctx context.Context) (Snapshot, error) {
	var (
		wg      sync.WaitGroup
		procs   []Proc
		psErr   error
		ioreg   ioregInfo
		ioregAt time.Time
		vmStat  []byte
	)
	wg.Go(func() { procs, psErr = listProcs(ctx) })
	wg.Go(func() {
		if out, err := run(ctx, "ioreg", "-r", "-c", "IOAccelerator", "-w", "0", "-l"); err == nil {
			ioreg, ioregAt = parseIOReg(string(out)), time.Now()
		}
	})
	wg.Go(func() { vmStat, _ = run(ctx, "vm_stat") })
	wg.Wait()
	if psErr != nil {
		return Snapshot{}, psErr
	}

	d := Snapshot{Procs: procs}
	d.Stats.GPU, d.Stats.GPUMem, d.Stats.GPUName = ioreg.util, ioreg.mem, ioreg.name
	gpu := s.gpuDelta(ioreg.secs, ioregAt)
	for i := range d.Procs {
		p := &d.Procs[i]
		p.GPU, p.GPUSecs = gpu[p.PID].pct, gpu[p.PID].secs
		d.Stats.CPU += p.CPU
	}
	d.Stats.CPU /= float64(runtime.NumCPU())
	d.Stats.Total = s.memTotal / GB
	d.Stats.Used = usedGiB(string(vmStat))
	d.Stats.Load = loadAvg()
	return d, nil
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, toolTimeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

// listProcs runs ps and skips ol itself and its own helper processes, which
// would otherwise show up as short-lived CPU spikes.
func listProcs(ctx context.Context) ([]Proc, error) {
	out, err := run(ctx, "ps", "-axo", "pid=,ppid=,pcpu=,rss=,args=")
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	var procs []Proc
	self := os.Getpid()
	for line := range strings.SplitSeq(string(out), "\n") {
		pid, ppid, p, ok := parsePS(line)
		if !ok || pid == self || ppid == self {
			continue
		}
		p.PID = pid
		procs = append(procs, p)
	}
	return procs, nil
}

// parsePS parses "pid ppid pcpu rss args…". The args keep their own spacing.
func parsePS(line string) (pid, ppid int, p Proc, ok bool) {
	var f [4]string
	rest := line
	for i := range f {
		rest = strings.TrimLeft(rest, " ")
		f[i], rest, _ = strings.Cut(rest, " ")
	}
	args := strings.TrimSpace(rest)
	if args == "" {
		return
	}
	var err1, err2, err3, err4 error
	pid, err1 = strconv.Atoi(f[0])
	ppid, err2 = strconv.Atoi(f[1])
	p.CPU, err3 = strconv.ParseFloat(f[2], 64)
	rss, err4 := strconv.ParseFloat(f[3], 64)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return
	}
	p.RSS, p.Args = rss*1024, args
	return pid, ppid, p, true
}

// sysctl zero-pads to n bytes because syscall.Sysctl drops a trailing NUL.
func sysctl(name string, n int) []byte {
	s, _ := syscall.Sysctl(name)
	return append([]byte(s), make([]byte, max(n-len(s), 0))...)
}

// loadAvg formats vm.loadavg, a struct { uint32 ldavg[3]; long fscale; }.
func loadAvg() string {
	b := sysctl("vm.loadavg", 24)
	scale := float64(binary.LittleEndian.Uint64(b[16:]))
	if scale <= 0 {
		return ""
	}
	la := func(i int) float64 { return float64(binary.LittleEndian.Uint32(b[4*i:])) / scale }
	return fmt.Sprintf("%.2f %.2f %.2f", la(0), la(1), la(2))
}

var (
	pageRe     = regexp.MustCompile(`page size of (\d+) bytes`)
	usedPageRe = regexp.MustCompile(`Pages (?:active|wired down|occupied by compressor):\s+(\d+)`)
)

// usedGiB sums the page counts Activity Monitor calls "memory used".
func usedGiB(vmStat string) float64 {
	pageSize := float64(os.Getpagesize())
	if m := pageRe.FindStringSubmatch(vmStat); m != nil {
		pageSize, _ = strconv.ParseFloat(m[1], 64)
	}
	var pages float64
	for _, m := range usedPageRe.FindAllStringSubmatch(vmStat, -1) {
		n, _ := strconv.ParseFloat(m[1], 64)
		pages += n
	}
	return pages * pageSize / GB
}

type gpuUse struct{ pct, secs float64 }

// gpuDelta turns cumulative per-process GPU seconds into a percentage since
// the previous call.
func (s *Sampler) gpuDelta(secs map[int]float64, now time.Time) map[int]gpuUse {
	use := make(map[int]gpuUse, len(secs))
	dt := now.Sub(s.gpuAt).Seconds()
	for pid, cur := range secs {
		u := gpuUse{secs: cur}
		if prev, ok := s.gpuPrev[pid]; ok && cur > prev && dt > 0 {
			u.pct = (cur - prev) / dt * 100
		}
		use[pid] = u
	}
	s.gpuPrev, s.gpuAt = secs, now
	return use
}
