package webui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/janmz/churchtools-slides/internal/winpath"
)

// Entry is a directory or file in the path chooser.
type Entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
}

// Listing is the content of a directory. An empty path is the start page with
// drives and common directories.
type Listing struct {
	Path    string  `json:"path"`
	Parent  string  `json:"parent"`
	Entries []Entry `json:"entries"`
}

// Browse lists directories and the files with one of the extensions. start
// holds additional directories for the start page.
func Browse(path string, extensions, start []string) (Listing, error) {
	if path = strings.Trim(strings.TrimSpace(path), `"`); path == "" {
		return Listing{Entries: startEntries(start)}, nil
	}
	if !filepath.IsAbs(path) || winpath.IsDevice(path) {
		return Listing{}, fmt.Errorf("%q ist kein vollständiger Pfad", path)
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return Listing{}, pathError(path, err)
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	files, err := os.ReadDir(path)
	if err != nil {
		return Listing{}, pathError(path, err)
	}
	list := Listing{Path: path, Entries: []Entry{}}
	if parent := filepath.Dir(path); parent != path {
		list.Parent = parent
	}
	for _, f := range files {
		name := f.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") || strings.HasPrefix(name, "~$") {
			continue
		}
		full := filepath.Join(path, name)
		dir := f.IsDir()
		if !dir && !f.Type().IsRegular() { // link or junction
			target, err := os.Stat(full)
			if err != nil {
				continue
			}
			dir = target.IsDir()
		}
		if dir || slices.Contains(extensions, strings.ToLower(filepath.Ext(name))) {
			list.Entries = append(list.Entries, Entry{Name: name, Path: full, Dir: dir})
		}
	}
	slices.SortStableFunc(list.Entries, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return list, nil
}

func startEntries(start []string) []Entry {
	dirs := slices.Clone(start)
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"), filepath.Join(home, "Downloads"), home)
	}
	entries := []Entry{}
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			entries = append(entries, Entry{Name: dir, Path: dir, Dir: true})
		}
	}
	for _, root := range roots() { // not checked: a missing network drive takes long
		entries = append(entries, Entry{Name: root, Path: root, Dir: true})
	}
	return entries
}

// CheckOutputDir makes sure that files can be created in a directory.
func CheckOutputDir(dir string) error {
	if !filepath.IsAbs(dir) || winpath.IsDevice(dir) {
		return fmt.Errorf("%q ist kein vollständiger Pfad", dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return pathError(dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s ist kein Ordner", dir)
	}
	f, err := os.CreateTemp(dir, "churchtools-slides-*.tmp")
	if err != nil {
		return fmt.Errorf("in %s kann nicht geschrieben werden: %w", dir, err)
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

func pathError(path string, err error) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("%s gibt es nicht", path)
	case errors.Is(err, os.ErrPermission):
		return fmt.Errorf("kein Zugriff auf %s", path)
	}
	return err
}
