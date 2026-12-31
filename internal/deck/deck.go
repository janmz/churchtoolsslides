// Package deck turns a running plan and a rule set into a list of slides and
// builds the presentation from it.
package deck

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/iolimit"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/bible"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
	"github.com/janmz/churchtools-slides/internal/parish"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// Text box positions on a slide template (0 = first).
const (
	firstBox  = 0
	secondBox = 1
)

// Service is a church service (Gottesdienst).
type Service struct {
	Name      string
	Start     time.Time // in local time of the congregation
	Preacher  string    // "" = nobody entered yet
	Confirmed bool      // the preacher has confirmed
}

// Input is everything the planning needs.
type Input struct {
	Service Service
	Next    *Service // the service after Service, nil = none found
	Items   []agenda.Item
	Rules   *rules.Set
	// Verse loads the verse of the week; called only when a rule needs it.
	Verse func() (kirchenjahr.Verse, error)
	// SongFile returns the presentation with the slides of a song that is not
	// in the song book; "" when there is none.
	SongFile func(song agenda.Song) (string, error)
	// Birthdays and Activities load what happens from one day to another
	// (both inclusive); called only when a rule needs it.
	Birthdays  func(from, to time.Time) ([]parish.Birthday, error)
	Activities func(from, to time.Time) (activities []parish.Activity, notes []string, err error)
	// Posts loads the posts of the campus with events and birthdays, a second
	// source for the lists; nil = none.
	Posts func() (Posts, error)
	// Select may change which entries of a merged list come onto the slides;
	// nil = the entries found in all sources.
	Select func(list *List)
	// LastSlide finds the slide with this template in the stored presentation
	// of the nearest other service; file "" = none. nil = never one.
	LastSlide func(template string) (file string, slide int, err error)
	// Sermon is the choice for the content "Predigt".
	Sermon Sermon
}

// Step is one slide, or all slides of a song file.
type Step struct {
	Source   string // position in the running plan
	Agenda   string // exact texts of that position; "" before and after
	Item     int    // index in Input.Items + 1; 0 = before or after
	Template string
	// Heading goes into the title line, in the format of the template's
	// headings (see pptx.Slide.SetHeading); "" = none.
	Heading   string
	Texts     map[int][]pptx.Paragraph // text box → text
	Columns   map[int]int              // text box → number of columns
	HideLabel []int                    // text boxes whose label is covered
	SongFile  string                   // append this presentation instead
	CopyFile  string                   // or copy slide CopySlide of this one
	CopySlide int
	// Parallel is a second text beside the first box (two translations).
	Parallel []pptx.Paragraph
	// Background is a picture file behind the slide, "" = none.
	Background string
	shared     bool // further contents may fill this slide
}

// Summary describes the step in one line.
func (s Step) Summary() string {
	if s.SongFile != "" {
		return "Liedfolien aus " + s.SongFile
	}
	if s.CopyFile != "" {
		return fmt.Sprintf("%s | %d. Folie aus %s", s.Template, s.CopySlide+1, filepath.Base(s.CopyFile))
	}
	parts := []string{s.Template}
	if s.Heading != "" {
		parts = append(parts, s.Heading)
	}
	for _, box := range []int{firstBox, secondBox} {
		var lines []string
		for _, p := range s.Texts[box] {
			lines = append(lines, strings.ReplaceAll(p.Text, "\t", " "))
		}
		if box == firstBox && len(s.Parallel) > 0 {
			lines = append(lines, "‖")
			for _, p := range s.Parallel {
				lines = append(lines, p.Text)
			}
		}
		if len(lines) > 0 {
			parts = append(parts, strings.Join(lines, " / "))
		}
	}
	if s.Background != "" {
		parts = append(parts, "Hintergrundbild "+filepath.Base(s.Background))
	}
	return strings.Join(parts, " | ")
}

// planner collects steps and warnings.
type planner struct {
	in       Input
	steps    []Step
	warnings []string
	// The posts are loaded once, when a list needs them.
	postsLoaded bool
	loadedPosts Posts
	postsErr    error
}

// Plan applies the rules to the running plan. Problems that still allow a
// presentation are returned as warnings.
func Plan(in Input) (steps []Step, warnings []string, err error) {
	p := &planner{in: in}
	if err := p.apply(rules.Before, in.Rules.Before(), nil); err != nil {
		return nil, nil, err
	}
	for i, item := range in.Items {
		actions := in.Rules.For(item)
		if len(actions) == 0 {
			if !item.IsHeader() {
				p.warn("Keine Regel für Ablaufpunkt %q – keine Folie erzeugt.", item.Label())
			}
			continue
		}
		from := len(p.steps)
		if err := p.apply(item.Label(), actions, &item); err != nil {
			return nil, nil, err
		}
		for j := from; j < len(p.steps); j++ {
			p.steps[j].Item = i + 1
		}
	}
	if err := p.apply(rules.After, in.Rules.After(), nil); err != nil {
		return nil, nil, err
	}
	if len(p.steps) == 0 {
		return nil, p.warnings, errors.New("aus Ablauf und Regeln ergeben sich keine Folien")
	}
	return p.steps, p.warnings, nil
}

func (p *planner) warn(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

// apply runs all actions of one position.
func (p *planner) apply(source string, actions []rules.Action, item *agenda.Item) error {
	first := len(p.steps)
	pulled := 0 // slides moved to the front of this position
	for _, action := range actions {
		if item == nil && action.Content.NeedsItem() {
			return fmt.Errorf("regeldatei Zeile %d: %q braucht einen Ablaufpunkt und ist bei %s nicht möglich", action.Line, action.Content, source)
		}
		step := Step{Source: source, Template: action.Template, Texts: map[int][]pptx.Paragraph{}}
		if item != nil {
			step.Agenda = item.Exact()
		}
		switch action.Content {
		case rules.Song:
			for _, song := range item.Songs() {
				if err := p.addSong(step, song); err != nil {
					return err
				}
			}
			continue
		case rules.Birthdays:
			p.addBirthdays(step)
			continue
		case rules.Activities:
			p.addActivities(step)
			continue
		case rules.Preview:
			p.addPreview(step)
			continue
		case rules.NoSlide:
			continue
		case rules.Sermon:
			p.addSermon(step, item)
			continue
		case rules.CopyLast:
			p.copyLast(&step)
		case rules.CollectionSong:
			for _, song := range item.CollectionSongs() {
				if !song.InSongbook() {
					p.warn("%s: Kollektelied ohne GB-/EB-Nummer – im 1. Textfeld steht nur „Lied“.", source)
				}
				p.steps = append(p.steps, p.songSlide(step, song, true))
			}
			continue
		case rules.SpecialSong:
			lines := item.SpecialSong()
			if len(lines) == 0 {
				p.warn("%s: Für das Sonderlied steht kein Text zwischen „ - “ und keine Bemerkung im Ablauf.", source)
			} else {
				step.Texts[secondBox] = pptx.Lines(lines...)
			}
			step.HideLabel = []int{firstBox} // no number: cover "Lied-Nr."
		case rules.Title:
			step.Heading = item.Title
		case rules.Pull:
			if !p.hasTemplate(step.Template) {
				p.steps = slices.Insert(p.steps, first+pulled, step)
				pulled++
			}
			continue
		case rules.Reading:
			passage, exact := item.Reading()
			if exact {
				passage = bible.Normalize(passage)
			} else {
				p.warn("%s: Keine Bibelstelle erkannt, bitte die Folie prüfen.", source)
			}
			step.Texts[firstBox] = pptx.Lines("Lesung:\t" + passage)
		}
		if action.Content.Fills() {
			p.fill(p.sharedStep(first, step), action.Content)
			continue
		}
		p.steps = append(p.steps, step)
	}
	return nil
}

// copyLast finds the slide to copy; without one the slide stays empty.
func (p *planner) copyLast(step *Step) {
	file, slide := "", 0
	var err error
	if p.in.LastSlide != nil {
		file, slide, err = p.in.LastSlide(step.Template)
	}
	switch {
	case err != nil:
		p.warn("%s: Frühere Folie %q nicht lesbar, Folie ohne Text: %v", step.Source, step.Template, err)
	case file == "":
		p.warn("%s: Keine frühere Folie %q gefunden – Folie ohne Text.", step.Source, step.Template)
	default:
		step.CopyFile, step.CopySlide = file, slide
	}
}

// hasTemplate reports whether a slide with this template was planned already.
func (p *planner) hasTemplate(template string) bool {
	return slices.ContainsFunc(p.steps, func(s Step) bool { return textnorm.FoldAlnum(s.Template) == textnorm.FoldAlnum(template) })
}

// sharedStep returns the directly preceding slide of the same position and
// template, so that e.g. Tagesvers and Lieder share the first slide.
func (p *planner) sharedStep(first int, step Step) *Step {
	last := len(p.steps) - 1
	if last < first || !p.steps[last].shared || p.steps[last].Template != step.Template {
		step.shared = true
		p.steps = append(p.steps, step)
		last = len(p.steps) - 1
	}
	return &p.steps[last]
}

func (p *planner) fill(step *Step, content rules.Content) {
	switch content {
	case rules.Verse:
		verse, err := p.in.Verse()
		if err != nil {
			p.warn("Wochenspruch fehlt: %v", err)
			return
		}
		step.Texts[firstBox] = pptx.Lines(verse.Text)
		if verse.Reference != "" {
			step.Texts[firstBox] = append(step.Texts[firstBox], pptx.Paragraph{Text: bible.Normalize(verse.Reference), Right: true, Italic: true})
		}
	case rules.SongList:
		if numbers := songNumbers(p.in.Items); len(numbers) > 0 {
			step.Texts[secondBox] = pptx.Lines(strings.Join(numbers, ", "))
		} else {
			step.HideLabel = append(step.HideLabel, secondBox)
		}
	case rules.NextService:
		next := p.in.Next
		if next == nil {
			p.warn("Kein nächster Gottesdienst in ChurchTools gefunden – die Folie %q bleibt ohne Text.", step.Template)
			return
		}
		lines := []string{nextServiceText(p.in.Service.Start, next.Start)}
		switch {
		case next.Preacher == "":
			p.warn("Für den nächsten Gottesdienst (%s) ist noch niemand für die Predigt eingetragen.", next.Start.Format("02.01. 15:04"))
		case !next.Confirmed:
			p.warn("Die Predigt im nächsten Gottesdienst (%s) ist angefragt, aber noch nicht zugesagt.", next.Preacher)
			fallthrough
		default:
			lines = append(lines, "Predigt: "+next.Preacher)
		}
		step.Texts[firstBox] = pptx.Lines(lines...)
	}
}

func (p *planner) addSong(step Step, song agenda.Song) error {
	if !song.InSongbook() {
		file, err := p.in.SongFile(song)
		if err != nil {
			return err
		}
		if file != "" {
			step.SongFile = file
			p.steps = append(p.steps, step)
			return nil
		}
		p.warn("%s: Lied ohne GB-/EB-Nummer und ohne eigene Liedfolien – nur eine Titelfolie erzeugt.", step.Source)
	}
	p.steps = append(p.steps, p.songSlide(step, song, false))
	return nil
}

// songSlide puts number and verses ("Lied 42" / "Strophen 1-3", inline:
// "Lied 42, 1-3") into the first and the name into the second text box.
func (p *planner) songSlide(step Step, song agenda.Song, inline bool) Step {
	lines := []string{strings.TrimSpace("Lied " + song.Number)}
	switch {
	case song.Verses != "" && inline:
		lines[0] += ", " + song.Verses
	case song.SingleVerse():
		lines = append(lines, "Strophe "+song.Verses)
	case song.Verses != "":
		lines = append(lines, "Strophen "+song.Verses)
	}
	// A new map per song: one position can contain several songs.
	step.Texts = map[int][]pptx.Paragraph{firstBox: pptx.Lines(lines...)}
	if song.Name == "" {
		p.warn("%s: Der Name des Liedes steht nicht im Ablauf.", step.Source)
	} else {
		step.Texts[secondBox] = pptx.Lines(song.Name)
	}
	return step
}

// songNumbers lists the song book numbers in order of first use.
func songNumbers(items []agenda.Item) []string {
	var numbers []string
	seen := map[string]bool{}
	for _, item := range items {
		if item.IsHeader() {
			continue
		}
		for _, song := range item.SongbookSongs() {
			if key := strings.ToLower(song.Number); !seen[key] {
				seen[key] = true
				numbers = append(numbers, song.Number)
			}
		}
	}
	return numbers
}

var weekdays = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}

// nextServiceText names day and time as seen from the current service.
func nextServiceText(current, next time.Time) string {
	midnight := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	days := int(midnight(next).Sub(midnight(current)).Hours() / 24)
	clock := next.Format("15:04") + " Uhr"
	weekday := weekdays[next.Weekday()]
	switch {
	case days == 0:
		return "Heute um " + clock
	case days <= 7:
		return "Nächsten " + weekday + " um " + clock
	default:
		return weekday + ", " + next.Format("02.01.") + " um " + clock
	}
}

// FindLayout finds a layout by name, ignoring case, spaces and punctuation.
func FindLayout(layouts []*pptx.Layout, name string) (*pptx.Layout, error) {
	for _, l := range layouts {
		if textnorm.FoldAlnum(l.Name) == textnorm.FoldAlnum(name) {
			return l, nil
		}
	}
	return nil, fmt.Errorf("folientemplate %q gibt es in der Vorlage nicht", name)
}

// CheckTemplates reports all rules whose template is missing.
func CheckTemplates(layouts []*pptx.Layout, set *rules.Set) error {
	var errs []error
	for _, action := range set.Actions() {
		if action.Content == rules.NoSlide {
			continue
		}
		if _, err := FindLayout(layouts, action.Template); err != nil {
			errs = append(errs, fmt.Errorf("regeldatei Zeile %d: %w", action.Line, err))
		}
	}
	return errors.Join(errs...)
}

// maxPictureBytes limits the size of a background picture.
const maxPictureBytes = 64 << 20

// maxSongFileBytes limits the size of song files (embedded videos included).
const maxSongFileBytes = 300 << 20

// LoadSongFile opens a presentation with song slides.
func LoadSongFile(path string) (*pptx.Package, error) {
	pkg, err := LoadPresentation(path)
	if err != nil {
		return nil, err
	}
	if pkg.Macros {
		return nil, fmt.Errorf("%s: Liedfolien mit Makros werden nicht unterstützt (bitte als .pptx speichern)", path)
	}
	if err := pkg.CheckImport(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return pkg, nil
}

// LoadPresentation reads a presentation with slides, with a size limit. Before
// copying a slide of it, check that slide with CheckSlideImport.
func LoadPresentation(path string) (*pptx.Package, error) {
	return loadPresentation(path, false)
}

// LoadOutline reads only the XML parts of a presentation (pptx.OpenOutline):
// fast for looking at the slides of large files on a network drive.
func LoadOutline(path string) (*pptx.Package, error) {
	return loadPresentation(path, true)
}

func loadPresentation(path string, outline bool) (*pptx.Package, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSongFileBytes {
		return nil, fmt.Errorf("%s ist keine Datei oder zu groß", path)
	}
	var pkg *pptx.Package
	if outline {
		pkg, err = pptx.OpenOutline(f, info.Size())
	} else {
		var data []byte
		if data, err = io.ReadAll(io.LimitReader(f, maxSongFileBytes+1)); err == nil {
			pkg, err = pptx.Open(data)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if pkg.SlideCount() == 0 {
		return nil, fmt.Errorf("%s enthält keine Folien", path)
	}
	return pkg, nil
}

// Build creates the presentation from the template and the planned steps.
func Build(template *pptx.Package, steps []Step) (data []byte, slides int, warnings []string, err error) {
	return BuildWithProgress(template, steps, nil)
}

// BuildWithProgress is Build; progress (if not nil) gets the number of slides
// after each step and the number of steps done.
func BuildWithProgress(template *pptx.Package, steps []Step, progress func(slides, done, total int)) (data []byte, slides int, warnings []string, err error) {
	template.RemoveSlides()
	report := func(done int) {
		if progress != nil {
			progress(template.SlideCount(), done, len(steps))
		}
	}
	width, height := template.Size()
	copied := map[string]*pptx.Package{} // stored presentations, opened once
	for i, step := range steps {
		if i > 0 {
			report(i)
		}
		if step.CopyFile != "" {
			src, ok := copied[step.CopyFile]
			if !ok {
				if src, err = LoadPresentation(step.CopyFile); err != nil {
					return nil, 0, nil, err
				}
				copied[step.CopyFile] = src
			}
			if err := template.AppendSlide(src, step.CopySlide); err != nil {
				return nil, 0, nil, fmt.Errorf("%s: %w", step.CopyFile, err)
			}
			continue
		}
		if step.SongFile != "" {
			song, err := LoadSongFile(step.SongFile)
			if err != nil {
				return nil, 0, nil, err
			}
			if w, h := song.Size(); w*height != h*width || w != width {
				warnings = append(warnings, fmt.Sprintf("%s hat ein anderes Folienformat als die Vorlage – bitte diese Folien prüfen.", step.SongFile))
			}
			if _, err := template.Append(song); err != nil {
				return nil, 0, nil, fmt.Errorf("%s: %w", step.SongFile, err)
			}
			continue
		}
		if err := addSlide(template, step); err != nil {
			return nil, 0, nil, fmt.Errorf("%s: %w", step.Source, err)
		}
	}
	report(len(steps))
	data, err = template.Save()
	return data, template.SlideCount(), warnings, err
}

func addSlide(template *pptx.Package, step Step) error {
	layout, err := FindLayout(template.Layouts(), step.Template)
	if err != nil {
		return err
	}
	slide, err := template.AddSlide(layout)
	if err != nil {
		return err
	}
	for box, text := range step.Texts {
		if err := slide.SetText(box, text); err != nil {
			return err
		}
	}
	if step.Heading != "" {
		if err := slide.SetHeading(step.Heading); err != nil {
			return err
		}
	}
	if len(step.Parallel) > 0 {
		if err := slide.SetParallel(firstBox, [][]pptx.Paragraph{step.Texts[firstBox], step.Parallel}); err != nil {
			return err
		}
	}
	if step.Background != "" {
		picture, err := iolimit.ReadFile(step.Background, maxPictureBytes)
		if err != nil {
			return fmt.Errorf("hintergrundbild: %w", err)
		}
		if err := slide.SetBackground(picture); err != nil {
			return fmt.Errorf("%s: %w", step.Background, err)
		}
	}
	for box, n := range step.Columns {
		if err := slide.SetColumns(box, n); err != nil {
			return err
		}
	}
	for _, box := range step.HideLabel {
		if err := slide.HideLabel(box); err != nil {
			return err
		}
	}
	return nil
}
