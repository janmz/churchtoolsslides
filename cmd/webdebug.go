package cmd

import (
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/rules"
)

// cacheKeep is how long preview, creation and debug view reuse what they
// loaded for a service.
const cacheKeep = 5 * time.Minute

// planCache keeps what ChurchTools and the church year page returned, so that
// trying rules does not load everything again for each change.
type planCache struct {
	eventID int
	until   time.Time
	values  map[string]any
}

// cachedLoad returns the stored value of name or loads it; errors are not
// stored. Without a cache (nil) it always loads.
func cachedLoad[T any](c *planCache, name string, load func() (T, error)) (T, error) {
	if c == nil {
		return load()
	}
	if v, ok := c.values[name].(T); ok {
		return v, nil
	}
	v, err := load()
	if err == nil {
		c.values[name] = v
	}
	return v, err
}

type debugInput struct {
	jobInput
	Rows []rules.Row `json:"rows"`
}

// debugItem is one position of the running plan in the debug view.
type debugItem struct {
	Label  string `json:"label"`
	Agenda string `json:"agenda"`
	Header bool   `json:"header"`
	// Rows are the indexes of the rules that apply.
	Rows []int `json:"rows"`
	// Suggestion is the position of a new rule for an item without one.
	Suggestion string   `json:"suggestion"`
	Steps      []string `json:"steps"`
}

type debugOutput struct {
	Items    []debugItem `json:"items"`
	Before   []string    `json:"before"`
	After    []string    `json:"after"`
	Warnings []string    `json:"warnings"`
	// Error is a problem of the rules that prevents all slides.
	Error string `json:"error"`
}

// debugRules applies the rules of the editor, saved or not, to the running
// plan and tells which rules apply to which position.
func (w *webApp) debugRules(in debugInput) (*debugOutput, error) {
	out := &debugOutput{}
	ruleSet, err := rules.ParseRows(in.Rows)
	if err != nil {
		out.Error = ruleMessage(err)
	}
	_, j, _, err := w.plan(in.jobInput, ruleSet, w.cacheFor(in.EventID, in.Reload), nil)
	if j == nil {
		return nil, err
	}
	if err != nil && out.Error == "" {
		out.Error = ruleMessage(err)
	}
	for _, item := range j.items {
		d := debugItem{
			Label: textnorm.Printable(item.Label()), Agenda: textnorm.Printable(item.Exact()),
			Header: item.IsHeader(), Rows: rules.MatchRows(in.Rows, item),
		}
		if len(d.Rows) == 0 {
			d.Suggestion = rules.Suggest(item)
		}
		out.Items = append(out.Items, d)
	}
	for _, step := range j.steps {
		text := textnorm.Printable(step.Summary())
		switch {
		case step.Item > 0 && step.Item <= len(out.Items):
			out.Items[step.Item-1].Steps = append(out.Items[step.Item-1].Steps, text)
		case step.Source == rules.After:
			out.After = append(out.After, text)
		default:
			out.Before = append(out.Before, text)
		}
	}
	for _, warning := range j.warnings {
		out.Warnings = append(out.Warnings, textnorm.Printable(warning))
	}
	return out, nil
}

// ruleMessage names rule n as in the editor: the set made from the rows has
// row n in line n.
func ruleMessage(err error) string {
	return textnorm.Printable(strings.ReplaceAll(err.Error(), "regeldatei Zeile ", "Regel "))
}
