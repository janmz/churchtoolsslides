// Package workspace manages the shared working directory: per campus the
// settings, the PowerPoint template, the rules, song files and the created
// presentations. Everybody with access to the directory uses the same data.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/iolimit"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/rules"
)

// Names inside the working directory.
const (
	campusesDir  = "gemeinden"
	settingsFile = "einstellungen.json"
	songsDir     = "lieder"
	decksDir     = "foliensaetze"

	maxTemplateBytes = 200 << 20
	maxRulesBytes    = 1 << 20
	maxKeepMonths    = 120
)

// Settings of a campus. Defaults are defined only in DefaultSettings.
type Settings struct {
	CampusID   int    `json:"campus_id"`
	CampusName string `json:"campus_name"`
	// EditorGroup is the ChurchTools group whose members may work with this
	// campus; "" = no check.
	EditorGroup string `json:"editor_group"`
	// ServiceNames: an event is a service when its name contains one of them.
	ServiceNames []string `json:"service_names"`
	// PreacherService is the beginning of the name of the preaching duty.
	PreacherService string `json:"preacher_service"`
	Template        string `json:"template"`
	Rules           string `json:"rules"`
	// KeepMonths: presentations unchanged for longer are deleted.
	KeepMonths int `json:"keep_months"`
}

// DefaultSettings returns the settings of a new campus.
func DefaultSettings(id int, name string) Settings {
	return Settings{
		CampusID: id, CampusName: name,
		EditorGroup:     "Folieneditoren",
		ServiceNames:    []string{"Gottesdienst", "Godi"},
		PreacherService: "Predigt",
		Template:        "vorlage.potx",
		Rules:           "regeln.txt",
		KeepMonths:      6,
	}
}

// Campus is the directory of one campus.
type Campus struct {
	Dir      string
	Settings Settings
}

// Find opens the directory of a campus; ok is false when it does not exist.
func Find(root string, id int) (campus *Campus, ok bool, err error) {
	base := filepath.Join(root, campusesDir)
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), fmt.Sprintf("-%d", id)) {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		data, err := iolimit.ReadFile(filepath.Join(dir, settingsFile), iolimit.MaxConfigBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue // creation was interrupted
		}
		if err != nil {
			return nil, false, err
		}
		settings := DefaultSettings(id, "")
		if err := json.Unmarshal(data, &settings); err != nil {
			return nil, false, fmt.Errorf("%s ist fehlerhaft: %w", filepath.Join(dir, settingsFile), err)
		}
		if settings.CampusID != id {
			continue
		}
		if err := settings.validate(); err != nil {
			return nil, false, fmt.Errorf("%s: %w", filepath.Join(dir, settingsFile), err)
		}
		return &Campus{Dir: dir, Settings: settings}, true, nil
	}
	return nil, false, nil
}

func (s Settings) validate() error {
	if s.KeepMonths < 1 || s.KeepMonths > maxKeepMonths {
		return fmt.Errorf("keep_months muss zwischen 1 und %d liegen", maxKeepMonths)
	}
	if !filepath.IsLocal(s.Template) || !filepath.IsLocal(s.Rules) {
		return errors.New("template und rules müssen Dateien im Ordner der Gemeinde sein")
	}
	for _, name := range s.ServiceNames {
		if textnorm.FoldAlnum(name) != "" {
			return nil
		}
	}
	return errors.New("service_names ist leer")
}

// Create sets up the directory of a new campus with a copy of the template
// and the default rules. The settings are written last, so an interrupted
// setup is repeated. An existing template or rule file is kept; existing
// settings are an error, because they would differ from the returned ones.
func Create(root string, settings Settings, template []byte) (*Campus, error) {
	if err := settings.validate(); err != nil {
		return nil, err
	}
	slug := textnorm.FoldAlnum(settings.CampusName)
	if slug == "" {
		slug = "gemeinde"
	}
	c := &Campus{Dir: filepath.Join(root, campusesDir, fmt.Sprintf("%.40s-%d", slug, settings.CampusID)), Settings: settings}
	for _, dir := range []string{c.SongsDir(), c.DecksDir()} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, err
	}
	for _, f := range []struct {
		path    string
		content []byte
	}{
		{c.TemplatePath(), template},
		{c.RulesPath(), rules.DefaultFile},
		{c.settingsPath(), append(data, '\n')},
	} {
		if err := writeNew(f.path, f.content); err != nil && (f.path == c.settingsPath() || !errors.Is(err, os.ErrExist)) {
			return nil, err
		}
	}
	return c, nil
}

// writeNew creates a file and never overwrites one. The file permissions are
// those of the shared directory.
func writeNew(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path) // incomplete file created by this call
	}
	return err
}

func (c *Campus) settingsPath() string { return filepath.Join(c.Dir, settingsFile) }

// TemplatePath returns the PowerPoint template of the campus.
func (c *Campus) TemplatePath() string { return filepath.Join(c.Dir, c.Settings.Template) }

// RulesPath returns the rule file of the campus.
func (c *Campus) RulesPath() string { return filepath.Join(c.Dir, c.Settings.Rules) }

// SongsDir returns the directory with song slides.
func (c *Campus) SongsDir() string { return filepath.Join(c.Dir, songsDir) }

// DecksDir returns the directory with the created presentations.
func (c *Campus) DecksDir() string { return filepath.Join(c.Dir, decksDir) }

// ReadTemplate reads the template file.
func (c *Campus) ReadTemplate() ([]byte, error) { return ReadTemplateFile(c.TemplatePath()) }

// ReadTemplateFile reads a template with a size limit.
func ReadTemplateFile(path string) ([]byte, error) {
	return iolimit.ReadFile(path, maxTemplateBytes)
}

// ReadRules reads and parses the rule file.
func (c *Campus) ReadRules() (*rules.Set, error) {
	data, err := iolimit.ReadFile(c.RulesPath(), maxRulesBytes)
	if err != nil {
		return nil, err
	}
	set, err := rules.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s:\n%w", c.RulesPath(), err)
	}
	return set, nil
}

// FindSong returns the presentation in the song directory whose file name is
// the song name (case, spaces and punctuation do not matter).
func (c *Campus) FindSong(name string) (string, error) {
	key := textnorm.FoldAlnum(name)
	if key == "" {
		return "", nil
	}
	entries, err := os.ReadDir(c.SongsDir())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if !e.IsDir() && strings.EqualFold(ext, ".pptx") && textnorm.FoldAlnum(strings.TrimSuffix(e.Name(), ext)) == key {
			return filepath.Join(c.SongsDir(), e.Name()), nil
		}
	}
	return "", nil
}

// deckName is the file name pattern of created presentations. Only files with
// such a name are ever deleted.
var deckName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{4}_[a-z0-9]+(?:_\d+)?\.pptx$`)

// SaveDeck stores a presentation. Earlier versions, which may have been edited
// by hand, are kept; the new one gets a number.
func (c *Campus) SaveDeck(start time.Time, name string, data []byte) (string, error) {
	if err := os.MkdirAll(c.DecksDir(), 0o750); err != nil {
		return "", err
	}
	slug := textnorm.FoldAlnum(name)
	if slug == "" {
		slug = "gottesdienst"
	}
	base := fmt.Sprintf("%s_%.60s", start.Format("2006-01-02_1504"), slug)
	for n := 1; ; n++ {
		file := base + ".pptx"
		if n > 1 {
			file = fmt.Sprintf("%s_%d.pptx", base, n)
		}
		path := filepath.Join(c.DecksDir(), file)
		err := writeNew(path, data)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return path, err
	}
}

// Deck is a stored presentation.
type Deck struct {
	Path     string
	Modified time.Time
	Expires  time.Time
}

// Decks lists the stored presentations, latest service first.
func (c *Campus) Decks() ([]Deck, error) {
	entries, err := os.ReadDir(c.DecksDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var decks []Deck
	for _, e := range entries {
		if !e.Type().IsRegular() || !deckName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // deleted in the meantime
		}
		decks = append(decks, Deck{
			Path: filepath.Join(c.DecksDir(), e.Name()), Modified: info.ModTime(),
			Expires: expiry(e.Name(), info.ModTime(), c.Settings.KeepMonths),
		})
	}
	sort.Slice(decks, func(i, j int) bool { return decks[i].Path > decks[j].Path })
	return decks, nil
}

// expiry counts the storage period from the last change or from the service
// (date in the file name), whichever is later.
func expiry(name string, modified time.Time, months int) time.Time {
	from := modified
	if service, err := time.ParseInLocation("2006-01-02", name[:10], time.Local); err == nil && service.After(from) {
		from = service
	}
	return from.AddDate(0, months, 0)
}

// RemoveExpired deletes presentations whose storage period is over and
// returns their names. Nothing is deleted through links to other directories.
func (c *Campus) RemoveExpired(now time.Time) ([]string, error) {
	for _, dir := range []string{filepath.Dir(c.Dir), c.Dir, c.DecksDir()} {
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
	}
	decks, err := c.Decks()
	if err != nil {
		return nil, err
	}
	var removed []string
	var errs []error
	for _, d := range decks {
		if !now.After(d.Expires) {
			continue
		}
		if err := os.Remove(d.Path); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, filepath.Base(d.Path))
	}
	return removed, errors.Join(errs...)
}
