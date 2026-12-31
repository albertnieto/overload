//go:build darwin

package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/albertnieto/overload/internal/view"
)

func TestParseTop(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want view.Options
		once bool
	}{
		{nil, view.Options{Style: view.Dense, Metric: view.All}, false},
		{[]string{"ram"}, view.Options{Style: view.Dense, Metric: view.RAM}, false},
		{[]string{"zen", "gpu", "-n", "5", "-1"}, view.Options{Style: view.Zen, Metric: view.GPU, Rows: 5}, true},
		{[]string{"-n", "3", "panels", "cpu"}, view.Options{Style: view.Panels, Metric: view.CPU, Rows: 3}, false},
	} {
		got, once, err := parseTop(tc.args)
		if err != nil || got != tc.want || once != tc.once {
			t.Errorf("parseTop(%v) = %+v %v %v, want %+v %v", tc.args, got, once, err, tc.want, tc.once)
		}
	}
	for _, bad := range [][]string{{"nope"}, {"-n"}, {"-n", "x"}, {"-n", "0"}, {"-n", "-4"}, {"cpu", "--wat"}} {
		if _, _, err := parseTop(bad); !errors.As(err, new(usageError)) {
			t.Errorf("parseTop(%v) err = %v, want a usage error", bad, err)
		}
	}
}

func TestParseDisk(t *testing.T) {
	got, err := parseDisk([]string{"-r", "~/Projects", "-n", "7"})
	if err != nil || got != (diskArgs{root: "~/Projects", rows: 7, force: true}) {
		t.Errorf("got %+v %v", got, err)
	}
	if got, _ := parseDisk(nil); got.rows != 15 || got.root != "" || got.force {
		t.Errorf("defaults: %+v", got)
	}
	for _, bad := range [][]string{{"-x"}, {"-n"}, {"-n", "0"}} {
		if _, err := parseDisk(bad); !errors.As(err, new(usageError)) {
			t.Errorf("parseDisk(%v) err = %v, want a usage error", bad, err)
		}
	}
}

func TestParsePick(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want []int
	}{
		{"1 3", 5, []int{0, 2}},
		{"a", 3, []int{0, 1, 2}},
		{"2-4", 9, []int{1, 2, 3}},
		{"3 1 1 3", 5, []int{0, 2}},
		{"0 9 -1 x", 3, nil},
		{"4-9", 5, []int{3, 4}},
		{"", 5, nil},
		{"1- -2 1-x", 3, nil},
	} {
		if got := parsePick(tc.in, tc.n); !slices.Equal(got, tc.want) {
			t.Errorf("parsePick(%q, %d) = %v, want %v", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestRunDispatch(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		if err := run([]string{arg}); !errors.Is(err, errHelp) {
			t.Errorf("run(%q) = %v, want errHelp", arg, err)
		}
	}
	if err := run([]string{"bogus"}); !errors.As(err, new(usageError)) {
		t.Errorf("unknown command: %v", err)
	}
	if err := run([]string{"trash"}); !errors.As(err, new(usageError)) {
		t.Errorf("trash without paths: %v", err)
	}
	if err := run([]string{"clean", "extra"}); !errors.As(err, new(usageError)) {
		t.Errorf("clean with arguments: %v", err)
	}
}

func TestExpand(t *testing.T) {
	for in, want := range map[string]string{"~": "/h", "~/x": "/h/x", "~x": "~x", "/a/~": "/a/~", "rel": "rel"} {
		if got := expand(in, "/h"); got != want {
			t.Errorf("expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzParsePick(f *testing.F) {
	f.Add("1 2-3 a", 5)
	f.Fuzz(func(t *testing.T, s string, n int) {
		if n < 0 || n > 1000 {
			t.Skip()
		}
		for _, i := range parsePick(s, n) {
			if i < 0 || i >= n {
				t.Fatalf("index %d out of range for n=%d", i, n)
			}
		}
	})
}
