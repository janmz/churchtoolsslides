package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSermonChoice(t *testing.T) {
	_, c := create(t)
	start := time.Date(2027, 1, 3, 10, 30, 0, 0, time.Local)
	if choice, err := c.Sermon(start); err != nil || !reflect.DeepEqual(choice, SermonChoice{}) {
		t.Fatalf("without file: %v, %v", choice, err)
	}
	want := SermonChoice{Modes: []string{"text", "zweisprachig"}, German: "10 Fürchte dich nicht.\n11 \"Zitat\"", English: "10 So do not fear."}
	if err := c.SaveSermon(start, want); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Sermon(start); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	// Unchanged: not written again.
	path := filepath.Join(c.SermonsDir(), "2027-01-03.json")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveSermon(start, want); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); !info.ModTime().Equal(old) {
		t.Error("unchanged choice written again")
	}
	if err := c.SaveSermon(start, SermonChoice{German: strings.Repeat("x", maxPassageLength+1)}); err == nil {
		t.Error("too long text accepted")
	}
	// A file of version 1.1.0.25 with one mode.
	if err := os.WriteFile(path, []byte(`{"mode": "bild"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Sermon(start); err != nil || !reflect.DeepEqual(got, SermonChoice{Modes: []string{"bild"}}) {
		t.Errorf("old file: %+v, %v", got, err)
	}
}

func TestSermonPicture(t *testing.T) {
	_, c := create(t)
	start := time.Date(2027, 1, 3, 10, 30, 0, 0, time.Local)
	if c.SermonPicture(start) != "" {
		t.Error("picture without file")
	}
	if _, err := c.SaveSermonPicture(start, []byte("kein Bild")); err == nil {
		t.Error("no PNG accepted")
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), "Bild"...)
	path, err := c.SaveSermonPicture(start, png)
	if err != nil || c.SermonPicture(start) != path {
		t.Fatalf("saved %q, %v", path, err)
	}
	if data, err := c.ReadSermonPicture(start); err != nil || string(data) != string(png) {
		t.Errorf("read %q, %v", data, err)
	}
}

func TestExpiredSermons(t *testing.T) {
	_, c := create(t)
	old := time.Date(2026, 1, 4, 10, 0, 0, 0, time.Local)
	recent := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	for _, start := range []time.Time{old, recent} {
		if err := c.SaveSermon(start, SermonChoice{Modes: []string{"titel"}}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(c.SermonsDir(), start.Format(time.DateOnly)+".json")
		if err := os.Chtimes(path, start, start); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(c.SermonsDir(), "notizen.txt")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := c.RemoveExpired(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(removed, ",") != filepath.Join("predigten", "2026-01-04.json") {
		t.Errorf("removed %q", removed)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("other file deleted")
	}
}
