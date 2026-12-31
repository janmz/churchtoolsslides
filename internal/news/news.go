// Package news reads the posts of a campus in ChurchTools ("Gemeinde-News",
// "Geburtstagskinder …"): their Markdown text is divided into sections, whose
// lines start with a date ("15.01. FeierAbend: …"), a weekday and time
// ("So 10:30 Uhr Gottesdienst") or a date and a name ("03.01. Name").
package news

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Preview sections in the order of their sources.
const (
	SpecialEvents = "Besondere Veranstaltungen"
	DatePreview   = "Terminvorschau"
	ShortPreview  = "Vorschau"
)

// Dated is an entry of a preview section.
type Dated struct {
	From, To time.Time // days; To = From for one day
	Date     string    // normalised: "12.-14.2." for "12-14.02", see normalDate
	Text     string    // without the description after a colon
}

// Timed is an entry of a week program.
type Timed struct {
	Start time.Time
	Timed bool // with a time of day
	Text  string
}

// Birthday is an entry of a birthday list.
type Birthday struct {
	Day  time.Time
	Name string
}

// Week is a section "Wochenprogramm 03.-09.01.".
type Week struct {
	From, To time.Time
	Entries  []Timed
}

// News is what a post contains.
type News struct {
	Preview   map[string][]Dated // section name → entries
	Weeks     []Week
	Birthdays []Birthday
}

// section is a heading with its lines.
type section struct {
	heading string
	lines   []string
}

var (
	link    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	htmlTag = regexp.MustCompile(`<[^>]*>`)
	spaces  = regexp.MustCompile(`\s+`)
	// clockAfter is a time unit after a number: "10.12 Uhr".
	clockAfter = regexp.MustCompile(`^\s*(?i:uhr|h)\b`)
	weekLine   = regexp.MustCompile(`^(Mo|Di|Mi|Do|Fr|Sa|So)\.?\s+(?:(\d{1,2})[:.](\d{2})\s*(?:Uhr)?\s+)?(\S.*)$`)
	// A colon that ends the short text, not one inside a time ("16:30").
	descriptionColon = regexp.MustCompile(`:(\s|$)`)
	clockText        = regexp.MustCompile(`(?i)\b\d{1,2}([:.]\d{2})?\s*(uhr|h)\b|\b\d{1,2}[:.]\d{2}\b`)
)

var weekdays = map[string]time.Weekday{
	"So": time.Sunday, "Mo": time.Monday, "Di": time.Tuesday, "Mi": time.Wednesday,
	"Do": time.Thursday, "Fr": time.Friday, "Sa": time.Saturday,
}

// clean removes Markdown and HTML from a line.
func clean(line string) string {
	line = link.ReplaceAllString(line, "$1")
	line = htmlTag.ReplaceAllString(line, " ")
	line = strings.NewReplacer("**", "", "__", "", "\\", "").Replace(line)
	return strings.TrimSpace(spaces.ReplaceAllString(line, " "))
}

// heading returns the text of a line that consists of bold text only
// ("**Vorschau**", "**Geburtstagskinder:**").
func heading(raw string) (string, bool) {
	raw = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(raw), "\\"))
	if !strings.HasPrefix(raw, "**") {
		return "", false
	}
	body := strings.TrimSuffix(raw, ":")
	if !strings.HasSuffix(body, "**") || len(body) < 5 {
		return "", false
	}
	text := strings.TrimSuffix(clean(body), ":")
	if text == "" {
		return "", false
	}
	// "**20.12. Spielenachmittag**" is an entry.
	if _, _, _, ok := parseDate(text, time.Time{}); ok {
		return "", false
	}
	return text, true
}

// sections divides the content at its headings; lines before the first one
// belong to the section "".
func sections(content string) []section {
	out := []section{{}}
	for _, raw := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if text, ok := heading(raw); ok {
			out = append(out, section{heading: text})
			continue
		}
		if line := clean(raw); line != "" {
			out[len(out)-1].lines = append(out[len(out)-1].lines, line)
		}
	}
	return out
}

// Parse reads a post "Gemeinde-News". Dates without a year get the year that
// brings them closest to ref.
func Parse(content string, ref time.Time) News {
	n := News{Preview: map[string][]Dated{}}
	for _, s := range sections(content) {
		h := strings.ToLower(s.heading)
		switch {
		case strings.HasPrefix(h, "besondere veranstaltungen"):
			n.Preview[SpecialEvents] = append(n.Preview[SpecialEvents], dated(s.lines, ref)...)
		case strings.HasPrefix(h, "terminvorschau"):
			n.Preview[DatePreview] = append(n.Preview[DatePreview], dated(s.lines, ref)...)
		case h == "vorschau":
			n.Preview[ShortPreview] = append(n.Preview[ShortPreview], dated(s.lines, ref)...)
		case strings.HasPrefix(h, "wochenprogramm"):
			if week, ok := parseWeek(strings.TrimSpace(s.heading[len("wochenprogramm"):]), s.lines, ref); ok {
				n.Weeks = append(n.Weeks, week)
			}
		case strings.HasPrefix(h, "geburtstagskinder"):
			n.Birthdays = append(n.Birthdays, birthdays(s.lines, ref)...)
		}
	}
	return n
}

// ParseBirthdays reads a post that is a list of birthdays as a whole.
func ParseBirthdays(content string, ref time.Time) []Birthday {
	var out []Birthday
	for _, s := range sections(content) {
		out = append(out, birthdays(s.lines, ref)...)
	}
	return out
}

func dated(lines []string, ref time.Time) []Dated {
	var out []Dated
	for _, line := range lines {
		from, to, n, ok := parseDate(line, ref)
		if !ok {
			continue // a description or a note without date
		}
		text := strings.TrimLeft(line[n:], " :-–")
		if loc := descriptionColon.FindStringIndex(text); loc != nil {
			text = text[:loc[0]]
		}
		text = strings.TrimRight(strings.TrimSpace(text), ":,;")
		if text == "" {
			continue
		}
		out = append(out, Dated{From: from, To: to, Date: normalDate(line[:n]), Text: text})
	}
	return out
}

func birthdays(lines []string, ref time.Time) []Birthday {
	var out []Birthday
	for _, line := range lines {
		from, to, n, ok := parseDate(line, ref)
		if !ok || !from.Equal(to) {
			continue
		}
		if name := strings.TrimSpace(strings.TrimLeft(line[n:], " :-–")); name != "" {
			out = append(out, Birthday{Day: from, Name: name})
		}
	}
	return out
}

// parseWeek reads "03.-09.01." and the lines "So 10:30 Uhr Gottesdienst". A
// weekday is the next day with that name from the previous line on, so that
// two Sundays of a range keep their order.
func parseWeek(rangeText string, lines []string, ref time.Time) (Week, bool) {
	from, to, n, ok := parseDate(rangeText, ref)
	if !ok || strings.TrimSpace(rangeText[n:]) != "" || to.Before(from) || to.Sub(from) > 14*24*time.Hour {
		return Week{}, false
	}
	week := Week{From: from, To: to}
	day := from
	for _, line := range lines {
		m := weekLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		found, ok := nextWeekday(day, to, weekdays[m[1]])
		if !ok {
			if found, ok = nextWeekday(from, to, weekdays[m[1]]); !ok {
				continue
			}
		}
		day = found
		entry := Timed{Start: found, Text: strings.TrimSpace(m[4])}
		if m[2] != "" {
			hour, _ := strconv.Atoi(m[2])
			minute, _ := strconv.Atoi(m[3])
			if hour < 24 && minute < 60 {
				entry.Start = found.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
				entry.Timed = true
			}
		}
		week.Entries = append(week.Entries, entry)
	}
	return week, true
}

func nextWeekday(from, to time.Time, wd time.Weekday) (time.Time, bool) {
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if d.Weekday() == wd {
			return d, true
		}
	}
	return time.Time{}, false
}

// datePart is "12.", "12.2." or "12.2.2027" (also without the dot after the
// day before a range, "22-23.01.", and after the month before a space or the
// end, "12.2 Text").
type datePart struct {
	day, month, year int
	yearDigits       int // as written: 2 or 4, 0 = no year
}

// String writes the part without leading zeros and with all dots: "4.1.",
// "12.", "31.1.2027", "10.4.27".
func (p datePart) String() string {
	out := strconv.Itoa(p.day) + "."
	if p.month > 0 {
		out += strconv.Itoa(p.month) + "."
	}
	switch p.yearDigits {
	case 2:
		out += fmt.Sprintf("%02d", p.year%100)
	case 4:
		out += strconv.Itoa(p.year)
	}
	return out
}

// normalDate writes a date text that parseDate accepted in one form: missing
// dots added, no leading zeros, "-" between the days of a range without
// spaces ("22 - 23.01" → "22.-23.1.").
func normalDate(s string) string {
	first, n := scanPart(s)
	out := first.String()
	rest := strings.TrimLeft(s[n:], " ")
	if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "–") {
		_, size := utf8.DecodeRuneInString(rest)
		if second, m := scanPart(strings.TrimLeft(rest[size:], " ")); m > 0 && second.month > 0 {
			out += "-" + second.String()
		}
	}
	return out
}

// scanPart reads a date part at the start of s and returns its length.
func scanPart(s string) (datePart, int) {
	var p datePart
	i := digits(s, 0, 2)
	if i == 0 {
		return p, 0
	}
	p.day, _ = strconv.Atoi(s[:i])
	if i >= len(s) || s[i] != '.' {
		return p, i // only valid before "-"
	}
	i++
	j := digits(s, i, 2)
	if j == i {
		return p, i
	}
	month, _ := strconv.Atoi(s[i:j])
	if month < 1 || month > 12 {
		return p, i
	}
	// Without the dot after the month only before a space or the end, and
	// not as a time ("10.30 Uhr" is no date anyway, "10.12 Uhr" neither).
	if j >= len(s) || s[j] != '.' {
		if j < len(s) && s[j] != ' ' || clockAfter.MatchString(s[j:]) {
			return p, i
		}
		p.month = month
		return p, j
	}
	p.month = month
	i = j + 1
	if k := digits(s, i, 4); k-i == 4 || k-i == 2 {
		p.year, _ = strconv.Atoi(s[i:k])
		p.yearDigits = k - i
		if p.year < 100 {
			p.year += 2000
		}
		i = k
	}
	return p, i
}

func digits(s string, from, most int) int {
	i := from
	for i < len(s) && i-from < most && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	// "123" is no day or month.
	if i < len(s) && s[i] >= '0' && s[i] <= '9' {
		return from
	}
	return i
}

// parseDate reads a day or a range of days at the start of s; n is the length
// of the date text. Without year the date closest to ref is taken.
func parseDate(s string, ref time.Time) (from, to time.Time, n int, ok bool) {
	first, n := scanPart(s)
	if n == 0 {
		return
	}
	last := first
	rest := strings.TrimLeft(s[n:], " ")
	if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "–") {
		_, size := utf8.DecodeRuneInString(rest)
		after := strings.TrimLeft(rest[size:], " ")
		if second, m := scanPart(after); m > 0 && second.month > 0 {
			last = second
			n = len(s) - len(after) + m
		}
	}
	// The end needs a month: "12." alone is no date.
	if last.month == 0 {
		return time.Time{}, time.Time{}, 0, false
	}
	// A number must not run into a word: "3.12.Text" is fine, "3.12x" is not.
	if n < len(s) {
		if r, _ := utf8.DecodeRuneInString(s[n:]); unicode.IsDigit(r) {
			return time.Time{}, time.Time{}, 0, false
		}
	}
	loc := ref.Location()
	if ref.IsZero() {
		loc = time.UTC
	}
	year := last.year
	if year == 0 {
		year = closestYear(last.day, last.month, ref)
	}
	to = time.Date(year, time.Month(last.month), last.day, 0, 0, 0, 0, loc)
	if to.Day() != last.day {
		return time.Time{}, time.Time{}, 0, false // 31.02.
	}
	month, year := first.month, first.year
	if month == 0 {
		month = last.month
	}
	if year == 0 {
		year = to.Year()
	}
	from = time.Date(year, time.Month(month), first.day, 0, 0, 0, 0, loc)
	if from.Day() != first.day {
		return time.Time{}, time.Time{}, 0, false
	}
	if from.After(to) && first.year == 0 {
		from = from.AddDate(-1, 0, 0) // "27.12.-02.01."
	}
	return from, to, n, true
}

func closestYear(day, month int, ref time.Time) int {
	if ref.IsZero() {
		return 2000 // only the form counts (leap day included)
	}
	best, bestDiff := ref.Year(), time.Duration(1<<62)
	for _, y := range []int{ref.Year() - 1, ref.Year(), ref.Year() + 1} {
		d := time.Date(y, time.Month(month), day, 0, 0, 0, 0, ref.Location()).Sub(ref)
		if d < 0 {
			d = -d
		}
		if d < bestDiff {
			best, bestDiff = y, d
		}
	}
	return best
}

// MatchTitle reports whether a title fits a pattern with "*" for any text;
// case and spaces do not count.
func MatchTitle(pattern, title string) bool {
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(spaces.ReplaceAllString(s, " "))) }
	parts := strings.Split(norm(pattern), "*")
	title = norm(title)
	if len(parts) == 1 {
		return title == parts[0]
	}
	if !strings.HasPrefix(title, strings.TrimSpace(parts[0])) {
		return false
	}
	title = title[len(strings.TrimSpace(parts[0])):]
	for _, part := range parts[1 : len(parts)-1] {
		part = strings.TrimSpace(part)
		i := strings.Index(title, part)
		if i < 0 {
			return false
		}
		title = title[i+len(part):]
	}
	return strings.HasSuffix(title, strings.TrimSpace(parts[len(parts)-1]))
}

// Comparable returns a text for comparing entries of different sources:
// without times, punctuation, case and spaces.
func Comparable(text string) string {
	text = clockText.ReplaceAllString(text, " ")
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Similar reports whether two texts are equal or one contains the other
// (see Comparable).
func Similar(a, b string) bool {
	a, b = Comparable(a), Comparable(b)
	if a == "" || b == "" {
		return false
	}
	return strings.Contains(a, b) || strings.Contains(b, a)
}
