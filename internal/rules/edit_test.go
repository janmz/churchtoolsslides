package rules

import (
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
