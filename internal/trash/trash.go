// Package trash moves files to the Trash, but only ones it is safe to move.
//
// The safety model is an allowlist, deliberately conservative: never root,
// never logs, diagnostics or security agents, never outside $HOME, never
// anything the user doesn't own, and always via the Trash rather than deleting.
// A false refusal is acceptable; a wrong move is not.
package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Scope says what kind of path is being checked.
type Scope uint8

const (
	// UserFiles are paths the user named explicitly (`ol trash`). ~/Library is off-limits.
	UserFiles Scope = iota
	// DevCaches are paths from Caches (`ol clean`); nothing else is allowed.
	DevCaches
)

// Cache is a rebuildable developer cache under $HOME.
type Cache struct {
	Rel, Note string
	Large     bool // expensive to fetch again
}

// Caches is the complete list of folders `ol clean` may touch.
var Caches = []Cache{
	{Rel: ".cache/pip", Note: "pip downloads, refetched on install"},
	{Rel: "Library/Caches/pip", Note: "pip downloads, refetched on install"},
	{Rel: ".cache/uv", Note: "uv downloads, refetched on install"},
	{Rel: "Library/Caches/Homebrew", Note: "brew downloads, refetched on install"},
	{Rel: "Library/Caches/go-build", Note: "go build cache, rebuilt"},
	{Rel: "go/pkg/mod/cache/download", Note: "go module downloads, refetched"},
	{Rel: ".npm/_cacache", Note: "npm cache, refetched"},
	{Rel: "Library/Caches/pnpm", Note: "pnpm cache, refetched"},
	{Rel: "Library/Caches/Yarn", Note: "yarn cache, refetched"},
	{Rel: ".bun/install/cache", Note: "bun cache, refetched"},
	{Rel: ".cargo/registry/cache", Note: "crate downloads, refetched"},
	{Rel: ".gradle/caches", Note: "gradle cache, refetched"},
	{Rel: "Library/Developer/Xcode/DerivedData", Note: "Xcode build output, rebuilt"},
	{Rel: "Library/Caches/ms-playwright", Note: "playwright browsers, re-download"},
	{Rel: "Library/Caches/node-gyp", Note: "node-gyp headers, refetched"},
	{Rel: "Library/Caches/Jedi", Note: "python completion cache, rebuilt"},
	{Rel: "Library/Caches/black", Note: "black formatter cache, rebuilt"},
	{Rel: ".cache/pre-commit", Note: "pre-commit envs, rebuilt"},
	{Rel: ".cache/huggingface", Note: "ML models, large re-download", Large: true},
}

var (
	// protectedHome are folders directly under $HOME that are never moved whole.
	protectedHome = []string{"Library", "Documents", "Desktop", "Downloads", "Pictures", "Movies", "Music", "Applications", "Public", "Projects"}

	// forbidden are substrings that mark logs, diagnostics, credentials and
	// endpoint-security or MDM agents. Any path component containing one is refused.
	forbidden = []string{
		"log", "diagnostic", "crash", "audit", "telemetry", "security", "keychain",
		"ssh", "gnupg", "gpg", "cert", "vpn", "defender", "wdav", "microsoft",
		"osquery", "globalprotect", "pangps", "paloalto", "forcepoint", "websense",
		"crowdstrike", "falcon", "jamf", "intune", "companyportal", "zscaler",
		"netskope", "tanium", "qualys", "sentinel", "cisco", "umbrella", "okta",
		"mdm", "edr",
	}
)

// Check reports why p must not be moved, or nil if it may. Symlinks in p's
// parent directories are resolved first, so a symlinked folder can't redirect
// a move into a protected place.
func Check(p, home string, scope Scope) error {
	if err := checkPath(p, home, scope); err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return err
	}
	realHome, err := filepath.EvalSymlinks(home) // $HOME itself may sit behind a symlink
	if err != nil {
		return err
	}
	if err := checkPath(filepath.Join(dir, filepath.Base(p)), realHome, scope); err != nil {
		return err
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || st.Uid != uint32(os.Getuid()) {
		return errors.New("not owned by you")
	}
	return nil
}

// checkPath is the purely lexical part of Check.
func checkPath(p, home string, scope Scope) error {
	rel, err := filepath.Rel(home, filepath.Clean(p))
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return errors.New("outside home")
	}
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) == 1 && (strings.HasPrefix(rel, ".") || slices.Contains(protectedHome, rel)):
		return errors.New("protected home folder")
	case scope == DevCaches && !slices.ContainsFunc(Caches, func(c Cache) bool { return c.Rel == rel }):
		return errors.New("not on the cache allowlist")
	case scope == UserFiles && parts[0] == "Library":
		return errors.New("~/Library is off-limits")
	}
	for _, part := range parts {
		low := strings.ToLower(part)
		for _, bad := range forbidden {
			if strings.Contains(low, bad) {
				return fmt.Errorf("protected name %q", part)
			}
		}
	}
	return nil
}

// Move checks p and moves it into ~/.Trash (created if missing), picking a free
// name on collision.
// It returns the new location.
func Move(p, home string, scope Scope) (string, error) {
	if err := Check(p, home, scope); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(home, ".Trash"), 0o700); err != nil {
		return "", err
	}
	base := filepath.Base(p)
	dest := filepath.Join(home, ".Trash", base)
	for i := 2; ; i++ {
		if _, err := os.Lstat(dest); os.IsNotExist(err) {
			break
		}
		dest = filepath.Join(home, ".Trash", fmt.Sprintf("%s %d", base, i))
	}
	if err := os.Rename(p, dest); err != nil {
		var le *os.LinkError
		if errors.As(err, &le) {
			err = le.Err // the paths are already on screen
		}
		return "", err
	}
	return dest, nil
}
