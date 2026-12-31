package trash

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckPath(t *testing.T) {
	const home = "/Users/test"
	j := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }

	for _, tc := range []struct {
		name  string
		path  string
		scope Scope
		ok    bool
	}{
		// user files
		{"file in Downloads", j("Downloads", "x.iso"), UserFiles, true},
		{"file in Documents", j("Documents", "file.zip"), UserFiles, true},
		{"Downloads itself", j("Downloads"), UserFiles, false},
		{"Documents itself", j("Documents"), UserFiles, false},
		{"home itself", home, UserFiles, false},
		{"hidden folder in home", j(".cache"), UserFiles, false},
		{"ssh keys", j(".ssh"), UserFiles, false},
		{"anything under ~/Library", j("Library", "Caches", "pip"), UserFiles, false},
		{"logs by name", j("Projects", "foo", "app.log"), UserFiles, false},
		{"outside home", "/var/log", UserFiles, false},
		{"parent traversal", j("..", "other"), UserFiles, false},
		{"sibling with the home prefix", "/Users/test2/file", UserFiles, false},
		{"EDR agent dir", j("Downloads", "CrowdStrike", "x"), UserFiles, false},
		{"case-insensitive match", j("Downloads", "MyKeychain.db"), UserFiles, false},
		// dev caches
		{"pip cache", j(".cache", "pip"), DevCaches, true},
		{"pip cache in Library", j("Library", "Caches", "pip"), DevCaches, true},
		{"go build cache", j("Library", "Caches", "go-build"), DevCaches, true},
		{"nested go cache", j("go", "pkg", "mod", "cache", "download"), DevCaches, true},
		{"not on the allowlist", j("Downloads", "x.iso"), DevCaches, false},
		{"parent of a cache", j(".cache"), DevCaches, false},
		{"child of a cache", j(".cache", "pip", "wheels"), DevCaches, false},
		{"other app cache", j("Library", "Caches", "PanGPS"), DevCaches, false},
		{"logs", j("Library", "Logs", "x"), DevCaches, false},
	} {
		err := checkPath(tc.path, home, tc.scope)
		if tc.ok && err != nil {
			t.Errorf("%s: want allow, got %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: want refuse", tc.name)
		}
	}
}

// Every allowlisted cache must itself pass the safety check, or `ol clean`
// would list entries it could never trash.
func TestAllowlistIsSelfConsistent(t *testing.T) {
	for _, c := range Caches {
		if err := checkPath(filepath.Join("/Users/test", c.Rel), "/Users/test", DevCaches); err != nil {
			t.Errorf("%s: %v", c.Rel, err)
		}
	}
}

func fixtureHome(t *testing.T) string {
	t.Helper()
	h, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"Library/Logs", "Downloads", ".Trash"} {
		if err := os.MkdirAll(filepath.Join(h, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckResolvesSymlinkedParent(t *testing.T) {
	h := fixtureHome(t)
	touch(t, h+"/Library/Logs/agent.txt")
	touch(t, h+"/Downloads/big.iso")
	if err := os.Symlink(h+"/Library/Logs", h+"/Downloads/innocent"); err != nil {
		t.Fatal(err)
	}

	if err := Check(h+"/Downloads/big.iso", h, UserFiles); err != nil {
		t.Errorf("want allow: %v", err)
	}
	if err := Check(h+"/Downloads/innocent/agent.txt", h, UserFiles); err == nil {
		t.Error("want refuse: the symlinked parent points into ~/Library/Logs")
	}
	if err := Check(h+"/Downloads/missing.iso", h, UserFiles); err == nil {
		t.Error("want an error for a missing path")
	}
}

// A home that is itself reached through a symlink (macOS temp dirs, or a home
// folder on another volume) must still work, and still protect its contents.
func TestCheckWithSymlinkedHome(t *testing.T) {
	real := fixtureHome(t)
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(real+"/.cache/pip", 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, real+"/Downloads/a.iso")
	touch(t, real+"/Library/Logs/agent.txt")

	if err := Check(link+"/.cache/pip", link, DevCaches); err != nil {
		t.Errorf("allowlisted cache via symlinked home: %v", err)
	}
	if err := Check(link+"/Downloads/a.iso", link, UserFiles); err != nil {
		t.Errorf("user file via symlinked home: %v", err)
	}
	if err := Check(link+"/Library/Logs/agent.txt", link, UserFiles); err == nil {
		t.Error("~/Library must stay off-limits through a symlinked home")
	}
	if err := Check(link+"/Downloads", link, UserFiles); err == nil {
		t.Error("top-level folders must stay protected through a symlinked home")
	}
}

func TestMoveAndNameCollisions(t *testing.T) {
	h := fixtureHome(t)
	var dests []string
	for range 3 {
		touch(t, h+"/Downloads/a.zip")
		dest, err := Move(h+"/Downloads/a.zip", h, UserFiles)
		if err != nil {
			t.Fatal(err)
		}
		dests = append(dests, dest)
	}
	want := []string{h + "/.Trash/a.zip", h + "/.Trash/a.zip 2", h + "/.Trash/a.zip 3"}
	for i := range want {
		if dests[i] != want[i] {
			t.Errorf("dest %d = %q, want %q", i, dests[i], want[i])
		}
		if _, err := os.Stat(dests[i]); err != nil {
			t.Errorf("%s not in Trash: %v", dests[i], err)
		}
	}
	if _, err := os.Stat(h + "/Downloads/a.zip"); !os.IsNotExist(err) {
		t.Error("original must be gone")
	}
}

func TestMoveCreatesMissingTrash(t *testing.T) {
	h := fixtureHome(t)
	if err := os.Remove(h + "/.Trash"); err != nil {
		t.Fatal(err)
	}
	touch(t, h+"/Downloads/a.zip")
	dest, err := Move(h+"/Downloads/a.zip", h, UserFiles)
	if err != nil || dest != h+"/.Trash/a.zip" {
		t.Fatalf("got %q, %v", dest, err)
	}
}

func TestMoveRefusesAndLeavesFilesAlone(t *testing.T) {
	h := fixtureHome(t)
	touch(t, h+"/Library/Logs/agent.txt")
	touch(t, h+"/Downloads/x.log")
	for _, p := range []string{h + "/Library/Logs/agent.txt", h + "/Downloads/x.log", h + "/Downloads", "/etc/hosts"} {
		if _, err := Move(p, h, UserFiles); err == nil {
			t.Errorf("Move(%s) must be refused", p)
		}
	}
	for _, p := range []string{h + "/Library/Logs/agent.txt", h + "/Downloads/x.log"} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must be untouched: %v", p, err)
		}
	}
	entries, _ := os.ReadDir(h + "/.Trash")
	if len(entries) != 0 {
		t.Errorf("Trash must stay empty, has %d entries", len(entries))
	}
}

func TestMoveCacheOnlyViaAllowlist(t *testing.T) {
	h := fixtureHome(t)
	if err := os.MkdirAll(h+"/.cache/pip", 0o755); err != nil {
		t.Fatal(err)
	}
	touch(t, h+"/.cache/pip/wheel")
	touch(t, h+"/Downloads/keep.iso")
	if _, err := Move(h+"/Downloads/keep.iso", h, DevCaches); err == nil {
		t.Error("a non-cache path must be refused in DevCaches scope")
	}
	if _, err := Move(h+"/.cache/pip", h, DevCaches); err != nil {
		t.Errorf("pip cache must move: %v", err)
	}
}

func FuzzCheckPath(f *testing.F) {
	f.Add("/Users/test/Downloads/x", uint8(0))
	f.Add("/Users/test/.cache/pip", uint8(1))
	f.Fuzz(func(t *testing.T, p string, scope uint8) {
		err := checkPath(p, "/Users/test", Scope(scope%2))
		if err != nil {
			return
		}
		// Whatever is allowed must live strictly below home, and not in a protected place.
		rel, rerr := filepath.Rel("/Users/test", filepath.Clean(p))
		if rerr != nil || rel == "." || rel == ".." || len(rel) > 2 && rel[:3] == "../" {
			t.Fatalf("allowed %q which is not below home", p)
		}
	})
}
