package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/textnorm"
	"github.com/spf13/cobra"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/deck"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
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
	// is the file from the song directory ("" = none).
	songFile func(song agenda.Song, found string) (string, error)
}

// job is the planned presentation for one service.
type job struct {
	event    ctapi.Event
	start    time.Time
	template *pptx.Package
	steps    []deck.Step
	warnings []string
}

// plan reads the running plan of the service and applies the rules.
func (s *session) plan(event ctapi.Event, next *ctapi.Event, a answers) (*job, error) {
	template, ruleSet, err := s.loadChecked()
	if err != nil {
		return nil, err
	}
	items, err := agenda.Load(s.client, event.ID)
	if err != nil {
		return nil, err
	}
	j := &job{event: event, start: event.StartDate.In(s.loc), template: template}
	in := deck.Input{
		Items: items, Rules: ruleSet, Service: deck.Service{Name: event.Name, Start: j.start},
		Verse:    func() (kirchenjahr.Verse, error) { return loadVerse(j.start, a.day) },
		SongFile: s.songFileFinder(a.songFile),
	}
	if next != nil {
		service, err := s.nextService(*next)
		if err != nil {
			j.warnings = append(j.warnings, fmt.Sprintf("Dienste nicht lesbar, die Predigt im nächsten Gottesdienst fehlt: %v", err))
		}
		in.Next = &service
	}
	steps, warnings, err := deck.Plan(in)
	j.steps, j.warnings = steps, append(j.warnings, warnings...)
	return j, err
}

// savedDeck is a created presentation.
type savedDeck struct {
	slides int
	path   string // in the directory of the campus
	copied string // in the personal output directory, "" = none
}

// save builds the presentation, stores it and deletes expired ones.
func (s *session) save(j *job) (savedDeck, error) {
	data, slides, warnings, err := deck.Build(j.template, j.steps)
	j.warnings = append(j.warnings, warnings...)
	if err != nil {
		return savedDeck{}, err
	}
	if err := ctcli.Interrupted(); err != nil {
		return savedDeck{}, err
	}
	s.removeExpired(j)
	result := savedDeck{slides: slides}
	if result.path, err = s.campus.SaveDeck(j.start, j.event.Name, data); err != nil {
		return result, fmt.Errorf("foliensatz nicht gespeichert: %w", err)
	}
	if absolute, err := filepath.Abs(result.path); err == nil {
		result.path = absolute
	}
	if dir := s.cfg.OutputDir; dir != "" {
		if workspace.IsDecksDir(dir) {
			j.warnings = append(j.warnings, "Nicht im Zielordner gespeichert: Er ist die Ablage einer Gemeinde, dort wird nach Ablauf der Frist gelöscht.")
		} else if result.copied, err = workspace.SaveDeckIn(dir, j.start, j.event.Name, data); err != nil {
			result.copied = ""
			j.warnings = append(j.warnings, fmt.Sprintf("Nicht im Zielordner gespeichert: %v", err))
		}
	}
	return result, nil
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
	saved, err := s.save(j)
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
		songFile: func(song agenda.Song, found string) (string, error) {
			if found != "" || !interactive() {
				return found, nil
			}
			return askSongFile(song.Name, songsDir)
		},
	}
}

// songFileFinder returns a function that finds the slides of a song in the
// song directory and then calls ask. Each song is asked for only once.
func (s *session) songFileFinder(ask func(agenda.Song, string) (string, error)) func(agenda.Song) (string, error) {
	known := map[string]string{}
	return func(song agenda.Song) (string, error) {
		key := textnorm.FoldAlnum(song.Name)
		if path, ok := known[key]; ok && key != "" {
			return path, nil
		}
		path, err := s.campus.FindSong(song.Name)
		if err != nil {
			return "", err
		}
		if path, err = ask(song, path); err != nil {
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
