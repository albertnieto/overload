//go:build darwin

package main

import (
	"bufio"
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/albertnieto/overload/internal/disk"
	"github.com/albertnieto/overload/internal/term"
	"github.com/albertnieto/overload/internal/trash"
)

// stdin is shared by every prompt so buffered input is never lost.
var stdin = bufio.NewReader(os.Stdin)

func ask(q string) string {
	fmt.Print(q + " ")
	s, _ := stdin.ReadString('\n')
	return strings.TrimSpace(s)
}

func confirm(q string) bool { return strings.EqualFold(ask(q+" [y/N]"), "y") }

func cleanCmd(args []string) error {
	if len(args) > 0 {
		return usageError(fmt.Sprintf("clean takes no arguments, got %q", args[0]))
	}
	if err := refuseRoot("clean"); err != nil {
		return err
	}
	h, err := home()
	if err != nil {
		return err
	}

	type item struct {
		trash.Cache
		path string
		size int64
	}
	found := make([]item, len(trash.Caches))
	var wg sync.WaitGroup
	for i, c := range trash.Caches {
		wg.Go(func() {
			p := filepath.Join(h, c.Rel)
			found[i] = item{c, p, disk.Size(p, h)}
		})
	}
	wg.Wait()
	items := slices.DeleteFunc(found, func(it item) bool { return it.size == 0 })
	slices.SortFunc(items, func(a, b item) int { return cmp.Compare(b.size, a.size) })

	for i, it := range items {
		c := term.Fg
		if it.Large {
			c = term.Yellow
		}
		var l term.Line
		fmt.Println(l.Add(term.Dim, fmt.Sprintf("%2d", i+1)).Add(term.Fg, term.LPad(disk.Human(it.size), 8)).
			Gap(2).Add(c, disk.Tilde(it.path, h)).Add(term.Dim, "  "+it.Note).String())
	}
	if s := disk.Size(filepath.Join(h, "Library/Containers/com.docker.docker"), h); s > 0 {
		fmt.Println(term.Paint(term.Faint, fmt.Sprintf("    %6s  docker, not touched; run `docker system prune` yourself", disk.Human(s))))
	}
	if len(items) == 0 || !term.IsTerminal(os.Stdin) {
		return nil
	}

	picked := parsePick(ask("trash which? (e.g. 1 3, a = all, enter = none):"), len(items))
	var sum int64
	for _, i := range picked {
		sum += items[i].size
	}
	if len(picked) == 0 || !confirm(fmt.Sprintf("move %d items (%s) to Trash?", len(picked), disk.Human(sum))) {
		return nil
	}
	var moved []string
	sum = 0
	for _, i := range picked {
		it := items[i]
		dest, err := trash.Move(it.path, h, trash.DevCaches)
		if err != nil {
			fmt.Println(term.Paint(term.Red, "skip "+disk.Tilde(it.path, h)+": "+err.Error()))
			continue
		}
		fmt.Println(term.Paint(term.Dim, "trashed ") + disk.Tilde(it.path, h))
		moved, sum = append(moved, dest), sum+it.size
	}
	if len(moved) > 0 && confirm(fmt.Sprintf("empty these %d from Trash now to free %s?", len(moved), disk.Human(sum))) {
		for _, p := range moved {
			if err := os.RemoveAll(p); err != nil {
				fmt.Println(term.Paint(term.Red, "skip "+disk.Tilde(p, h)+": "+err.Error()))
			}
		}
		fmt.Println(volumeLine())
	}
	return nil
}

// parsePick turns "1 3-4" (or "a" for everything) into zero-based indexes
// below n, sorted and without duplicates. Anything that isn't "N" or "N-M" is
// ignored, so a typo can never select more than was typed.
func parsePick(s string, n int) []int {
	if s == "a" {
		s = "1-" + strconv.Itoa(n)
	}
	seen := map[int]bool{}
	for _, f := range strings.Fields(s) {
		a, b, isRange := strings.Cut(f, "-")
		lo, err := strconv.Atoi(a)
		if err != nil {
			continue
		}
		hi := lo
		if isRange {
			if hi, err = strconv.Atoi(b); err != nil {
				continue
			}
		}
		for k := max(lo, 1); k <= min(hi, n); k++ {
			seen[k-1] = true
		}
	}
	out := make([]int, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
