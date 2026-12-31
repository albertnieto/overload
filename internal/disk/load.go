//go:build darwin

package disk

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// Result is a scanned tree and how it was obtained.
type Result struct {
	Tree    Tree
	Full    bool  // scanned from scratch
	Files   int64 // entries read by a full scan
	Updated int   // directories re-read by an incremental update
}

// Load returns the tree for root: from the cache, brought up to date with
// FSEvents, unless force is set or the cache is missing or unusable, in which
// case it scans from scratch. progress is as in Scan.
func Load(root, home string, force bool, progress func(files int64)) (Result, error) {
	event := currentEventID() // taken before reading, so edits made during a scan are replayed next time
	cache := loadCache(root, home)
	var changed, deep []string
	full := force || cache == nil
	if !full {
		changed, deep, full = changedSince(cache.Root, cache.Event)
	}
	if full {
		tree, files, err := Scan(root, home, progress)
		if err != nil {
			return Result{}, err
		}
		saveCache(cacheFile{Root: root, Event: event, Nodes: tree})
		return Result{Tree: tree, Full: true, Files: files}, nil
	}
	n := cache.Nodes.update(cache.Root, home, changed, deep, progress)
	saveCache(cacheFile{Root: cache.Root, Event: event, Nodes: cache.Nodes})
	return Result{Tree: cache.Nodes, Updated: n}, nil
}

// update re-reads the directories FSEvents reported: changed ones shallowly,
// deep ones (events were coalesced) with their whole subtree. root is the
// directory the tree was scanned from. It returns how many it refreshed.
func (t Tree) update(root, home string, changed, deep []string, progress func(int64)) int {
	s, err := newScanner(root, home)
	if err != nil {
		return 0
	}
	rescan := func(dir string) {
		if sub, _, err := Scan(dir, home, progress); err == nil {
			maps.Copy(t, sub)
		}
	}
	deepSet := set(deep)
	seen := map[string]bool{}
	var n int
	for _, d := range slices.Concat(changed, deep) {
		if seen[d] || s.skip[d] || !within(d, root) || t[d] == nil {
			continue
		}
		seen[d] = true
		n++
		if _, err := os.Lstat(d); err != nil {
			t.remove(d)
			continue
		}
		if deepSet[d] {
			t.remove(d)
			rescan(d)
			continue
		}
		old, fresh := set(t[d].Kids), s.entries(d)
		t[d] = fresh
		now := set(fresh.Kids)
		for k := range old {
			if !now[k] {
				t.remove(filepath.Join(d, k))
			}
		}
		for k := range now {
			if !old[k] {
				rescan(filepath.Join(d, k))
			}
		}
	}
	return n
}

func set(keys []string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}
