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
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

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
	sermonsDir   = "predigten"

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
	// SongsDir holds the song slides: a directory in the campus directory or
	// an absolute path; "" = "lieder" in the campus directory.
	SongsDir string `json:"songs_dir"`
	// BirthdayGroup is the ChurchTools group of the persons who agreed to the
	// publication of their birthday; "" = the person field decides.
	BirthdayGroup string `json:"birthday_group"`
	// BirthdaysWithoutConsent: without BirthdayGroup the person field is not
	// checked, birthdays of persons who said no are shown, too.
	BirthdaysWithoutConsent bool `json:"birthdays_without_consent"`
	// PastorGroup is the ChurchTools group of the pastors whose absences are
	// shown; "" = none.
	PastorGroup string `json:"pastor_group"`
	// GroupCalendars are shown even if ChurchTools does not confirm that all
	// members can see them.
	GroupCalendars []string `json:"group_calendars"`
	// NewsTitle and BirthdayPostTitle are the titles of the posts of the
	// campus with events and birthdays, "*" for any text; "" = the default
	// (also in settings written before).
	NewsTitle         string `json:"news_title"`
	BirthdayPostTitle string `json:"birthday_post_title"`
	// ImageModel and ImagePrompt create the picture of a sermon with ComfyUI;
	// "" = the default. In the prompt <bibelstelle>, <titel> and <bibeltext>
	// are replaced.
	ImageModel  string `json:"image_model"`
	ImagePrompt string `json:"image_prompt"`
	// KeepMonths: presentations unchanged for longer are deleted.
	KeepMonths int `json:"keep_months"`
}

// DefaultSettings returns the settings of a new campus.
func DefaultSettings(id int, name string) Settings {
	return Settings{
		CampusID: id, CampusName: name,
		EditorGroup:       "Folieneditoren",
		ServiceNames:      []string{"Gottesdienst", "Godi"},
		PreacherService:   "Predigt",
		Template:          "vorlage.potx",
		Rules:             "regeln.txt",
		GroupCalendars:    []string{},
		NewsTitle:         DefaultNewsTitle,
		BirthdayPostTitle: DefaultBirthdayPostTitle,
		ImageModel:        DefaultImageModel,
		ImagePrompt:       DefaultImagePrompt,
		KeepMonths:        6,
	}
}

// Default titles of the posts with events and birthdays.
const (
	DefaultNewsTitle         = "Gemeinde-News *"
	DefaultBirthdayPostTitle = "Geburtstagskinder*"
)

// PostTitles returns the title patterns of the posts with events and
// birthdays, with the defaults for empty ones.
func (s Settings) PostTitles() (newsTitle, birthdayTitle string) {
	newsTitle, birthdayTitle = strings.TrimSpace(s.NewsTitle), strings.TrimSpace(s.BirthdayPostTitle)
	if newsTitle == "" {
		newsTitle = DefaultNewsTitle
	}
	if birthdayTitle == "" {
		birthdayTitle = DefaultBirthdayPostTitle
	}
	return newsTitle, birthdayTitle
}

// Defaults for the picture of a sermon.
const (
	DefaultImageModel  = "flux1-dev-fp8.safetensors"
	DefaultImagePrompt = "Erstelle ein Bild als Hintergrundfolie für eine Predigt zu <bibelstelle>. Das Format ist 16:9 und der normale Folienhintergrund ist Weiß. Auf dem Bild soll kein Text zu sehen sein. Wenn sinnvoll eine zeitgenössische, fotorealistische Darstellung der Kernszene oder Kernaussage."
)

// ImageSettings returns model and prompt for the picture of a sermon, with
// the defaults for empty ones.
func (s Settings) ImageSettings() (model, prompt string) {
	model, prompt = strings.TrimSpace(s.ImageModel), strings.TrimSpace(s.ImagePrompt)
	if model == "" {
		model = DefaultImageModel
	}
	if prompt == "" {
		prompt = DefaultImagePrompt
	}
	return model, prompt
}

// Limits of the image settings.
const (
	maxModelLength  = 200
	maxPromptLength = 4000
)

// SetImage changes model and prompt for the pictures ("" = default).
func (c *Campus) SetImage(model, prompt string) error {
	model, prompt = strings.TrimSpace(model), strings.TrimSpace(prompt)
	if len(model) > maxModelLength || strings.ContainsFunc(model, unicode.IsControl) {
		return fmt.Errorf("der Name des Modells darf höchstens %d Zeichen ohne Steuerzeichen haben", maxModelLength)
	}
	if utf8.RuneCountInString(prompt) > maxPromptLength {
		return fmt.Errorf("der Prompt darf höchstens %d Zeichen haben", maxPromptLength)
	}
	if err := c.replaceSettings(map[string]any{"image_model": model, "image_prompt": prompt}); err != nil {
		return err
	}
	c.Settings.ImageModel, c.Settings.ImagePrompt = model, prompt
	return nil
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
	if s.SongsDir != "" && (!filepath.IsLocal(s.SongsDir) && !filepath.IsAbs(s.SongsDir) || winpath.IsDevice(s.SongsDir)) {
		return errors.New("songs_dir muss ein Ordner im Ordner der Gemeinde oder ein vollständiger Pfad sein")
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
	if err := c.replaceSettings(map[string]any{"template": settings.Template}); err != nil {
		return err
	}
	c.Settings = settings
	return nil
}

// SetSongsDir changes the directory with the song slides for everybody who
// uses this campus; "" = the default. Like SetTemplate, a directory inside the
// campus directory is stored relative to it.
func (c *Campus) SetSongsDir(path string) error {
	if path != "" {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("%q ist kein vollständiger Pfad", path)
		}
		path = filepath.Clean(path)
		if dir, err := filepath.Abs(c.Dir); err == nil {
			if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
				path = rel
			}
		}
	}
	settings := c.Settings
	settings.SongsDir = path
	if err := settings.validate(); err != nil {
		return err
	}
	if err := c.replaceSettings(map[string]any{"songs_dir": path}); err != nil {
		return err
	}
	c.Settings.SongsDir = path
	return nil
}

// Sources are the settings that say where birthdays and activities come
// from.
type Sources struct {
	BirthdayGroup, PastorGroup   string
	WithoutConsent               bool
	GroupCalendars               []string
	NewsTitle, BirthdayPostTitle string // "" = default
}

// maxTitleLength limits a title pattern of a post.
const maxTitleLength = 200

// SetSources changes where birthdays and activities come from.
func (c *Campus) SetSources(src Sources) error {
	if src.GroupCalendars == nil {
		src.GroupCalendars = []string{}
	}
	src.NewsTitle, src.BirthdayPostTitle = strings.TrimSpace(src.NewsTitle), strings.TrimSpace(src.BirthdayPostTitle)
	for _, title := range []string{src.NewsTitle, src.BirthdayPostTitle} {
		if len(title) > maxTitleLength || strings.ContainsFunc(title, unicode.IsControl) {
			return fmt.Errorf("der Titel eines Beitrags darf höchstens %d Zeichen ohne Steuerzeichen haben", maxTitleLength)
		}
	}
	if err := c.replaceSettings(map[string]any{
		"birthday_group": src.BirthdayGroup, "pastor_group": src.PastorGroup, "birthdays_without_consent": src.WithoutConsent,
		"group_calendars": src.GroupCalendars, "news_title": src.NewsTitle, "birthday_post_title": src.BirthdayPostTitle,
	}); err != nil {
		return err
	}
	c.Settings.BirthdayGroup, c.Settings.PastorGroup, c.Settings.GroupCalendars = src.BirthdayGroup, src.PastorGroup, src.GroupCalendars
	c.Settings.BirthdaysWithoutConsent = src.WithoutConsent
	c.Settings.NewsTitle, c.Settings.BirthdayPostTitle = src.NewsTitle, src.BirthdayPostTitle
	return nil
}

// replaceSettings writes single values. Others may have changed the file in
// the meantime, so all other values are kept as they are there.
func (c *Campus) replaceSettings(changes map[string]any) error {
	current, err := iolimit.ReadFile(c.settingsPath(), iolimit.MaxConfigBytes)
	if err != nil {
		return err
	}
	values := map[string]any{}
	if err := json.Unmarshal(current, &values); err != nil {
		return fmt.Errorf("%s ist fehlerhaft: %w", c.settingsPath(), err)
	}
	maps.Copy(values, changes)
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(c.settingsPath(), append(data, '\n'))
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
func (c *Campus) SongsDir() string {
	switch {
	case c.Settings.SongsDir == "":
		return filepath.Join(c.Dir, songsDir)
	case filepath.IsAbs(c.Settings.SongsDir):
		return c.Settings.SongsDir
	}
	return filepath.Join(c.Dir, c.Settings.SongsDir)
}

// DecksDir returns the directory with the created presentations.
func (c *Campus) DecksDir() string { return filepath.Join(c.Dir, decksDir) }

// ReadTemplate reads the template file.
func (c *Campus) ReadTemplate() ([]byte, error) { return ReadTemplateFile(c.TemplatePath()) }

// ReadTemplateFile reads a template with a size limit.
//
// The last file read is kept while its size and modification time stay the
// same: on a network drive reading takes seconds, and every preview needs it.
func ReadTemplateFile(path string) ([]byte, error) {
	if winpath.IsDevice(path) {
		return nil, fmt.Errorf("%s ist keine Datei", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s ist keine Datei", path)
	}
	lastTemplate.mu.Lock()
	defer lastTemplate.mu.Unlock()
	t := &lastTemplate
	if t.data != nil && t.path == path && t.size == info.Size() && t.modified.Equal(info.ModTime()) {
		return slices.Clone(t.data), nil
	}
	data, err := iolimit.ReadFile(path, maxTemplateBytes)
	if err != nil {
		return nil, err
	}
	t.path, t.size, t.modified, t.data = path, info.Size(), info.ModTime(), data
	return slices.Clone(data), nil
}

// lastTemplate is the template read last (see ReadTemplateFile).
var lastTemplate struct {
	mu       sync.Mutex
	path     string
	size     int64
	modified time.Time
	data     []byte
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

// Limits for the song directory, which may be large and on a network drive.
const (
	maxSongDepth   = 3     // subdirectories below the song directory
	maxSongEntries = 20000 // files and directories looked at
	maxSongChoices = 20
)

// SongFiles lists the presentations (.pptx) in the song directory and its
// subdirectories. A missing directory has none.
func (c *Campus) SongFiles() ([]string, error) {
	root := c.SongsDir()
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var files []string
	seen := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // an unreadable subdirectory
		}
		if seen++; seen > maxSongEntries {
			return fs.SkipAll
		}
		name := d.Name()
		if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$")) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if rel, err := filepath.Rel(root, path); err == nil && rel != "." && strings.Count(rel, string(filepath.Separator)) >= maxSongDepth {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(name), ".pptx") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// SongMatches are the song files for a song name.
type SongMatches struct {
	// Exact is the only file whose name is the song name (case and spaces
	// aside); "" when there is none or more than one.
	Exact string
	// Similar are the other files whose name contains the song name or is
	// contained in it (punctuation aside), and several exact ones.
	Similar []string
}

// MatchSongs finds the files for a song name among files (from SongFiles).
func MatchSongs(files []string, name string) SongMatches {
	plain := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	want, key := plain(name), textnorm.FoldAlnum(name)
	if key == "" {
		return SongMatches{}
	}
	var exact, similar []string
	for _, file := range files {
		base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		fold := textnorm.FoldAlnum(base)
		switch {
		case plain(base) == want:
			exact = append(exact, file)
		case fold == key, len(key) >= 4 && strings.Contains(fold, key), len(fold) >= 4 && strings.Contains(key, fold):
			similar = append(similar, file)
		}
	}
	m := SongMatches{Similar: similar}
	if len(exact) == 1 {
		m.Exact = exact[0]
	} else {
		m.Similar = append(exact, similar...)
	}
	sort.SliceStable(m.Similar, func(i, j int) bool { return len(m.Similar[i]) < len(m.Similar[j]) })
	if len(m.Similar) > maxSongChoices {
		m.Similar = m.Similar[:maxSongChoices]
	}
	return m
}

// deckName is the file name pattern of created presentations: "2026-12-31
// Gottesdienst.pptx", earlier versions "2026-12-31 Gottesdienst 1.bak.pptx"
// and the names of versions up to 1.1.0.18 ("2026-12-31_1030_godi.pptx").
// Only files with such a name are ever deleted.
var deckName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?: Gottesdienst(?: \d+\.bak)?|_\d{4}_[a-z0-9]+(?:_\d+)?)\.pptx$`)

// backupName marks an earlier version of a presentation.
var backupName = regexp.MustCompile(`(?i) \d+\.bak\.pptx$`)

// IsBackup reports whether a stored presentation is an earlier version.
func IsBackup(path string) bool { return backupName.MatchString(filepath.Base(path)) }

// DeckName is the file name of the presentation of a service.
func DeckName(start time.Time) string { return start.Format("2006-01-02") + " Gottesdienst.pptx" }

// SaveDeck stores a presentation in the directory of the campus.
func (c *Campus) SaveDeck(start time.Time, data []byte) (path, backup string, err error) {
	if err := os.MkdirAll(c.DecksDir(), 0o750); err != nil {
		return "", "", err
	}
	return SaveDeckIn(c.DecksDir(), start, data)
}

// SaveDeckIn stores a presentation as "yyyy-mm-dd Gottesdienst.pptx" in an
// existing directory. An earlier version, which may have been edited by hand,
// becomes "yyyy-mm-dd Gottesdienst <n>.bak.pptx" with the first free n; its
// name is returned as backup ("" = there was none).
func SaveDeckIn(dir string, start time.Time, data []byte) (path, backup string, err error) {
	path = filepath.Join(dir, DeckName(start))
	base := strings.TrimSuffix(DeckName(start), ".pptx")
	// Somebody else may save the same service meanwhile: try again.
	for range 5 {
		err := writeNew(path, data)
		if !errors.Is(err, os.ErrExist) {
			return path, backup, err
		}
		if backup, err = moveToBackup(dir, base, path); err != nil {
			return "", "", err
		}
	}
	return "", "", fmt.Errorf("%s wird gerade von jemand anderem gespeichert", path)
}

// moveToBackup renames a presentation to the first free backup name.
func moveToBackup(dir, base, path string) (string, error) {
	for n := 1; n <= 9999; n++ {
		backup := filepath.Join(dir, fmt.Sprintf("%s %d.bak.pptx", base, n))
		_, err := os.Lstat(backup)
		if err == nil {
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if err := os.Rename(path, backup); err != nil {
			return "", fmt.Errorf("%s lässt sich nicht in %s umbenennen (in PowerPoint geöffnet?): %w", filepath.Base(path), filepath.Base(backup), err)
		}
		return backup, nil
	}
	return "", fmt.Errorf("zu viele frühere Fassungen von %s", filepath.Base(path))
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
	decks, err := listDecks(c.DecksDir(), deckName)
	for i := range decks {
		decks[i].Expires = expiry(filepath.Base(decks[i].Path), decks[i].Modified, c.Settings.KeepMonths)
	}
	return decks, err
}

// datedName matches presentations whose name begins with the service date,
// whoever made them ("2026-10-18 Gottesdienst-v2.pptx").
var datedName = regexp.MustCompile(`(?i)^\d{4}-\d{2}-\d{2}.*\.pptx$`)

// DatedDecks lists the presentations in another directory (such as the
// personal output directory) whose name begins with a date, latest first;
// Expires stays empty. A missing directory has none.
func DatedDecks(dir string) ([]Deck, error) { return listDecks(dir, datedName) }

func listDecks(dir string, name *regexp.Regexp) ([]Deck, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var decks []Deck
	for _, e := range entries {
		if !e.Type().IsRegular() || !name.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // deleted in the meantime
		}
		decks = append(decks, Deck{Path: filepath.Join(dir, e.Name()), Modified: info.ModTime()})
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
	sermons, err := c.removeExpiredSermons(now)
	return append(removed, sermons...), errors.Join(append(errs, err)...)
}
