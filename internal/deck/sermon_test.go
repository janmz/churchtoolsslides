package deck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janmz/churchtools-slides/internal/bible"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/pptx/pptxtest"
)

const sermonRules = `"Predigt" "Lesung" "Predigt"`

func sermonInput(t *testing.T, s Sermon, title string) Input {
	t.Helper()
	in := input(t, sermonRules, title)
	in.Sermon = s
	return in
}

func TestSermonModes(t *testing.T) {
	const title = "Predigt zur Jahreslosung Jeremia 41,10"
	for _, c := range []struct {
		name    string
		sermon  Sermon
		title   string
		want    string
		warning string
	}{
		{"fixed", Sermon{}, title, "Lesung", ""},
		{"title", Sermon{Modes: []string{SermonTitle}}, title, "Lesung | " + title, ""},
		{"title of a rule without item", Sermon{Modes: []string{SermonTitle}}, "", "Lesung | Predigt", ""},
		{"text", Sermon{Modes: []string{SermonText}, German: "10 Fürchte dich nicht."}, title, "Lesung | Jeremia 41, 10 | Fürchte dich nicht. / Hoffnung für alle", ""},
		{"text missing", Sermon{Modes: []string{SermonText}}, title, "Lesung", "noch nicht in der Vorschau eingefügt"},
		{"no passage", Sermon{Modes: []string{SermonText}, German: "Text"}, "Predigt", "Lesung", "keine vollständige Bibelstelle"},
		{"bilingual", Sermon{Modes: []string{SermonBilingual}, German: "10 Fürchte dich nicht.", English: "10 So do not fear."}, title,
			"Lesung | Jeremia 41, 10 | Fürchte dich nicht. / Hoffnung für alle / ‖ / So do not fear. / New International Version", ""},
		{"bilingual without English", Sermon{Modes: []string{SermonBilingual}, German: "Fürchte dich nicht."}, title,
			"Lesung | Jeremia 41, 10 | Fürchte dich nicht. / Hoffnung für alle", "englische Predigttext"},
		{"picture", Sermon{Modes: []string{SermonImage}, Image: filepath.Join("x", "bild.png")}, title, "Lesung | " + title + " | Hintergrundbild bild.png", ""},
		{"picture missing", Sermon{Modes: []string{SermonImage}}, title, "Lesung | " + title, "noch nicht erzeugt"},
		// Several modes one after another, in the order of the page.
		{"several", Sermon{Modes: []string{SermonText, SermonFixed, SermonTitle}, German: "Fürchte dich nicht."}, title,
			"Lesung\nLesung | " + title + "\nLesung | Jeremia 41, 10 | Fürchte dich nicht. / Hoffnung für alle", ""},
	} {
		in := sermonInput(t, c.sermon, c.title)
		if c.title == "" {
			in = input(t, `"NACH" "Lesung" "Predigt"`)
			in.Sermon = c.sermon
		}
		got, warnings := plan(t, in)
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		joined := strings.Join(warnings, "\n")
		if c.warning == "" && joined != "" || !strings.Contains(joined, c.warning) {
			t.Errorf("%s: warnings %q, want %q", c.name, joined, c.warning)
		}
	}
}

func TestSermonItem(t *testing.T) {
	in := input(t, sermonRules+"\n\"Lied\" \"Lied Gesangbuch\" \"Lied\"", "Lied", "Predigt zu Jer 41,10")
	if item := SermonItem(in.Items, in.Rules); item == nil || item.Number != 2 {
		t.Errorf("sermon item = %v", item)
	}
	if item := SermonItem(in.Items[:1], in.Rules); item != nil {
		t.Errorf("without sermon: %v", item)
	}
}

func TestLongPassagePages(t *testing.T) {
	var verses []string
	for i := 1; i <= 12; i++ {
		verses = append(verses, strings.Repeat("Wort ", 14)+"Ende.")
	}
	numbered := func(texts []string) string {
		var b strings.Builder
		for i, text := range texts {
			fmt.Fprintf(&b, "%d %s ", i+1, text)
		}
		return b.String()
	}
	german := numbered(verses)
	pages := pageTexts(bible.Verses(german), textLimit)
	if len(pages) < 2 {
		t.Fatalf("pages %q", pages)
	}
	for _, page := range pages {
		if bible.Length(page) > textLimit {
			t.Errorf("page too long: %d", bible.Length(page))
		}
	}
	if strings.Join(pages, " ") != strings.Join(verses, " ") {
		t.Errorf("text changed: %q", pages)
	}

	// The same verse numbers: the same verses on each slide.
	english := strings.ReplaceAll(german, "Wort", "Word")
	left, right := parallelPages(bible.Verses(german), bible.Verses(english))
	if len(left) != len(right) || len(left) < 3 {
		t.Fatalf("parallel pages %d / %d", len(left), len(right))
	}
	for i := range left {
		if strings.Count(left[i], "Ende.") != strings.Count(right[i], "Ende.") {
			t.Errorf("slide %d: %q / %q", i, left[i], right[i])
		}
	}
	// Different numbers: equal parts.
	left, right = parallelPages(bible.Verses(german), bible.Verses("Ohne Nummern. "+strings.Repeat("Word ", 30)))
	if len(left) != len(right) {
		t.Errorf("parallel pages %d / %d", len(left), len(right))
	}
}

func TestBuildSermon(t *testing.T) {
	dir := t.TempDir()
	picture := filepath.Join(dir, "bild.png")
	if err := os.WriteFile(picture, append([]byte("\x89PNG\r\n\x1a\n"), "Bild"...), 0o600); err != nil {
		t.Fatal(err)
	}
	in := input(t, sermonRules+"\n\"NACH\" \"Lesung\" \"Predigt\"", "Predigt zu Jer 41,10")
	in.Sermon = Sermon{Modes: []string{SermonBilingual}, German: "Fürchte dich nicht.", English: "So do not fear.", Image: picture}
	steps, _, err := Plan(in)
	if err != nil {
		t.Fatal(err)
	}
	// The second slide shows the picture.
	steps[1].Parallel, steps[1].Background = nil, picture
	pkg, err := pptx.Open(pptxtest.File(pptxtest.Options{Template: true}))
	if err != nil {
		t.Fatal(err)
	}
	data, slides, _, err := Build(pkg, steps)
	if err != nil {
		t.Fatal(err)
	}
	if slides != 2 {
		t.Fatalf("%d slides", slides)
	}
	first := zipPart(t, data, "ppt/slides/slide1.xml")
	if !strings.Contains(first, ">So do not fear.<") || strings.Count(first, "<p:sp>") != 2 {
		t.Errorf("parallel texts:\n%s", first)
	}
	if second := zipPart(t, data, "ppt/slides/slide2.xml"); !strings.Contains(second, "<p:bg>") {
		t.Errorf("background missing:\n%s", second)
	}
	steps[1].Background = filepath.Join(dir, "fehlt.png")
	if _, _, _, err := Build(pkg, steps); err == nil || !strings.Contains(err.Error(), "hintergrundbild") {
		t.Errorf("missing picture: %v", err)
	}
}
