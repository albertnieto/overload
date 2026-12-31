package label

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/albertnieto/overload/internal/sample"
)

func noCwd() string { return "" }

func TestCommand(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		// plain binaries: name plus up to two short arguments
		{"/usr/bin/find . -name x", "find . x"},
		{"/sbin/launchd", "launchd"},
		{"/usr/sbin/cfprefsd agent", "cfprefsd agent"},
		{"/bin/sleep 100", "sleep 100"},
		// opaque long blobs are dropped
		{"/usr/libexec/foo " + strings.Repeat("A", 60), "foo"},
		// bundles
		{"/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder", "Finder"},
		{"/Applications/Cursor.app/Contents/Frameworks/Cursor Helper (Renderer).app/Contents/MacOS/Cursor Helper (Renderer) --type=renderer", "Cursor · renderer"},
		{"/Applications/Cursor.app/Contents/Frameworks/Cursor Helper (GPU).app/Contents/MacOS/Cursor Helper (GPU) --type=gpu-process", "Cursor · gpu"},
		{"Cursor Helper (Plugin): extension-host demo-project [1-2]", "Cursor · demo-project"},
		// interpreters
		{"python3 -m pytest tests", "pytest · tests"},
		{"/usr/bin/python3 -c import numpy.linalg; print(1)", "python3 -c numpy.linalg"},
		{"/usr/bin/python3 -c print(1)", "python3 -c"},
		{"bash", "bash"},
		{"node", "node"},
		{"sh -c /usr/bin/find . -name x", "find . x"},
		{"", ""},
	} {
		if got := Command(tc.args, noCwd); got != tc.want {
			t.Errorf("Command(%q)\n got %q\nwant %q", tc.args, got, tc.want)
		}
	}
}

func TestCommandScriptContext(t *testing.T) {
	// A script inside a git repo is labeled by the repo, and --out by its last two elements.
	repo := t.TempDir()
	mkdirAll(t, repo+"/.git", repo+"/src")
	t.Setenv("HOME", t.TempDir()) // so the repo is "below $HOME"-agnostic: only $HOME itself is excluded
	got := Command("python3 "+repo+"/src/train.py --out /data/runs/exp1", noCwd)
	base := repo[strings.LastIndex(repo, "/")+1:]
	if want := "train.py · " + base + " · runs/exp1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Relative scripts resolve through the working directory.
	got = Command("python3 src/train.py", func() string { return repo })
	if want := "train.py · " + base; got != want {
		t.Errorf("relative: got %q, want %q", got, want)
	}
}

// Without a script, the working directory names what the interpreter is doing.
func TestCommandUsesWorkingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "myproj")
	mkdirAll(t, dir)
	if got, want := Command("bash", func() string { return dir }), "bash · myproj"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSplitCmdHandlesSpacesInPaths(t *testing.T) {
	dir := t.TempDir() + "/Some App.app/Contents/MacOS"
	mkdirAll(t, dir)
	writeFile(t, dir+"/Some App")
	exe, rest := splitCmd(dir + "/Some App --flag value")
	if exe != dir+"/Some App" || len(rest) != 2 || rest[0] != "--flag" {
		t.Errorf("got %q %q", exe, rest)
	}
	if got := Command(dir+"/Some App --type=gpu-process", noCwd); got != "Some App · gpu" {
		t.Errorf("got %q", got)
	}
}

func TestLabelerCachesByPidAndArgs(t *testing.T) {
	l := New()
	p := sample.Proc{PID: 7, Args: "/bin/sleep 100"}
	if got := l.Label(p); got != "sleep 100" {
		t.Fatalf("got %q", got)
	}
	p.Args = "/bin/sleep 200" // pid reused by another command
	if got := l.Label(p); got != "sleep 200" {
		t.Fatalf("stale label after args changed: %q", got)
	}
	l.Observe(nil) // pid 7 is gone
	if len(l.plain) != 0 {
		t.Errorf("dead pid not forgotten: %v", l.plain)
	}
}

func TestLabelerDockerHelper(t *testing.T) {
	l := New()
	p := sample.Proc{PID: 1, Args: "/Applications/Docker.app/Contents/MacOS/com.docker.virtualization --cpus 12 --memoryMiB 8192"}
	if got, want := l.Label(p), "Docker · virtualization · 8G/12cpu"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// An unknown VM shows a placeholder at once; resolution happens in the
// background and never blocks Label.
func TestLabelerVMDoesNotBlock(t *testing.T) {
	l := New()
	p := sample.Proc{PID: 1, Args: "/System/Library/Frameworks/Virtualization.framework/Versions/A/XPCServices/com.apple.Virtualization.VirtualMachine.xpc/Contents/MacOS/com.apple.Virtualization.VirtualMachine"}
	l.Observe([]sample.Proc{p})
	if got := l.Label(p); got != "VirtualMachine" && !strings.HasPrefix(got, "VirtualMachine") {
		t.Errorf("got %q, want a placeholder", got)
	}
	l.Wait(testWait) // pid 1 (launchd) has no VM files; lookup must still finish
}

func FuzzCommand(f *testing.F) {
	for _, s := range []string{
		"/usr/bin/python3 -c import os\\012print(1)", "node", "sh -c sh -c sh -c x", "-c", "python -m",
		"/Applications/A B.app/Contents/MacOS/A B --type=x", "x extension-host y [1]",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, args string) {
		if len(args) > 2000 {
			t.Skip()
		}
		Command(args, noCwd)
	})
}

func BenchmarkCommand(b *testing.B) {
	const args = "/opt/homebrew/bin/python3.12 /Users/x/work/model/train.py --out runs/exp42 --epochs 10"
	for b.Loop() {
		Command(args, noCwd)
	}
}
