package term

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

// IsTerminal reports whether f is a terminal (and not, say, /dev/null).
func IsTerminal(f *os.File) bool {
	var t syscall.Termios
	return ioctl(f.Fd(), syscall.TIOCGETA, unsafe.Pointer(&t)) == nil
}

// Size returns the window size of f, or 100x40 when it isn't a terminal.
func Size(f *os.File) (w, h int) {
	var ws struct{ Row, Col, X, Y uint16 }
	if ioctl(f.Fd(), syscall.TIOCGWINSZ, unsafe.Pointer(&ws)) != nil || ws.Col == 0 {
		return 100, 40
	}
	return int(ws.Col), int(ws.Row)
}

// DetectMode picks the richest color mode out supports, honoring NO_COLOR.
// Terminal.app only does 24-bit from macOS 26 on, hence the 256-color fallback.
func DetectMode(out *os.File) Mode {
	if !IsTerminal(out) || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return Plain
	}
	if ct := os.Getenv("COLORTERM"); strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return TrueColor
	}
	return Color256
}

// MakeRaw turns off line buffering and echo on f (signals stay enabled, so
// Ctrl-C still works) and returns a function that restores the old settings.
func MakeRaw(f *os.File) (restore func(), err error) {
	var old syscall.Termios
	fd := f.Fd()
	if err := ioctl(fd, syscall.TIOCGETA, unsafe.Pointer(&old)); err != nil {
		return nil, err
	}
	raw := old
	raw.Lflag &^= syscall.ICANON | syscall.ECHO
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	if err := ioctl(fd, syscall.TIOCSETA, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	return func() { _ = ioctl(fd, syscall.TIOCSETA, unsafe.Pointer(&old)) }, nil
}
