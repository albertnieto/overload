//go:build darwin

package disk

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// sandbox returns a resolved temp dir (FSEvents reports real paths, and
// macOS temp dirs live behind the /var → /private/var symlink) and points
// $HOME at a separate one so caches never touch the real home.
func sandbox(t *testing.T) (root, home string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	return root, home
}

func write(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	root, home := sandbox(t)
	write(t, root+"/a/one.bin", 1<<20)
	write(t, root+"/a/b/two.bin", 2<<20)
	write(t, root+"/c/tiny", 10)
	if err := os.Symlink(root+"/a", root+"/link"); err != nil {
		t.Fatal(err)
	}

	tree, files, err := Scan(root, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	// root, a, a/b, c
	if len(tree) != 4 {
		t.Errorf("scanned %d dirs, want 4: %v", len(tree), slices.Sorted(keys(tree)))
	}
	if tree[root+"/link"] != nil {
		t.Error("symlinks must not be followed")
	}
	if files < 6 {
		t.Errorf("files = %d, want at least 6 entries", files)
	}
	a, b, c := tree.Total(root+"/a"), tree.Total(root+"/a/b"), tree.Total(root+"/c")
	if b < 2<<20 || a < b+1<<20 || c > 1<<20 {
		t.Errorf("totals a=%d b=%d c=%d are implausible", a, b, c)
	}
	if got := tree.Total(root); got < a+c {
		t.Errorf("root total %d must cover its children (%d + %d)", got, a, c)
	}
	folders := tree.Folders(root)
	if len(folders) != 2 {
		t.Fatalf("folders = %v, want a and c (the symlink is not a folder)", folders)
	}
	if tree.Total(root+"/missing") != 0 || tree.Folders(root+"/missing") != nil {
		t.Error("unknown dirs must read as empty")
	}
}

func TestScanListsBigFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a 51 MB file")
	}
	root, home := sandbox(t)
	write(t, root+"/x/huge.bin", BigFile+1<<20)
	write(t, root+"/x/small.bin", 1<<20)
	tree, _, err := Scan(root, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	big := tree.BigFiles(root)
	if len(big) != 1 || big[0].Path != root+"/x/huge.bin" || big[0].Size < BigFile {
		t.Errorf("big files = %v", big)
	}
	if got := Size(root+"/x/huge.bin", home); got != big[0].Size {
		t.Errorf("Size(file) = %d, want %d", got, big[0].Size)
	}
}

func TestScanSkipsTrashAndCloudFolders(t *testing.T) {
	_, home := sandbox(t)
	write(t, home+"/.Trash/old.bin", 1<<20)
	write(t, home+"/Library/CloudStorage/Drive/x.bin", 1<<20)
	write(t, home+"/OneDrive - Corp/y.bin", 1<<20)
	write(t, home+"/Documents/keep.bin", 1<<20)
	tree, _, err := Scan(home, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/.Trash", "/Library/CloudStorage", "/OneDrive - Corp"} {
		if tree[home+p] != nil {
			t.Errorf("%s must be skipped", p)
		}
	}
	if tree[home+"/Documents"] == nil {
		t.Error("Documents must be scanned")
	}
}

func TestScanMissingRoot(t *testing.T) {
	_, home := sandbox(t)
	if _, _, err := Scan(home+"/nope", home, nil); err == nil {
		t.Error("want an error for a missing root")
	}
}

func TestScanReportsProgress(t *testing.T) {
	root, home := sandbox(t)
	for i := range 300 {
		write(t, filepath.Join(root, "d", string(rune('a'+i%26)), string(rune('A'+i/26))), 1)
	}
	var last int64
	if _, _, err := Scan(root, home, func(n int64) { last = n }); err != nil {
		t.Fatal(err)
	}
	_ = last // the ticker may not fire on a fast scan; this only has to be race-free
}

func TestSizeOfMissingAndSymlink(t *testing.T) {
	root, home := sandbox(t)
	write(t, root+"/f", 1<<20)
	if err := os.Symlink(root+"/f", root+"/l"); err != nil {
		t.Fatal(err)
	}
	if Size(root+"/nope", home) != 0 || Size(root+"/l", home) != 0 {
		t.Error("missing paths and symlinks have size 0")
	}
	if Size(root, home) < 1<<20 {
		t.Error("directory size must include its files")
	}
}

func TestUpdate(t *testing.T) {
	root, home := sandbox(t)
	write(t, root+"/keep/k.bin", 1<<20)
	write(t, root+"/gone/g.bin", 1<<20)
	write(t, root+"/grow/g.bin", 1<<20)
	write(t, root+"/deep/sub/d.bin", 1<<20)
	tree, _, err := Scan(root, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	before := tree.Total(root)

	if err := os.RemoveAll(root + "/gone"); err != nil {
		t.Fatal(err)
	}
	write(t, root+"/grow/more.bin", 4<<20)
	write(t, root+"/added/new/n.bin", 1<<20) // a whole new subtree under a changed dir
	write(t, root+"/deep/sub/d2.bin", 2<<20)
	_ = os.RemoveAll(root + "/keep") // reported both as changed and gone

	changed := []string{root, root + "/gone", root + "/grow", root + "/keep", "/elsewhere", root + "/untracked"}
	n := tree.update(root, home, changed, []string{root + "/deep"}, nil)
	// root (which also forgets gone and keep), grow and deep; the rest are unknown or outside root
	if n != 3 {
		t.Errorf("updated %d dirs, want 3", n)
	}
	for _, p := range []string{"/gone", "/keep"} {
		if tree[root+p] != nil {
			t.Errorf("%s should be forgotten", p)
		}
	}
	for _, p := range []string{"/added", "/added/new", "/deep/sub"} {
		if tree[root+p] == nil {
			t.Errorf("%s should be scanned", p)
		}
	}

	want, _, err := Scan(root, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, exp := tree.Total(root), want.Total(root); got != exp {
		t.Errorf("incremental total %d != fresh scan %d (was %d)", got, exp, before)
	}
	if len(tree) != len(want) {
		t.Errorf("incremental tree has %d dirs, fresh scan %d", len(tree), len(want))
	}
}

func TestCacheRoundTrip(t *testing.T) {
	root, home := sandbox(t)
	write(t, root+"/sub/f", 1<<20)
	tree, _, _ := Scan(root, home, nil)
	saveCache(cacheFile{Root: root, Event: 42, Nodes: tree})

	got := loadCache(root, home)
	if got == nil || got.Event != 42 || got.Root != root || got.Total() != tree.Total(root) {
		t.Fatalf("round trip failed: %+v", got)
	}
	// a sub-directory can be answered from the cache of its parent
	if sub := loadCache(root+"/sub", root); sub == nil || sub.Root != root {
		t.Errorf("parent cache not used: %+v", sub)
	}
	if loadCache(root+"/missing", home) != nil {
		t.Error("a root the cache doesn't know must miss")
	}
	info, err := os.Stat(filepath.Dir(cachePath(root)))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("cache dir must be private: %v %v", info, err)
	}
}

func (c *cacheFile) Total() int64 { return c.Nodes.Total(c.Root) }

func TestCacheIgnoresOtherVersionsAndGarbage(t *testing.T) {
	root, home := sandbox(t)
	write(t, root+"/f", 1)
	tree, _, _ := Scan(root, home, nil)
	saveCache(cacheFile{Root: root, Nodes: tree})
	path := cachePath(root)

	if err := os.WriteFile(path, []byte("not gob"), 0o600); err != nil {
		t.Fatal(err)
	}
	if loadCache(root, home) != nil {
		t.Error("garbage must be ignored")
	}
	_ = os.Remove(path)
	if loadCache(root, home) != nil {
		t.Error("missing cache must miss")
	}
}

func TestLoadFullThenIncremental(t *testing.T) {
	root, home := sandbox(t)
	write(t, root+"/a/f.bin", 1<<20)

	first, err := Load(root, home, false, nil)
	if err != nil || !first.Full || first.Files < 2 {
		t.Fatalf("first load: %+v %v", first, err)
	}
	write(t, root+"/a/g.bin", 3<<20)
	want := first.Tree.Total(root) + 3<<20

	// The FSEvents journal lags the filesystem by a moment, so allow a few tries.
	var second Result
	for range 20 {
		if second, err = Load(root, home, false, nil); err != nil {
			t.Fatal(err)
		}
		if second.Tree.Total(root) >= want {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if second.Full {
		t.Skip("FSEvents asked for a full rescan; nothing incremental to verify here")
	}
	if got := second.Tree.Total(root); got < want {
		t.Errorf("incremental update missed the new file: total %d, want at least %d", got, want)
	}

	forced, err := Load(root, home, true, nil)
	if err != nil || !forced.Full {
		t.Errorf("force must rescan: %+v %v", forced, err)
	}
	if _, err := Load(root+"/missing", home, false, nil); err == nil {
		t.Error("want an error for a missing root")
	}
}

func TestFormatting(t *testing.T) {
	for _, tc := range []struct {
		b    int64
		want string
	}{
		{0, "0K"}, {1023, "1K"}, {2048, "2K"}, {1 << 20, "1M"}, {1500 << 10, "1M"},
		{1 << 30, "1.0G"}, {3 << 29, "1.5G"},
	} {
		if got := Human(tc.b); got != tc.want {
			t.Errorf("Human(%d) = %q, want %q", tc.b, got, tc.want)
		}
	}
	for _, tc := range []struct{ p, want string }{
		{"/Users/x/Projects/a", "~/Projects/a"},
		{"/Users/x", "~"},
		{"/Users/xavier/a", "/Users/xavier/a"},
		{"/opt/a", "/opt/a"},
	} {
		if got := Tilde(tc.p, "/Users/x"); got != tc.want {
			t.Errorf("Tilde(%q) = %q, want %q", tc.p, got, tc.want)
		}
	}
	if total, free := Volume(); total == 0 || free > total {
		t.Errorf("Volume() = %d, %d", total, free)
	}
}

func keys[K comparable, V any](m map[K]V) func(yield func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func BenchmarkScan(b *testing.B) {
	root := b.TempDir()
	for i := range 20 {
		for j := range 20 {
			dir := filepath.Join(root, string(rune('a'+i)), string(rune('a'+j)))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				b.Fatal(err)
			}
			for k := range 10 {
				_ = os.WriteFile(filepath.Join(dir, string(rune('0'+k))), []byte("x"), 0o644)
			}
		}
	}
	for b.Loop() {
		if _, _, err := Scan(root, root, nil); err != nil {
			b.Fatal(err)
		}
	}
}
