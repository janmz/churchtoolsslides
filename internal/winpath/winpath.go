// Package winpath classifies Windows paths that reach further than a drive:
// opening a network path sends the user's login to that computer, opening a
// device path may block for ever.
package winpath

import (
	"os"
	"path/filepath"
	"strings"
)

// parts splits a path that starts with two separators.
func parts(path string) []string {
	path = strings.ReplaceAll(path, "/", `\`)
	rest, ok := strings.CutPrefix(path, `\\`)
	if !ok {
		return nil
	}
	return strings.Split(rest, `\`)
}

// IsDevice reports device paths and named pipes (\\.\x, \\?\x, \??\x,
// \\host\pipe\x).
func IsDevice(path string) bool {
	if strings.HasPrefix(strings.ReplaceAll(path, "/", `\`), `\??\`) {
		return true
	}
	p := parts(path)
	if len(p) == 0 {
		return false
	}
	return p[0] == "" || p[0] == "." || p[0] == "?" || len(p) > 1 && strings.EqualFold(p[1], "pipe")
}

// Host returns the computer of a network path in lower case, "" for others.
func Host(path string) string {
	if p := parts(path); len(p) > 0 && !IsDevice(path) {
		return strings.ToLower(p[0])
	}
	return ""
}

// InUserProfile reports whether a path lies in the user's profile directory.
func InUserProfile(path string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(home, path)
	return err == nil && filepath.IsLocal(rel)
}
