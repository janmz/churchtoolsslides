package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctconfig"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/config"
	"github.com/janmz/churchtools-slides/internal/deck"
	"github.com/janmz/churchtools-slides/internal/rules"
	"github.com/janmz/churchtools-slides/internal/webui"
	"github.com/janmz/churchtools-slides/internal/winpath"
	"github.com/janmz/churchtools-slides/internal/workspace"
)

// accountLifetime limits how long login, campuses and group membership are
// reused between requests.
const accountLifetime = 10 * time.Minute

// webApp implements the actions of the web interface. It never asks in the
// terminal: open questions are returned to the page.
type webApp struct {
	version string
	port    int

	mu       sync.Mutex // one action at a time
	account  *account
	opened   time.Time
	allowed  map[string]bool  // editor groups the user is a member of
	titles   map[int][]string // campus → positions of recent running plans
	campusID int              // shown by the page, for downloads
	// cache holds what preview, creation and debug view loaded for one
	// service.
	cache *planCache
	// painting: a picture is being created, the lock is free meanwhile.
	painting bool
}

// cacheFor returns what was loaded for a service in the last minutes; reload
// drops it.
func (w *webApp) cacheFor(eventID int, reload bool) *planCache {
	if c := w.cache; reload || c == nil || c.eventID != eventID || time.Now().After(c.until) {
		w.cache = &planCache{eventID: eventID, until: time.Now().Add(cacheKeep), values: map[string]any{}}
	}
	return w.cache
}

func newWebApp(version string) *webApp { return &webApp{version: version} }

func (w *webApp) server(port int) *webui.Server {
	w.port = port
	return &webui.Server{
		Port: port,
		Actions: map[string]webui.Action{
			"state":     action(w, w.state),
			"login":     action(w, w.login),
			"setup":     action(w, w.setup),
			"template":  action(w, w.setTemplate),
			"songsDir":  action(w, w.setSongsDir),
			"trust":     action(w, w.trustHost),
			"output":    action(w, w.setOutput),
			"port":      action(w, w.setPort),
			"sources":   action(w, w.setSources),
			"groups":    action(w, w.groups),
			"rules":     action(w, w.rules),
			"saveRules": action(w, w.saveRules),
			"preview":   action(w, func(in jobInput) (*jobOutput, error) { return w.preview(in, nil) }),
			"debug":     action(w, w.debugRules),
			"create":    action(w, func(in jobInput) (*jobOutput, error) { return w.create(in, nil) }),
			"picture":   action(w, w.sermonPicture),
			"models":    action(w, w.comfyModels),
			"image":     action(w, w.setImage),
			// Not serialised: a missing network drive may take long.
			"browse": func(body []byte) (any, error) {
				in, err := webui.Decode[browseInput](body)
				if err != nil {
					return nil, err
				}
				return browse(in)
			},
		},
		Streams: map[string]webui.Stream{
			"preview": stream(w, w.preview),
			"create":  stream(w, w.create),
			"paint":   w.paintStream,
		},
		Deck: w.deckPath,
	}
}

// stream is action for a Stream.
func stream[In, Out any](w *webApp, run func(In, func(string)) (Out, error)) webui.Stream {
	return func(body []byte, progress func(string)) (any, error) {
		in, err := webui.Decode[In](body)
		if err != nil {
			return nil, err
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		out, err := run(in, progress)
		if err != nil {
			w.account = nil // log in again next time
		}
		return out, err
	}
}

// action decodes the request and runs one action at a time.
func action[In, Out any](w *webApp, run func(In) (Out, error)) webui.Action {
	return func(body []byte) (any, error) {
		in, err := webui.Decode[In](body)
		if err != nil {
			return nil, err
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		out, err := run(in)
		if err != nil {
			w.account = nil // log in again next time
		}
		return out, err
	}
}

// open returns the logged-in user.
func (w *webApp) open() (*account, error) {
	if w.account != nil && time.Since(w.opened) < accountLifetime {
		return w.account, nil
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	client, err := login(cfg)
	if err != nil {
		return nil, err
	}
	a, err := openAccount(cfg, client)
	if err != nil {
		return nil, err
	}
	w.account, w.opened, w.allowed = a, time.Now(), map[string]bool{}
	w.titles = map[int][]string{}
	return a, nil
}

func (w *webApp) checkPermission(a *account, group string) error {
	if w.allowed[group] {
		return nil
	}
	if err := checkPermission(a.client, a.user.ID, group); err != nil {
		return err
	}
	w.allowed[group] = true
	return nil
}

// session opens the directory of a campus; nil when it is not set up yet.
func (w *webApp) session(campusID int) (*session, error) {
	a, err := w.open()
	if err != nil {
		return nil, err
	}
	if _, ok := a.campusByID(campusID); !ok {
		return nil, errors.New("diese Gemeinde ist in ChurchTools nicht sichtbar")
	}
	campus, exists, err := workspace.Find(workDir, campusID)
	if err != nil || !exists {
		return nil, err
	}
	if err := w.checkPermission(a, campus.Settings.EditorGroup); err != nil {
		return nil, err
	}
	w.campusID = campusID
	return &session{account: a, campus: campus}, nil
}

// existing is session for actions that need a campus directory.
func (w *webApp) existing(campusID int) (*session, error) {
	s, err := w.session(campusID)
	if err == nil && s == nil {
		err = errors.New("diese Gemeinde ist noch nicht eingerichtet")
	}
	return s, err
}

type option struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// serviceOption is a service in the list of the page.
type serviceOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Day  string `json:"day"`  // YYYY-MM-DD
	Deck string `json:"deck"` // stored presentation of the day, "" = none
}

type storedDeck struct {
	Name string `json:"name"`
	Keep string `json:"keep"`
}

type stateInput struct {
	CampusID int    `json:"campusId"`
	From     string `json:"from"`
}

type stateOutput struct {
	Version    string   `json:"version"`
	Port       int      `json:"port"`
	WorkDir    string   `json:"workDir"`
	LoggedIn   bool     `json:"loggedIn"`
	Instance   string   `json:"instance"`
	MainURL    string   `json:"mainUrl"`
	Campuses   []option `json:"campuses"`
	CampusID   int      `json:"campusId"`
	CampusErr  string   `json:"campusError"`
	NeedsSetup bool     `json:"needsSetup"`
	Group      string   `json:"group"`
	// Template is the file in use or the suggestion for a new campus.
	Template    string `json:"template"`
	TemplateErr string `json:"templateError"`
	// TrustHost is a computer the user has to confirm before the template is
	// opened there.
	TrustHost string `json:"trustHost"`
	// TemplatePrivate: others cannot reach the file in this user's profile.
	TemplatePrivate bool            `json:"templatePrivate"`
	OutputDir       string          `json:"outputDir"`
	Services        []serviceOption `json:"services"`
	ServicesErr     string          `json:"servicesError"`
	Decks           []storedDeck    `json:"decks"`
	DecksDir        string          `json:"decksDir"`
	SongsDir        string          `json:"songsDir"`
	SongsDirDefault bool            `json:"songsDirDefault"`
	KeepMonths      int             `json:"keepMonths"`
	SavedPort       int             `json:"savedPort"`
	ServicesDays    int             `json:"servicesDays"`
	BirthdayGroup   string          `json:"birthdayGroup"`
	PastorGroup     string          `json:"pastorGroup"`
	WithoutConsent  bool            `json:"withoutConsent"`
	GroupCalendars  []string        `json:"groupCalendars"`
	NewsTitle       string          `json:"newsTitle"`
	BirthdayTitle   string          `json:"birthdayPostTitle"`
	ComfyURL        string          `json:"comfyUrl"`
	ImageModel      string          `json:"imageModel"`
	ImagePrompt     string          `json:"imagePrompt"`
}

// state returns everything the page shows. Problems of one part are reported
// there, so the others stay usable.
func (w *webApp) state(in stateInput) (*stateOutput, error) {
	out := &stateOutput{Version: w.version, Port: w.port, SavedPort: w.port, WorkDir: absolute(workDir), ServicesDays: searchDays}
	if !config.Exists(configPath) {
		return out, nil
	}
	stored, err := config.LoadFile(configPath)
	if err != nil {
		return nil, err
	}
	out.Instance, out.MainURL, out.OutputDir = stored.BaseURL, stored.MainURL, stored.OutputDir
	if stored.Port != 0 {
		out.SavedPort = stored.Port
	}
	a, err := w.open()
	if err != nil {
		return nil, err
	}
	out.LoggedIn, out.Instance = true, a.client.BaseURL()
	for _, c := range a.campuses {
		out.Campuses = append(out.Campuses, option{c.ID, c.Name})
	}
	campus, ok := a.campusByID(in.CampusID)
	if !ok {
		if campus, ok = a.knownCampus(); !ok {
			return out, nil // the page asks for the campus
		}
	}
	out.CampusID = campus.ID
	if a.user.CampusID != campus.ID && a.cfg.CampusID != campus.ID {
		a.cfg.CampusID = campus.ID
		if err := ctconfig.SetJSONKey(configPath, config.KeyCampusID, campus.ID); err != nil {
			return nil, err
		}
	}

	s, err := w.session(campus.ID)
	if err != nil {
		out.CampusErr = webui.PrintableLines(err.Error())
		return out, nil
	}
	if s == nil {
		out.NeedsSetup = true
		out.Group = workspace.DefaultSettings(campus.ID, campus.Name).EditorGroup
		if found := templateFiles(); len(found) == 1 {
			out.Template = absolute(found[0])
		}
		return out, nil
	}
	out.Template, out.KeepMonths = absolute(s.campus.TemplatePath()), s.campus.Settings.KeepMonths
	out.DecksDir, out.SongsDir = absolute(s.campus.DecksDir()), absolute(s.campus.SongsDir())
	out.SongsDirDefault = s.campus.Settings.SongsDir == ""
	settings := s.campus.Settings
	out.BirthdayGroup, out.PastorGroup, out.GroupCalendars = settings.BirthdayGroup, settings.PastorGroup, settings.GroupCalendars
	out.WithoutConsent = settings.BirthdaysWithoutConsent
	out.NewsTitle, out.BirthdayTitle = settings.PostTitles()
	out.ImageModel, out.ImagePrompt = settings.ImageSettings()
	out.ComfyURL = comfyURL(a.cfg)
	out.TemplatePrivate = winpath.InUserProfile(out.Template)
	if out.TrustHost = s.untrustedHost(); out.TrustHost != "" {
		out.TemplateErr = "" // the page asks
	} else if _, _, err := s.loadChecked(); err != nil {
		out.TemplateErr = webui.PrintableLines(err.Error())
	}
	services, err := s.servicesFrom(in.From)
	if err != nil {
		out.ServicesErr = webui.PrintableLines(err.Error())
	}
	decks, err := s.campus.Decks()
	if err != nil {
		return nil, err
	}
	saved := map[string]bool{}
	for _, d := range decks {
		name := filepath.Base(d.Path)
		saved[name] = true
		out.Decks = append(out.Decks, storedDeck{name, d.Expires.In(s.loc).Format("02.01.2006")})
	}
	for _, e := range services {
		start := e.StartDate.In(s.loc)
		o := serviceOption{ID: e.ID, Name: start.Format("02.01.2006, 15:04") + " Uhr – " + e.Name, Day: start.Format(time.DateOnly)}
		if name := workspace.DeckName(start); saved[name] {
			o.Deck = name
		}
		out.Services = append(out.Services, o)
	}
	return out, nil
}

// servicesFrom lists the services from a day (YYYY-MM-DD) on, "" = now.
func (s *session) servicesFrom(day string) ([]ctapi.Event, error) {
	from := time.Now()
	if day != "" {
		var err error
		if from, err = time.ParseInLocation("2006-01-02", day, s.loc); err != nil {
			return nil, errors.New("ungültiges Datum")
		}
	}
	return s.campusServices(from)
}

type loginInput struct {
	Instance string `json:"instance"`
	MainURL  string `json:"mainUrl"`
	Token    string `json:"token"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginOutput struct {
	// SuggestMain is the central instance named by the instance. The user has
	// to confirm it before any credentials are sent there.
	SuggestMain string `json:"suggestMain"`
}

func (w *webApp) login(in loginInput) (*loginOutput, error) {
	// Only the file: values from CT_* must never be written to disk.
	var cfg config.Config
	if config.Exists(configPath) {
		var err error
		if cfg, err = config.LoadFile(configPath); err != nil {
			return nil, err
		}
	}
	cfg.BaseURL = ctconfig.NormalizeBaseURL(in.Instance)
	if err := ctconfig.ValidateInstanceURL("ChurchTools-Instanz", cfg.BaseURL); err != nil {
		return nil, err
	}
	if cfg.MainURL = ""; strings.TrimSpace(in.MainURL) != "" {
		cfg.MainURL = ctconfig.NormalizeBaseURL(in.MainURL)
	}
	if strings.TrimSpace(in.Token) != "" {
		cfg.UseLoginToken(in.Token)
	} else {
		cfg.UsePassword(in.Username, in.Password)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if _, err := login(cfg); err != nil {
		if cfg.MainURL == "" {
			if found, discoverErr := ctapi.DiscoverMainInstanceURL(cfg.BaseURL); discoverErr == nil {
				return &loginOutput{SuggestMain: found}, nil
			}
		}
		return nil, err
	}
	if err := config.Save(configPath, cfg); err != nil {
		return nil, err
	}
	w.account = nil
	return &loginOutput{}, nil
}

type done struct{}

type setupInput struct {
	CampusID int    `json:"campusId"`
	Group    string `json:"group"`
	Template string `json:"template"`
}

// setup creates the directory of a campus. The template stays where it is.
func (w *webApp) setup(in setupInput) (*done, error) {
	a, err := w.open()
	if err != nil {
		return nil, err
	}
	campus, ok := a.campusByID(in.CampusID)
	if !ok {
		return nil, errors.New("bitte eine Gemeinde wählen")
	}
	if _, exists, err := workspace.Find(workDir, campus.ID); err != nil || exists {
		return nil, errors.Join(err, errors.New("diese Gemeinde ist schon eingerichtet"))
	}
	settings := workspace.DefaultSettings(campus.ID, campus.Name)
	settings.EditorGroup = strings.TrimSpace(in.Group)
	if err := w.checkPermission(a, settings.EditorGroup); err != nil {
		return nil, err
	}
	if settings.Template, err = checkTemplatePath(in.Template); err != nil {
		return nil, err
	}
	if err := a.trust(winpath.Host(settings.Template)); err != nil { // chosen by the user
		return nil, err
	}
	_, err = workspace.Create(workDir, settings, nil)
	return &done{}, err
}

func checkTemplatePath(path string) (string, error) {
	if path = cleanPath(path); !filepath.IsAbs(path) {
		return "", errors.New("bitte die PowerPoint-Vorlage auswählen")
	}
	if winpath.IsDevice(path) {
		return "", errors.New("bitte eine PowerPoint-Datei auswählen")
	}
	_, _, err := openTemplate(path)
	return filepath.Clean(path), err
}

type pathInput struct {
	CampusID int    `json:"campusId"`
	Path     string `json:"path"`
}

func (w *webApp) setTemplate(in pathInput) (*done, error) {
	w.cache = nil // the settings change what is loaded
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	path, err := checkTemplatePath(in.Path)
	if err != nil {
		return nil, err
	}
	if err := s.trust(winpath.Host(path)); err != nil { // chosen by the user
		return nil, err
	}
	return &done{}, s.campus.SetTemplate(path)
}

// setSongsDir changes the song directory of the campus; "" = the default.
func (w *webApp) setSongsDir(in pathInput) (*done, error) {
	w.cache = nil // the settings change what is loaded
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	if in.Path != "" {
		if !filepath.IsAbs(in.Path) || winpath.IsDevice(in.Path) {
			return nil, fmt.Errorf("%q ist kein vollständiger Pfad", in.Path)
		}
		if err := s.trust(winpath.Host(in.Path)); err != nil { // chosen by the user
			return nil, err
		}
		if info, err := os.Stat(in.Path); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s ist kein Ordner", in.Path)
		}
	}
	return &done{}, s.campus.SetSongsDir(in.Path)
}

type trustInput struct {
	CampusID int    `json:"campusId"`
	Host     string `json:"host"`
}

// trustHost confirms the computer with the template. It must be the one shown
// to the user; the shared settings may have changed since.
func (w *webApp) trustHost(in trustInput) (*done, error) {
	w.cache = nil // the settings change what is loaded
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	if in.Host == "" || in.Host != s.untrustedHost() {
		return nil, errors.New("die Vorlage wurde inzwischen geändert – bitte neu laden")
	}
	return &done{}, s.trust(in.Host)
}

// setOutput changes the personal output directory, "" = none.
func (w *webApp) setOutput(in pathInput) (*done, error) {
	w.cache = nil // the settings change what is loaded
	a, err := w.open()
	if err != nil {
		return nil, err
	}
	dir := cleanPath(in.Path)
	if dir != "" {
		if err := webui.CheckOutputDir(dir); err != nil {
			return nil, err
		}
		if workspace.IsDecksDir(dir) {
			return nil, errors.New("dieser Ordner ist die Ablage einer Gemeinde, dort wird nach Ablauf der Frist gelöscht – bitte einen anderen wählen")
		}
		dir = filepath.Clean(dir)
	}
	if err := ctconfig.SetJSONKey(configPath, config.KeyOutputDir, dir); err != nil {
		return nil, err
	}
	a.cfg.OutputDir = dir
	return &done{}, nil
}

type sourcesInput struct {
	CampusID       int      `json:"campusId"`
	BirthdayGroup  string   `json:"birthdayGroup"`
	PastorGroup    string   `json:"pastorGroup"`
	WithoutConsent bool     `json:"withoutConsent"`
	GroupCalendars []string `json:"groupCalendars"`
	NewsTitle      string   `json:"newsTitle"`
	BirthdayTitle  string   `json:"birthdayPostTitle"`
}

// setSources stores the groups and calendars for birthdays and activities.
func (w *webApp) setSources(in sourcesInput) (*done, error) {
	w.cache = nil // the settings change what is loaded
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	for _, name := range []*string{&in.BirthdayGroup, &in.PastorGroup} {
		if *name = strings.TrimSpace(*name); *name == "" {
			continue
		}
		if _, err := s.client.FindGroupByName(*name); err != nil {
			return nil, err
		}
	}
	var calendars []string
	for _, name := range in.GroupCalendars {
		if name = strings.TrimSpace(name); name != "" {
			calendars = append(calendars, name)
		}
	}
	return &done{}, s.campus.SetSources(workspace.Sources{
		BirthdayGroup: in.BirthdayGroup, PastorGroup: in.PastorGroup, WithoutConsent: in.WithoutConsent, GroupCalendars: calendars,
		NewsTitle: in.NewsTitle, BirthdayPostTitle: in.BirthdayTitle,
	})
}

type groupsOutput struct {
	Groups []string `json:"groups"`
}

// groups lists the names of the groups of the campus for the selection of
// the birthday and pastor groups, sorted and without duplicates.
func (w *webApp) groups(in campusInput) (*groupsOutput, error) {
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	groups, err := s.client.ListGroups(ctapi.GroupListOptions{CampusID: in.CampusID})
	if err != nil {
		return nil, err
	}
	out := &groupsOutput{Groups: []string{}}
	seen := map[string]bool{}
	for _, g := range groups {
		name := strings.TrimSpace(g.Name)
		if key := strings.ToLower(name); name != "" && !seen[key] {
			seen[key] = true
			out.Groups = append(out.Groups, name)
		}
	}
	slices.SortFunc(out.Groups, func(a, b string) int { return strings.Compare(textnorm.FoldAlnum(a), textnorm.FoldAlnum(b)) })
	return out, nil
}

type portInput struct {
	Port int `json:"port"`
}

// setPort stores the port for the next start.
func (w *webApp) setPort(in portInput) (*done, error) {
	if err := config.ValidatePort(in.Port); err != nil {
		return nil, err
	}
	if !config.Exists(configPath) {
		return nil, errors.New("bitte zuerst anmelden")
	}
	return &done{}, ctconfig.SetJSONKey(configPath, config.KeyPort, in.Port)
}

type jobInput struct {
	CampusID int    `json:"campusId"`
	From     string `json:"from"`
	EventID  int    `json:"eventId"`
	// Day is the chosen name of the day in the church year.
	Day string `json:"day"`
	// Songs maps song names to files chosen on the page; noSongFile = none.
	Songs map[string]string `json:"songs"`
	// Lists maps entries of merged lists (ListItem.Key) to the choice on the
	// page; missing ones keep their default.
	Lists map[string]bool `json:"lists"`
	// Reload loads everything again instead of using what was loaded for
	// this service in the last minutes.
	Reload bool `json:"reload"`
	// Sermon is the choice for the sermon slides; nil = the stored one.
	Sermon *sermonInput `json:"sermon"`
}

type stepOutput struct {
	Source string `json:"source"`
	Agenda string `json:"agenda"` // exact texts of the running plan
	Text   string `json:"text"`
}

type songOutput struct {
	Name string `json:"name"`
	Path string `json:"path"` // "" = without song slides
	// Choices are the files of the song directory that may fit.
	Choices []string `json:"choices"`
	// Pending: there is no exact match, the user has to choose.
	Pending bool `json:"pending"`
}

// noSongFile is the answer "without song slides".
const noSongFile = "-"

// listOutput is a merged list (birthdays, activities, preview).
type listOutput struct {
	Source  string       `json:"source"`
	Content string       `json:"content"`
	Sources []string     `json:"sources"`
	Notes   []string     `json:"notes"`
	Same    bool         `json:"same"` // all sources agree
	Items   []itemOutput `json:"items"`
}

type itemOutput struct {
	Key      string   `json:"key"`
	Text     string   `json:"text"`
	Sources  []string `json:"sources"`
	Variants []string `json:"variants"`
	Differs  bool     `json:"differs"`
	Checked  bool     `json:"checked"`
}

type jobOutput struct {
	Steps    []stepOutput  `json:"steps"`
	Warnings []string      `json:"warnings"`
	Days     []string      `json:"days"`
	Day      string        `json:"day"`
	Songs    []songOutput  `json:"songs"`
	Lists    []listOutput  `json:"lists"`
	Sermon   *sermonOutput `json:"sermon"` // nil = no rule "Predigt" applies
	// Only after create:
	Slides int    `json:"slides"`
	Path   string `json:"path"`
	Copied string `json:"copied"`
}

// plan plans the presentation with the answers given on the page.
func (w *webApp) plan(in jobInput, ruleSet *rules.Set, cache *planCache, progress func(string)) (*session, *job, *jobOutput, error) {
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, nil, nil, err
	}
	services, err := cachedLoad(cache, "services:"+in.From, func() ([]ctapi.Event, error) { return s.servicesFrom(in.From) })
	if err != nil {
		return nil, nil, nil, err
	}
	index := -1
	for i, e := range services {
		if e.ID == in.EventID {
			index = i
		}
	}
	if index < 0 {
		return nil, nil, nil, errors.New("der Gottesdienst ist nicht mehr in der Liste – bitte neu laden")
	}
	var next *ctapi.Event
	if index+1 < len(services) {
		next = &services[index+1]
	}

	out := &jobOutput{}
	var sermon *workspace.SermonChoice
	if in.Sermon != nil {
		sermon = &workspace.SermonChoice{Modes: in.Sermon.Modes, German: in.Sermon.German, English: in.Sermon.English}
	}
	j, err := s.plan(services[index], next, answers{
		rules: ruleSet, cache: cache, progress: progress, sermon: sermon,
		day: func(titles []string) (int, error) {
			out.Days, out.Day = titles, titles[0]
			for i, title := range titles {
				if title == in.Day {
					out.Day = title
					return i, nil
				}
			}
			return 0, nil
		},
		songFile: func(song agenda.Song, found workspace.SongMatches) (string, error) {
			entry := songOutput{Name: song.Name, Choices: []string{}}
			if found.Exact != "" {
				entry.Path = absolute(found.Exact)
				entry.Choices = append(entry.Choices, entry.Path)
			}
			for _, file := range found.Similar {
				entry.Choices = append(entry.Choices, absolute(file))
			}
			switch chosen := in.Songs[song.Name]; {
			case chosen == noSongFile:
				entry.Path = ""
			case chosen != "":
				if !filepath.IsAbs(chosen) || winpath.IsDevice(chosen) {
					return "", fmt.Errorf("%q ist kein vollständiger Pfad", chosen)
				}
				// Checked once: a later click must not read the file again.
				if _, err := cachedLoad(cache, "song:"+chosen, func() (bool, error) {
					_, err := deck.LoadSongFile(chosen)
					return true, err
				}); err != nil {
					return "", err
				}
				entry.Path = chosen
			case found.Exact == "" && len(found.Similar) > 0:
				entry.Pending = true
			}
			out.Songs = append(out.Songs, entry)
			return entry.Path, nil
		},
		lists: func(list *deck.List) {
			shown := listOutput{
				Source: textnorm.Printable(list.Source), Content: string(list.Content), Same: list.Same(),
				Sources: printable(list.Sources), Notes: printable(list.Notes), Items: []itemOutput{},
			}
			for i := range list.Items {
				item := &list.Items[i]
				if checked, ok := in.Lists[item.Key]; ok {
					item.Checked = checked
				}
				shown.Items = append(shown.Items, itemOutput{
					Key: item.Key, Text: textnorm.Printable(item.Text), Sources: printable(item.Sources),
					Variants: printable(item.Variants), Differs: item.Differs, Checked: item.Checked,
				})
			}
			out.Lists = append(out.Lists, shown)
		},
	})
	if err == nil {
		out.Sermon = s.sermonOutput(j)
	}
	return s, j, out, err
}

// printable makes texts from ChurchTools safe to show; never nil.
func printable(texts []string) []string {
	out := make([]string, 0, len(texts))
	for _, t := range texts {
		out = append(out, textnorm.Printable(t))
	}
	return out
}

func (o *jobOutput) describe(j *job) {
	for _, step := range j.steps {
		o.Steps = append(o.Steps, stepOutput{textnorm.Printable(step.Source), textnorm.Printable(step.Agenda), textnorm.Printable(step.Summary())})
	}
	for _, warning := range j.warnings {
		o.Warnings = append(o.Warnings, textnorm.Printable(warning))
	}
}

func (w *webApp) preview(in jobInput, progress func(string)) (*jobOutput, error) {
	_, j, out, err := w.plan(in, nil, w.cacheFor(in.EventID, in.Reload), progress)
	if err != nil {
		return nil, err
	}
	out.describe(j)
	return out, nil
}

// create builds what the preview showed: what was loaded for it is used
// again (see jobInput.Reload).
func (w *webApp) create(in jobInput, progress func(string)) (*jobOutput, error) {
	s, j, out, err := w.plan(in, nil, w.cacheFor(in.EventID, in.Reload), progress)
	if err != nil {
		return nil, err
	}
	for _, song := range out.Songs {
		if song.Pending {
			return nil, fmt.Errorf("bitte zuerst wählen, welche Liedfolien für „%s“ verwendet werden", textnorm.Printable(song.Name))
		}
	}
	saved, err := s.save(j, progress)
	if err != nil {
		return nil, err
	}
	out.describe(j)
	out.Slides, out.Path, out.Copied = saved.slides, saved.path, saved.copied
	return out, nil
}

// deckPath finds a stored presentation of the campus shown by the page. Only
// names from the list are accepted.
func (w *webApp) deckPath(name string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, err := w.existing(w.campusID)
	if err != nil {
		return "", err
	}
	decks, err := s.campus.Decks()
	if err != nil {
		return "", err
	}
	for _, d := range decks {
		if filepath.Base(d.Path) == name {
			return d.Path, nil
		}
	}
	return "", errors.New("diesen Foliensatz gibt es nicht mehr")
}

type browseInput struct {
	Path string `json:"path"`
	Kind string `json:"kind"` // template, song or dir
}

func browse(in browseInput) (webui.Listing, error) {
	extensions := map[string][]string{"template": {".potx", ".potm", ".pptx"}, "song": {".pptx"}}[in.Kind]
	return webui.Browse(in.Path, extensions, []string{absolute(workDir)})
}

// absolute shows a path independent of the current directory.
func absolute(path string) string {
	if full, err := filepath.Abs(path); err == nil {
		return full
	}
	return path
}
