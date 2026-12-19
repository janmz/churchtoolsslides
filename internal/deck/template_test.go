package deck

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// TestRealTemplate checks that the default rules fit the template in assets/
// (skipped when it is missing). With CT_SLIDES_OUT=<directory> the results
// are written there, to look at them in PowerPoint.
func TestRealTemplate(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "assets", "*.potx"))
	if len(files) == 0 {
		t.Skip("keine Vorlage in assets/")
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("CT_SLIDES_OUT")
	if dir == "" {
		dir = t.TempDir()
	}
	song := filepath.Join(dir, "Rückenwind.pptx")
	if err := os.WriteFile(song, pptxtest.File(pptxtest.Options{Theme: "Lied", Slides: []string{"Vers 1"}}), 0o600); err != nil {
		t.Fatal(err)
	}

	build := func(name string, in Input) {
		template, err := pptx.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckTemplates(template.Layouts(), in.Rules); err != nil {
			t.Fatal(err)
		}
		steps, _, err := Plan(in)
		if err != nil {
			t.Fatal(err)
		}
		result, slides, _, err := Build(template, steps)
		if err != nil {
			t.Fatal(err)
		}
		if saved, err := pptx.Open(result); err != nil || saved.SlideCount() != slides {
			t.Fatalf("slides = %d, %v", slides, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), result, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	in := input(t, string(rules.DefaultFile), "Eingangslied GB 42,1-4 Schöpfer der ganzen Welt", "Lesung: 1. Samuel 16, 1-13",
		"Predigt", "Lied GB 279, 2 Kommt und empfangt den Geist", "Schlusslied GB 299")
	build("mit-gb.pptx", in)

	in = input(t, string(rules.DefaultFile), "Lied: Rückenwind")
	in.Verse = func() (kirchenjahr.Verse, error) {
		return kirchenjahr.Verse{Text: "Fürchtet euch nicht! Siehe, ich verkündige euch große Freude, die allem Volk widerfahren wird; denn euch ist heute der Heiland geboren, welcher ist Christus, der Herr, in der Stadt Davids.", Reference: "Lk 2,10b.11"}, nil
	}
	in.Service.Start = sunday.AddDate(0, 0, -14)
	in.SongFile = func(agenda.Song) (string, error) { return os.Getenv("CT_SLIDES_SONG"), nil }
	build("ohne-gb.pptx", in)
}
