package deck

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janmz/churchtools-slides/internal/agenda"
	"github.com/janmz/churchtools-slides/internal/kirchenjahr"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
	"github.com/janmz/churchtools-slides/internal/rules"
)

// TestRealTemplate checks that the default rules fit the template in assets/
// (skipped when it is missing). With CT_SLIDES_OUT=<directory> the results
// are written there, to look at them in PowerPoint. CT_SLIDES_TEMPLATE=<file>
// uses another template, e.g. a .potm.
func TestRealTemplate(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "assets", "*.potx"))
	if path := os.Getenv("CT_SLIDES_TEMPLATE"); path != "" {
		files = []string{path}
	}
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

	build("listen.pptx", listInput(t, `"VOR" "" "Aktivitäten, Geburtstage"
"NACH" "Vorschau" "Geburtstage"`))

	// The collection song on the layout formatted only by its sample text.
	if pkg, err := pptx.Open(data); err == nil {
		if _, err := FindLayout(pkg.Layouts(), "Kollektenlied"); err == nil {
			build("kollekte.pptx", input(t, `"Kollektelied" "Kollektenlied" "Kollektelied"`, "Lied GB 106, 1-3 Die Nacht ist vorgedrungen (Kollekte)"))
		}
	}

	// The preview from a post, every entry chosen.
	in = postsInput(t, `"Bekanntmachungen" "" "Vorschau"`)
	in.Select = func(l *List) {
		for i := range l.Items {
			l.Items[i].Checked = true
		}
	}
	build("vorschau.pptx", in)

	// The choices for the sermon, when the template has a layout "Predigt".
	probe, err := pptx.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FindLayout(probe.Layouts(), "Predigt"); err != nil {
		return
	}
	picture := os.Getenv("CT_SLIDES_PICTURE")
	if picture == "" {
		picture = filepath.Join(dir, "bild.png")
		writePicture(t, picture)
	}
	var german, english strings.Builder
	for v := 1; v <= 6; v++ {
		fmt.Fprintf(&german, "%d Dies ist der %d. Vers eines Beispieltextes, der zeigt, wie lange Abschnitte auf mehrere Folien verteilt werden. ", v, v)
		fmt.Fprintf(&english, "%d This is verse %d of a sample text that shows how long passages are spread over several slides. ", v, v)
	}
	in = input(t, `"Predigt" "Predigt" "Predigt"`+"\n"+`"Losungen" "Informationen" "Titel übernehmen"`,
		"Predigt zur Jahreslosung Jeremia 41,10", "Losungen")
	// All options one after another, as for the preacher to choose from.
	in.Sermon = Sermon{Modes: SermonModes, German: german.String(), English: english.String(), Image: picture}
	build("predigt.pptx", in)
}

// writePicture writes a light 16:9 picture with a gradient.
func writePicture(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1360, 768))
	for y := range 768 {
		for x := range 1360 {
			img.Set(x, y, color.RGBA{uint8(150 + x/14), uint8(170 + y/10), 230, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
