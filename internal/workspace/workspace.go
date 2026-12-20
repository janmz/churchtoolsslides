// Package workspace manages the shared working directory: per campus the
// settings, the PowerPoint template, the rules, song files and the created
// presentations. Everybody with access to the directory uses the same data.
package workspace

import (
	"crypto/rand"
	"crypto/sha256"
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
	"github.com/janmz/churchtools-slides/internal/winpath"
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
	// Template is a file in the campus directory or an absolute path.
	Template string `json:"template"`
	Rules    string `json:"rules"`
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
	if !filepath.IsLocal(s.Template) && !filepath.IsAbs(s.Template) || winpath.IsDevice(s.Template) {
		return errors.New("template muss eine Datei im Ordner der Gemeinde oder ein vollständiger Pfad sein")
	}
	if !filepath.IsLocal(s.Rules) {
		return errors.New("rules muss eine Datei im Ordner der Gemeinde sein")
	}
	for _, name := range s.ServiceNames {
		if textnorm.FoldAlnum(name) != "" {
			return nil
		}
	}
	return errors.New("service_names ist leer")
}

// Create sets up the directory of a new campus with the default rules and a
// copy of the template (not needed when the settings name an absolute path). The settings are written last, so an interrupted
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
	data, err := settings.encode()
	if err != nil {
		return nil, err
	}
	type file struct {
		path    string
		content []byte
	}
	files := []file{{c.RulesPath(), rules.DefaultFile}, {c.settingsPath(), data}}
	if !filepath.IsAbs(settings.Template) {
		files = append([]file{{c.TemplatePath(), template}}, files...)
	}
	for _, f := range files {
		if err := writeNew(f.path, f.content); err != nil && (f.path == c.settingsPath() || !errors.Is(err, os.ErrExist)) {
			return nil, err
		}
	}
	return c, nil
}

func (s Settings) encode() ([]byte, error) {
	data, err := json.MarshalIndent(s, "", "  ")
	return append(data, '\n'), err
}

// SetTemplate changes the template for everybody who uses this campus. The
// file stays where it is; path must be absolute. Files in the campus directory
// are stored relative to it, so they are found under any drive letter.
func (c *Campus) SetTemplate(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%q ist kein vollständiger Pfad", path)
	}
	settings := c.Settings
	settings.Template = filepath.Clean(path)
	if dir, err := filepath.Abs(c.Dir); err == nil {
		if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
			settings.Template = rel
		}
	}
	if err := settings.validate(); err != nil {
		return err
	}
	// Others may have changed the file in the meantime: replace only this value.
	current, err := iolimit.ReadFile(c.settingsPath(), iolimit.MaxConfigBytes)
	if err != nil {
		return err
	}
	values := map[string]any{}
	if err := json.Unmarshal(current, &values); err != nil {
		return fmt.Errorf("%s ist fehlerhaft: %w", c.settingsPath(), err)
	}
	values["template"] = settings.Template
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := replaceFile(c.settingsPath(), data); err != nil {
		return err
	}
	c.Settings = settings
	return nil
}

// writeTemp writes content to a new file next to path and returns its name.
// The permissions are those of the shared directory.
func writeTemp(path string, content []byte) (string, error) {
	tmp := fmt.Sprintf("%s.%s.tmp", path, rand.Text())
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", err
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return tmp, err
}

// replaceFile replaces a file in one step, so others never read half of it.
func replaceFile(path string, content []byte) error {
	tmp, err := writeTemp(path, content)
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// writeNew creates a file and never overwrites one. The name is reserved with
// an empty file that the complete content replaces in one step, so an
// interrupted run leaves no damaged presentation behind.
func writeNew(path string, content []byte) error {
	if _, err := os.Lstat(path); err == nil {
		return os.ErrExist
	}
	tmp, err := writeTemp(path, content)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err = f.Close(); err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		_ = os.Remove(path) // reserved by this call
	}
	return err
}

func (c *Campus) settingsPath() string { return filepath.Join(c.Dir, settingsFile) }

// TemplatePath returns the PowerPoint template of the campus.
func (c *Campus) TemplatePath() string {
	if filepath.IsAbs(c.Settings.Template) {
		return c.Settings.Template
	}
	return filepath.Join(c.Dir, c.Settings.Template)
}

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
	if winpath.IsDevice(path) {
		return nil, fmt.Errorf("%s ist keine Datei", path)
	}
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s ist keine Datei", path)
	}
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

// RulesFile returns the content of the rule file and a fingerprint of it.
func (c *Campus) RulesFile() (data []byte, version string, err error) {
	data, err = iolimit.ReadFile(c.RulesPath(), maxRulesBytes)
	return data, fmt.Sprintf("%x", sha256.Sum256(data)), err
}

// EditRules changes the rule file if it still has the fingerprint version. The
// former file is kept with the extension ".bak".
func (c *Campus) EditRules(version string, edit func(old []byte) ([]byte, error)) error {
	old, current, err := c.RulesFile()
	if err != nil {
		return err
	}
	if current != version {
		return errors.New("die Regeln wurden inzwischen an anderer Stelle geändert – bitte neu laden und die Änderung wiederholen")
	}
	data, err := edit(old)
	if err != nil {
		return err
	}
	if _, err := rules.Parse(data); err != nil {
		return err
	}
	if err := replaceFile(c.RulesPath()+".bak", old); err != nil {
		return err
	}
	return replaceFile(c.RulesPath(), data)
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

// SaveDeck stores a presentation in the directory of the campus.
func (c *Campus) SaveDeck(start time.Time, name string, data []byte) (string, error) {
	if err := os.MkdirAll(c.DecksDir(), 0o750); err != nil {
		return "", err
	}
	return SaveDeckIn(c.DecksDir(), start, name, data)
}

// SaveDeckIn stores a presentation in an existing directory. Earlier versions,
// which may have been edited by hand, are kept; the new one gets a number.
func SaveDeckIn(dir string, start time.Time, name string, data []byte) (string, error) {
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
		path := filepath.Join(dir, file)
		err := writeNew(path, data)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return path, err
	}
}

// IsDecksDir reports whether dir is the presentation directory of any campus,
// also through links. Expired files are deleted there.
func IsDecksDir(dir string) bool {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if !strings.EqualFold(filepath.Base(dir), decksDir) {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(dir), settingsFile))
	return err == nil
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
