package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/janmz/churchtools-slides/internal/parish"
	"github.com/janmz/churchtools-slides/internal/pptx"
)

// newsPost has the sections of a post "Gemeinde-News" for the week of
// sunday (20.12.2026).
const newsPost = "**Wochenprogramm 20.-26.12.**\\\nSo 10:30 Uhr Gottesdienst (Person A)\\\n" +
	"So 18:00 Uhr Abendgottesdienst mit Abendmahl\\\nDi 19:00 Uhr Hauskreis\\\nDo 22:00 Uhr Christnacht\n\n" +
	"**Besondere Veranstaltungen**\\\n**20.12. Spielenachmittag**\\\n**4.1. Gottesdienst um 14:00 Uhr:** Im Anschluss Kaffee.\\\n**31.01. Kirchenkaffee mit Flohmarkt**: stöbern\n\n" +
	"**Terminvorschau**\\\n04.01. Gottesdienst um 14h\\\n31.01. Flohmarkt nach dem Gottesdienst\\\n12.-14.2.Bauwochenende\n\n" +
	"**Geburtstagskinder:**\\\n20.12. Person A\\\n22.12. Person X\\\nHerzliche Segenswünsche!"

func postsInput(t *testing.T, ruleText string) Input {
	t.Helper()
	in := listInput(t, ruleText)
	published := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	in.Posts = func() (Posts, error) {
		return Posts{
			News:      &parish.Post{Title: "Gemeinde-News Dezember", Content: newsPost, Published: published},
			Birthdays: &parish.Post{Title: "Geburtstagskinder im Dezember", Content: "20.12. Person A\n\n21.12. Person Y\n\n30.12. Person Z", Published: published},
		}, nil
	}
	return in
}

// lists plans and returns the merged lists and the texts of the slides.
func lists(t *testing.T, in Input, check func(*ListItem) bool) ([]List, []string, string) {
	t.Helper()
	var got []List
	in.Select = func(l *List) {
		if check != nil {
			for i := range l.Items {
				l.Items[i].Checked = check(&l.Items[i])
			}
		}
		got = append(got, *l)
	}
	slides, warnings := texts(t, in)
	return got, slides, warnings
}

func describe(l List) string {
	var out []string
	for _, item := range l.Items {
		mark := " "
		if item.Checked {
			mark = "x"
		}
		if item.Differs {
			mark += "!"
		}
		line := mark + " " + item.Text + " [" + strings.Join(item.Sources, ", ") + "]"
		if len(item.Variants) > 0 {
			line += " ~ " + strings.Join(item.Variants, " | ")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func TestMergedBirthdays(t *testing.T) {
	got, slides, _ := lists(t, postsInput(t, `"Bekanntmachungen" "Geburtstage" "Geburtstage"`), nil)
	if len(got) != 1 {
		t.Fatalf("lists: %d", len(got))
	}
	want := strings.Join([]string{
		"x So 20.12. Person A [ChurchTools, Gemeinde-News, Geburtstagsbeitrag]",
		" ! Mo 21.12. Person Y [Geburtstagsbeitrag]",
		" ! Di 22.12. Person X [Gemeinde-News]",
		// The posts end before the next service.
		"x So 27.12. Person B [ChurchTools]",
	}, "\n")
	if describe(got[0]) != want || got[0].Same() || len(got[0].Notes) != 2 {
		t.Errorf("list:\n%s\nnotes %q", describe(got[0]), got[0].Notes)
	}
	if len(slides) != 1 || slides[0] != "\tSo 20.12.\tPerson A\n\tSo 27.12.\tPerson B" {
		t.Errorf("slides: %q", slides)
	}

	// All chosen: in the order of the days.
	_, slides, _ = lists(t, postsInput(t, `"Bekanntmachungen" "Geburtstage" "Geburtstage"`), func(*ListItem) bool { return true })
	if len(slides) != 1 || strings.Count(slides[0], "Person") != 4 || !strings.Contains(slides[0], "Person Y\n\tDi 22.12.\tPerson X") {
		t.Errorf("slides: %q", slides)
	}

	// Without a caller the differing entries are named in a warning.
	_, warnings := texts(t, postsInput(t, `"Bekanntmachungen" "Geburtstage" "Geburtstage"`))
	if !strings.Contains(warnings, "„Mo 21.12. Person Y“ (Geburtstagsbeitrag)") {
		t.Errorf("warnings: %s", warnings)
	}

	// Nothing chosen: no slide (only the sermon's).
	_, slides, warnings = lists(t, postsInput(t, `"VOR" "" "Geburtstage, Predigt"`), func(*ListItem) bool { return false })
	if len(slides) != 1 || !strings.Contains(warnings, "Keine Geburtstage ausgewählt") {
		t.Errorf("%q, %s", slides, warnings)
	}
}

func TestMergedActivities(t *testing.T) {
	got, _, _ := lists(t, postsInput(t, `"Bekanntmachungen" "" "Aktivitäten"`), nil)
	want := strings.Join([]string{
		" ! So Freizeit (bis 22.12.) [ChurchTools]",
		"x So 18:00 Abendgottesdienst mit Abendmahl und Chor der Gemeinde [ChurchTools, Gemeinde-News] ~ So 18:00 Abendgottesdienst mit Abendmahl",
		"x Mo 09:00 Person C abwesend (bis 12:00) [Abwesenheit]",
		" ! Di 19:00 Hauskreis [Gemeinde-News]",
		" ! Mi Aktionstag [ChurchTools]",
		"x Do 22:00 Christnacht [ChurchTools, Gemeinde-News]",
		"x Sa Person C abwesend (bis 03.01.) [Abwesenheit]",
	}, "\n")
	if len(got) != 1 || describe(got[0]) != want {
		t.Errorf("list:\n%s", describe(got[0]))
	}
}

func TestPreview(t *testing.T) {
	got, slides, _ := lists(t, postsInput(t, `"Bekanntmachungen" "" "Vorschau"`), nil)
	want := strings.Join([]string{
		"x 4.1. Gottesdienst um 14:00 Uhr [Besondere Veranstaltungen, Terminvorschau]",
		" ! 31.1. Kirchenkaffee mit Flohmarkt [Besondere Veranstaltungen]",
		" ! 31.1. Flohmarkt nach dem Gottesdienst [Terminvorschau]",
		// After the last entry of "Besondere Veranstaltungen".
		"x 12.-14.2. Bauwochenende [Terminvorschau]",
	}, "\n")
	if len(got) != 1 || describe(got[0]) != want {
		t.Errorf("list:\n%s", describe(got[0]))
	}
	if len(slides) != 1 || slides[0] != "\t4.1.\tGottesdienst um 14:00 Uhr\n\t12.-14.2.\tBauwochenende" {
		t.Errorf("slides: %q", slides)
	}

	// Without post the slide stays empty.
	in := listInput(t, `"Bekanntmachungen" "" "Vorschau"`)
	if slides, warnings := texts(t, in); len(slides) != 1 || slides[0] != "" || !strings.Contains(warnings, "Kein Beitrag") {
		t.Errorf("%q, %s", slides, warnings)
	}
}

// The date column of the preview ends after the longest date.
func TestPreviewFormat(t *testing.T) {
	short := previewFormat([][]string{{"\t4.1.\tA"}, {"\t31.1.\tB"}})
	long := previewFormat([][]string{{"\t4.1.\tA"}, {"\t12.-14.2.\tB"}})
	for _, f := range []pptx.Paragraph{short, long} {
		if len(f.Tabs) != 2 || !f.Tabs[0].Right || f.Tabs[1].Right || f.Tabs[1].Pos != f.Tabs[0].Pos+pptx.EMUPerCM/2 || f.Hanging != f.Tabs[1].Pos {
			t.Errorf("format %+v", f)
		}
	}
	// "31.1." needs about 2.3 cm, "12.-14.2." about 4.4 cm at 36 pt.
	if cm := float64(short.Tabs[0].Pos) / pptx.EMUPerCM; cm < 2 || cm > 3 {
		t.Errorf("short dates end at %.1f cm", cm)
	}
	if cm := float64(long.Tabs[0].Pos) / pptx.EMUPerCM; cm < 4 || cm > 5 {
		t.Errorf("long dates end at %.1f cm", cm)
	}
}
