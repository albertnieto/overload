//go:build darwin

package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/albertnieto/overload/internal/disk"
	"github.com/albertnieto/overload/internal/term"
)

type diskArgs struct {
	root  string // "" means $HOME
	rows  int
	force bool
}

func parseDisk(args []string) (a diskArgs, err error) {
	a.rows = 15
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-r":
			a.force = true
		case arg == "-n":
			if a.rows, err = rowsArg(args, i+1); err != nil {
				return a, err
			}
			i++
		case strings.HasPrefix(arg, "-"):
			return a, usageError(fmt.Sprintf("unknown flag %q", arg))
		default:
			a.root = arg
		}
	}
	return a, nil
}

func diskCmd(args []string) error {
	a, err := parseDisk(args)
	if err != nil {
		return err
	}
	h, err := home()
	if err != nil {
		return err
	}
	root := h
	if a.root != "" {
		if root, err = filepath.Abs(expand(a.root, h)); err != nil {
			return err
		}
		// FSEvents reports real paths, so /tmp must become /private/tmp.
		if root, err = filepath.EvalSymlinks(root); err != nil {
			return err
		}
	}

	var progress func(int64)
	if term.IsTerminal(os.Stderr) {
		progress = func(files int64) { fmt.Fprintf(os.Stderr, "\r\x1b[Kscanning… %d files", files) }
	}
	start := time.Now()
	res, err := disk.Load(root, h, a.force, progress)
	if progress != nil {
		fmt.Fprint(os.Stderr, "\r\x1b[K") // erase the progress line
	}
	if err != nil {
		return err
	}

	footer := fmt.Sprintf("cached · %d dirs updated · %.1fs", res.Updated, time.Since(start).Seconds())
	if res.Full {
		footer = fmt.Sprintf("full scan · %d files · %.1fs", res.Files, time.Since(start).Seconds())
	}
	w, _ := term.Size(os.Stdout)
	fmt.Println(volumeLine())
	printHits("folders", res.Tree.Folders(root), a.rows, true, h, w)
	printHits("files ≥ "+disk.Human(disk.BigFile), res.Tree.BigFiles(root), a.rows, false, h, w)
	fmt.Println("\n" + term.Paint(term.Faint, term.Fit(footer+" · drill down: ol disk <folder> · ol trash <path> · ol clean", w)))
	return nil
}

func printHits(title string, hits []disk.Hit, n int, bars bool, home string, width int) {
	fmt.Println("\n" + term.Paint(term.Accent, title))
	slices.SortFunc(hits, func(a, b disk.Hit) int { return cmp.Compare(b.Size, a.Size) })
	for _, h := range hits[:min(n, len(hits))] {
		var l term.Line
		l.Add(term.Fg, term.LPad(disk.Human(h.Size), 7)).Gap(2)
		if bars {
			l.Bar(float64(h.Size)/float64(max(hits[0].Size, 1)), 12, false).Gap(2)
		}
		fmt.Println(l.Add(term.Dim, term.Fit(disk.Tilde(h.Path, home), width-l.Len())).String())
	}
}

// volumeLine renders the data volume's usage: "disk used 300/460G free 160G ▍▍▍".
func volumeLine() string {
	total, free := disk.Volume()
	const gb = 1 << 30
	f := float64(total-free) / max(float64(total), 1)
	var l term.Line
	l.Add(term.Accent, "disk").Add(term.Dim, "  used ").
		Add(term.Fg, fmt.Sprintf("%.0f/%.0fG", float64(total-free)/gb, float64(total)/gb)).
		Add(term.Dim, "  free ").Add(term.Heat(f), fmt.Sprintf("%.1fG", float64(free)/gb)).
		Gap(2).Bar(f, 20, true)
	return l.String()
}

// expand resolves a leading ~ to the home folder.
func expand(p, home string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return home + p[1:]
	}
	return p
}
