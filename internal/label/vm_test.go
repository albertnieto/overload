package label

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albertnieto/overload/internal/sample"
)

const testWait = 10 * time.Second

func mkdirAll(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		paths          []string
		product, name  string
		wantDiskSuffix string
	}{
		{
			[]string{
				"/Applications/Docker.app/Contents/Resources/linuxkit/kernel",
				"/Users/x/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
			},
			"Docker", "VM", "Docker.raw",
		},
		{
			[]string{"/Users/x/Library/Containers/com.utmapp.UTM/Data/Documents/DevBox.utm/Data/disk.qcow2"},
			"UTM", "DevBox", "disk.qcow2",
		},
		{[]string{"/Users/x/.lima/default/diffdisk"}, "Lima", "default", ""},
		{[]string{"/Users/x/Library/Application Support/OrbStack/data/disk.img"}, "OrbStack", "VM", "disk.img"},
		{[]string{"/Users/x/Parallels/Win11.pvm/harddisk.hdd", "/Users/x/Parallels/Win11.pvm/disk.img"}, "Parallels", "Win11", "disk.img"},
		{[]string{"/Users/x/VM/Ubuntu.vmwarevm/Ubuntu.vmdk"}, "VMware", "Ubuntu", "Ubuntu.vmdk"},
		{[]string{"/Users/x/VMs/mystery.raw"}, "", "mystery.raw", "mystery.raw"},
		{[]string{"/etc/hosts"}, "", "", ""},
		{nil, "", "", ""},
	} {
		info, disk := classify(tc.paths)
		if info.product != tc.product || info.name != tc.name {
			t.Errorf("classify(%v) = %q %q, want %q %q", tc.paths, info.product, info.name, tc.product, tc.name)
		}
		if !strings.HasSuffix(disk, tc.wantDiskSuffix) {
			t.Errorf("classify(%v) disk = %q, want suffix %q", tc.paths, disk, tc.wantDiskSuffix)
		}
	}
}

func TestParseAllotment(t *testing.T) {
	for _, tc := range []struct{ args, cpus, mem string }{
		{"com.docker.virtualization --cpus 12 --memoryMiB 8192 --disk /tmp/Docker.raw", "12", "8G"},
		{"vz --cpus=4 --memory=1536", "4", "1.5G"},
		{"vm --cpu-count 2 --memory-mib 512", "2", "512M"},
		{"vm --memoryMiB 0", "", ""},
		{"nothing here", "", ""},
	} {
		if cpus, mem := parseAllotment(tc.args); cpus != tc.cpus || mem != tc.mem {
			t.Errorf("parseAllotment(%q) = %q %q, want %q %q", tc.args, cpus, mem, tc.cpus, tc.mem)
		}
	}
}

func TestVMFormat(t *testing.T) {
	for _, tc := range []struct {
		info vmInfo
		top  string
		want string
	}{
		{vmInfo{"Docker", "VM", "12", "8G"}, "quantum_backend 35%", "Docker · VM · 8G/12cpu · quantum_backend 35%"},
		{vmInfo{name: "mystery.raw"}, "", "VirtualMachine · mystery.raw"},
		{vmInfo{product: "Lima", name: "Lima"}, "", "Lima"},
		{vmInfo{product: "UTM", name: "Dev", cpus: "4"}, "", "UTM · Dev · 4cpu"},
		{vmInfo{}, "", "VirtualMachine"},
	} {
		if got := tc.info.format(tc.top); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestDockerVirtLabel(t *testing.T) {
	got := dockerVirtLabel("/Applications/Docker.app/Contents/MacOS/com.docker.virtualization --cpus 12 --memoryMiB 8192")
	if want := "Docker · virtualization · 8G/12cpu"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestIsVirtMachine(t *testing.T) {
	if !isVirtMachine("/System/Library/Frameworks/Virtualization.framework/.../com.apple.Virtualization.VirtualMachine") {
		t.Fatal("expected match")
	}
	if isVirtMachine("/Applications/Docker.app/Contents/MacOS/com.docker.virtualization") {
		t.Fatal("docker virt helper is not the XPC VM")
	}
}

func TestAllotmentFindsLauncher(t *testing.T) {
	disk := "/Users/x/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw"
	procs := procsOf(
		"/bin/zsh",
		"/Applications/Docker.app/Contents/MacOS/com.docker.virtualization --cpus 6 --memoryMiB 4096",
	)
	if cpus, mem := allotment(procs, disk, "Docker"); cpus != "6" || mem != "4G" {
		t.Errorf("got %q %q", cpus, mem)
	}
	procs = procsOf("/usr/bin/other", "vz-launcher --disk "+filepath.Join("/x", "disk.img")+" --cpus 2 --memory 2048")
	if cpus, mem := allotment(procs, "/x/disk.img", "UTM"); cpus != "2" || mem != "2G" {
		t.Errorf("matching by disk path: got %q %q", cpus, mem)
	}
}

func procsOf(args ...string) []sample.Proc {
	procs := make([]sample.Proc, len(args))
	for i, a := range args {
		procs[i] = sample.Proc{PID: i + 1, Args: a}
	}
	return procs
}
