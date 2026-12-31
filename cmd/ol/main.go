//go:build darwin

// Command ol shows what is loading your Mac, finds what fills its disk, and
// safely trashes dev caches.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/albertnieto/overload/internal/term"
)

const help = `ol — what's loading your Mac

  ol                   live view, 1s refresh
  ol zen | panels      other looks (dense is default)
  ol cpu | ram | gpu   sort / focus by metric
  ol -1                print once and exit
  ol -n N              rows (per section)
  ol disk [path]       biggest folders and files (read-only, cached)
  ol disk -r           force full rescan (ignore cache)
  ol disk -n N         rows per list (default 15)
  ol clean             trash allowlisted dev caches
  ol trash <path>...   move your own files to Trash (never logs, ~/Library, security)
  ol version           print the version

  Apple VMs (Virtualization.VirtualMachine) are labeled via open disks:
  Docker / UTM / Lima / OrbStack · size/cpus · busiest container when Docker.

  keys  c r g a  metric · s style · q quit
`

// version is set at release time with -ldflags "-X main.version=…".
var version = "dev"

// usageError marks a mistake in how ol was invoked, as opposed to a failure.
type usageError string

func (e usageError) Error() string { return string(e) }

var errHelp = errors.New("help requested")

func main() {
	term.SetMode(term.DetectMode(os.Stdout))
	err := run(os.Args[1:])
	var usage usageError
	switch {
	case err == nil:
	case errors.Is(err, errHelp):
		fmt.Print(help)
	case errors.As(err, &usage):
		fmt.Fprintf(os.Stderr, "ol: %v\nTry 'ol help'.\n", usage)
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "ol:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch rest := args[1:]; args[0] {
		case "disk":
			return diskCmd(rest)
		case "clean":
			return cleanCmd(rest)
		case "trash":
			return trashCmd(rest)
		case "version", "-V", "--version":
			fmt.Println("ol", buildVersion())
			return nil
		case "help", "-h", "--help":
			return errHelp
		}
	}
	return topCmd(args)
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version // go install …@vX.Y.Z
	}
	return version
}

func home() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("can't find your home folder: %w", err)
	}
	return h, nil
}

// refuseRoot guards commands that move files: root's $HOME is not the user's.
func refuseRoot(cmd string) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("%s: refusing to run as root", cmd)
	}
	return nil
}
