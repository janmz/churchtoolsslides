package deck

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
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
	want := `Begrüßung | Spruch / Philipper 4, 4 | 42, 7
Lied Gesangbuch | Lied 42 / Strophen 1-4 | Schöpfer
Lesung | Lesung: Jesaja 60, 1-3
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
	steps, _, _ := Plan(in)
	if verse := steps[0].Texts[firstBox]; len(verse) != 2 || verse[0].Italic || !verse[1].Italic || !verse[1].Right {
		t.Errorf("reference of the verse not italic: %+v", verse)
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
	for _, want := range []string{"offline", "Kaffee", "ohne GB-/EB-Nummer", "Keine Bibelstelle", "Kein nächster Gottesdienst"} {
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
	want := `Begrüßung | Spruch / Philipper 4, 4 | 1, 2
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

func TestPlanSongNumberInNote(t *testing.T) {
	in := input(t, string(rules.DefaultFile), "Eröffnungslied: Es ist ein Ros entsprungen", "Lobpreis-Lied: Ein Licht geht uns auf in der Dunkelheit")
	in.Items[0].Note = "164, 1 - 3"
	in.Items[1].Note = "257, 1 - 4"
	got, warnings := plan(t, in)
	for _, want := range []string{"| 164, 257", "Lied Gesangbuch | Lied 164 / Strophen 1-3 | Es ist ein Ros entsprungen",
		"Lied Gesangbuch | Lied 257 / Strophen 1-4 | Ein Licht geht uns auf in der Dunkelheit"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing in:\n%s", want, got)
		}
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: %v", warnings)
	}
}

func TestSpecialSongTitleAndNoSlide(t *testing.T) {
	ruleText := `"instrumental" "Lied Gesangbuch" "Sonderlied"
"Lied" "Lied Gesangbuch" "Lied"
"Stille" "" "Keine Folie"
"*" "Informationen" "Titel übernehmen"`
	in := input(t, ruleText, "Lied: - instrumental -", "Stille", "3. Tauferinnerung", "Lied GB 42")
	in.Items[2].Title = "Tauferinnerung" // numbering is removed by agenda.Parse
	in.Items = append(in.Items, agenda.Item{Type: agenda.TypeHeader, Title: "Senden"})
	steps, warnings, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range steps {
		got = append(got, s.Summary())
	}
	want := "Lied Gesangbuch | instrumental\nInformationen | Tauferinnerung\nLied Gesangbuch | Lied 42"
	if strings.Join(got, "\n") != want {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
	if len(steps) > 0 && (len(steps[0].HideLabel) != 1 || steps[0].HideLabel[0] != firstBox) {
		t.Errorf("label of Sonderlied: %v", steps[0].HideLabel)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "Name des Liedes") {
		t.Errorf("warnings: %v", warnings) // only "GB 42" has no name
	}
	in = input(t, `"Musik" "" "Sonderlied"`, "Musik")
	if _, warnings, _ := Plan(in); len(warnings) != 0 {
		t.Errorf("fallback to the title: %v", warnings)
	}
}

func TestCollectionSong(t *testing.T) {
	// The rule comes last and still wins over "Lied" and "*lied".
	ruleText := `"VOR" "Begrüßung" "Lieder"
"Lied" "Lied Gesangbuch" "Lied"
"*lied" "Lied Gesangbuch" "Lied"
"Kollektelied" "Lied Gesangbuch Kollekte" "Kollektelied"`
	in := input(t, ruleText, "Eingangslied GB 42", "Lied zur Kollekte: Großer Gott", "Schlusslied GB 7 (Kollekte)", "Lied: Rückenwind")
	in.Items[1].Note = "331, 1-3"
	in.Items[3].Note = "Kollekte"
	got, warnings := plan(t, in)
	want := `Begrüßung | 42, 331, 7
Lied Gesangbuch | Lied 42
Lied Gesangbuch Kollekte | Lied 331, 1-3 | Großer Gott
Lied Gesangbuch Kollekte | Lied 7
Lied Gesangbuch Kollekte | Lied | Rückenwind`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if w := strings.Join(warnings, "\n"); !strings.Contains(w, "Kollektelied ohne GB-/EB-Nummer") || !strings.Contains(w, "Name des Liedes") {
		t.Errorf("warnings: %v", warnings)
	}
}

func TestTitleInTitleBox(t *testing.T) {
	in := input(t, `"Losungen" "Informationen" "Titel übernehmen"`, "Losungen")
	steps, _, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := pptx.Open(pptxtest.File(pptxtest.Options{Template: true}))
	if err != nil {
		t.Fatal(err)
	}
	if box := pkg.Layouts()[5].TitleBox(); box != 1 {
		t.Fatalf("title box = %d", box)
	}
	data, _, _, err := Build(pkg, steps)
	if err != nil {
		t.Fatal(err)
	}
	slide := zipPart(t, data, "ppt/slides/slide1.xml")
	title := regexp.MustCompile(`<p:ph type="title"/>.*?</p:sp>`).FindString(slide)
	if !strings.Contains(title, ">Losungen<") || strings.Count(slide, ">Losungen<") != 1 {
		t.Errorf("title not in the title box:\n%s", slide)
	}
}

// zipPart reads one part of a presentation.
func zipPart(t *testing.T, data []byte, name string) string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestPull(t *testing.T) {
	ruleText := `"Hören" "" "Statisch-Trennfolie weiß"
"Lesung" "Lesung" "Lesung"
"Lesung" "" "Vorziehen-Trennfolie weiß"`
	// Missing: in front of the position, even though the rule comes last.
	got, _ := plan(t, input(t, ruleText, "Lesung: Jes 60,1", "Lesung: Mt 2,1"))
	want := "Trennfolie weiß\nLesung | Lesung: Jesaja 60, 1\nLesung | Lesung: Matthäus 2, 1"
	if got != want {
		t.Errorf("missing slide:\n%s", got)
	}
	// Already there: nothing added.
	got, _ = plan(t, input(t, ruleText, "Hören", "Lesung: Jes 60,1"))
	if want := "Trennfolie weiß\nLesung | Lesung: Jesaja 60, 1"; got != want {
		t.Errorf("slide there:\n%s", got)
	}
	steps, _, err := Plan(input(t, ruleText, "Lesung: Jes 60,1"))
	if err != nil || steps[0].Item != 1 || steps[1].Item != 1 {
		t.Errorf("items: %+v, %v", steps, err)
	}
}

func TestCopyLast(t *testing.T) {
	// A stored presentation whose second slide uses the template.
	stored, err := pptx.Open(pptxtest.File(pptxtest.Options{Template: true}))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Andere", "Abkündigung vom letzten Mal"} {
		layout := stored.Layouts()[5]
		if text == "Andere" {
			layout = stored.Layouts()[1]
		}
		s, err := stored.AddSlide(layout)
		if err == nil {
			err = s.SetText(0, pptx.Lines(text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := stored.Save()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "2026-12-13 Gottesdienst.pptx")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}

	ruleText := `"Mitteilungen" "Informationen" "Letzte kopieren"`
	in := input(t, ruleText, "Mitteilungen")
	var asked string
	in.LastSlide = func(template string) (string, int, error) {
		asked = template
		return file, 1, nil
	}
	got, warnings := plan(t, in)
	if asked != "Informationen" || got != "Informationen | 2. Folie aus 2026-12-13 Gottesdienst.pptx" || len(warnings) != 0 {
		t.Errorf("asked %q, plan %q, warnings %v", asked, got, warnings)
	}
	steps, _, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	template, err := pptx.Open(pptxtest.File(pptxtest.Options{Template: true}))
	if err != nil {
		t.Fatal(err)
	}
	out, slides, _, err := Build(template, steps)
	if err != nil {
		t.Fatal(err)
	}
	if slide := zipPart(t, out, "ppt/slides/slide1.xml"); slides != 1 || !strings.Contains(slide, "Abkündigung vom letzten Mal") || strings.Contains(slide, "Andere") {
		t.Errorf("slides %d:\n%s", slides, slide)
	}

	// Nothing found or unreadable: the template without text.
	for _, result := range []error{nil, errors.New("kaputt")} {
		in.LastSlide = func(string) (string, int, error) { return "", 0, result }
		got, warnings = plan(t, in)
		if got != "Informationen" || len(warnings) != 1 {
			t.Errorf("fallback %v: %q, %v", result, got, warnings)
		}
	}
	in.LastSlide = nil
	if _, warnings = plan(t, in); len(warnings) != 1 || !strings.Contains(warnings[0], "Keine frühere Folie") {
		t.Errorf("without finder: %v", warnings)
	}
}
