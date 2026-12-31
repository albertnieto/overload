//go:build darwin

package main

import (
	"fmt"
	"path/filepath"

	"github.com/albertnieto/overload/internal/disk"
	"github.com/albertnieto/overload/internal/term"
	"github.com/albertnieto/overload/internal/trash"
)

func trashCmd(args []string) error {
	if len(args) == 0 {
		return usageError("trash needs at least one path")
	}
	if err := refuseRoot("trash"); err != nil {
		return err
	}
	h, err := home()
	if err != nil {
		return err
	}

	var ok []string
	var sum int64
	for _, a := range args {
		p, err := filepath.Abs(expand(a, h))
		if err == nil {
			err = trash.Check(p, h, trash.UserFiles)
		}
		if err != nil {
			fmt.Println(term.Paint(term.Red, "refuse "+disk.Tilde(p, h)+": "+err.Error()))
			continue
		}
		s := disk.Size(p, h)
		fmt.Printf("%8s  %s\n", disk.Human(s), disk.Tilde(p, h))
		ok, sum = append(ok, p), sum+s
	}
	if len(ok) == 0 || !confirm(fmt.Sprintf("move %d items (%s) to Trash?", len(ok), disk.Human(sum))) {
		return nil
	}
	for _, p := range ok {
		if _, err := trash.Move(p, h, trash.UserFiles); err != nil {
			fmt.Println(term.Paint(term.Red, "skip "+disk.Tilde(p, h)+": "+err.Error()))
			continue
		}
		fmt.Println(term.Paint(term.Dim, "trashed ") + disk.Tilde(p, h))
	}
	fmt.Println(term.Paint(term.Dim, "in Trash — empty it in Finder to free the space"))
	return nil
}
