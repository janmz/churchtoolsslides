// Package kirchenjahr reads the verse of the week or day (Wochenspruch) from
// https://kirchenjahr-evangelisch.de/.
package kirchenjahr

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/iolimit"
)

// BaseURL is the web site with the liturgical calendar.
const BaseURL = "https://kirchenjahr-evangelisch.de/"

const (
	requestTimeout = 20 * time.Second
	maxPageBytes   = 5 << 20
)

// Verse is the verse of a day with its Bible reference.
type Verse struct{ Text, Reference string }

// Day is a day of the church year.
type Day struct {
	Title string
	Date  time.Time // midnight UTC
	URL   string
}

// Client reads the web site.
type Client struct {
	base string
	http *http.Client
}

// NewClient creates a client; base is BaseURL except in tests.
func NewClient(base string) *Client {
	return &Client{base: base, http: &http.Client{Timeout: requestTimeout, CheckRedirect: sameHost}}
}

// sameHost follows redirects only within the web site.
func sameHost(req *http.Request, via []*http.Request) error {
	first := via[0].URL
	if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host || len(via) > 5 {
		return errors.New("unerwartete Weiterleitung")
	}
	return nil
}

var (
	dayLink   = regexp.MustCompile(`<a\s[^>]*data-holiday-date="[^>]*>`)
	attribute = regexp.MustCompile(`([a-zA-Z-]+)="([^"]*)"`)
	// Heading "Spruch der Woche" / "Spruch des Tages", then the entry text.
	verseEntry = regexp.MustCompile(`(?s)>\s*Spruch (?:der Woche|des Tages)\s*<.*?<div[^>]*>(.*?)</div>`)
	tags       = regexp.MustCompile(`<[^>]*>`)
	// Hints for screen readers such as ", neuer Tab" behind a link.
	screenReaderOnly = regexp.MustCompile(`(?s)<(?:span|div)\b[^>]*\bclass="[^"]*\bsr-only\b[^"]*"[^>]*>.*?</(?:span|div)>`)
)

// Days returns the days of the church year that apply to date: those on the
// date itself, or the Sunday of the week it belongs to. Several entries are
// possible (e.g. Reformationsfest on a Sunday).
func (c *Client) Days(date time.Time) ([]Day, error) {
	page, err := c.get(c.base)
	if err != nil {
		return nil, err
	}
	all := parseDays(page)
	if len(all) == 0 {
		return nil, errors.New("auf kirchenjahr-evangelisch.de wurde kein Kalender gefunden (Seite geändert?)")
	}
	day := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	for _, candidate := range []time.Time{day, day.AddDate(0, 0, -int(day.Weekday()))} {
		var found []Day
		for _, d := range all {
			if d.Date.Equal(candidate) {
				found = append(found, d)
			}
		}
		if len(found) > 0 {
			return found, nil
		}
	}
	return nil, fmt.Errorf("kirchenjahr-evangelisch.de nennt keinen Feiertag zum %s", day.Format("02.01.2006"))
}

func parseDays(page string) []Day {
	var days []Day
	seen := map[string]bool{}
	for _, tag := range dayLink.FindAllString(page, -1) {
		attrs := map[string]string{}
		for _, m := range attribute.FindAllStringSubmatch(tag, -1) {
			attrs[m[1]] = html.UnescapeString(m[2])
		}
		date, err := time.Parse("02.01.2006", attrs["data-holiday-date"])
		link := attrs["href"]
		if err != nil || link == "" || seen[link+attrs["data-holiday-date"]] {
			continue
		}
		seen[link+attrs["data-holiday-date"]] = true
		days = append(days, Day{Title: strings.TrimSpace(attrs["data-holiday-title"]), Date: date, URL: link})
	}
	return days
}

// Verse reads the verse of a day.
func (c *Client) Verse(day Day) (Verse, error) {
	base, err := url.Parse(c.base)
	if err != nil {
		return Verse{}, err
	}
	link, err := base.Parse(day.URL)
	if err != nil || link.Host != base.Host || link.Scheme != base.Scheme {
		return Verse{}, fmt.Errorf("unerwartete Adresse für %s: %s", day.Title, day.URL)
	}
	page, err := c.get(link.String())
	if err != nil {
		return Verse{}, err
	}
	return parseVerse(page)
}

func parseVerse(page string) (Verse, error) {
	m := verseEntry.FindStringSubmatch(page)
	if m == nil {
		return Verse{}, errors.New("auf kirchenjahr-evangelisch.de wurde kein Spruch gefunden (Seite geändert?)")
	}
	text := html.UnescapeString(tags.ReplaceAllString(screenReaderOnly.ReplaceAllString(m[1], ""), ""))
	text = strings.Join(strings.Fields(text), " ")
	// "Text" | Reference
	verse := Verse{Text: text}
	if i := strings.LastIndex(text, "|"); i >= 0 {
		verse = Verse{Text: strings.TrimSpace(text[:i]), Reference: strings.TrimSpace(text[i+1:])}
	}
	if len(verse.Text) > 1 && strings.HasPrefix(verse.Text, `"`) && strings.HasSuffix(verse.Text, `"`) {
		verse.Text = strings.TrimSpace(verse.Text[1 : len(verse.Text)-1])
	}
	if verse.Text == "" {
		return Verse{}, errors.New("der Spruch auf kirchenjahr-evangelisch.de ist leer")
	}
	return verse, nil
}

func (c *Client) get(address string) (string, error) {
	resp, err := c.http.Get(address)
	if err != nil {
		return "", fmt.Errorf("kirchenjahr-evangelisch.de nicht erreichbar: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("kirchenjahr-evangelisch.de antwortet mit Status %d", resp.StatusCode)
	}
	body, err := iolimit.ReadAll(resp.Body, maxPageBytes)
	return string(body), err
}
