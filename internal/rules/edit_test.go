package rules

import (
	"fmt"
	"strings"
	"testing"

	"github.com/janmz/churchtools-slides/internal/agenda"
)

func render(t *testing.T, old string, rows []Row) string {
	t.Helper()
	data, err := Render([]byte(old), rows)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRenderUnchanged(t *testing.T) {
	for _, text := range []string{
		string(DefaultFile),
		"# Kopf\r\n\r\n\"A\"   \"B\" \"Lied\" # Ende\r\n\r\n# Schluss\r\n",
		"\"A\" \"\" \"Statisch-X, Statisch-Y, Lied\"\n\"A\" \"B\"\n",
	} {
		want := strings.ReplaceAll(text, "\r\n", "\n")
		got := strings.ReplaceAll(render(t, text, Rows([]byte(text))), "\r\n", "\n")
		if got != want || strings.Contains(text, "\r\n") != strings.Contains(render(t, text, Rows([]byte(text))), "\r\n") {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}

func TestRenderChanges(t *testing.T) {
	old := `# Kopf

# zu A
"A"  "T1"  "Lied"   # hinten

# frei

# zu B
"B"  "T2"  "Tagesvers, Lieder"
# zu C
"C"  ""    "Statisch-X, Statisch-Y"
# Ende
`
	rows := Rows([]byte(old))
	if len(rows) != 4 || rows[2].Template != "X" || rows[3].Template != "Y" || rows[2].Line != rows[3].Line {
		t.Fatalf("rows = %+v", rows)
	}
	a, b, c1, c2 := rows[0], rows[1], rows[2], rows[3]
	a.Template = `T "neu"`
	added := Row{Position: "Neu", Template: "Eins, zwei", Contents: []Content{Static, SongList}}

	// Changed, moved and new rules; comments go with their rule.
	got := render(t, old, []Row{c1, c2, a, added, b})
	want := []string{"# Kopf", "", "# zu C", `"C"  ""    "Statisch-X, Statisch-Y"`, "# zu A", `"A" "T ""neu""" "Lied" # hinten`,
		`"Neu" "Eins, zwei" "Statisch, Lieder"`, "", "# frei", "", "# zu B", `"B"  "T2"  "Tagesvers, Lieder"`, "# Ende"}
	gotLines := strings.Split(strings.TrimSpace(got), "\n")
	if len(gotLines) != len(want) {
		t.Fatalf("got:\n%s", got)
	}
	for i := range want {
		if strings.Join(strings.Fields(gotLines[i]), " ") != strings.Join(strings.Fields(want[i]), " ") {
			t.Errorf("line %d: %q, want %q", i+1, gotLines[i], want[i])
		}
	}
	set := parse(t, got)
	if got := contents(set.For(agenda.Item{Title: "Neu"})); got != "Statisch@Eins, zwei,Lieder@Eins, zwei" {
		t.Error(got)
	}

	// Deleted rules take their comment along, free comments stay.
	got = render(t, old, []Row{a, c1})
	for _, gone := range []string{"zu B", `"B"`, "Statisch-Y"} {
		if strings.Contains(got, gone) {
			t.Errorf("%s still in:\n%s", gone, got)
		}
	}
	for _, kept := range []string{"# Kopf", "# frei", "# zu C", "Statisch-X", "# Ende"} {
		if !strings.Contains(got, kept) {
			t.Errorf("%s missing in:\n%s", kept, got)
		}
	}
}

func TestRenderRejects(t *testing.T) {
	for _, row := range []Row{
		{Position: "", Template: "T", Contents: []Content{Song}},
		{Position: "A", Template: "T"},
		{Position: "A", Template: "T", Contents: []Content{"Unsinn"}},
		{Position: "A\n\"B\"", Template: "T", Contents: []Content{Song}},
		{Raw: "kaputt", Error: "x"},
	} {
		if data, err := Render([]byte(`"A" "T" "Lied"`), []Row{row}); err == nil {
			t.Errorf("%+v accepted: %s", row, data)
		}
	}
}

func TestPositionName(t *testing.T) {
	for _, tt := range []struct{ kind, title, want string }{
		{"text", "Eingangslied GB 42,1-4 Schöpfer", "Eingangslied"},
		{"text", "Lesung: Jesaja 60,1-3", "Lesung"},
		{"text", "Lesung Jes 60", "Lesung Jes"},
		{"text", "3. Begrüßung", "Begrüßung"},
		{"text", "Zeit der Gemeinschaft – Saal", "Zeit der Gemeinschaft"},
		{"text", "Schöpfer der Welt GB 42", ""},
		{"song", "Rückenwind", ""},
		{"song", "Lied: Rückenwind", "Lied"},
		{"text", "Lobpreis-Lied: Ein Licht", "Lobpreis-Lied"},
		{"text", "Eröffnungslied: Es ist ein Ros entsprungen", "Eröffnungslied"},
		{"header", "Beginn", "Beginn"},
		{"text", "***", ""},
	} {
		if got := PositionName(agenda.Item{Type: tt.kind, Title: tt.title}); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.title, got, tt.want)
		}
	}
}

func TestChoicesAreValid(t *testing.T) {
	if len(ContentOptions()) != len(contentInfo) {
		t.Error("content missing in the editor")
	}
	for _, name := range CommonPositions {
		if _, err := parseRule(1, `"`+name+`" "T" "Lied"`); err != nil {
			t.Error(err)
		}
	}
}

func TestPullRule(t *testing.T) {
	set := parse(t, `"Lesung" "Lesung" "Vorziehen-Hören, Lesung"
"Predigt" "Hören" "Vorziehen"`)
	if got := contents(set.For(agenda.Item{Title: "Lesung", Number: 1})); got != "Vorziehen@Hören,Lesung@Lesung" {
		t.Errorf("Lesung: %s", got)
	}
	if got := contents(set.For(agenda.Item{Title: "Predigt", Number: 2})); got != "Vorziehen@Hören" {
		t.Errorf("Predigt: %s", got)
	}
	// The pulled template belongs to the content, not to the row.
	if got := fmt.Sprint(Rows([]byte(`"Predigt" "Hören" "Vorziehen"
"Lesung" "Lesung" "Vorziehen-Hören, Lesung"
"Lied" "" "Vorziehen-Hören"`))); got != "[{1 Predigt  [Vorziehen-Hören]  } {2 Lesung Lesung [Vorziehen-Hören Lesung]  } {3 Lied  [Vorziehen-Hören]  }]" {
		t.Errorf("rows: %s", got)
	}
	old := []byte("\"Predigt\" \"Hören\" \"Vorziehen\"\n\"Stille\" \"\" \"Keine Folie\"\n")
	if got, err := Render(old, Rows(old)); err != nil || string(got) != string(old) {
		t.Errorf("unchanged lines rewritten: %q, %v", got, err)
	}
	line, err := Row{Position: "Lesung", Contents: []Content{"Vorziehen-Hören"}}.format()
	if err != nil || !strings.Contains(line, `"Vorziehen-Hören"`) {
		t.Errorf("%s, %v", line, err)
	}
	if _, err := (Row{Position: "Lesung", Template: "Hören", Contents: []Content{Pull}}).format(); err == nil {
		t.Error("pull without its template accepted")
	}
	if Content("Vorziehen-Hören").NeedsItem() || !Content("Titel übernehmen").NeedsItem() {
		t.Error("NeedsItem")
	}
}

func TestNoSlideAndCatchAll(t *testing.T) {
	set := parse(t, `"Lied" "Lied Gesangbuch" "Lied"
"Stille" "" "Keine Folie"
"*" "Informationen" "Titel übernehmen"`)
	for _, tt := range []struct {
		item agenda.Item
		want string
	}{
		{agenda.Item{Type: "text", Title: "Stille"}, "Keine Folie@"},
		{agenda.Item{Type: "text", Title: "Tauferinnerung"}, "Titel übernehmen@Informationen"},
		{agenda.Item{Type: "text", Title: "Lied: Rückenwind"}, "Lied@Lied Gesangbuch"},
		{agenda.Item{Type: agenda.TypeHeader, Title: "Hören"}, ""},
		{agenda.Item{Type: "text", Title: "", Number: 3}, ""},
	} {
		if got := contents(set.For(tt.item)); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.item.Title, got, tt.want)
		}
	}
	for _, bad := range []string{`"Stille" "Trennfolie" "Keine Folie"`, `"Stille" "" "Keine Folie, Statisch-X"`} {
		if _, err := Parse([]byte(bad)); err == nil || !strings.Contains(err.Error(), "Keine Folie") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	line, err := Row{Position: "Stille", Contents: []Content{NoSlide}}.format()
	if err != nil || !strings.Contains(line, `""`) {
		t.Errorf("%s, %v", line, err)
	}
	if got := contents(parse(t, `"Musik" "" "Sonderlied"`).For(agenda.Item{Title: "Musik"})); got != "Sonderlied@Lied Gesangbuch" {
		t.Errorf("default template of Sonderlied: %s", got)
	}
}

func TestMatchRows(t *testing.T) {
	rows := []Row{
		{Position: "VOR", Template: "Begrüßung", Contents: []Content{Verse}},
		{Position: "*lied", Template: "Lied Gesangbuch", Contents: []Content{Song}},
		{Position: "Lesung", Template: "Lesung", Contents: []Content{Reading}},
		{Raw: "kaputt", Error: "fehlerhaft"},
		{Position: "lesung", Contents: []Content{"Vorziehen-Hören"}},
		{Position: "Gebet"}, // new, still incomplete
	}
	for title, want := range map[string]string{
		"Eingangslied GB 42": "[1]", "Lesung: Jes 60": "[2 4]", "Gebet": "[5]", "Kollekte": "[]",
	} {
		if got := fmt.Sprint(MatchRows(rows, agenda.Item{Type: "text", Title: title})); got != want {
			t.Errorf("%q: %s, want %s", title, got, want)
		}
	}
	set, err := ParseRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if got := contents(set.For(agenda.Item{Title: "Lesung"})); got != "Lesung@Lesung,Vorziehen@Hören" {
		t.Errorf("parsed rows: %s", got)
	}
	if len(set.Before()) != 1 || set.Before()[0].Line != 1 {
		t.Errorf("line of row 1: %+v", set.Before())
	}
}

func TestCollectionRows(t *testing.T) {
	rows := []Row{
		{Position: "Lied", Template: "Lied Gesangbuch", Contents: []Content{Song}},
		{Position: "kollektelied", Template: "Lied Gesangbuch Kollekte", Contents: []Content{CollectionSong}},
		{Position: "Kollektelied", Template: "Trennfolie weiß", Contents: []Content{Sermon}},
	}
	collection := agenda.Item{Type: "text", Title: "Lied: Großer Gott GB 331", Note: "Kollekte"}
	plain := agenda.Item{Type: "text", Title: "Lied: Großer Gott GB 331"}
	if got := fmt.Sprint(MatchRows(rows, collection), MatchRows(rows, plain)); got != "[1 2] [0]" {
		t.Errorf("rows: %s", got)
	}
	set, err := ParseRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if got := contents(set.For(collection)) + " / " + contents(set.For(plain)); got != "Kollektelied@Lied Gesangbuch Kollekte,Predigt@Trennfolie weiß / Lied@Lied Gesangbuch" {
		t.Errorf("set: %s", got)
	}
	if got := Suggest(collection); got != CollectionPosition {
		t.Errorf("suggestion: %s", got)
	}
	if got := set.For(agenda.Item{Type: "text", Title: "Kollektelied"}); got != nil {
		t.Errorf("title without song: %v", got)
	}
}

func TestSuggest(t *testing.T) {
	for _, tt := range []struct {
		item agenda.Item
		want string
	}{
		{agenda.Item{Type: "text", Title: "Fürbitten für die Welt", Number: 4}, "Fürbitten für die Welt"},
		{agenda.Item{Type: "text", Title: "Lesung: Jes 60", Number: 4}, "Lesung"},
		{agenda.Item{Type: "song", Title: "Rückenwind", Number: 2}, "Lied"},
		{agenda.Item{Type: "text", Title: "***", Number: 7}, "7"},
		{agenda.Item{Type: "header", Title: "H Ö R E N"}, "H Ö R E N"},
		{agenda.Item{Type: "header", Title: "---"}, ""},
	} {
		if got := Suggest(tt.item); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.item.Title, got, tt.want)
		} else if got != "" && MatchRows([]Row{{Position: got}}, tt.item) == nil {
			t.Errorf("%q: suggestion %q does not fit", tt.item.Title, got)
		}
	}
}
