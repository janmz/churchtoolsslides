package deck

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/news"
	"github.com/janmz/churchtools-slides/internal/parish"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// The lists are made for the columns of the template "Gemeindeveranstaltungen":
// day, time (right-aligned) and text, separated by tabs.
const (
	activityDays  = 7  // including the day of the service
	linesPerSlide = 7  // fit in the size of the template
	textColumn    = 30 // characters beside day and time
)

// Birthdays: "<tab>So 20.12.<tab>Name" with a hanging indent of 5.5 cm, the
// date right-aligned at 5.0 cm and the name at 5.5 cm. From birthdayColumns
// names on a slide the text box gets two columns.
var birthdayFormat = pptx.Paragraph{
	Hanging: 5.5 * pptx.EMUPerCM,
	Tabs:    []pptx.Tab{{Pos: 5 * pptx.EMUPerCM, Right: true}, {Pos: 5.5 * pptx.EMUPerCM}},
}

const birthdayColumns = 7

// The preview: "<tab>12.-14.2.<tab>Text" like the birthdays, the end of the
// dates right-aligned where the longest date of the list ends, the text 0.5 cm
// after it (also its further lines).
const (
	previewSize = 36 // points: the body of the template "Vorschau"
	previewGap  = pptx.EMUPerCM / 2
	// previewMargin is added to the estimated width of the longest date.
	previewMargin = pptx.EMUPerCM / 5
)

// previewFormat is the paragraph format for the dates of entries.
func previewFormat(entries [][]string) pptx.Paragraph {
	longest := int64(0)
	for _, lines := range entries {
		for _, line := range lines {
			if fields := strings.Split(line, "\t"); len(fields) == 3 {
				longest = max(longest, dateWidth(fields[1], previewSize))
			}
		}
	}
	end := longest + previewMargin
	return pptx.Paragraph{Hanging: end + previewGap, Tabs: []pptx.Tab{{Pos: end, Right: true}, {Pos: end + previewGap}}}
}

// dateWidth estimates the width of a date text in EMU at a font size
// (points), from typical widths of the characters in em.
func dateWidth(text string, size int) int64 {
	em := 0.0
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			em += 0.5
		case r == '.' || r == ',':
			em += 0.25
		case r == '-' || r == '–':
			em += 0.3
		case r == ' ':
			em += 0.22
		default:
			em += 0.55
		}
	}
	return int64(em * float64(size) * 12700)
}

// addBirthdays adds slides with the birthdays up to the next service from
// ChurchTools and those of the next 7 days from the posts.
func (p *planner) addBirthdays(step Step) {
	from := p.in.Service.Start
	to := from.AddDate(0, 0, activityDays)
	if p.in.Next != nil {
		to = p.in.Next.Start
	} else {
		p.warn("%s: Kein nächster Gottesdienst gefunden – Geburtstage nur bis %s.", step.Source, to.Format("02.01."))
	}
	first := startOfDay(from)
	people := sourceList{name: SourceChurchTools, from: first, to: startOfDay(to)}
	if p.in.Birthdays != nil {
		birthdays, err := p.in.Birthdays(from, to)
		if err != nil {
			p.warn("%s: Geburtstage fehlen: %v", step.Source, err)
		}
		for _, b := range birthdays {
			people.items = append(people.items, birthdayCandidate(b.Day, b.Name))
		}
	}
	sources := []sourceList{people}
	posts, notes := p.posts(step.Source)
	last := first.AddDate(0, 0, activityDays-1)
	if n := p.parsedNews(posts); n != nil {
		sources = append(sources, postBirthdays(SourceNews, n.Birthdays, first, last))
	}
	if posts.Birthdays != nil {
		sources = append(sources, postBirthdays(SourceBirthdayPost, news.ParseBirthdays(posts.Birthdays.Content, from), first, last))
	}
	list := merge(step.Source, rules.Birthdays, sources)
	list.Notes = notes
	if len(list.Items) == 0 {
		p.warn("%s: Keine Geburtstage mit Zustimmung bis %s – keine Folie erzeugt.", step.Source, to.Format("02.01."))
		return
	}
	entries := p.choose(list)
	if len(entries) == 0 {
		p.warn("%s: Keine Geburtstage ausgewählt – keine Folie erzeugt.", step.Source)
		return
	}
	// A template made for birthdays has its own heading and columns.
	heading := "Geburtstage"
	if strings.Contains(textnorm.FoldAlnum(step.Template), "geburtstag") {
		heading = ""
	}
	p.addList(step, heading, entries, listFormat{entry: birthdayFormat, columnsFrom: birthdayColumns})
}

// birthdayCandidate is "<tab>So 20.12.<tab>Name", one paragraph: the hanging
// indent wraps long names.
func birthdayCandidate(day time.Time, name string) candidate {
	day = startOfDay(day)
	date := shortWeekday(day) + " " + day.Format("02.01.")
	return candidate{start: day, end: day, text: name, lines: []string{"\t" + date + "\t" + name}}
}

// postBirthdays are the birthdays of a post from one day to another.
func postBirthdays(name string, birthdays []news.Birthday, from, to time.Time) sourceList {
	src := sourceList{name: name}
	for _, b := range birthdays {
		if !b.Day.Before(from) && !b.Day.After(to) {
			src.items = append(src.items, birthdayCandidate(b.Day, b.Name))
		}
	}
	// A post for one month covers only the days of its list.
	src.from, src.to = covering(src.items, from, to)
	return src
}

// addActivities adds slides with the appointments and absences of a week from
// ChurchTools and the week program of the post "Gemeinde-News".
func (p *planner) addActivities(step Step) {
	service := p.in.Service.Start
	first := startOfDay(service)
	last := first.AddDate(0, 0, activityDays-1)
	calendar := sourceList{name: SourceChurchTools, from: first, to: last}
	absent := sourceList{name: SourceAbsence, from: first, to: last, fixed: true}
	if p.in.Activities != nil {
		activities, notes, err := p.in.Activities(service, service.AddDate(0, 0, activityDays-1))
		for _, note := range notes {
			p.warn("%s: %s", step.Source, note)
		}
		if err != nil {
			p.warn("%s: Aktivitäten aus ChurchTools fehlen: %v", step.Source, err)
		}
		for _, a := range activities {
			c, ok := activityCandidate(a, service)
			switch {
			case !ok:
			case a.Absence:
				absent.items = append(absent.items, c)
			default:
				calendar.items = append(calendar.items, c)
			}
		}
	}
	sources := []sourceList{calendar, absent}
	posts, notes := p.posts(step.Source)
	if n := p.parsedNews(posts); n != nil {
		week := sourceList{name: SourceNews, from: last, to: first}
		for _, w := range n.Weeks {
			if w.To.Before(first) || w.From.After(last) {
				continue
			}
			week.from, week.to = minTime(week.from, w.From), maxTime(week.to, w.To)
			for _, e := range w.Entries {
				if day := startOfDay(e.Start); day.Before(first) || day.After(last) {
					continue
				}
				a := parish.Activity{Start: e.Start, End: e.Start, AllDay: !e.Timed, Title: e.Text}
				if c, ok := activityCandidate(a, service); ok {
					week.items = append(week.items, c)
				}
			}
		}
		week.from, week.to = maxTime(week.from, first), minTime(week.to, last)
		sources = append(sources, week)
	}
	list := merge(step.Source, rules.Activities, sources)
	list.Notes = notes
	entries := p.choose(list)
	if len(entries) == 0 {
		// The slide stays, so that the order of the service is the same.
		if len(list.Items) == 0 {
			p.warn("%s: Keine Aktivitäten in den nächsten %d Tagen – Folie ohne Einträge.", step.Source, activityDays)
		} else {
			p.warn("%s: Keine Aktivitäten ausgewählt – Folie ohne Einträge.", step.Source)
		}
		p.steps = append(p.steps, step)
		return
	}
	p.addList(step, "", entries, listFormat{})
}

// activityCandidate compares an activity by the day and time it is shown with.
func activityCandidate(a parish.Activity, service time.Time) (candidate, bool) {
	lines := activityLines(a, service)
	if lines == nil {
		return candidate{}, false
	}
	day, clock := startOfDay(a.Start), ""
	if !a.AllDay {
		clock = a.Start.Format("15:04")
	}
	if day.Before(startOfDay(service)) {
		day, clock = startOfDay(service), ""
	}
	return candidate{start: day, end: day, clock: clock, text: a.Title, lines: lines}, true
}

// previewSources are the sections of the post "Gemeinde-News" with events.
var previewSources = []string{news.SpecialEvents, news.DatePreview, news.ShortPreview}

// addPreview adds slides with the events after the day of the service from
// the post "Gemeinde-News": "<date> <event>".
func (p *planner) addPreview(step Step) {
	after := startOfDay(p.in.Service.Start).AddDate(0, 0, 1)
	posts, notes := p.posts(step.Source)
	n := p.parsedNews(posts)
	var sources []sourceList
	if n != nil {
		for _, name := range previewSources {
			src := sourceList{name: name, from: after, to: after}
			for _, e := range n.Preview[name] {
				if e.To.Before(after) {
					continue
				}
				src.items = append(src.items, candidate{start: e.From, end: e.To, text: e.Text, lines: []string{"\t" + e.Date + "\t" + e.Text}})
				src.to = maxTime(src.to, e.To)
			}
			sources = append(sources, src)
		}
	}
	list := merge(step.Source, rules.Preview, sources)
	list.Notes = notes
	entries := p.choose(list)
	if len(entries) == 0 {
		switch {
		case n == nil:
			p.warn("%s: Kein Beitrag mit Gemeinde-News gefunden – Vorschau ohne Einträge.", step.Source)
		case len(list.Items) == 0:
			p.warn("%s: Keine Termine nach dem Gottesdienst in den Gemeinde-News – Vorschau ohne Einträge.", step.Source)
		default:
			p.warn("%s: Keine Termine ausgewählt – Vorschau ohne Einträge.", step.Source)
		}
		p.steps = append(p.steps, step)
		return
	}
	p.addList(step, "", entries, listFormat{entry: previewFormat(entries)})
}

// startOfDay returns midnight of the day of t in its location.
func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// activityLines returns the lines of an activity; nil when it is over or
// already running at the service (as is the service itself).
func activityLines(a parish.Activity, service time.Time) []string {
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	sameDay := date(a.Start) == date(a.End)
	// An evening past midnight belongs to the day on which it began.
	long := !sameDay && (a.AllDay || a.End.Sub(a.Start) >= 12*time.Hour)
	if !a.AllDay && (!a.End.After(service) || !long && !a.Start.After(service)) {
		return nil
	}
	day, clock := a.Start, ""
	if !a.AllDay {
		clock = a.Start.Format("15:04")
	}
	if date(a.Start) < date(service) {
		day, clock = service, ""
	}
	text := a.Title
	if a.Absence {
		text += " abwesend"
	}
	switch {
	case long:
		text += " (bis " + a.End.Format("02.01.") + ")"
	case a.Absence && !a.AllDay:
		text += " (bis " + a.End.Format("15:04") + ")"
	}
	return column(shortWeekday(day)+"\t"+clock+"\t", text)
}

// column breaks a text so that further lines stay in the last column.
func column(prefix, text string) []string {
	lines := []string{prefix}
	used := 0
	for _, word := range strings.Fields(text) {
		n := utf8.RuneCountInString(word)
		switch {
		case used > 0 && used+1+n > textColumn:
			lines = append(lines, "\t\t")
			used = 0
		case used > 0:
			lines[len(lines)-1] += " "
			used++
		}
		lines[len(lines)-1] += word
		used += n
	}
	return lines
}

// listFormat is the layout of the entries of a list.
type listFormat struct {
	entry       pptx.Paragraph // paragraph format of the entries (without text)
	columnsFrom int            // entries on a slide from which it has two columns; 0 = never
}

// addList distributes entries over as many slides as needed. An entry is not
// divided.
func (p *planner) addList(step Step, heading string, entries [][]string, format listFormat) {
	for len(entries) > 0 {
		capacity := linesPerSlide
		if format.columnsFrom > 0 && len(entries) >= format.columnsFrom {
			capacity *= 2
		}
		var paragraphs []pptx.Paragraph
		if heading != "" {
			paragraphs = append(paragraphs, pptx.Paragraph{Text: heading})
		}
		n := 0
		for ; len(entries) > 0 && (n == 0 || len(paragraphs)+len(entries[0]) <= capacity); n++ {
			for _, line := range entries[0] {
				para := format.entry
				para.Text = line
				paragraphs = append(paragraphs, para)
			}
			entries = entries[1:]
		}
		step.Texts = map[int][]pptx.Paragraph{firstBox: paragraphs}
		step.Columns = nil
		if format.columnsFrom > 0 && n >= format.columnsFrom {
			step.Columns = map[int]int{firstBox: 2}
		}
		p.steps = append(p.steps, step)
	}
}

// shortWeekday returns e.g. "So", without a dot.
func shortWeekday(t time.Time) string { return weekdays[t.Weekday()][:2] }
