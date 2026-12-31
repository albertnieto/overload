package label

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/albertnieto/overload/internal/sample"
)

// vmTTL is how long a VM's labeling data is trusted before a background refresh.
const vmTTL = 5 * time.Second

// helperTimeout bounds lsof and docker so a stuck daemon can't pile up processes.
const helperTimeout = 10 * time.Second

// Labeler names processes. Command lines are labeled once and cached by pid;
// Apple Virtualization VMs need slow lookups (open files, `docker stats`) that
// run in the background while the last known label is shown, so rendering
// never waits on them. A Labeler is safe for concurrent use.
type Labeler struct {
	mu     sync.Mutex
	procs  []sample.Proc // latest sample, used to find a VM's launch flags
	plain  map[int]plainEntry
	vms    map[int]*vmEntry
	docker dockerState
	jobs   sync.WaitGroup // in-flight background lookups
}

type plainEntry struct{ args, label string }

type vmEntry struct {
	info  vmInfo
	at    time.Time
	known bool // info has been resolved at least once
	busy  bool // a lookup is running
}

type dockerState struct {
	top  string // "container 35%" for the busiest container
	at   time.Time
	busy bool
}

// New returns an empty Labeler.
func New() *Labeler {
	return &Labeler{plain: map[int]plainEntry{}, vms: map[int]*vmEntry{}}
}

// Observe feeds the latest process list: it forgets dead pids and starts
// background lookups for VMs whose data is missing or stale.
func (l *Labeler) Observe(procs []sample.Proc) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.procs = procs
	alive := make(map[int]bool, len(procs))
	for _, p := range procs {
		alive[p.PID] = true
		if isVirtMachine(p.Args) {
			l.refreshVM(p.PID)
		}
	}
	for pid := range l.plain {
		if !alive[pid] {
			delete(l.plain, pid)
		}
	}
	for pid := range l.vms {
		if !alive[pid] {
			delete(l.vms, pid)
		}
	}
}

// Label returns the display name of p.
func (l *Labeler) Label(p sample.Proc) string {
	if isVirtMachine(p.Args) {
		return l.vmLabel(p.PID)
	}
	l.mu.Lock()
	e, ok := l.plain[p.PID]
	l.mu.Unlock()
	if ok && e.args == p.Args {
		return e.label
	}
	var s string
	if isDockerVirt(p.Args) {
		s = dockerVirtLabel(p.Args)
	} else {
		s = Command(p.Args, func() string { return cwdOf(p.PID) })
	}
	l.mu.Lock()
	l.plain[p.PID] = plainEntry{p.Args, s}
	l.mu.Unlock()
	return s
}

// Wait blocks until background lookups finish or timeout passes. One-shot
// output uses it so labels are complete before printing.
func (l *Labeler) Wait(timeout time.Duration) {
	done := make(chan struct{})
	go func() { l.jobs.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func (l *Labeler) vmLabel(pid int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refreshVM(pid)
	info, top := l.vms[pid].info, ""
	if info.product == "Docker" {
		top = l.docker.top
	}
	return info.format(top)
}

// refreshVM starts a background lookup unless one is running or the data is
// fresh. Callers hold l.mu.
func (l *Labeler) refreshVM(pid int) {
	e := l.vms[pid]
	if e == nil {
		e = &vmEntry{}
		l.vms[pid] = e
	}
	if e.busy || (e.known && time.Since(e.at) < vmTTL) {
		return
	}
	e.busy = true
	l.jobs.Add(1)
	go l.loadVM(pid, l.procs)
}

func (l *Labeler) loadVM(pid int, procs []sample.Proc) {
	defer l.jobs.Done()
	info, disk := classify(openFiles(pid))
	info.cpus, info.mem = allotment(procs, disk, info.product)
	l.mu.Lock()
	if e := l.vms[pid]; e != nil {
		e.info, e.at, e.known, e.busy = info, time.Now(), true, false
	}
	l.mu.Unlock()
	if info.product == "Docker" {
		l.refreshDocker()
	}
}

func (l *Labeler) refreshDocker() {
	l.mu.Lock()
	if l.docker.busy || time.Since(l.docker.at) < vmTTL {
		l.mu.Unlock()
		return
	}
	l.docker.busy = true
	l.jobs.Add(1)
	l.mu.Unlock()
	go func() {
		defer l.jobs.Done()
		top := busiestContainer()
		l.mu.Lock()
		l.docker = dockerState{top, time.Now(), false}
		l.mu.Unlock()
	}()
}

// allotment finds the CPU/memory a VM was given from the flags of the process
// that launched it.
func allotment(procs []sample.Proc, disk, product string) (cpus, mem string) {
	for _, p := range procs {
		if product == "Docker" && isDockerVirt(p.Args) {
			return parseAllotment(p.Args)
		}
		if disk != "" && strings.Contains(p.Args, disk) {
			return parseAllotment(p.Args)
		}
		if product == "Lima" {
			exe, _ := splitCmd(p.Args)
			if base := filepath.Base(exe); base == "limactl" || base == "vz" || strings.Contains(p.Args, "/.lima/") {
				if c, m := parseAllotment(p.Args); c != "" || m != "" {
					return c, m
				}
			}
		}
	}
	return "", ""
}

func output(timeout time.Duration, name string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, _ := exec.CommandContext(ctx, name, args...).Output()
	return out
}

func openFiles(pid int) (paths []string) {
	for l := range strings.SplitSeq(string(output(helperTimeout, "lsof", "-Fn", "-p", strconv.Itoa(pid))), "\n") {
		if strings.HasPrefix(l, "n/") {
			paths = append(paths, l[1:])
		}
	}
	return paths
}

func cwdOf(pid int) string {
	for l := range strings.SplitSeq(string(output(helperTimeout, "lsof", "-a", "-d", "cwd", "-Fn", "-p", strconv.Itoa(pid))), "\n") {
		if strings.HasPrefix(l, "n") {
			return l[1:]
		}
	}
	return ""
}

// busiestContainer returns "name 35%" for the Docker container using the most
// CPU, or "" when Docker is unreachable or everything is idle.
func busiestContainer() string {
	out := output(helperTimeout, "docker", "stats", "--no-stream", "--format", "{{.Name}}\t{{.CPUPerc}}")
	var name string
	var best float64
	for ln := range strings.SplitSeq(string(out), "\n") {
		n, pct, ok := strings.Cut(ln, "\t")
		if !ok || n == "" {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(pct), "%"), 64)
		if err == nil && v > best {
			name, best = n, v
		}
	}
	switch {
	case name == "" || best < 0.5:
		return ""
	case best >= 10:
		return fmt.Sprintf("%s %.0f%%", name, best)
	}
	return fmt.Sprintf("%s %.1f%%", name, best)
}
