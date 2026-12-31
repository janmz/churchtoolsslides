package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
	"github.com/janmz/churchtools-slides/internal/workspace"
)

// writeStoredDeck writes a presentation with one slide per layout index.
func writeStoredDeck(t *testing.T, path string, modified time.Time, layouts ...int) {
	t.Helper()
	p, err := pptx.Open(pptxtest.File(pptxtest.Options{Template: true}))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range layouts {
		if _, err := p.AddSlide(p.Layouts()[i]); err != nil {
			t.Fatal(err)
		}
	}
	data, err := p.Save()
	if err == nil {
		err = os.WriteFile(path, data, 0o600)
	}
	if err == nil {
		err = os.Chtimes(path, modified, modified)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestLastSlideFinder(t *testing.T) {
	campus := &workspace.Campus{Dir: t.TempDir()}
	dir := campus.DecksDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	const info, reading = 5, 2                                                              // "Informationen", "Lesung"
	writeStoredDeck(t, filepath.Join(dir, "2026-12-20 Gottesdienst.pptx"), now, info)       // the service itself
	writeStoredDeck(t, filepath.Join(dir, "2026-12-13 Gottesdienst 1.bak.pptx"), now, info) // earlier version
	writeStoredDeck(t, filepath.Join(dir, "2026-12-13 Gottesdienst.pptx"), now.Add(-time.Hour), 1, info)
	writeStoredDeck(t, filepath.Join(dir, "2026-12-27 Gottesdienst.pptx"), now, reading) // as near, without the slide
	writeStoredDeck(t, filepath.Join(dir, "2026-11-01 Gottesdienst.pptx"), now, reading, info)
	if err := os.WriteFile(filepath.Join(dir, "2026-12-19 Gottesdienst.pptx"), []byte("kaputt"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &session{account: &account{loc: time.UTC}, campus: campus}
	check := func(want map[string]lastSlide) {
		t.Helper()
		find := s.lastSlideFinder(time.Date(2026, 12, 20, 10, 30, 0, 0, time.UTC))
		for template, w := range want {
			got, err := find(template)
			if err != nil {
				t.Fatal(err)
			}
			if got.file != "" {
				got.file = filepath.Base(got.file)
			}
			if got != w {
				t.Errorf("%s: got %+v, want %+v", template, got, w)
			}
		}
	}
	check(map[string]lastSlide{
		"Informationen": {"2026-12-13 Gottesdienst.pptx", 1},
		"lesung":        {"2026-12-27 Gottesdienst.pptx", 0},
		"Fehlt":         {},
	})

	// The personal output directory counts, too, with any name after the date.
	out := t.TempDir()
	writeStoredDeck(t, filepath.Join(out, "2026-12-17 Gottesdienst-v2.pptx"), now, reading, reading, info)
	writeStoredDeck(t, filepath.Join(out, "Gottesdienst 2026-12-19.pptx"), now, info) // no date in front
	s.cfg.OutputDir = out
	check(map[string]lastSlide{
		"Informationen": {"2026-12-17 Gottesdienst-v2.pptx", 2},
		"lesung":        {"2026-12-17 Gottesdienst-v2.pptx", 0},
	})
	s.cfg.OutputDir = filepath.Join(out, "fehlt")
	check(map[string]lastSlide{"Informationen": {"2026-12-13 Gottesdienst.pptx", 1}})
}
