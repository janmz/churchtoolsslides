package deck

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/janmz/churchtools-slides/internal/parish"
)

// listInput has one week of examples.
func listInput(t *testing.T, ruleText string) Input {
	t.Helper()
	in := input(t, ruleText, "Bekanntmachungen")
	in.Birthdays = func(from, to time.Time) ([]parish.Birthday, error) {
		if !from.Equal(sunday) || !to.Equal(in.Next.Start) {
			return nil, fmt.Errorf("period %s - %s", from, to)
		}
		return []parish.Birthday{{Day: sunday, Name: "Person A"}, {Day: sunday.AddDate(0, 0, 7), Name: "Person B"}}, nil
	}
	in.Activities = func(from, _ time.Time) ([]parish.Activity, []string, error) {
		at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC) }
		return []parish.Activity{
			{Start: at(18, 0, 0), End: at(22, 0, 0), AllDay: true, Title: "Freizeit"},
			{Start: at(20, 9, 0), End: at(20, 10, 0), Title: "Gebetskreis"},
			{Start: from, End: at(20, 11, 30), Title: "Gottesdienst"},
			{Start: at(20, 18, 0), End: at(20, 19, 0), Title: "Abendgottesdienst mit Abendmahl und Chor der Gemeinde"},
			{Start: at(21, 9, 0), End: at(21, 12, 0), Absence: true, Title: "Person C"},
			{Start: at(23, 0, 0), End: at(23, 0, 0), AllDay: true, Title: "Aktionstag"},
			{Start: at(24, 22, 0), End: at(25, 1, 0), Title: "Christnacht"},
			{Start: at(26, 0, 0), End: at(26, 0, 0).AddDate(0, 0, 8), AllDay: true, Absence: true, Title: "Person C"},
		}, []string{"Hinweis"}, nil
	}
	return in
}

func texts(t *testing.T, in Input) (slides []string, warnings string) {
	t.Helper()
	steps, notes, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		var lines []string
		for _, p := range s.Texts[firstBox] {
			lines = append(lines, p.Text)
		}
		slides = append(slides, strings.Join(lines, "\n"))
	}
	return slides, strings.Join(notes, "\n")
}

func TestActivitySlides(t *testing.T) {
	got, warnings := texts(t, listInput(t, `"Bekanntmachungen" "" "Aktivitäten"`))
	want := []string{
		"So\t\tFreizeit (bis 22.12.)\n" +
			"So\t18:00\tAbendgottesdienst mit\n\t\tAbendmahl und Chor der\n\t\tGemeinde\n" +
			"Mo\t09:00\tPerson C abwesend (bis 12:00)\n" +
			"Mi\t\tAktionstag\n" +
			"Do\t22:00\tChristnacht",
		"Sa\t\tPerson C abwesend (bis 03.01.)",
	}
	if strings.Join(got, "\n--\n") != strings.Join(want, "\n--\n") {
		t.Errorf("got:\n%s", strings.Join(got, "\n--\n"))
	}
	if !strings.Contains(warnings, "Hinweis") {
		t.Errorf("warnings: %s", warnings)
	}
}

func TestBirthdaySlides(t *testing.T) {
	for template, want := range map[string]string{
		"Liedfolie Text": "Geburtstage\n\tSo 20.12.\tPerson A\n\tSo 27.12.\tPerson B",
		"Geburtstage":    "\tSo 20.12.\tPerson A\n\tSo 27.12.\tPerson B",
	} {
		got, _ := texts(t, listInput(t, fmt.Sprintf(`"Bekanntmachungen" %q "Geburtstage"`, template)))
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q", template, got)
		}
	}

	// Without result there is no empty slide, but a warning.
	in := listInput(t, `"VOR" "" "Geburtstage, Predigt"`)
	in.Birthdays = func(time.Time, time.Time) ([]parish.Birthday, error) { return nil, parish.ErrNoBirthdayGroup }
	if got, warnings := texts(t, in); len(got) != 1 || !strings.Contains(warnings, "Gruppe") {
		t.Errorf("%q, %s", got, warnings)
	}
	in.Birthdays = func(time.Time, time.Time) ([]parish.Birthday, error) { return nil, nil }
	if got, warnings := texts(t, in); len(got) != 1 || !strings.Contains(warnings, "Keine Geburtstage") {
		t.Errorf("%q, %s", got, warnings)
	}
	in = listInput(t, `"VOR" "" "Aktivitäten, Predigt"`)
	in.Activities = func(time.Time, time.Time) ([]parish.Activity, []string, error) {
		return nil, nil, errors.New("offline")
	}
	// Activities: the slide stays, without entries.
	if got, warnings := texts(t, in); len(got) != 2 || got[0] != "" || !strings.Contains(warnings, "offline") {
		t.Errorf("%q, %s", got, warnings)
	}
	in.Activities = func(time.Time, time.Time) ([]parish.Activity, []string, error) { return nil, nil, nil }
	if got, warnings := texts(t, in); len(got) != 2 || got[0] != "" || !strings.Contains(warnings, "Folie ohne Einträge") {
		t.Errorf("%q, %s", got, warnings)
	}
}

func TestLongListsAreDivided(t *testing.T) {
	in := listInput(t, `"VOR" "" "Geburtstage"`)
	in.Birthdays = func(time.Time, time.Time) ([]parish.Birthday, error) {
		var all []parish.Birthday
		for i := 1; i <= 17; i++ {
			all = append(all, parish.Birthday{Day: sunday, Name: fmt.Sprintf("Person %d", i)})
		}
		return all, nil
	}
	// 13 names in two columns (with the heading), then 4 in one column.
	got, _ := texts(t, in)
	if len(got) != 2 || strings.Count(got[0], "Person") != 13 || strings.Count(got[1], "Person") != 4 {
		t.Fatalf("slides: %q", got)
	}
	steps, _, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].Columns[firstBox] != 2 || steps[1].Columns != nil {
		t.Errorf("columns: %v, %v", steps[0].Columns, steps[1].Columns)
	}
	for _, slide := range got {
		if !strings.HasPrefix(slide, "Geburtstage\n") {
			t.Errorf("slide: %q", slide)
		}
	}
	entry := steps[0].Texts[firstBox][1]
	if entry.Hanging != 1980000 || len(entry.Tabs) != 2 || !entry.Tabs[0].Right || entry.Tabs[0].Pos != 1800000 || entry.Tabs[1].Pos != 1980000 {
		t.Errorf("format: %+v", entry)
	}
	if head := steps[0].Texts[firstBox][0]; head.Hanging != 0 || head.Tabs != nil {
		t.Errorf("heading format: %+v", head)
	}

	// Up to 6 names stay in one column; 7 get two.
	for names, columns := range map[int]int{6: 0, 7: 2} {
		in.Birthdays = func(time.Time, time.Time) ([]parish.Birthday, error) {
			var all []parish.Birthday
			for i := 1; i <= names; i++ {
				all = append(all, parish.Birthday{Day: sunday, Name: fmt.Sprintf("Person %d", i)})
			}
			return all, nil
		}
		steps, _, err := Plan(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(steps) != 1 || steps[0].Columns[firstBox] != columns {
			t.Errorf("%d names: %d slides, columns %v", names, len(steps), steps[0].Columns)
		}
	}
}
