//go:build darwin

package disk

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// scanner reads directories without leaving one filesystem, following
// symlinks, or entering folders that sync to the cloud or hold the Trash.
type scanner struct {
	home  string
	dev   int32
	skip  map[string]bool
	files atomic.Int64
}

func newScanner(root, home string) (*scanner, error) {
	st, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	return &scanner{
		home: home,
		dev:  st.Sys().(*syscall.Stat_t).Dev,
		skip: map[string]bool{
			filepath.Join(home, ".Trash"):                   true,
			filepath.Join(home, "Library/CloudStorage"):     true,
			filepath.Join(home, "Library/Mobile Documents"): true,
		},
	}, nil
}

// entries reads the direct children of dir.
func (s *scanner) entries(dir string) *Node {
	nd := &Node{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if s.skip[p] || (dir == s.home && strings.HasPrefix(e.Name(), "OneDrive")) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		st := fi.Sys().(*syscall.Stat_t)
		if st.Dev != s.dev {
			continue
		}
		size := st.Blocks * 512
		nd.Bytes += size
		s.files.Add(1)
		switch {
		case fi.IsDir():
			nd.Kids = append(nd.Kids, e.Name())
		case size >= BigFile:
			nd.Big = append(nd.Big, Hit{p, size})
		}
	}
	return nd
}

// Scan reads the whole tree below root and returns it with the number of
// entries seen. progress, if set, is called about ten times a second with the
// running count. Directories are read concurrently.
func Scan(root, home string, progress func(files int64)) (Tree, int64, error) {
	s, err := newScanner(root, home)
	if err != nil {
		return nil, 0, err
	}
	if progress != nil {
		done := make(chan struct{})
		defer close(done)
		go func() {
			t := time.NewTicker(100 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					progress(s.files.Load())
				}
			}
		}()
	}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		tree  = Tree{}
		slots = make(chan struct{}, 64) // bounds the number of concurrent readers
	)
	var walk func(dir string)
	walk = func(dir string) {
		nd := s.entries(dir)
		mu.Lock()
		tree[dir] = nd
		mu.Unlock()
		for _, k := range nd.Kids {
			p := filepath.Join(dir, k)
			select {
			case slots <- struct{}{}:
				wg.Go(func() { defer func() { <-slots }(); walk(p) })
			default:
				walk(p)
			}
		}
	}
	walk(root)
	wg.Wait()
	return tree, s.files.Load(), nil
}

// Size is the allocated size of the file or directory at p, 0 if it is a
// symlink or missing.
func Size(p, home string) int64 {
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return 0
	}
	if !fi.IsDir() {
		return fi.Sys().(*syscall.Stat_t).Blocks * 512
	}
	tree, _, err := Scan(p, home, nil)
	if err != nil {
		return 0
	}
	return tree.Total(p)
}
