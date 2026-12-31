package deck

import (
	"slices"
	"strings"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/bible"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// Sermon modes for the content "Predigt", chosen in the preview.
const (
	SermonFixed     = "fest"         // no text: the layout shows "Predigt"
	SermonTitle     = "titel"        // the title of the position
	SermonText      = "text"         // the German passage
	SermonBilingual = "zweisprachig" // German and English side by side
	SermonImage     = "bild"         // a picture behind the title
)

// SermonModes lists the modes in the order of the page.
var SermonModes = []string{SermonFixed, SermonTitle, SermonText, SermonBilingual, SermonImage}

// ValidSermonMode reports whether a mode is known.
func ValidSermonMode(mode string) bool { return slices.Contains(SermonModes, mode) }

// Sermon is the choice for the slides of the content "Predigt".
type Sermon struct {
	// Modes come one after another, in the order of SermonModes (for the
	// preacher to choose from); none = SermonFixed.
	Modes           []string
	German, English string // pasted texts of the passage (bible.German, bible.English)
	Image           string // picture file for SermonImage, "" = none yet
}

// NeedsPassage reports whether a mode works only with a Bible passage.
func NeedsPassage(mode string) bool {
	return mode == SermonText || mode == SermonBilingual || mode == SermonImage
}

// Characters of a passage on one slide; longer passages get more slides.
const (
	textLimit     = 420
	parallelLimit = 260
)

// SermonItem returns the first position of the running plan with the
// content "Predigt", nil = none.
func SermonItem(items []agenda.Item, set *rules.Set) *agenda.Item {
	for i, item := range items {
		if item.IsHeader() {
			continue
		}
		for _, action := range set.For(item) {
			if action.Content == rules.Sermon {
				return &items[i]
			}
		}
	}
	return nil
}

// addSermon adds the slides of the sermon for each chosen mode. With
// SermonFixed the slide stays without text: the layout shows "Predigt". The
// other modes write their heading (title or Bible passage) into the title
// line. What is missing for a mode is reported, and its slide stays without
// text.
func (p *planner) addSermon(step Step, item *agenda.Item) {
	s := p.in.Sermon
	if item == nil { // a rule before or after the running plan
		item = &agenda.Item{}
	}
	passage, hasPassage := item.Passage()
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = "Predigt"
	}
	modes := s.Modes
	if len(modes) == 0 {
		modes = []string{SermonFixed}
	}
	for _, mode := range SermonModes {
		if !slices.Contains(modes, mode) {
			continue
		}
		page := step
		page.Texts = map[int][]pptx.Paragraph{}
		switch {
		case mode == SermonFixed:
		case mode == SermonTitle:
			page.Heading = title
		case !hasPassage:
			p.warn("%s: Im Titel und in der Bemerkung steht keine vollständige Bibelstelle – %s nicht möglich, die Folie bleibt ohne Text.", step.Source, sermonNames[mode])
		case mode == SermonImage:
			page.Heading = title
			if s.Image == "" {
				p.warn("%s: Das Bild zur Predigt ist noch nicht erzeugt – die Folie zeigt nur den Titel.", step.Source)
			}
			page.Background = s.Image
		case strings.TrimSpace(s.German) == "":
			p.warn("%s: Der Predigttext (%s) ist noch nicht in der Vorschau eingefügt – die Folie bleibt ohne Text.", step.Source, bible.German)
		case mode == SermonBilingual && strings.TrimSpace(s.English) == "":
			p.warn("%s: Der englische Predigttext (%s) fehlt noch – die zweisprachigen Folien zeigen nur den deutschen Text.", step.Source, bible.English)
			fallthrough
		case mode == SermonText:
			for _, text := range pageTexts(bible.Verses(s.German), textLimit) {
				p.steps = append(p.steps, passageStep(page, text, passage, bible.GermanName))
			}
			continue
		default: // bilingual
			left, right := parallelPages(bible.Verses(s.German), bible.Verses(s.English))
			for i := range left {
				slide := passageStep(page, left[i], passage, bible.GermanName)
				slide.Parallel = passageStep(page, right[i], passage, bible.EnglishName).Texts[firstBox]
				p.steps = append(p.steps, slide)
			}
			continue
		}
		p.steps = append(p.steps, page)
	}
}

// sermonNames name the modes in warnings.
var sermonNames = map[string]string{
	SermonText: "der Predigttext ist", SermonBilingual: "der zweisprachige Predigttext ist", SermonImage: "das Bild ist",
}

// passageStep is one slide of a passage: the reference as heading, the text
// and below it the translation, like the reference of the verse of the week.
func passageStep(step Step, text, passage, translation string) Step {
	step.Heading = passage
	step.Texts = map[int][]pptx.Paragraph{firstBox: {
		{Text: text},
		{Text: translation, Right: true, Italic: true},
	}}
	return step
}

// pageTexts groups verses into slides of at most limit characters; a longer
// verse is divided.
func pageTexts(verses []bible.Verse, limit int) []string {
	var pages []string
	current := ""
	for _, v := range verses {
		for _, piece := range bible.Split(v.Text, pagesFor(v.Text, limit)) {
			if current != "" && bible.Length(current)+1+bible.Length(piece) > limit {
				pages = append(pages, current)
				current = ""
			}
			current = strings.TrimSpace(current + " " + piece)
		}
	}
	if current != "" || len(pages) == 0 {
		pages = append(pages, current)
	}
	return pages
}

// pagesFor is the number of slides a text needs.
func pagesFor(text string, limit int) int {
	return max(1, (bible.Length(text)+limit-1)/limit)
}

// parallelPages divides two translations into the same number of slides. With
// the same verse numbers in both, each slide shows the same verses;
// otherwise both texts are divided into equal parts.
func parallelPages(left, right []bible.Verse) (l, r []string) {
	if !sameNumbers(left, right) {
		a, b := joinVerses(left), joinVerses(right)
		n := max(pagesFor(a, parallelLimit), pagesFor(b, parallelLimit))
		return pad(bible.Split(a, n), n), pad(bible.Split(b, n), n)
	}
	curL, curR := "", ""
	flush := func() {
		if curL != "" || curR != "" {
			l, r = append(l, curL), append(r, curR)
			curL, curR = "", ""
		}
	}
	for i := range left {
		a, b := left[i].Text, right[i].Text
		if n := max(pagesFor(a, parallelLimit), pagesFor(b, parallelLimit)); n > 1 {
			flush()
			l, r = append(l, pad(bible.Split(a, n), n)...), append(r, pad(bible.Split(b, n), n)...)
			continue
		}
		if bible.Length(curL)+1+bible.Length(a) > parallelLimit || bible.Length(curR)+1+bible.Length(b) > parallelLimit {
			flush()
		}
		curL, curR = strings.TrimSpace(curL+" "+a), strings.TrimSpace(curR+" "+b)
	}
	flush()
	return l, r
}

// sameNumbers reports whether both texts have the same verse numbers.
func sameNumbers(a, b []bible.Verse) bool {
	if len(a) != len(b) || len(a) < 2 {
		return false
	}
	for i := range a {
		if a[i].Number != b[i].Number || a[i].Number == 0 {
			return false
		}
	}
	return true
}

func joinVerses(verses []bible.Verse) string {
	texts := make([]string, len(verses))
	for i, v := range verses {
		texts[i] = v.Text
	}
	return strings.Join(texts, " ")
}

// pad fills up to n parts with empty ones.
func pad(parts []string, n int) []string {
	for len(parts) < n {
		parts = append(parts, "")
	}
	return parts
}
