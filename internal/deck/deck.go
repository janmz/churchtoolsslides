// Package deck turns a running plan and a rule set into a list of slides and
// builds the presentation from it.
package deck

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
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
}

// Step is one slide, or all slides of a song file.
type Step struct {
	Source    string // position in the running plan
	Template  string
	Texts     map[int][]pptx.Paragraph // text box → text
	HideLabel []int                    // text boxes whose label is covered
	SongFile  string                   // append this presentation instead
	shared    bool                     // further contents may fill this slide
}

// Summary describes the step in one line.
func (s Step) Summary() string {
	if s.SongFile != "" {
		return "Liedfolien aus " + s.SongFile
	}
	parts := []string{s.Template}
	for _, box := range []int{firstBox, secondBox} {
		var lines []string
		for _, p := range s.Texts[box] {
			lines = append(lines, strings.ReplaceAll(p.Text, "\t", " "))
		}
		if len(lines) > 0 {
			parts = append(parts, strings.Join(lines, " / "))
		}
	}
	return strings.Join(parts, " | ")
}

// planner collects steps and warnings.
type planner struct {
	in       Input
	steps    []Step
	warnings []string
}

// Plan applies the rules to the running plan. Problems that still allow a
// presentation are returned as warnings.
func Plan(in Input) (steps []Step, warnings []string, err error) {
	p := &planner{in: in}
	if err := p.apply(rules.Before, in.Rules.Before(), nil); err != nil {
		return nil, nil, err
	}
	for _, item := range in.Items {
		actions := in.Rules.For(item)
		if len(actions) == 0 {
			if !item.IsHeader() {
				p.warn("Keine Regel für Ablaufpunkt %q – keine Folie erzeugt.", item.Label())
			}
			continue
		}
		if err := p.apply(item.Label(), actions, &item); err != nil {
			return nil, nil, err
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
	for _, action := range actions {
		if item == nil && (action.Content == rules.Song || action.Content == rules.Reading) {
			return fmt.Errorf("regeldatei Zeile %d: %q braucht einen Ablaufpunkt und ist bei %s nicht möglich", action.Line, action.Content, source)
		}
		step := Step{Source: source, Template: action.Template, Texts: map[int][]pptx.Paragraph{}}
		switch action.Content {
		case rules.Song:
			for _, song := range item.Songs() {
				if err := p.addSong(step, song); err != nil {
					return err
				}
			}
			continue
		case rules.Reading:
			passage, exact := item.Reading()
			if !exact {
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
			step.Texts[firstBox] = append(step.Texts[firstBox], pptx.Paragraph{Text: verse.Reference, Right: true})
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
		p.warn("%s: Lied ohne GB-Nummer und ohne eigene Liedfolien – nur eine Titelfolie erzeugt.", step.Source)
	}
	lines := []string{strings.TrimSpace("Lied " + song.Number)}
	switch {
	case song.SingleVerse():
		lines = append(lines, "Strophe "+song.Verses)
	case song.Verses != "":
		lines = append(lines, "Strophen "+song.Verses)
	}
	if song.Name == "" {
		p.warn("%s: Der Name des Liedes steht nicht im Ablauf.", step.Source)
	} else {
		step.Texts = map[int][]pptx.Paragraph{secondBox: pptx.Lines(song.Name)}
	}
	// A copy per song: one position can contain several songs.
	texts := map[int][]pptx.Paragraph{firstBox: pptx.Lines(lines...)}
	for box, text := range step.Texts {
		texts[box] = text
	}
	step.Texts = texts
	p.steps = append(p.steps, step)
	return nil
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
		if _, err := FindLayout(layouts, action.Template); err != nil {
			errs = append(errs, fmt.Errorf("regeldatei Zeile %d: %w", action.Line, err))
		}
	}
	return errors.Join(errs...)
}

// maxSongFileBytes limits the size of song files (embedded videos included).
const maxSongFileBytes = 300 << 20

// LoadSongFile opens a presentation with song slides.
func LoadSongFile(path string) (*pptx.Package, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSongFileBytes {
		return nil, fmt.Errorf("%s ist keine Datei oder zu groß", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	pkg, err := pptx.Open(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if pkg.SlideCount() == 0 {
		return nil, fmt.Errorf("%s enthält keine Folien", path)
	}
	if err := pkg.CheckImport(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return pkg, nil
}

// Build creates the presentation from the template and the planned steps.
func Build(template *pptx.Package, steps []Step) (data []byte, slides int, warnings []string, err error) {
	template.RemoveSlides()
	width, height := template.Size()
	for _, step := range steps {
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
	for _, box := range step.HideLabel {
		if err := slide.HideLabel(box); err != nil {
			return err
		}
	}
	return nil
}
