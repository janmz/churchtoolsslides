package cmd

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/deck"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// Running plans whose positions are offered in the rule editor.
const (
	recentPlans = 8
	recentDays  = 56
)

type campusInput struct {
	CampusID int `json:"campusId"`
}

type templateOption struct {
	Name  string `json:"name"`
	Boxes int    `json:"boxes"`
}

type rulesOutput struct {
	Version string      `json:"version"`
	File    string      `json:"file"`
	Rows    []rules.Row `json:"rows"`
	// Recent are positions of this campus, Common the usual ones.
	Recent    []string              `json:"recent"`
	Common    []string              `json:"common"`
	Templates []templateOption      `json:"templates"`
	Contents  []rules.ContentOption `json:"contents"`
	// Note tells why positions of running plans are missing.
	Note string `json:"note"`
}

// rules returns the rule file and the choices for the editor.
func (w *webApp) rules(in campusInput) (*rulesOutput, error) {
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	template, err := s.loadTemplate()
	if err != nil {
		return nil, err
	}
	data, version, err := s.campus.RulesFile()
	if err != nil {
		return nil, err
	}
	out := &rulesOutput{
		Version: version, File: absolute(s.campus.RulesPath()), Rows: rules.Rows(data),
		Common: rules.CommonPositions, Contents: rules.ContentOptions(),
	}
	for _, layout := range template.Layouts() {
		if !slices.ContainsFunc(out.Templates, func(t templateOption) bool { return textnorm.FoldAlnum(t.Name) == textnorm.FoldAlnum(layout.Name) }) {
			out.Templates = append(out.Templates, templateOption{layout.Name, len(layout.Boxes)})
		}
	}
	// The file may spell a template differently: use the name of the layout,
	// so the menu finds it.
	for i, row := range out.Rows {
		if layout, err := deck.FindLayout(template.Layouts(), row.Template); err == nil {
			out.Rows[i].Template = layout.Name
		}
	}
	recent, ok := w.titles[in.CampusID]
	if !ok {
		if recent, err = s.recentPositions(time.Now()); err != nil {
			out.Note = "Titel aus euren Abläufen fehlen: " + textnorm.Printable(err.Error())
		} else {
			w.titles[in.CampusID] = recent
		}
	}
	out.Recent = recent
	return out, nil
}

// recentPositions collects the names of the positions in the running plans
// around now, the most frequent first.
func (s *session) recentPositions(now time.Time) ([]string, error) {
	events, err := s.campusServices(now.AddDate(0, 0, -recentDays))
	if err != nil {
		return nil, err
	}
	distance := func(e ctapi.Event) time.Duration { return e.StartDate.Sub(now).Abs() }
	sort.SliceStable(events, func(i, j int) bool { return distance(events[i]) < distance(events[j]) })
	names := map[string]string{}
	count := map[string]int{}
	var lastErr error
	for _, e := range events[:min(len(events), recentPlans)] {
		items, err := agenda.Load(s.client, e.ID)
		if err != nil { // often there is no running plan yet
			lastErr = err
			continue
		}
		for _, item := range items {
			name := rules.PositionName(item)
			key := textnorm.FoldAlnum(name)
			if key == "" {
				continue
			}
			if names[key] == "" {
				names[key] = name
			}
			count[key]++
		}
	}
	if len(names) == 0 {
		return nil, lastErr
	}
	keys := make([]string, 0, len(names))
	for key := range names {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if count[keys[i]] != count[keys[j]] {
			return count[keys[i]] > count[keys[j]]
		}
		return keys[i] < keys[j]
	})
	result := make([]string, len(keys))
	for i, key := range keys {
		result[i] = names[key]
	}
	return result, nil
}

type saveRulesInput struct {
	CampusID int         `json:"campusId"`
	Version  string      `json:"version"`
	Rows     []rules.Row `json:"rows"`
}

// saveRules checks the edited rules against the template and stores them.
func (w *webApp) saveRules(in saveRulesInput) (*done, error) {
	s, err := w.existing(in.CampusID)
	if err != nil {
		return nil, err
	}
	template, err := s.loadTemplate()
	if err != nil {
		return nil, err
	}
	if err := checkRows(in.Rows, template.Layouts()); err != nil {
		return nil, err
	}
	return &done{}, s.campus.EditRules(in.Version, func(old []byte) ([]byte, error) { return rules.Render(old, in.Rows) })
}

func checkRows(rows []rules.Row, layouts []*pptx.Layout) error {
	if len(rows) == 0 {
		return errors.New("mindestens eine Regel ist nötig")
	}
	var errs []error
	for i, row := range rows {
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("Regel %d: %s", i+1, fmt.Sprintf(format, args...)))
		}
		switch {
		case row.Error != "":
			fail("Die Zeile ist fehlerhaft – bitte löschen und neu anlegen.")
			continue
		case strings.TrimSpace(row.Position) == "":
			fail("Die Ablaufposition fehlt.")
		case len(row.Contents) == 0:
			fail("Der Inhalt fehlt.")
		}
		noSlide := slices.Contains(row.Contents, rules.NoSlide)
		switch {
		case noSlide && strings.TrimSpace(row.Template) != "":
			fail("Bei %q bleibt das Folientemplate leer.", rules.NoSlide)
		case noSlide && len(row.Contents) > 1:
			fail("%q steht allein, ohne weitere Inhalte.", rules.NoSlide)
		case strings.TrimSpace(row.Template) == "":
			if !row.OwnTemplate() {
				fail("Das Folientemplate fehlt.")
			}
		default:
			if _, err := deck.FindLayout(layouts, row.Template); err != nil {
				fail("Das Folientemplate %q gibt es in der Vorlage nicht.", row.Template)
			}
		}
		for _, content := range row.Contents {
			if row.Outside() && content.NeedsItem() {
				fail("%q braucht einen Ablaufpunkt und ist vor oder nach dem Ablauf nicht möglich.", content)
			}
			if base, own := content.Split(); base == rules.Pull {
				if own == "" {
					fail("Bei %q fehlt das Folientemplate, das vorgezogen wird.", rules.Pull)
				} else if _, err := deck.FindLayout(layouts, own); err != nil {
					fail("Das Folientemplate %q (%s) gibt es in der Vorlage nicht.", own, rules.Pull)
				}
			}
		}
	}
	return errors.Join(errs...)
}
