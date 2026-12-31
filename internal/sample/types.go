// Package sample reads what is loading the machine: per-process CPU, RAM and
// GPU use plus system totals. It shells out to the stock macOS tools (ps,
// ioreg, vm_stat) and needs no privileges.
package sample

// GB is one gibibyte in bytes.
const GB = 1 << 30

// Proc is one running process.
type Proc struct {
	PID     int
	CPU     float64 // percent of one core
	RSS     float64 // bytes
	GPU     float64 // percent of GPU time since the previous sample
	GPUSecs float64 // cumulative GPU seconds
	Args    string  // full command line
}

// Stats are the system-wide numbers shown in the header.
type Stats struct {
	CPU     float64 // percent of all cores
	GPU     float64 // device utilization, percent
	Used    float64 // GiB in use (active + wired + compressed)
	Total   float64 // GiB installed
	GPUMem  float64 // GiB of system memory held by the GPU
	Load    string  // "1m 5m 15m"
	GPUName string
}

// Snapshot is one reading of the whole machine.
type Snapshot struct {
	Procs []Proc
	Stats Stats
}
