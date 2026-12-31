//go:build darwin

// Package disk finds what is using space. It scans a directory tree into
// per-directory totals, caches the result, and on later runs re-reads only
// the directories FSEvents reports as changed.
package disk

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
)

// BigFile is the size from which a file is listed individually.
const BigFile = 50 << 20

// Hit is a path and its allocated size.
type Hit struct {
	Path string
	Size int64
}

// Node is one directory: only its direct entries, not its subtree.
type Node struct {
	Bytes int64    // allocated bytes of the entries directly inside
	Kids  []string // names of subdirectories
	Big   []Hit    // files of at least BigFile
}

// Tree maps absolute directory paths to their Nodes.
type Tree map[string]*Node

// walk calls fn for dir and every directory below it that the tree knows.
func (t Tree) walk(dir string, fn func(*Node)) {
	n := t[dir]
	if n == nil {
		return
	}
	fn(n)
	for _, k := range n.Kids {
		t.walk(filepath.Join(dir, k), fn)
	}
}

// Total is the allocated size of dir and everything below it.
func (t Tree) Total(dir string) int64 {
	var sum int64
	t.walk(dir, func(n *Node) { sum += n.Bytes })
	return sum
}

// Folders lists the subdirectories of root with their totals.
func (t Tree) Folders(root string) []Hit {
	n := t[root]
	if n == nil {
		return nil
	}
	hits := make([]Hit, len(n.Kids))
	for i, k := range n.Kids {
		p := filepath.Join(root, k)
		hits[i] = Hit{p, t.Total(p)}
	}
	return hits
}

// BigFiles lists every file of at least BigFile below root.
func (t Tree) BigFiles(root string) []Hit {
	var hits []Hit
	t.walk(root, func(n *Node) { hits = append(hits, n.Big...) })
	return hits
}

// remove forgets dir and everything below it.
func (t Tree) remove(dir string) {
	if n := t[dir]; n != nil {
		for _, k := range n.Kids {
			t.remove(filepath.Join(dir, k))
		}
		delete(t, dir)
	}
}

// within reports whether p is root or lies below it.
func within(p, root string) bool { return strings.HasPrefix(p+"/", root+"/") }

// Volume returns the capacity and free bytes of the data volume.
func Volume() (total, free uint64) {
	var s syscall.Statfs_t
	if syscall.Statfs("/System/Volumes/Data", &s) != nil {
		if syscall.Statfs("/", &s) != nil {
			return 0, 0
		}
	}
	return s.Blocks * uint64(s.Bsize), s.Bavail * uint64(s.Bsize)
}

// Human formats a byte count as "1.5G", "320M" or "12K".
func Human(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0fM", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%.0fK", float64(b)/1024)
}

// Tilde abbreviates a path under home to ~/….
func Tilde(p, home string) string {
	if within(p, home) {
		return "~" + p[len(home):]
	}
	return p
}
