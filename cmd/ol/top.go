//go:build darwin

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/albertnieto/overload/internal/label"
	"github.com/albertnieto/overload/internal/sample"
	"github.com/albertnieto/overload/internal/term"
	"github.com/albertnieto/overload/internal/view"
)

// historyLen is how many 1s CPU readings the sparkline keeps.
const historyLen = 60

// parseTop reads the arguments of the process view. Words and flags can come
// in any order: `ol ram zen -n 10`.
func parseTop(args []string) (o view.Options, once bool, err error) {
	o = view.Options{Style: view.Dense, Metric: view.All}
	for i := 0; i < len(args); i++ {
		a := args[i]
		m, isMetric := view.ParseMetric(a)
		s, isStyle := view.ParseStyle(a)
		switch {
		case isMetric:
			o.Metric = m
		case isStyle:
			o.Style = s
		case a == "-1":
			once = true
		case a == "-n":
			if o.Rows, err = rowsArg(args, i+1); err != nil {
				return o, false, err
			}
			i++
		default:
			return o, false, usageError(fmt.Sprintf("unknown argument %q", a))
		}
	}
	return o, once, nil
}

// rowsArg reads the positive number after a -n flag.
func rowsArg(args []string, i int) (int, error) {
	if i >= len(args) {
		return 0, usageError("-n needs a number")
	}
	n, err := strconv.Atoi(args[i])
	if err != nil || n < 1 {
		return 0, usageError(fmt.Sprintf("invalid row count %q", args[i]))
	}
	return n, nil
}

func topCmd(args []string) error {
	o, once, err := parseTop(args)
	if err != nil {
		return err
	}
	// A live view needs a terminal on both ends; otherwise print one frame.
	if once || !term.IsTerminal(os.Stdin) || !term.IsTerminal(os.Stdout) {
		return snapshot(o)
	}
	return live(o)
}

// session is the state shared by the one-shot and live views.
type session struct {
	sampler interface {
		Sample(context.Context) (sample.Snapshot, error)
	}
	labeler *label.Labeler
	history []float64
}

// newSession reads the real machine, or synthetic data when OL_DEMO is set
// (for recordings and screenshots that must not show real processes).
func newSession() *session {
	s := &session{labeler: label.New()}
	if os.Getenv("OL_DEMO") != "" {
		s.sampler = sample.NewDemo()
	} else {
		s.sampler = sample.New()
	}
	return s
}

func (s *session) sample(ctx context.Context) (sample.Snapshot, error) {
	snap, err := s.sampler.Sample(ctx)
	if err != nil {
		return snap, err
	}
	s.labeler.Observe(snap.Procs)
	if s.history = append(s.history, snap.Stats.CPU); len(s.history) > historyLen {
		s.history = slices.Delete(s.history, 0, 1)
	}
	return snap, nil
}

func (s *session) frame(o view.Options, snap sample.Snapshot, live bool) []string {
	w, h := term.Size(os.Stdout)
	return view.Render(o, view.Input{
		Snap: snap, History: s.history, Label: s.labeler.Label,
		Width: w, Height: h, Now: time.Now(), Live: live,
	})
}

// snapshot prints one frame. GPU % is a delta between two samples and VM
// labels need a moment to resolve, so it takes two readings and waits.
func snapshot(o view.Options) error {
	ctx := context.Background()
	s := newSession()
	if _, err := s.sample(ctx); err != nil {
		return err
	}
	s.labeler.Wait(3 * time.Second)
	time.Sleep(500 * time.Millisecond)
	snap, err := s.sample(ctx)
	if err != nil {
		return err
	}
	fmt.Println(strings.Join(s.frame(o, snap, false), "\n"))
	return nil
}

// emit writes terminal control output in a single call. A failed write to a
// closed terminal has nowhere useful to be reported.
func emit(s string) { _, _ = os.Stdout.WriteString(s) }

func live(o view.Options) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	restore, err := term.MakeRaw(os.Stdin)
	if err != nil {
		return err
	}
	defer restore()
	emit("\x1b[?1049h\x1b[?25l") // alternate screen, hide cursor
	defer emit("\x1b[?25h\x1b[?1049l")

	keys := make(chan byte)
	go func() {
		defer close(keys)
		b := make([]byte, 1)
		for {
			if _, err := os.Stdin.Read(b); err != nil {
				return
			}
			select {
			case keys <- b[0]:
			case <-ctx.Done():
				return
			}
		}
	}()
	resize := make(chan os.Signal, 1)
	signal.Notify(resize, syscall.SIGWINCH)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	s := newSession()
	snap, err := s.sample(ctx)
	for err == nil {
		emit("\x1b[H" + strings.Join(s.frame(o, snap, true), "\x1b[K\n") + "\x1b[K\x1b[J")
		select {
		case <-ctx.Done():
			return nil
		case <-resize:
		case <-tick.C:
			snap, err = s.sample(ctx)
		case b, ok := <-keys:
			if !ok {
				return nil
			}
			switch b {
			case 'q':
				return nil
			case 'a':
				o.Metric = view.All
			case 'c':
				o.Metric = view.CPU
			case 'r':
				o.Metric = view.RAM
			case 'g':
				o.Metric = view.GPU
			case 's':
				o.Style = o.Style.Next()
			}
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	return err
}
