//go:build darwin

package sample

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	utilRe    = regexp.MustCompile(`"Device Utilization %"=(\d+)`)
	gpuMemRe  = regexp.MustCompile(`"In use system memory"=(\d+)`)
	modelRe   = regexp.MustCompile(`"model" = "([^"]+)"`)
	coresRe   = regexp.MustCompile(`"gpu-core-count" = (\d+)`)
	creatorRe = regexp.MustCompile(`"IOUserClientCreator" = "pid (\d+)`)
	gpuTimeRe = regexp.MustCompile(`"accumulatedGPUTime"=(\d+)`)
)

// ioregInfo is what we read out of the IOAccelerator registry tree.
type ioregInfo struct {
	util float64         // device utilization, percent
	mem  float64         // GiB of system memory in use by the GPU
	name string          // "Apple M1 Max · 32 cores"
	secs map[int]float64 // pid → cumulative GPU seconds
}

// parseIOReg extracts GPU totals and per-process GPU time from `ioreg -r -c
// IOAccelerator -l -w 0`. Per-process time is the nanosecond counter of each
// user client, attributed to its creating pid. Within a client AppUsage is
// listed before IOUserClientCreator, so every registry node is parsed alone.
func parseIOReg(out string) ioregInfo {
	info := ioregInfo{secs: map[int]float64{}}
	for node := range strings.SplitSeq(out, "+-o ") {
		if m := creatorRe.FindStringSubmatch(node); m != nil {
			pid, _ := strconv.Atoi(m[1])
			for _, t := range gpuTimeRe.FindAllStringSubmatch(node, -1) {
				ns, _ := strconv.ParseFloat(t[1], 64)
				info.secs[pid] += ns / 1e9
			}
			continue
		}
		if m := utilRe.FindStringSubmatch(node); m != nil {
			u, _ := strconv.ParseFloat(m[1], 64)
			info.util = max(info.util, u)
		}
		if m := gpuMemRe.FindStringSubmatch(node); m != nil {
			n, _ := strconv.ParseFloat(m[1], 64)
			info.mem += n / GB
		}
		if m := modelRe.FindStringSubmatch(node); m != nil && info.name == "" {
			info.name = m[1]
			if c := coresRe.FindStringSubmatch(node); c != nil {
				info.name += " · " + c[1] + " cores"
			}
		}
	}
	return info
}
