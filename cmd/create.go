package cmd

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/textnorm"
	"github.com/spf13/cobra"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/deck"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
	"github.com/janmz/churchtools-slides/internal/parish"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/rules"
	"github.com/janmz/churchtools-slides/internal/workspace"
)

var (
	dateFlag string
	dryRun   bool
)

// verseURL is the source of the verse of the week; replaced in tests.
var verseURL = kirchenjahr.BaseURL

var createCmd = &cobra.Command{
	Use:   "create",
	Short: "Folien für den nächsten Gottesdienst erstellen (Standard)",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  func(cmd *cobra.Command, _ []string) error { return runCreate(cmd) },
}

var layoutsCmd = &cobra.Command{
	Use:   "layouts",
	Short: "Folientemplates und Textfelder der Vorlage anzeigen",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  runLayouts,
}

var decksCmd = &cobra.Command{
	Use:   "decks",
	Short: "Gespeicherte Foliensätze anzeigen",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  runDecks,
}

func addCreateFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&dateFlag, "date", "", "Gottesdienst an diesem Tag (JJJJ-MM-TT) statt des nächsten")
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "Nur anzeigen, welche Folien entstehen")
}

// loadTemplate opens the template of the campus.
func (s *session) loadTemplate() (*pptx.Package, error) {
	if host := s.untrustedHost(); host != "" {
		return nil, fmt.Errorf("die Vorlage liegt auf dem Rechner %q, dem du noch nicht zugestimmt hast", host)
	}
	_, pkg, err := openTemplate(s.campus.TemplatePath())
	return pkg, err
}

// loadChecked opens template and rules and checks that they fit together.
func (s *session) loadChecked() (*pptx.Package, *rules.Set, error) {
	ruleSet, err := s.campus.ReadRules()
	if err != nil {
		return nil, nil, err
	}
	template, err := s.loadTemplate()
	if err != nil {
		return nil, nil, err
	}
	return template, ruleSet, deck.CheckTemplates(template.Layouts(), ruleSet)
}

// answers supplies what the running plan leaves open: terminal questions or
// the fields of the web interface.
type answers struct {
	// day chooses when a date has more than one name in the church year.
	day func(titles []string) (int, error)
	// songFile returns the slides of a song without a song book number; found
	// are the files of the song directory for its name.
	songFile func(song agenda.Song, found workspace.SongMatches) (string, error)
	// rules replaces the rule file, e.g. with unsaved rules of the editor;
	// their templates are not checked.
	rules *rules.Set
	// cache keeps loaded data between plans; nil = load everything.
	cache *planCache
	// lists may change which entries of a merged list come onto the slides;
	// nil = the entries found in all sources.
	lists func(list *deck.List)
	// progress gets what is being done, e.g. for the page; nil = nothing.
	progress func(text string)
	// sermon is the choice of the page for the sermon slides, stored for the
	// service; nil = the stored one.
	sermon *workspace.SermonChoice
}

// note reports progress, if somebody listens.
func (a answers) note(text string) {
	if a.progress != nil {
		a.progress(text)
	}
}

// loading is cachedLoad with a progress note when something is loaded.
func loading[T any](a answers, name, text string, load func() (T, error)) (T, error) {
	return cachedLoad(a.cache, name, func() (T, error) {
		a.note(text)
		return load()
	})
}

// job is the planned presentation for one service.
type job struct {
	event    ctapi.Event
	start    time.Time
	template *pptx.Package
	items    []agenda.Item
	steps    []deck.Step
	warnings []string
	// sermon is the position with the content "Predigt", nil = none; choice
	// is what was chosen for it.
	sermon *agenda.Item
	choice workspace.SermonChoice
}

// plan reads the running plan of the service and applies the rules.
func (s *session) plan(event ctapi.Event, next *ctapi.Event, a answers) (*job, error) {
	var template *pptx.Package
	ruleSet := a.rules
	var err error
	a.note("Vorlage und Regeln werden gelesen …")
	if ruleSet == nil {
		template, ruleSet, err = s.loadChecked()
	} else {
		template, err = s.loadTemplate()
	}
	if err != nil {
		return nil, err
	}
	items, err := loading(a, "items", "Ablauf wird aus ChurchTools gelesen …", func() ([]agenda.Item, error) { return agenda.Load(s.client, event.ID) })
	if err != nil {
		return nil, err
	}
	j := &job{event: event, start: event.StartDate.In(s.loc), template: template, items: items}
	in := deck.Input{
		Items: items, Rules: ruleSet, Service: deck.Service{Name: event.Name, Start: j.start},
		Verse: func() (kirchenjahr.Verse, error) {
			return loading(a, "verse", "Wochenspruch wird gelesen …", func() (kirchenjahr.Verse, error) { return loadVerse(j.start, a.day) })
		},
		SongFile: s.songFileFinder(j, a),
	}
	findLast := s.lastSlideFinder(j.start)
	in.LastSlide = func(template string) (string, int, error) {
		r, err := loading(a, "last:"+textnorm.FoldAlnum(template), "Frühere Foliensätze werden nach „"+template+"“ durchsucht …", func() (lastSlide, error) { return findLast(template) })
		return r.file, r.slide, err
	}
	source := s.parish()
	in.Birthdays = func(from, to time.Time) ([]parish.Birthday, error) {
		return loading(a, "birthdays", "Geburtstage werden aus ChurchTools gelesen …", func() ([]parish.Birthday, error) { return source.Birthdays(from, to) })
	}
	in.Activities = func(from, to time.Time) ([]parish.Activity, []string, error) {
		type result struct {
			activities []parish.Activity
			notes      []string
		}
		r, err := loading(a, "activities", "Termine und Abwesenheiten werden gelesen …", func() (result, error) {
			activities, notes, err := source.Activities(from, to)
			return result{activities, notes}, err
		})
		return r.activities, r.notes, err
	}
	newsTitle, birthdayTitle := s.campus.Settings.PostTitles()
	in.Posts = func() (deck.Posts, error) {
		return loading(a, "posts", "Beiträge der Gemeinde werden gelesen …", func() (deck.Posts, error) {
			found, err := source.LatestPosts(j.start, newsTitle, birthdayTitle)
			if err != nil {
				return deck.Posts{}, err
			}
			return deck.Posts{News: found[0], Birthdays: found[1]}, nil
		})
	}
	in.Select = a.lists
	if next != nil {
		service, err := loading(a, "next", "Nächster Gottesdienst wird gelesen …", func() (deck.Service, error) { return s.nextService(*next) })
		if err != nil {
			j.warnings = append(j.warnings, fmt.Sprintf("Dienste nicht lesbar, die Predigt im nächsten Gottesdienst fehlt: %v", err))
		}
		in.Next = &service
	}
	if err := s.sermon(j, a.sermon, &in); err != nil {
		return nil, err
	}
	a.note("Folien werden geplant …")
	steps, warnings, err := deck.Plan(in)
	j.steps, j.warnings = steps, append(j.warnings, warnings...)
	return j, err
}

// sermon reads the choice for the sermon slides, or stores the one given.
func (s *session) sermon(j *job, given *workspace.SermonChoice, in *deck.Input) error {
	j.sermon = deck.SermonItem(in.Items, in.Rules)
	choice, err := s.campus.Sermon(j.start)
	if err != nil {
		j.warnings = append(j.warnings, fmt.Sprintf("Auswahl zur Predigt nicht lesbar, es gilt „ohne Text“: %v", err))
	}
	if given != nil {
		for _, mode := range given.Modes {
			if !deck.ValidSermonMode(mode) {
				return fmt.Errorf("unbekannte Auswahl zur Predigt: %q", mode)
			}
		}
		choice = *given
		if err := s.campus.SaveSermon(j.start, choice); err != nil {
			return fmt.Errorf("auswahl zur Predigt nicht gespeichert: %w", err)
		}
	}
	choice.Modes = slices.DeleteFunc(slices.Clone(choice.Modes), func(m string) bool { return !deck.ValidSermonMode(m) })
	if len(choice.Modes) == 0 {
		choice.Modes = []string{deck.SermonFixed}
	}
	j.choice = choice
	in.Sermon = deck.Sermon{Modes: choice.Modes, German: choice.German, English: choice.English, Image: s.campus.SermonPicture(j.start)}
	return nil
}

// lastSlide is a slide in a stored presentation; file "" = none.
type lastSlide struct {
	file  string
	slide int
}

// lastSlideFinder searches the presentations of other services, in the
// directory of the campus and in the personal output directory, for a slide
// with a template: nearest service date first, then the current version
// before earlier ones (.bak), then the newer file. Unreadable files and slides
// that cannot be copied are skipped.
func (s *session) lastSlideFinder(start time.Time) func(template string) (lastSlide, error) {
	layouts := map[string][]string{} // file → layout of each copyable slide ("" = not), nil = unreadable
	return func(template string) (lastSlide, error) {
		decks, err := s.campus.Decks()
		if err != nil {
			return lastSlide{}, err
		}
		if dir := s.cfg.OutputDir; dir != "" && !workspace.IsDecksDir(dir) {
			more, err := workspace.DatedDecks(dir)
			if err != nil {
				return lastSlide{}, fmt.Errorf("zielordner: %w", err)
			}
			decks = append(decks, more...)
		}
		y, m, d := start.Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, s.loc)
		type candidate struct {
			workspace.Deck
			days   int
			backup bool
		}
		var candidates []candidate
		for _, stored := range decks {
			date, err := time.ParseInLocation(time.DateOnly, filepath.Base(stored.Path)[:10], s.loc)
			if err != nil || date.Equal(day) {
				continue // the service itself
			}
			days := int(math.Round(math.Abs(date.Sub(day).Hours()) / 24))
			candidates = append(candidates, candidate{stored, days, workspace.IsBackup(stored.Path)})
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			a, b := candidates[i], candidates[j]
			switch {
			case a.days != b.days:
				return a.days < b.days
			case a.backup != b.backup:
				return !a.backup
			}
			return a.Modified.After(b.Modified)
		})
		want := textnorm.FoldAlnum(template)
		for _, c := range candidates {
			names, ok := layouts[c.Path]
			if !ok {
				if pkg, err := deck.LoadOutline(c.Path); err == nil {
					names = pkg.SlideLayouts()
					for i := range names {
						if pkg.CheckSlideImport(i) != nil {
							names[i] = ""
						}
					}
				}
				layouts[c.Path] = names
			}
			for i, name := range names {
				if textnorm.FoldAlnum(name) == want {
					return lastSlide{c.Path, i}, nil
				}
			}
		}
		return lastSlide{}, nil
	}
}

// parish reads birthdays and activities with the settings of the campus.
func (s *session) parish() *parish.Source {
	settings := s.campus.Settings
	return &parish.Source{
		Client: s.client, Loc: s.loc, CampusID: settings.CampusID, SingleCampus: len(s.campuses) == 1,
		BirthdayGroup: settings.BirthdayGroup, PastorGroup: settings.PastorGroup, GroupCalendars: settings.GroupCalendars,
		WithoutConsent: settings.BirthdaysWithoutConsent,
	}
}

// savedDeck is a created presentation.
type savedDeck struct {
	slides int
	path   string // in the directory of the campus
	copied string // in the personal output directory, "" = none
}

// save builds the presentation, stores it and deletes expired ones; progress
// (nil = none) gets what is being done.
func (s *session) save(j *job, progress func(text string)) (savedDeck, error) {
	note := func(format string, args ...any) {
		if progress != nil {
			progress(fmt.Sprintf(format, args...))
		}
	}
	data, slides, warnings, err := deck.BuildWithProgress(j.template, j.steps, func(slides, done, total int) {
		note("%d Folien erzeugt (Schritt %d von %d) …", slides, done, total)
	})
	j.warnings = append(j.warnings, warnings...)
	if err != nil {
		return savedDeck{}, err
	}
	if err := ctcli.Interrupted(); err != nil {
		return savedDeck{}, err
	}
	s.removeExpired(j)
	result := savedDeck{slides: slides}
	note("Foliensatz mit %d Folien wird gespeichert …", slides)
	var backup string
	if result.path, backup, err = s.campus.SaveDeck(j.start, data); err != nil {
		return result, fmt.Errorf("foliensatz nicht gespeichert: %w", err)
	}
	noteBackup(j, backup)
	if absolute, err := filepath.Abs(result.path); err == nil {
		result.path = absolute
	}
	if dir := s.cfg.OutputDir; dir != "" {
		if workspace.IsDecksDir(dir) {
			j.warnings = append(j.warnings, "Nicht im Zielordner gespeichert: Er ist die Ablage einer Gemeinde, dort wird nach Ablauf der Frist gelöscht.")
		} else {
			note("Kopie im Zielordner wird gespeichert …")
			if result.copied, backup, err = workspace.SaveDeckIn(dir, j.start, data); err != nil {
				result.copied = ""
				j.warnings = append(j.warnings, fmt.Sprintf("Nicht im Zielordner gespeichert: %v", err))
			} else {
				noteBackup(j, backup)
			}
		}
	}
	return result, nil
}

// noteBackup tells where the former version of the presentation is now.
func noteBackup(j *job, backup string) {
	if backup != "" {
		j.warnings = append(j.warnings, "Die vorige Fassung heißt jetzt "+backup+".")
	}
}

// removeExpired deletes presentations whose storage period is over. A problem
// does not prevent the new presentation.
func (s *session) removeExpired(j *job) {
	removed, err := s.campus.RemoveExpired(time.Now())
	if err != nil {
		j.warnings = append(j.warnings, fmt.Sprintf("Abgelaufene Foliensätze nicht gelöscht: %v", err))
	}
	for _, name := range removed {
		j.warnings = append(j.warnings, "Aufbewahrungszeit abgelaufen, gelöscht: "+name)
	}
}

func runCreate(cmd *cobra.Command) error {
	s, err := openSession()
	if err != nil {
		return err
	}
	if _, _, err := s.loadChecked(); err != nil { // before any questions
		return fmt.Errorf("%w\nAlle Folientemplates zeigt 'churchtools-slides layouts'", err)
	}
	event, next, err := s.pickService(dateFlag)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "\n%s: %s am %s Uhr\n", textnorm.Printable(s.campus.Settings.CampusName), textnorm.Printable(event.Name), event.StartDate.In(s.loc).Format("02.01.2006 um 15:04"))

	j, err := s.plan(event, next, terminalAnswers(s.campus.SongsDir()))
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "\nFolien:")
	for _, step := range j.steps {
		fmt.Fprintf(out, "  %-30.30s  %s\n", textnorm.Printable(step.Source), textnorm.Printable(step.Summary()))
	}
	if dryRun {
		printWarnings(j.warnings)
		return nil
	}
	saved, err := s.save(j, nil)
	if err != nil {
		return err
	}
	printWarnings(j.warnings)
	fmt.Fprintf(out, "\nFertig: %d Folien gespeichert (wird %d Monate aufbewahrt):\n%s\n", saved.slides, s.campus.Settings.KeepMonths, saved.path)
	if saved.copied != "" {
		fmt.Fprintf(out, "Zusätzlich im Zielordner:\n%s\n", saved.copied)
	}
	return nil
}

func printWarnings(warnings []string) {
	if len(warnings) == 0 {
		return
	}
	fmt.Fprintln(os.Stderr, "\nBitte prüfen:")
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "  - %s\n", textnorm.Printable(w))
	}
}

// nextService reads the preacher of the next service. Without access to the
// duties the result has only day and time.
func (s *session) nextService(event ctapi.Event) (deck.Service, error) {
	duties, err := s.client.ListServices()
	return s.toService(event, duties), err
}

// loadVerse reads the verse of the week. choose is called when the day has
// more than one name (e.g. Reformationsfest on a Sunday).
func loadVerse(date time.Time, choose func(titles []string) (int, error)) (kirchenjahr.Verse, error) {
	client := kirchenjahr.NewClient(verseURL)
	days, err := client.Days(date)
	if err != nil {
		return kirchenjahr.Verse{}, err
	}
	index := 0
	if len(days) > 1 {
		titles := make([]string, len(days))
		for i, d := range days {
			titles[i] = d.Title
		}
		if index, err = choose(titles); err != nil {
			return kirchenjahr.Verse{}, err
		}
	}
	return client.Verse(days[index])
}

// terminalAnswers asks in the terminal; without one it uses defaults.
func terminalAnswers(songsDir string) answers {
	return answers{
		day: func(titles []string) (int, error) {
			if interactive() {
				return choose("Wochenspruch: Welcher Tag des Kirchenjahrs gilt?", titles)
			}
			fmt.Fprintf(os.Stderr, "Warnung: Mehrere Tage im Kirchenjahr (%s), verwendet wird der erste.\n", textnorm.Printable(strings.Join(titles, ", ")))
			return 0, nil
		},
		songFile: func(song agenda.Song, found workspace.SongMatches) (string, error) {
			if found.Exact != "" || !interactive() {
				return found.Exact, nil
			}
			if len(found.Similar) > 0 {
				options := append(slices.Clone(found.Similar), "Andere Datei angeben", "Ohne Liedfolien")
				i, err := choose(fmt.Sprintf("Welche Fassung der Liedfolien für %q?", song.Name), options)
				switch {
				case err != nil:
					return "", err
				case i < len(found.Similar):
					return found.Similar[i], nil
				case i == len(options)-1:
					return "", nil
				}
			}
			return askSongFile(song.Name, songsDir)
		},
	}
}

// songFileFinder returns a function that finds the slides of a song in the
// song directory and then calls ask. Each song is asked for only once; the
// directory is read once, and not at all on a computer the user has not
// confirmed.
func (s *session) songFileFinder(j *job, a answers) func(agenda.Song) (string, error) {
	ask := a.songFile
	known := map[string]string{}
	var files []string
	listed := false
	return func(song agenda.Song) (string, error) {
		key := textnorm.FoldAlnum(song.Name)
		if path, ok := known[key]; ok && key != "" {
			return path, nil
		}
		if !listed {
			listed = true
			dir := s.campus.SongsDir()
			var err error
			if host := s.untrustedHostOf(dir); host != "" {
				j.warnings = append(j.warnings, fmt.Sprintf("Der Liedordner liegt auf dem Rechner %q, dem du noch nicht zugestimmt hast – bitte den Liedordner einmal neu auswählen.", host))
			} else if files, err = loading(a, "songs:"+dir, "Liedordner wird durchsucht …", s.campus.SongFiles); err != nil {
				j.warnings = append(j.warnings, fmt.Sprintf("Liedordner %s nicht lesbar: %v", dir, err))
			}
		}
		path, err := ask(song, workspace.MatchSongs(files, song.Name))
		if err != nil {
			return "", err
		}
		known[key] = path
		return path, nil
	}
}

func askSongFile(name, songsDir string) (string, error) {
	if name == "" {
		name = "(ohne Namen)"
	}
	fmt.Fprintf(os.Stderr, "\nDas Lied %q steht nicht im Gesangbuch. Bitte die PowerPoint-Datei mit den Liedfolien angeben\n"+
		"(Datei in dieses Fenster ziehen; Eingabe = ohne Liedfolien weiter).\n"+
		"Tipp: Dateien im Ordner %s werden über den Liednamen automatisch gefunden.\n", textnorm.Printable(name), songsDir)
	for {
		line, err := ctcli.ReadLine("Datei: ")
		if err != nil {
			return "", err
		}
		path := cleanPath(line)
		if path == "" {
			return "", nil
		}
		if _, err := deck.LoadSongFile(path); err != nil {
			fmt.Fprintf(os.Stderr, "Nicht verwendbar: %s\n", textnorm.Printable(err.Error()))
			continue
		}
		return path, nil
	}
}

func runLayouts(cmd *cobra.Command, _ []string) error {
	s, err := openSession()
	if err != nil {
		return err
	}
	pkg, err := s.loadTemplate()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Folientemplates in %s:\n", s.campus.TemplatePath())
	for _, layout := range pkg.Layouts() {
		fmt.Fprintf(out, "\n%s\n", textnorm.Printable(layout.Name))
		for i, box := range layout.Boxes {
			fmt.Fprintf(out, "  %d. Textfeld, Mustertext: %s\n", i+1, textnorm.Printable(box.Prompt))
		}
	}
	return nil
}

func runDecks(cmd *cobra.Command, _ []string) error {
	s, err := openSession()
	if err != nil {
		return err
	}
	decks, err := s.campus.Decks()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if len(decks) == 0 {
		fmt.Fprintln(out, "Noch keine Foliensätze gespeichert.")
	}
	for _, d := range decks {
		fmt.Fprintf(out, "%s  (aufbewahrt bis %s)\n", d.Path, d.Expires.In(s.loc).Format("02.01.2006"))
	}
	return nil
}
