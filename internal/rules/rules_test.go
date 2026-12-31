package rules

import (
	"strings"
	"testing"

	"github.com/janmz/churchtools-slides/internal/agenda"
)

func parse(t *testing.T, text string) *Set {
	t.Helper()
	set, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func contents(actions []Action) string {
	names := make([]string, len(actions))
	for i, a := range actions {
		names[i] = string(a.Content) + "@" + a.Template
	}
	return strings.Join(names, ",")
}

func TestDefaultFile(t *testing.T) {
	set := parse(t, string(DefaultFile))
	if got := contents(set.Before()); got != "Tagesvers@Begrüßung,Lieder@Begrüßung" {
		t.Errorf("before = %s", got)
	}
	if got := contents(set.After()); got != "NächsterGoDi@Nächster Gottesdienst (Freitext)" {
		t.Errorf("after = %s", got)
	}
	for title, want := range map[string]string{
		"Eingangslied GB 42":             "Lied@Lied Gesangbuch",
		"Schöpfer der Welt GB 42":        "Lied@Lied Gesangbuch",
		"Schlusslied: Rückenwind":        "Lied@Lied Gesangbuch",
		"Lobpreis-Lied: Ein Licht":       "Lied@Lied Gesangbuch",
		"Eröffnungslied: Es ist ein Ros": "Lied@Lied Gesangbuch",
		"Schriftlesung Jes 60,1":         "Lesung@Lesung",
		"Predigt: Licht":                 "Predigt@Trennfolie weiß",
		"Abkündigungen":                  "",
	} {
		if got := contents(set.For(agenda.Item{Type: "text", Title: title, Number: 1})); got != want {
			t.Errorf("%q: got %q, want %q", title, got, want)
		}
	}
	if got := contents(set.For(agenda.Item{Type: agenda.TypeSong, Title: "Rückenwind"})); got == "" {
		t.Error("linked song has no rule")
	}
}

func TestPositionsAndOrder(t *testing.T) {
	set := parse(t, "\ufeff# Kommentar\r\n"+
		`"3" "Inhalt" "Statisch-Kirchenkaffee" # dritter Punkt`+"\r\n"+
		`"Zeit der Gemeinschaft" "" "Statisch-Zeit der Gemeinschaft, Lieder"`+"\n"+
		`"zeit der gemeinschaft" "Titel ""X""" "predigt"`+"\n")
	if got := contents(set.For(agenda.Item{Title: "Zeit der Gemeinschaft", Number: 3})); got != "Statisch@Kirchenkaffee" {
		t.Errorf("number: %s", got)
	}
	want := `Statisch@Zeit der Gemeinschaft,Lieder@Begrüßung,Predigt@Titel "X"`
	if got := contents(set.For(agenda.Item{Title: "Heute: Zeit der Gemeinschaft!", Number: 1})); got != want {
		t.Errorf("name: %s", got)
	}
	if got := set.For(agenda.Item{Title: "Gemeinschaft der Zeit"}); got != nil {
		t.Errorf("wrong order matched: %v", got)
	}
}

func TestParseReportsAllErrors(t *testing.T) {
	_, err := Parse([]byte("\"A\" \"B\"\n\"A\" \"B\" \"Unsinn\"\n„A“ \"B\" \"Lied\"\n\"A\" \"B\" \"Lied\n\"A\" \"\" \"Statisch-\"\n\"\" \"B\" \"Lied\""))
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"Zeile 1", "Zeile 2", "Zeile 3", "Zeile 4", "Zeile 5", "Zeile 6", "Unsinn"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q missing in:\n%v", want, err)
		}
	}
	for _, bad := range []string{"", "# nur Kommentar", "\xff\xfe"} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
