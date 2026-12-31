// Package label turns raw process command lines into short, human labels such
// as "pytest · test_model.py · my-project", and identifies which product owns
// an Apple Virtualization VM.
package label

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var importRe = regexp.MustCompile(`(?:from|import)\s+([\w.]+)`)

// Command turns a command line into "what · project · run". cwd is only
// called when a relative script path needs a working directory to resolve.
func Command(args string, cwd func() string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	if _, ws, ok := strings.Cut(args, "extension-host "); ok {
		app, _, _ := strings.Cut(args, " Helper")
		ws, _, _ = strings.Cut(ws, " [")
		return app + " · " + ws
	}
	exe, rest := splitCmd(args)
	bin := filepath.Base(exe)
	if isInterp(bin) {
		return script(bin, rest, cwd)
	}
	if app := appName(exe); app != "" {
		detail := strings.Trim(strings.TrimPrefix(bin, app), " ()")
		for _, a := range rest {
			if t, ok := strings.CutPrefix(a, "--type="); ok {
				detail = strings.TrimSuffix(t, "-process")
			}
		}
		if detail == "" || detail == "Helper" {
			return app
		}
		return app + " · " + detail
	}
	parts := []string{bin}
	for _, a := range rest {
		// long slash-free args are opaque blobs (base64 -LaunchArguments, tokens)
		if !strings.HasPrefix(a, "-") && len(parts) < 3 && (len(a) <= 40 || strings.Contains(a, "/")) {
			parts = append(parts, filepath.Base(a))
		}
	}
	return strings.Join(parts, " ")
}

func script(bin string, rest []string, cwd func() string) string {
	bin = strings.ToLower(bin)
	var what, file, out string
	for i := 0; i < len(rest); i++ {
		a, next := rest[i], ""
		if i+1 < len(rest) {
			next = rest[i+1]
		}
		switch {
		case a == "-c":
			code := strings.ReplaceAll(strings.Join(rest[i+1:], " "), `\012`, " ")
			if !strings.HasPrefix(bin, "python") {
				return Command(code, cwd)
			}
			what = bin + " -c"
			if mod := longestImport(code); mod != "" {
				what += " " + mod
			}
			i = len(rest)
		case a == "-m" && what == "":
			what, i = next, i+1
		case a == "--out" || a == "--output" || a == "-o":
			out, i = next, i+1
		case !strings.HasPrefix(a, "-") && file == "":
			file = a
		}
	}
	if what == "" && file == "" {
		what = bin
	}
	var parts []string
	for _, s := range []string{what, filepath.Base(file), project(file, cwd), runTag(out)} {
		if s != "" && s != "." {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

// longestImport guesses what a `python -c` one-liner is about: its longest
// imported module name.
func longestImport(code string) string {
	var mod string
	for _, m := range importRe.FindAllStringSubmatch(code, -1) {
		if len(m[1]) > len(mod) {
			mod = m[1]
		}
	}
	return mod
}

// project names the enclosing git repo (below $HOME), else the script's folder.
func project(file string, cwd func() string) string {
	dir := filepath.Dir(file)
	if !filepath.IsAbs(file) {
		dir = filepath.Join(cwd(), dir)
	}
	home, _ := os.UserHomeDir()
	if !filepath.IsAbs(dir) || dir == home || dir == "/" {
		return ""
	}
	for d := dir; d != home && d != "/"; d = filepath.Dir(d) {
		if _, err := os.Stat(d + "/.git"); err == nil {
			return filepath.Base(d)
		}
	}
	return filepath.Base(dir)
}

// runTag shortens an output path to its last two elements ("runs/exp1").
func runTag(out string) string {
	if out == "" {
		return ""
	}
	if dir := filepath.Base(filepath.Dir(out)); dir != "." && dir != ".." {
		return dir + "/" + filepath.Base(out)
	}
	return filepath.Base(out)
}

// splitCmd finds the executable even when its path has spaces
// (/Applications/Microsoft Teams.app/…).
func splitCmd(args string) (string, []string) {
	f := strings.Fields(args)
	if len(f) == 0 {
		return "", nil
	}
	for i := 1; strings.HasPrefix(f[0], "/") && i <= min(len(f), 16); i++ {
		exe := strings.Join(f[:i], " ")
		if st, err := os.Stat(exe); err == nil && !st.IsDir() {
			return exe, f[i:]
		}
	}
	return f[0], f[1:]
}

func appName(path string) string {
	for _, p := range strings.Split(path, "/") {
		if name, ok := strings.CutSuffix(p, ".app"); ok {
			return name
		}
	}
	return ""
}

func isInterp(bin string) bool {
	b := strings.ToLower(bin)
	switch b {
	case "node", "ruby", "perl", "bash", "zsh", "sh", "deno", "bun", "java":
		return true
	}
	return strings.HasPrefix(b, "python")
}
