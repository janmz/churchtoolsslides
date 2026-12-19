package deck

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
	"github.com/janmz/churchtools-slides/internal/rules"
)

var sunday = time.Date(2026, 12, 20, 10, 30, 0, 0, time.UTC)

func input(t *testing.T, ruleText string, titles ...string) Input {
	t.Helper()
	set, err := rules.Parse([]byte(ruleText))
	if err != nil {
		t.Fatal(err)
	}
	in := Input{
		Service: Service{Start: sunday},
		Next:    &Service{Start: sunday.AddDate(0, 0, 7), Preacher: "Person A", Confirmed: true},
		Rules:   set,
		Verse: func() (kirchenjahr.Verse, error) {
			return kirchenjahr.Verse{Text: "Spruch", Reference: "Phil 4,4"}, nil
		},
		SongFile: func(agenda.Song) (string, error) { return "", nil },
	}
	for i, title := range titles {
		in.Items = append(in.Items, agenda.Item{Type: "text", Title: title, Number: i + 1})
	}
	return in
}

func plan(t *testing.T, in Input) (summary string, warnings []string) {
	t.Helper()
	steps, warnings, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	lines := make([]string, len(steps))
	for i, s := range steps {
		lines[i] = s.Summary()
	}
	return strings.Join(lines, "\n"), warnings
}

func TestPlanWithDefaultRules(t *testing.T) {
	in := input(t, string(rules.DefaultFile), "Lied GB 42,1-4 Schöpfer", "Lesung: Jes 60,1-3", "Predigt", "Loblied GB 7, 2 Sonne", "Schlusslied GB 42,5 Schöpfer")
	got, warnings := plan(t, in)
	want := `Begrüßung | Spruch / Phil 4,4 | 42, 7
Lied Gesangbuch | Lied 42 / Strophen 1-4 | Schöpfer
Lesung | Lesung: Jes 60,1-3
Trennfolie weiß
Lied Gesangbuch | Lied 7 / Strophe 2 | Sonne
Lied Gesangbuch | Lied 42 / Strophe 5 | Schöpfer
Nächster Gottesdienst (Freitext) | Nächsten Sonntag um 10:30 Uhr / Predigt: Person A`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: %v", warnings)
	}
}

func TestPlanWarnings(t *testing.T) {
	in := input(t, string(rules.DefaultFile), "Lied: Rückenwind", "Kaffee", "Lesung")
	in.Verse = func() (kirchenjahr.Verse, error) { return kirchenjahr.Verse{}, errors.New("offline") }
	in.Next = nil
	steps, warnings, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 4 || len(steps[0].HideLabel) != 1 || steps[0].HideLabel[0] != 1 {
		t.Fatalf("steps = %+v", steps)
	}
	all := strings.Join(warnings, "\n")
	for _, want := range []string{"offline", "Kaffee", "ohne GB-Nummer", "Keine Bibelstelle", "Kein nächster Gottesdienst"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q missing in:\n%s", want, all)
		}
	}
}

func TestSeveralContentsPerPosition(t *testing.T) {
	in := input(t, `"VOR" "Begrüßung" "Tagesvers"
"VOR" "Begrüßung" "Lieder"
"VOR" "" "Statisch-Trennfolie weiß"
"Lied" "Lied Gesangbuch" "Lied, Statisch-Trennfolie weiß"`, "GB 1 Eins, GB 2 Zwei")
	got, _ := plan(t, in)
	want := `Begrüßung | Spruch / Phil 4,4 | 1, 2
Trennfolie weiß
Lied Gesangbuch | Lied 1 | Eins
Lied Gesangbuch | Lied 2 | Zwei
Trennfolie weiß`
	if got != want {
		t.Errorf("got:\n%s", got)
	}
	in = input(t, `"VOR" "" "Lied"`)
	if _, _, err := Plan(in); err == nil {
		t.Error("Lied without position accepted")
	}
}

func TestNextServiceText(t *testing.T) {
	for _, tt := range []struct {
		next time.Time
		want string
	}{
		{sunday.Add(7*time.Hour + 30*time.Minute), "Heute um 18:00 Uhr"},
		{time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC), "Nächsten Donnerstag um 16:00 Uhr"},
		{sunday.AddDate(0, 0, 7), "Nächsten Sonntag um 10:30 Uhr"},
		{sunday.AddDate(0, 0, 14), "Sonntag, 03.01. um 10:30 Uhr"},
	} {
		if got := nextServiceText(sunday, tt.next); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestBuildWithSongFile(t *testing.T) {
	song := filepath.Join(t.TempDir(), "Rückenwind.pptx")
	if err := os.WriteFile(song, pptxtest.File(pptxtest.Options{Theme: "Lied", Slides: []string{"Vers 1", "Vers 2"}, Height: 6858000}), 0o600); err != nil {
		t.Fatal(err)
	}
	in := input(t, string(rules.DefaultFile), "Lied: Rückenwind", "Predigt")
	in.SongFile = func(agenda.Song) (string, error) { return song, nil }
	steps, warnings, err := Plan(in)
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	template, err := pptx.Open(pptxtest.File(pptxtest.Options{Template: true, Slides: []string{"Muster"}}))
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckTemplates(template.Layouts(), in.Rules); err != nil {
		t.Fatal(err)
	}
	data, slides, warnings, err := Build(template, steps)
	if err != nil {
		t.Fatal(err)
	}
	if slides != 5 || len(warnings) != 1 || !strings.Contains(warnings[0], "Folienformat") {
		t.Errorf("slides = %d, warnings = %v", slides, warnings)
	}
	if _, err := pptx.Open(data); err != nil {
		t.Error(err)
	}
}

func TestCheckTemplatesReportsAll(t *testing.T) {
	in := input(t, "\"A\" \"Fehlt\" \"Lied\"\n\"B\" \"LESUNG\" \"Lesung\"\n\"C\" \"\" \"Predigt\"")
	template, err := pptx.Open(pptxtest.File(pptxtest.Options{}))
	if err != nil {
		t.Fatal(err)
	}
	err = CheckTemplates(template.Layouts(), in.Rules)
	if err == nil || !strings.Contains(err.Error(), "Zeile 1") || strings.Contains(err.Error(), "Zeile 2") || !strings.Contains(err.Error(), "Zeile 3") {
		t.Errorf("err = %v", err)
	}
}
