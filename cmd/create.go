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
	data, err := s.campus.ReadTemplate()
	if err != nil {
		return nil, fmt.Errorf("vorlage nicht lesbar: %w", err)
	}
	pkg, err := pptx.Open(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.campus.TemplatePath(), err)
	}
	return pkg, nil
}

func runCreate(cmd *cobra.Command) error {
	s, err := openSession()
	if err != nil {
		return err
	}
	ruleSet, err := s.campus.ReadRules()
	if err != nil {
		return err
	}
	template, err := s.loadTemplate()
	if err != nil {
		return err
	}
	if err := deck.CheckTemplates(template.Layouts(), ruleSet); err != nil {
		return fmt.Errorf("%w\nAlle Namen zeigt 'churchtools-slides layouts'", err)
	}

	event, nextEvent, err := s.pickService(dateFlag)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	start := event.StartDate.In(s.loc)
	fmt.Fprintf(out, "\n%s: %s am %s Uhr\n", textnorm.Printable(s.campus.Settings.CampusName), textnorm.Printable(event.Name), start.Format("02.01.2006 um 15:04"))

	items, err := agenda.Load(s.client, event.ID)
	if err != nil {
		return err
	}
	in := deck.Input{
		Items: items, Rules: ruleSet, Service: deck.Service{Name: event.Name, Start: start},
		Verse:    func() (kirchenjahr.Verse, error) { return loadVerse(start) },
		SongFile: s.songFileFinder(),
	}
	if nextEvent != nil {
		in.Next = s.nextService(*nextEvent)
	}
	steps, warnings, err := deck.Plan(in)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "\nFolien:")
	for _, step := range steps {
		fmt.Fprintf(out, "  %-30.30s  %s\n", textnorm.Printable(step.Source), textnorm.Printable(step.Summary()))
	}
	if dryRun {
		printWarnings(warnings)
		return nil
	}

	removeExpired(s)
	data, slides, buildWarnings, err := deck.Build(template, steps)
	if err != nil {
		return err
	}
	if err := ctcli.Interrupted(); err != nil {
		return err
	}
	path, err := s.campus.SaveDeck(start, event.Name, data)
	if err != nil {
		return fmt.Errorf("foliensatz nicht gespeichert: %w", err)
	}
	printWarnings(append(warnings, buildWarnings...))
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	fmt.Fprintf(out, "\nFertig: %d Folien gespeichert (wird %d Monate aufbewahrt):\n%s\n", slides, s.campus.Settings.KeepMonths, path)
	return nil
}

// removeExpired deletes presentations whose storage period is over. A problem
// does not prevent the new presentation.
func removeExpired(s *session) {
	removed, err := s.campus.RemoveExpired(time.Now())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: Abgelaufene Foliensätze nicht gelöscht: %s\n", textnorm.Printable(err.Error()))
	}
	for _, name := range removed {
		fmt.Fprintf(os.Stderr, "Aufbewahrungszeit abgelaufen, gelöscht: %s\n", name)
	}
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
// duties the slide shows only day and time.
func (s *session) nextService(event ctapi.Event) *deck.Service {
	duties, err := s.client.ListServices()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: Dienste nicht lesbar, die Predigt fehlt: %s\n", textnorm.Printable(err.Error()))
	}
	service := s.toService(event, duties)
	return &service
}

// loadVerse reads the verse of the week and asks when the day has more than
// one name (e.g. Reformationsfest on a Sunday).
func loadVerse(date time.Time) (kirchenjahr.Verse, error) {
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
		if interactive() {
			if index, err = choose("Wochenspruch: Welcher Tag des Kirchenjahrs gilt?", titles); err != nil {
				return kirchenjahr.Verse{}, err
			}
		} else {
			fmt.Fprintf(os.Stderr, "Warnung: Mehrere Tage im Kirchenjahr (%s), verwendet wird der erste.\n", textnorm.Printable(strings.Join(titles, ", ")))
		}
	}
	return client.Verse(days[index])
}

// songFileFinder returns a function that finds the slides of a song: first in
// the song directory, then by asking. Each song is asked for only once.
func (s *session) songFileFinder() func(agenda.Song) (string, error) {
	answers := map[string]string{}
	return func(song agenda.Song) (string, error) {
		key := textnorm.FoldAlnum(song.Name)
		if path, ok := answers[key]; ok && key != "" {
			return path, nil
		}
		path, err := s.campus.FindSong(song.Name)
		if err != nil {
			return "", err
		}
		if path == "" && interactive() {
			if path, err = askSongFile(song.Name, s.campus.SongsDir()); err != nil {
				return "", err
			}
		}
		answers[key] = path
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
