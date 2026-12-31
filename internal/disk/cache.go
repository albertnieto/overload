//go:build darwin

package disk

import (
	"encoding/gob"
	"encoding/hex"
	"hash/fnv"
	"os"
	"path/filepath"
)

// cacheVersion must change whenever the cached Tree's meaning does.
const cacheVersion = 2

// cacheFile is a scan plus the FSEvents id it was taken at, so the next run
// only has to re-read what changed since.
type cacheFile struct {
	Version int
	Root    string
	Event   uint64
	Nodes   Tree
}

func cachePath(root string) string {
	h := fnv.New64a()
	h.Write([]byte(root))
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "overload", "disk-"+hex.EncodeToString(h.Sum(nil))+".gob")
}

// loadCache prefers a cache of root itself, then the home cache if it covers root.
func loadCache(root, home string) *cacheFile {
	for _, r := range []string{root, home} {
		f, err := os.Open(cachePath(r))
		if err != nil {
			continue
		}
		var c cacheFile
		err = gob.NewDecoder(f).Decode(&c)
		_ = f.Close()
		if err == nil && c.Version == cacheVersion && c.Nodes[root] != nil && within(root, c.Root) {
			return &c
		}
	}
	return nil
}

// saveCache writes atomically and privately: it lists the user's folders.
// Failing to cache is harmless, the next run just rescans.
func saveCache(c cacheFile) {
	c.Version = cacheVersion
	path := cachePath(c.Root)
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "disk-*.gob")
	if err != nil {
		return
	}
	if err := gob.NewEncoder(tmp).Encode(c); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return
	}
	if tmp.Close() != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
	}
}
