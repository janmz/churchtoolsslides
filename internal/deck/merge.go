package deck

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/janmz/churchtools-slides/internal/news"
	"github.com/janmz/churchtools-slides/internal/parish"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// Names of the sources of a list, as shown in the preview.
const (
	SourceChurchTools  = "ChurchTools"
	SourceNews         = "Gemeinde-News"
	SourceBirthdayPost = "Geburtstagsbeitrag"
	SourceAbsence      = "Abwesenheit"
)

// Posts are the posts of the campus that list events and birthdays; nil =
// none found.
type Posts struct {
	News      *parish.Post // "Gemeinde-News …"
	Birthdays *parish.Post // "Geburtstagskinder …"
}

// List is a list slide (birthdays, activities, preview) merged from several
// sources. Select may change Checked before the slides are made.
type List struct {
	Source  string // position in the running plan
	Content rules.Content
	Sources []string // sources with entries for the period, in order
	Notes   []string // where the entries come from
	Items   []ListItem
}

// Same reports whether all sources agree, so that every entry is checked.
func (l *List) Same() bool {
	for _, item := range l.Items {
		if item.Differs {
			return false
		}
	}
	return true
}

// ListItem is one entry of a list.
type ListItem struct {
	Key      string   // stable while the sources do not change
	Text     string   // as on the slide, in one line
	Sources  []string // where it was found
	Variants []string // differing texts of other sources
	Differs  bool     // missing in a source that covers its day
	Checked  bool     // comes onto the slide
	lines    []string
	start    time.Time
	clock    string
}

// candidate is an entry of one source.
type candidate struct {
	start, end time.Time // days; end = start for one day
	clock      string    // "15:04", "" = none
	text       string    // compared with other sources
	lines      []string  // on the slide
	fixed      bool      // from a source that is not compared
}

// sourceList is what one source has for the period.
type sourceList struct {
	name     string
	from, to time.Time // the days it covers
	items    []candidate
	fixed    bool // not compared (absences): its entries are always checked
}

// covering returns the period of the items within from and to.
func covering(items []candidate, from, to time.Time) (time.Time, time.Time) {
	first, last := to, from
	for _, c := range items {
		first, last = minTime(first, c.start), maxTime(last, c.end)
	}
	return maxTime(first, from), minTime(last, to)
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (a candidate) same(b candidate) bool {
	if a.fixed || b.fixed || a.end.Before(b.start) || b.end.Before(a.start) {
		return false
	}
	if a.clock != "" && b.clock != "" && a.clock != b.clock {
		return false
	}
	return news.Similar(a.text, b.text)
}

// merge joins the entries of all sources. An entry is checked when every
// source that has entries and covers its day has it, too.
func merge(source string, content rules.Content, sources []sourceList) List {
	list := List{Source: source, Content: content}
	var found []candidate // the first candidate of each item
	for _, src := range sources {
		if len(src.items) == 0 {
			continue
		}
		list.Sources = append(list.Sources, src.name)
		for _, c := range src.items {
			c.fixed = src.fixed
			i := slices.IndexFunc(found, func(f candidate) bool { return f.same(c) })
			if i >= 0 && !slices.Contains(list.Items[i].Sources, src.name) {
				item := &list.Items[i]
				item.Sources = append(item.Sources, src.name)
				if text := oneLine(c.lines); news.Comparable(text) != news.Comparable(item.Text) && !slices.Contains(item.Variants, text) {
					item.Variants = append(item.Variants, text)
				}
				continue
			}
			found = append(found, c)
			list.Items = append(list.Items, ListItem{
				Text: oneLine(c.lines), Sources: []string{src.name}, Checked: c.fixed,
				lines: c.lines, start: c.start, clock: c.clock,
			})
		}
	}
	keys := map[string]int{}
	for i := range list.Items {
		item := &list.Items[i]
		if !found[i].fixed {
			item.Differs = false
			for _, src := range sources {
				if len(src.items) > 0 && !src.fixed && !item.start.Before(src.from) && !item.start.After(src.to) && !slices.Contains(item.Sources, src.name) {
					item.Differs = true
				}
			}
			item.Checked = !item.Differs
		}
		key := fmt.Sprintf("%s|%s|%s", content, item.start.Format(time.DateOnly), news.Comparable(item.Text))
		if keys[key]++; keys[key] > 1 {
			key += fmt.Sprintf("#%d", keys[key])
		}
		item.Key = key
	}
	slices.SortStableFunc(list.Items, func(a, b ListItem) int {
		if c := a.start.Compare(b.start); c != 0 {
			return c
		}
		return strings.Compare(a.clock, b.clock)
	})
	return list
}

func oneLine(lines []string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(strings.Join(lines, " "), "\t", " ")), " ")
}

// choose lets the caller change the list and returns the lines of the checked
// entries. Without the caller differing entries are left out with a warning.
func (p *planner) choose(list List) [][]string {
	if p.in.Select != nil {
		p.in.Select(&list)
	} else {
		var left []string
		for _, item := range list.Items {
			if item.Differs {
				left = append(left, fmt.Sprintf("„%s“ (%s)", item.Text, strings.Join(item.Sources, ", ")))
			}
		}
		if len(left) > 0 {
			p.warn("%s: Nicht in allen Quellen und darum nicht übernommen (in der Oberfläche wählbar): %s", list.Source, strings.Join(left, "; "))
		}
	}
	var entries [][]string
	for _, item := range list.Items {
		if item.Checked {
			entries = append(entries, item.lines)
		}
	}
	return entries
}

// posts loads the posts once; errors become one warning.
func (p *planner) posts(source string) (Posts, []string) {
	if p.in.Posts == nil {
		return Posts{}, nil
	}
	if !p.postsLoaded {
		p.postsLoaded = true
		p.loadedPosts, p.postsErr = p.in.Posts()
	}
	if p.postsErr != nil {
		p.warn("%s: Beiträge nicht lesbar: %v", source, p.postsErr)
		return Posts{}, nil
	}
	var notes []string
	for _, post := range []*parish.Post{p.loadedPosts.News, p.loadedPosts.Birthdays} {
		if post != nil {
			notes = append(notes, fmt.Sprintf("Beitrag „%s“ vom %s", post.Title, post.Published.Format("02.01.2006")))
		}
	}
	return p.loadedPosts, notes
}

// parsedNews returns the contents of the post "Gemeinde-News", nil = none.
func (p *planner) parsedNews(posts Posts) *news.News {
	if posts.News == nil {
		return nil
	}
	n := news.Parse(posts.News.Content, p.in.Service.Start)
	return &n
}
