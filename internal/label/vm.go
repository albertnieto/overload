package label

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	cpusRe = regexp.MustCompile(`(?:--cpus|--cpu-count)[= ](\d+)`)
	memRe  = regexp.MustCompile(`(?:--memoryMiB|--memory-mib|--memory)[= ](\d+)`)

	diskExts = []string{".raw", ".qcow2", ".img", ".iso", ".vmdk", ".vhdx", ".dmg"}
)

// vmInfo describes a virtual machine as far as we could tell from its open
// files and the flags of its helper processes.
type vmInfo struct {
	product, name string // "Docker", "VM"
	cpus, mem     string // "12", "8G"
}

func isVirtMachine(args string) bool {
	return strings.Contains(args, "Virtualization.VirtualMachine")
}

func isDockerVirt(args string) bool {
	if !strings.Contains(args, "com.docker.virtualization") {
		return false // cheap pre-check; splitCmd stats the filesystem
	}
	exe, _ := splitCmd(args)
	return filepath.Base(exe) == "com.docker.virtualization"
}

// vmRules map an open file path to the product that owns it, in priority
// order. name extracts a short instance name from the path.
var vmRules = []struct {
	product string
	match   func(p, low string) bool
	name    func(p string) string
}{
	{"Docker", func(p, _ string) bool {
		return strings.Contains(p, "com.docker.docker") || strings.Contains(p, "/linuxkit/") || filepath.Base(p) == "Docker.raw"
	}, func(string) string { return "VM" }},
	{"UTM", func(p, low string) bool {
		return strings.Contains(p, "com.utmapp.UTM") || strings.Contains(low, ".utm/")
	}, between(".utm")},
	{"Lima", func(p, _ string) bool {
		return strings.Contains(p, "/.lima/") || strings.Contains(p, "/Lima/")
	}, limaName},
	{"OrbStack", func(p, _ string) bool {
		return strings.Contains(p, "OrbStack") || strings.Contains(p, ".orbstack")
	}, func(string) string { return "VM" }},
	{"Parallels", func(p, low string) bool {
		return strings.Contains(p, "Parallels") || strings.Contains(low, ".pvm/")
	}, between(".pvm")},
	{"VMware", func(p, low string) bool {
		return strings.Contains(p, "VMware") || strings.HasSuffix(low, ".vmx") || strings.Contains(low, ".vmwarevm")
	}, between(".vmwarevm")},
}

// classify maps the open files of a VM process to its product and name. disk
// is the VM's disk image, which links it to the helper process that launched it.
func classify(paths []string) (info vmInfo, disk string) {
	var fallback string
	for _, p := range paths {
		low := strings.ToLower(p)
		for _, r := range vmRules {
			if r.match(p, low) {
				return vmInfo{product: r.product, name: r.name(p)}, firstDisk(paths, p)
			}
		}
		if isDiskImage(p) && fallback == "" {
			fallback = p
		}
	}
	if fallback != "" {
		return vmInfo{name: filepath.Base(fallback)}, fallback
	}
	return vmInfo{}, ""
}

// between returns a func that names an instance after the path element ending
// in suffix: …/Foo.utm/Data/… → "Foo".
func between(suffix string) func(string) string {
	return func(p string) string {
		for part := range strings.SplitSeq(p, "/") {
			if name, ok := strings.CutSuffix(part, suffix); ok && name != "" {
				return name
			}
		}
		return "VM"
	}
}

// limaName reads the instance out of ~/.lima/<instance>/….
func limaName(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if part == ".lima" && i+1 < len(parts) && parts[i+1] != "" {
			return parts[i+1]
		}
	}
	return "VM"
}

func firstDisk(paths []string, hint string) string {
	if isDiskImage(hint) {
		return hint
	}
	for _, p := range paths {
		if isDiskImage(p) {
			return p
		}
	}
	return hint
}

func isDiskImage(p string) bool {
	low := strings.ToLower(p)
	for _, ext := range diskExts {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

// parseAllotment reads the CPU and memory given to a VM from its launch flags.
func parseAllotment(args string) (cpus, mem string) {
	if m := cpusRe.FindStringSubmatch(args); m != nil {
		cpus = m[1]
	}
	if m := memRe.FindStringSubmatch(args); m != nil {
		n, _ := strconv.Atoi(m[1])
		mem = formatMemMiB(n)
	}
	return cpus, mem
}

func formatMemMiB(n int) string {
	switch {
	case n <= 0:
		return ""
	case n%1024 == 0:
		return strconv.Itoa(n/1024) + "G"
	case n >= 1024:
		return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(float64(n)/1024, 'f', 1, 64), "0"), ".") + "G"
	}
	return strconv.Itoa(n) + "M"
}

func formatAllot(cpus, mem string) string {
	switch {
	case mem != "" && cpus != "":
		return mem + "/" + cpus + "cpu"
	case mem != "":
		return mem
	case cpus != "":
		return cpus + "cpu"
	}
	return ""
}

// format renders "Product · name · mem/cpus · busiest container".
func (v vmInfo) format(top string) string {
	product := v.product
	if product == "" {
		product = "VirtualMachine"
	}
	parts := []string{product}
	if v.name != "" && v.name != product {
		parts = append(parts, v.name)
	}
	if a := formatAllot(v.cpus, v.mem); a != "" {
		parts = append(parts, a)
	}
	if top != "" {
		parts = append(parts, top)
	}
	return strings.Join(parts, " · ")
}

// dockerVirtLabel labels Docker Desktop's com.docker.virtualization helper.
func dockerVirtLabel(args string) string {
	parts := []string{"Docker", "virtualization"}
	if a := formatAllot(parseAllotment(args)); a != "" {
		parts = append(parts, a)
	}
	return strings.Join(parts, " · ")
}
