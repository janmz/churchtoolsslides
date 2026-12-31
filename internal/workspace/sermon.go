package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/janmz/churchtools-utilities/iolimit"
)

// SermonChoice is what the preview chose for the sermon of one service: the
// modes (see deck.SermonModes) and the pasted texts of the passage.
type SermonChoice struct {
	Modes   []string `json:"modes"`
	German  string   `json:"german,omitempty"`
	English string   `json:"english,omitempty"`
	// Mode is the only mode of files written by version 1.1.0.25.
	Mode string `json:"mode,omitempty"`
}

// Limits of the sermon files.
const (
	maxPassageLength  = 20000 // characters of a pasted text
	maxModes          = 10
	maxSermonBytes    = 1 << 20
	maxSermonPicture  = 64 << 20
	sermonPictureName = ".png"
)

// sermonFile is the name of a file of a service day ("2027-01-03.json").
var sermonFile = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.(?:json|png)$`)

// SermonsDir holds the choices and pictures of the sermons.
func (c *Campus) SermonsDir() string { return filepath.Join(c.Dir, sermonsDir) }

func (c *Campus) sermonPath(start time.Time, ext string) string {
	return filepath.Join(c.SermonsDir(), start.Format(time.DateOnly)+ext)
}

// Sermon reads the choice for the service; without one it is empty.
func (c *Campus) Sermon(start time.Time) (SermonChoice, error) {
	var choice SermonChoice
	data, err := iolimit.ReadFile(c.sermonPath(start, ".json"), maxSermonBytes)
	if errors.Is(err, os.ErrNotExist) {
		return choice, nil
	}
	if err != nil {
		return choice, err
	}
	if err := json.Unmarshal(data, &choice); err != nil {
		return SermonChoice{}, fmt.Errorf("%s ist fehlerhaft: %w", c.sermonPath(start, ".json"), err)
	}
	if len(choice.Modes) == 0 && choice.Mode != "" {
		choice.Modes = []string{choice.Mode}
	}
	choice.Mode = ""
	return choice, nil
}

// SaveSermon stores the choice for the service; an unchanged choice is not
// written again.
func (c *Campus) SaveSermon(start time.Time, choice SermonChoice) error {
	choice.German, choice.English = strings.TrimSpace(choice.German), strings.TrimSpace(choice.English)
	choice.Mode = ""
	if len(choice.Modes) > maxModes {
		return fmt.Errorf("höchstens %d Auswahlen zur Predigt", maxModes)
	}
	for _, text := range []string{choice.German, choice.English} {
		if utf8.RuneCountInString(text) > maxPassageLength || !utf8.ValidString(text) {
			return fmt.Errorf("ein Predigttext darf höchstens %d Zeichen haben", maxPassageLength)
		}
	}
	data, err := json.MarshalIndent(choice, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := c.sermonPath(start, ".json")
	if old, err := iolimit.ReadFile(path, maxSermonBytes); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(c.SermonsDir(), 0o750); err != nil {
		return err
	}
	return replaceFile(path, data)
}

// SermonPicture returns the picture of the service, "" = none.
func (c *Campus) SermonPicture(start time.Time) string {
	path := c.sermonPath(start, sermonPictureName)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// ReadSermonPicture reads the picture of the service.
func (c *Campus) ReadSermonPicture(start time.Time) ([]byte, error) {
	return iolimit.ReadFile(c.sermonPath(start, sermonPictureName), maxSermonPicture)
}

// SaveSermonPicture stores a PNG picture for the service and replaces an
// earlier one.
func (c *Campus) SaveSermonPicture(start time.Time, png []byte) (string, error) {
	if !bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) || len(png) > maxSermonPicture {
		return "", errors.New("das Bild ist kein PNG-Bild oder zu groß")
	}
	if err := os.MkdirAll(c.SermonsDir(), 0o750); err != nil {
		return "", err
	}
	path := c.sermonPath(start, sermonPictureName)
	return path, replaceFile(path, png)
}

// removeExpiredSermons deletes choices and pictures like the presentations:
// after the storage period, counted from the change or the service.
func (c *Campus) removeExpiredSermons(now time.Time) ([]string, error) {
	dir := c.SermonsDir()
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s ist eine Verknüpfung, dort wird nichts gelöscht", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var removed []string
	var errs []error
	for _, e := range entries {
		if !e.Type().IsRegular() || !sermonFile.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || !now.After(expiry(e.Name(), info.ModTime(), c.Settings.KeepMonths)) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, filepath.Join(sermonsDir, e.Name()))
	}
	return removed, errors.Join(errs...)
}
