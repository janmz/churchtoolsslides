package news

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// sample has the form of a real post: Markdown with hard line breaks
// ("\" at the end), bold markers that do not fit the entries and
// descriptions after the short texts.
const sample = "**Gottesdienste**\\\nHerzliche Einladung um 10.30 Uhr!\\\n\\\n" +
	"**Wochenprogramm 27.12.-02.01.**\\\nSo 10:30 Uhr Gottesdienst (Person A)\\\nDo 17:00 Uhr Gottesdienst zum Jahresschluss\n\n" +
	"**Wochenprogramm 03.-09.01.**\\\nSo 14:00 Uhr Gottesdienst mit Mahlfeier, anschließend Kaffee\\\nSo 19:45 Uhr Chorprobe\\\nMi  12:00 Uhr Mittagstisch\\\nDo Hausbesuche\n\n" +
	"**Vorschau**\\\n**15.01. Feierabend:** 17-19 Uhr eine Runde mit Austausch.**\\\n16.01. Kindergottesdienst:** Um 15 Uhr ein kurzer Gottesdienst.\\\n" +
	"**22-23.01. Übernachtung im Gemeindehaus:** Helfende Hände sind willkommen.**\\\n31.01.** **Kirchenkaffee mit** **Flohmarkt**: \\\n" +
	"Mit einer Tasse Kaffee stöbern. Fragen an [person@example.org](mailto:person@example.org). \\\n**12.-14.2.Bauwochenende:** Am 12. und 13. Februar bauen wir.\n\n" +
	"**Besondere Veranstaltungen**\\\n**20.12. Spielenachmittag**\\\n**24.12. Heiligabend um 16:30 Uhr**: lebendig und besinnlich\\\n**Weihnachtsfeiertage**: keine Gottesdienste\\\n**4.1. Gottesdienst um 14:00 Uhr:** Im Anschluss Kaffee.\n\n" +
	"**Terminvorschau**\\\n04.01. Gottesdienst um 14h, anschließend Kaffee und Kuchen\\\n31.01. Flohmarkt nach dem Gottesdienst\\\n12.-14.2.Bauwochenende\n\n<br />\n\n**Zum Vormerken:**\\\nAm 10.04.2027 Chorwerkstatt\n\n" +
	"**Geburtstagskinder:**\\\n22.12. Person B\\\n03.01.  Person C\\\n04.01.Person D\\\nHerzliche Segenswünsche!\n\n" +
	"**Spenden**\\\n**Weltmission:** Am 1.Advent gesammelt."

func day(m time.Month, d int, year ...int) time.Time {
	y := 2027
	if m >= time.November {
		y = 2026
	}
	if len(year) > 0 {
		y = year[0]
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestParse(t *testing.T) {
	ref := time.Date(2027, 1, 3, 14, 0, 0, 0, time.UTC)
	n := Parse(sample, ref)

	var got []string
	for _, name := range []string{ShortPreview, SpecialEvents, DatePreview} {
		for _, e := range n.Preview[name] {
			got = append(got, fmt.Sprintf("%s|%s|%s|%s|%s", name, e.From.Format("02.01.06"), e.To.Format("02.01.06"), e.Date, e.Text))
		}
	}
	want := []string{
		"Vorschau|15.01.27|15.01.27|15.1.|Feierabend",
		"Vorschau|16.01.27|16.01.27|16.1.|Kindergottesdienst",
		"Vorschau|22.01.27|23.01.27|22.-23.1.|Übernachtung im Gemeindehaus",
		"Vorschau|31.01.27|31.01.27|31.1.|Kirchenkaffee mit Flohmarkt",
		"Vorschau|12.02.27|14.02.27|12.-14.2.|Bauwochenende",
		"Besondere Veranstaltungen|20.12.26|20.12.26|20.12.|Spielenachmittag",
		"Besondere Veranstaltungen|24.12.26|24.12.26|24.12.|Heiligabend um 16:30 Uhr",
		"Besondere Veranstaltungen|04.01.27|04.01.27|4.1.|Gottesdienst um 14:00 Uhr",
		"Terminvorschau|04.01.27|04.01.27|4.1.|Gottesdienst um 14h, anschließend Kaffee und Kuchen",
		"Terminvorschau|31.01.27|31.01.27|31.1.|Flohmarkt nach dem Gottesdienst",
		"Terminvorschau|12.02.27|14.02.27|12.-14.2.|Bauwochenende",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("preview:\n%s", strings.Join(got, "\n"))
	}

	got = nil
	for _, w := range n.Weeks {
		got = append(got, w.From.Format("02.01.06")+"-"+w.To.Format("02.01.06"))
		for _, e := range w.Entries {
			got = append(got, fmt.Sprintf("  %s %v %s", e.Start.Format("Mon 02.01. 15:04"), e.Timed, e.Text))
		}
	}
	want = []string{
		"27.12.26-02.01.27",
		"  Sun 27.12. 10:30 true Gottesdienst (Person A)",
		"  Thu 31.12. 17:00 true Gottesdienst zum Jahresschluss",
		"03.01.27-09.01.27",
		"  Sun 03.01. 14:00 true Gottesdienst mit Mahlfeier, anschließend Kaffee",
		"  Sun 03.01. 19:45 true Chorprobe",
		"  Wed 06.01. 12:00 true Mittagstisch",
		"  Thu 07.01. 00:00 false Hausbesuche",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("weeks:\n%s", strings.Join(got, "\n"))
	}

	got = nil
	for _, b := range n.Birthdays {
		got = append(got, b.Day.Format("02.01.06")+" "+b.Name)
	}
	if strings.Join(got, ", ") != "22.12.26 Person B, 03.01.27 Person C, 04.01.27 Person D" {
		t.Errorf("birthdays: %q", got)
	}
}

func TestTwoSundaysInOneWeek(t *testing.T) {
	n := Parse("**Wochenprogramm 27.12.-03.01.**\\\nSo 10:30 Uhr Gottesdienst\\\nDo 17:00 Uhr Jahresschluss\\\nSo 14:00 Uhr Gottesdienst", time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
	if len(n.Weeks) != 1 || len(n.Weeks[0].Entries) != 3 || n.Weeks[0].Entries[2].Start.Format("02.01.06 15:04") != "03.01.27 14:00" {
		t.Errorf("%+v", n.Weeks)
	}
}

func TestParseBirthdays(t *testing.T) {
	post := "01.12. Person A\n\n03.12. Person  B\n\n04.12.Person C\n\n31.02. Kein Tag\n\nHerzliche Glück- und Segenswünsche allen, die Geburtstag feiern!"
	got := ParseBirthdays(post, time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	if len(got) != 3 || got[1].Name != "Person B" || got[2].Name != "Person C" || !got[2].Day.Equal(day(time.December, 4)) {
		t.Errorf("%+v", got)
	}
}

func TestParseDate(t *testing.T) {
	ref := time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"15.01. Text":          "15.01.27-15.01.27 6",
		"4.1. Text":            "04.01.27-04.01.27 4",
		"22-23.01. Text":       "22.01.27-23.01.27 9",
		"12.-14.2.Text":        "12.02.27-14.02.27 9",
		"27.12.-02.01.":        "27.12.26-02.01.27 13",
		"31.1.2027 Text":       "31.01.27-31.01.27 9",
		"10.04.27 Text":        "10.04.27-10.04.27 8",
		"17-19 Uhr":            "",
		"10:30 Uhr":            "",
		"12. Januar":           "",
		"123.4. Text":          "",
		"31.02. Text":          "",
		"So 10:30 Uhr":         "",
		"1.Advent":             "",
		"3.12.4 nicht gemeint": "",
		// Missing dots after the month.
		"15.01 Text":    "15.01.27-15.01.27 5",
		"12.-14.2":      "12.02.27-14.02.27 8",
		"10.12 Uhr":     "",
		"10.12Uhr":      "",
		"10.30 Text":    "",
		"12. - 14.2. x": "12.02.27-14.02.27 11",
	} {
		from, to, n, ok := parseDate(text, ref)
		got := ""
		if ok {
			got = fmt.Sprintf("%s-%s %d", from.Format("02.01.06"), to.Format("02.01.06"), n)
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestMatchTitle(t *testing.T) {
	for _, c := range []struct {
		pattern, title string
		want           bool
	}{
		{"Gemeinde-News *", "Gemeinde-News Standort A zu Weihnachten", true},
		{"Gemeinde-News *", "gemeinde-news  für Dezember", true},
		{"Gemeinde-News *", "Einladung zu den Gemeinde-News", false},
		{"Geburtstagskinder*", "Geburtstagskinder im Dezember", true},
		{"Geburtstagskinder*", "Geburtstage im Oktober", false},
		{"*News*Dezember", "Gemeinde-News für Dezember", true},
		{"*News*Dezember", "Gemeinde-News für Dezember 2026", false},
		{"Bekanntgaben", "bekanntgaben", true},
	} {
		if got := MatchTitle(c.pattern, c.title); got != c.want {
			t.Errorf("%q ~ %q: %v", c.pattern, c.title, got)
		}
	}
}

func TestSimilar(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Gottesdienst", "Gottesdienst mit Mahlfeier (Person A), anschließend Kaffee", true},
		{"Gottesdienst um 14h, anschließend Kaffee", "Gottesdienst um 14:00 Uhr, anschließend Kaffee", true},
		{"Kirchenkaffee mit Flohmarkt", "Flohmarkt nach dem Gottesdienst", false},
		{"Person  B", "person b", true},
		{"", "Text", false},
	} {
		if got := Similar(c.a, c.b); got != c.want {
			t.Errorf("%q ~ %q: %v", c.a, c.b, got)
		}
	}
}

func TestNormalDate(t *testing.T) {
	for text, want := range map[string]string{
		"15.01.":        "15.1.",
		"04.01":         "4.1.",
		"22-23.01.":     "22.-23.1.",
		"22 - 23.01":    "22.-23.1.",
		"12.–14.2.":     "12.-14.2.",
		"27.12.-02.01.": "27.12.-2.1.",
		"31.1.2027":     "31.1.2027",
		"10.04.27":      "10.4.27",
		"01.10.":        "1.10.",
	} {
		if got := normalDate(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
		if _, _, n, ok := parseDate(text, time.Time{}); !ok || n != len(text) {
			t.Errorf("%q not read whole: %d %v", text, n, ok)
		}
	}
}
